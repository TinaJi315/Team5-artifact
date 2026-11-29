package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------------------
// state machine

// step is one allowed move: to which status, and who may take it.
// by is "seller" (the consignment's own seller), "staff" (role staff|admin) or "system" (by == nil; done by the order and payout code).
type step struct{ to, by string }

var consignNext = map[string][]step{
	"applied":             {{"accepted_for_intake", "staff"}, {"rejected", "staff"}},
	"accepted_for_intake": {{"received", "staff"}},
	"received":            {{"testing", "staff"}},
	"testing":             {{"tested", "staff"}, {"return_requested", "staff"}}, // staff may send a (re)tested PC back
	"tested":              {{"price_proposed", "staff"}, {"return_requested", "staff"}},
	"price_proposed":      {{"listed", "seller"}, {"countered", "seller"}, {"return_requested", "seller"}},
	"countered":           {{"listed", "staff"}, {"price_proposed", "staff"}},
	"listed":              {{"return_requested", "seller"}, {"reserved", "system"}},
	"reserved":            {{"listed", "system"}, {"sold", "system"}},
	"sold":                {{"payout_recorded", "system"}, {"testing", "system"}},
	"return_requested":    {{"returned", "staff"}},
}

var consignStatuses = map[string]bool{"applied": true, "rejected": true, "accepted_for_intake": true, "received": true,
	"testing": true, "tested": true, "price_proposed": true, "countered": true, "listed": true, "reserved": true,
	"sold": true, "payout_recorded": true, "return_requested": true, "returned": true}

// listedLike statuses use the stored final price and fee.
var listedLike = map[string]bool{"listed": true, "reserved": true, "sold": true, "payout_recorded": true}

// testKeys is the test checklist. wifi may be null (no Wi-Fi in the PC).
var testKeys = []string{"boots", "cpu_stress", "gpu_stress", "benchmark", "storage_health", "ports", "wifi"}

var staffSlots = map[string]bool{"photo_front": true, "photo_side": true, "photo_inside": true, "photo_ports": true,
	"test_cpu": true, "test_gpu": true, "test_benchmark": true}

// moveConsignment is the only way a consignment changes status. It row-locks the consignment, checks the move
// against consignNext and the actor, checks what the new status needs, applies the move's own field changes,
// writes the event and notifies the seller. by == nil means a system step.
func (s *Server) moveConsignment(ctx context.Context, tx pgx.Tx, id int64, to string, by *User, note string) error {
	var (
		from, intake, review, arrival string
		sellerID                      int64
		cpuID, gpuID, ram, storage    *int
		grade                         *string
		tests                         map[string]json.RawMessage
		proposed, counter             *int
		counterUsed                   bool
	)
	err := tx.QueryRow(ctx, `SELECT status, seller_id, intake_instructions, review_note, arrival_condition,
		cpu_id, gpu_id, ram_gb, storage_gb, grade, tests, proposed_cents, counter_cents, counter_used
		FROM consignments WHERE id = $1 FOR UPDATE`, id).
		Scan(&from, &sellerID, &intake, &review, &arrival, &cpuID, &gpuID, &ram, &storage, &grade, &tests,
			&proposed, &counter, &counterUsed)
	if err != nil {
		return err
	}
	var st *step
	for i, x := range consignNext[from] {
		if x.to == to {
			st = &consignNext[from][i]
		}
	}
	if st == nil {
		return badRequest("a consignment that is %s can't move to %s", strings.ReplaceAll(from, "_", " "), strings.ReplaceAll(to, "_", " "))
	}
	switch st.by {
	case "system":
		if by != nil {
			return forbidden("that step happens on its own")
		}
	case "seller":
		if by == nil || by.ID != sellerID {
			return forbidden("only the seller can do that")
		}
	case "staff":
		if !isStaff(by) {
			return forbidden("staff only")
		}
	}

	// what the new status needs
	switch to {
	case "accepted_for_intake":
		if intake == "" {
			return badRequest("intake instructions are needed (drop-off or ship-to details)")
		}
	case "rejected":
		if review == "" {
			return badRequest("a reason is needed")
		}
	case "received":
		if arrival == "" {
			return badRequest("the condition on arrival is needed")
		}
	case "tested":
		if missing, err := sheetMissing(ctx, tx, id, cpuID, gpuID, ram, storage, grade, tests); err != nil {
			return err
		} else if len(missing) > 0 {
			return badRequest("test sheet incomplete: %s", strings.Join(missing, ", "))
		}
	case "price_proposed":
		if from == "tested" && proposed == nil {
			return badRequest("a proposed price is needed")
		}
	case "countered":
		if counterUsed {
			return badRequest("you can counter only once")
		}
		if counter == nil {
			return badRequest("a counter price is needed")
		}
	}

	// the move's own field changes
	set := ""
	var args []any
	switch {
	case to == "received":
		set = ", received_at = now()"
	case to == "testing":
		// a PC (re)entering testing gets a fresh price later: no stale offer, counter or final price survives
		set = ", proposed_cents = NULL, counter_cents = NULL, final_cents = NULL"
	case to == "countered":
		set = ", counter_used = true"
	case to == "price_proposed" && from == "tested":
		// a fresh proposal (also after a returned PC is retested): the seller may counter once again
		set = ", counter_used = false, counter_cents = NULL"
	case to == "listed" && (from == "price_proposed" || from == "countered"):
		fee, err := s.feePercent(ctx)
		if err != nil {
			return err
		}
		price := proposed
		if from == "countered" {
			price = counter
		}
		set = ", final_cents = $3, fee_percent = $4, listed_at = now()"
		args = append(args, *price, fee)
	}
	if _, err := tx.Exec(ctx, `UPDATE consignments SET status = $2, updated_at = now()`+set+` WHERE id = $1`,
		append([]any{id, to}, args...)...); err != nil {
		return err
	}

	if err := s.logConsignStep(ctx, tx, id, sellerID, to, by, note); err != nil {
		return err
	}

	if to == "listed" {
		// becoming listed (accepted, or back from reserved): match against open buy tickets;
		// pairs already matched are not notified again
		return s.recordMatches(ctx, tx, nil, &id)
	}
	return nil
}

// logConsignStep writes the event for a status change already made and notifies the seller.
// by == nil means a system step.
func (s *Server) logConsignStep(ctx context.Context, tx pgx.Tx, id, sellerID int64, to string, by *User, note string) error {
	var userID *int64
	if by != nil {
		userID = &by.ID
	}
	if _, err := tx.Exec(ctx, `INSERT INTO consignment_events (consignment_id, status, note, user_id) VALUES ($1, $2, $3, $4)`,
		id, to, note, userID); err != nil {
		return err
	}
	return s.notify(ctx, tx, sellerID, "consignment", map[string]any{"consignment_id": id, "status": to, "note": note})
}

// sheetMissing names what the test sheet still lacks before a consignment can be marked tested.
func sheetMissing(ctx context.Context, tx pgx.Tx, id int64, cpuID, gpuID, ram, storage *int, grade *string, tests map[string]json.RawMessage) ([]string, error) {
	var missing []string
	if cpuID == nil {
		missing = append(missing, "CPU")
	}
	if gpuID == nil {
		missing = append(missing, "GPU")
	}
	if ram == nil {
		missing = append(missing, "RAM")
	}
	if storage == nil {
		missing = append(missing, "storage")
	}
	if grade == nil {
		missing = append(missing, "grade")
	}
	for _, k := range testKeys {
		v, ok := tests[k]
		if !ok || (k != "wifi" && isNull(v)) {
			missing = append(missing, "test "+k)
		}
	}
	var photos, cpuShot, gpuShot bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE(bool_or(slot LIKE 'photo\_%'), false),
		COALESCE(bool_or(slot = 'test_cpu'), false), COALESCE(bool_or(slot = 'test_gpu'), false)
		FROM consignment_files WHERE consignment_id = $1`, id).Scan(&photos, &cpuShot, &gpuShot); err != nil {
		return nil, err
	}
	if !photos {
		missing = append(missing, "a listing photo")
	}
	if !cpuShot {
		missing = append(missing, "CPU test screenshot")
	}
	if !gpuShot {
		missing = append(missing, "GPU test screenshot")
	}
	return missing, nil
}

func isNull(v json.RawMessage) bool { return len(v) == 0 || string(bytes.TrimSpace(v)) == "null" }

func (s *Server) feePercent(ctx context.Context) (int, error) {
	return s.settingInt(ctx, "fee_percent")
}

// feeCents is price × percent / 100, rounded half up, in whole cents.
func feeCents(price, percent int) int { return (price*percent + 50) / 100 }

// ---------------------------------------------------------------------------
// price references

type newPCRef struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	PriceCents int    `json:"price_cents"`
}

// priceRefs gives staff two references for a price proposal: the eBay used going rate for the GPU (median of the
// tracker's latest daily window with sales; nil without a tracker) and the cheapest active new PC whose BOM CPU and
// GPU both score at least as high as the consigned PC's (nil if none).
func (s *Server) priceRefs(ctx context.Context, cpuID, gpuID int64) (usedGPUCents *int, newPC *newPCRef) {
	if s.tracker != nil && gpuID != 0 {
		var card *int
		if err := s.db.QueryRow(ctx, `SELECT tracker_used_card_id FROM hw_models WHERE id = $1`, gpuID).Scan(&card); err != nil {
			log.Printf("price refs: %v", err)
		} else if card != nil {
			var cents int
			err := s.tracker.QueryRow(ctx, `SELECT round(median_price * 100)::int FROM used_daily
				WHERE card_id = $1 AND sales > 0 AND median_price IS NOT NULL ORDER BY day DESC LIMIT 1`, *card).Scan(&cents)
			if err == nil {
				usedGPUCents = &cents
			} else if !errors.Is(err, pgx.ErrNoRows) {
				log.Printf("price refs tracker: %v", err)
			}
		}
	}
	if cpuID != 0 && gpuID != 0 {
		var p newPCRef
		err := s.db.QueryRow(ctx, `
			SELECT p.slug, p.name, p.price_cents FROM products p
			WHERE p.active
			  AND EXISTS (SELECT 1 FROM product_parts pp JOIN parts pa ON pa.id = pp.part_id JOIN hw_models m ON m.id = pa.hw_model_id
			              WHERE pp.product_id = p.id AND pa.category = 'cpu' AND m.score >= (SELECT score FROM hw_models WHERE id = $1))
			  AND EXISTS (SELECT 1 FROM product_parts pp JOIN parts pa ON pa.id = pp.part_id JOIN hw_models m ON m.id = pa.hw_model_id
			              WHERE pp.product_id = p.id AND pa.category = 'gpu' AND m.score >= (SELECT score FROM hw_models WHERE id = $2))
			ORDER BY p.price_cents, p.id LIMIT 1`, cpuID, gpuID).Scan(&p.Slug, &p.Name, &p.PriceCents)
		if err == nil {
			newPC = &p
		} else if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("price refs: %v", err)
		}
	}
	return usedGPUCents, newPC
}

// ---------------------------------------------------------------------------
// reading

type consignFile struct {
	ID   int64  `json:"id"`
	Slot string `json:"slot"`
	Path string `json:"path"`
}

type priceRefsJSON struct {
	UsedGPUCents *int      `json:"used_gpu_cents"`
	NewPC        *newPCRef `json:"new_pc"`
}

type consignJSON struct {
	ID                 int64           `json:"id"`
	Status             string          `json:"status"`
	Description        string          `json:"description"`
	City               string          `json:"city"`
	Handoff            string          `json:"handoff"`
	Phone              string          `json:"phone"`
	ReviewNote         string          `json:"review_note"`
	IntakeInstructions string          `json:"intake_instructions"`
	ReceivedAt         *time.Time      `json:"received_at"`
	ArrivalCondition   string          `json:"arrival_condition"`
	CPUID              *int            `json:"cpu_id"`
	CPUName            *string         `json:"cpu_name"`
	GPUID              *int            `json:"gpu_id"`
	GPUName            *string         `json:"gpu_name"`
	RAMGB              *int            `json:"ram_gb"`
	StorageGB          *int            `json:"storage_gb"`
	Grade              *string         `json:"grade"`
	ConditionNotes     string          `json:"condition_notes"`
	Tests              json.RawMessage `json:"tests"`
	ProposedCents      *int            `json:"proposed_cents"`
	CounterCents       *int            `json:"counter_cents"`
	CounterUsed        bool            `json:"counter_used"`
	FinalCents         *int            `json:"final_cents"`
	PriceCents         *int            `json:"price_cents"` // the price in play: proposed, counter or final
	FeePercent         int             `json:"fee_percent"`
	FeeCents           *int            `json:"fee_cents"`
	PayoutCents        *int            `json:"payout_cents"`
	ListedAt           *time.Time      `json:"listed_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	Events             []eventJSON     `json:"events,omitempty"`
	Files              []consignFile   `json:"files,omitempty"`
	// staff only
	SellerEmail string         `json:"seller_email,omitempty"`
	SellerName  string         `json:"seller_name,omitempty"`
	PriceRefs   *priceRefsJSON `json:"price_refs,omitempty"`

	storedFee *int
}

const consignSelect = `SELECT c.id, c.status, c.description, c.city, c.handoff, c.phone, c.review_note, c.intake_instructions,
	c.received_at, c.arrival_condition, c.cpu_id, cm.name, c.gpu_id, gm.name, c.ram_gb, c.storage_gb, c.grade,
	c.condition_notes, c.tests, c.proposed_cents, c.counter_cents, c.counter_used, c.final_cents, c.fee_percent,
	c.listed_at, c.created_at, c.updated_at, u.email, u.display_name
	FROM consignments c JOIN users u ON u.id = c.seller_id
	LEFT JOIN hw_models cm ON cm.id = c.cpu_id LEFT JOIN hw_models gm ON gm.id = c.gpu_id `

func scanConsign(row pgx.Row) (*consignJSON, error) {
	c := &consignJSON{}
	err := row.Scan(&c.ID, &c.Status, &c.Description, &c.City, &c.Handoff, &c.Phone, &c.ReviewNote, &c.IntakeInstructions,
		&c.ReceivedAt, &c.ArrivalCondition, &c.CPUID, &c.CPUName, &c.GPUID, &c.GPUName, &c.RAMGB, &c.StorageGB, &c.Grade,
		&c.ConditionNotes, &c.Tests, &c.ProposedCents, &c.CounterCents, &c.CounterUsed, &c.FinalCents, &c.storedFee,
		&c.ListedAt, &c.CreatedAt, &c.UpdatedAt, &c.SellerEmail, &c.SellerName)
	return c, err
}

// fillMoney sets the price in play, fee and payout. The fee percent is the current setting until listed, then the stored one.
func (c *consignJSON) fillMoney(currentFee int) {
	c.FeePercent = currentFee
	if listedLike[c.Status] && c.storedFee != nil {
		c.FeePercent = *c.storedFee
	}
	switch {
	case c.Status == "price_proposed":
		c.PriceCents = c.ProposedCents
	case c.Status == "countered":
		c.PriceCents = c.CounterCents
	case listedLike[c.Status]:
		c.PriceCents = c.FinalCents
	}
	if c.PriceCents != nil {
		fee := feeCents(*c.PriceCents, c.FeePercent)
		payout := *c.PriceCents - fee
		c.FeeCents, c.PayoutCents = &fee, &payout
	}
}

func (s *Server) listConsignments(ctx context.Context, where string, args ...any) ([]*consignJSON, error) {
	fee, err := s.feePercent(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, consignSelect+where+` ORDER BY c.updated_at DESC, c.id DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*consignJSON, error) { return scanConsign(r) })
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		c.fillMoney(fee)
	}
	return list, nil
}

// loadConsignment reads one consignment with its events and files.
func (s *Server) loadConsignment(ctx context.Context, id int64) (*consignJSON, error) {
	list, err := s.listConsignments(ctx, `WHERE c.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, notFound()
	}
	c := list[0]
	if c.Events, err = loadEvents(ctx, s.db, "consignment_events", "consignment_id", id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT id, slot, path FROM consignment_files WHERE consignment_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	if c.Files, err = pgx.CollectRows(rows, pgx.RowToStructByPos[consignFile]); err != nil {
		return nil, err
	}
	return c, nil
}

// sellerView hides staff-only fields.
func (c *consignJSON) sellerView() *consignJSON {
	c.SellerEmail, c.SellerName, c.PriceRefs = "", "", nil
	return c
}

// ---------------------------------------------------------------------------
// seller routes

func (s *Server) handleConsignApply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Description string `json:"description"`
		City        string `json:"city"`
		Handoff     string `json:"handoff"`
		Phone       string `json:"phone"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Description, in.City, in.Phone = strings.TrimSpace(in.Description), strings.TrimSpace(in.City), strings.TrimSpace(in.Phone)
	switch {
	case in.Description == "" || len([]rune(in.Description)) > 3000:
		fail(w, badRequest("describe the PC (up to 3000 characters)"))
		return
	case in.City == "" || len([]rune(in.City)) > 80:
		fail(w, badRequest("enter your city"))
		return
	case in.Handoff != "dropoff" && in.Handoff != "ship":
		fail(w, badRequest("handoff must be dropoff or ship"))
		return
	case in.Phone == "" || len([]rune(in.Phone)) > 40:
		fail(w, badRequest("enter a contact phone"))
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	var id int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO consignments (seller_id, description, city, handoff, phone)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, u.ID, in.Description, in.City, in.Handoff, in.Phone).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO consignment_events (consignment_id, status, user_id) VALUES ($1, 'applied', $2)`, id, u.ID)
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

// ownConsignment returns the status of a consignment the current user is selling; others get 404.
func (s *Server) ownConsignment(ctx context.Context, q querier, r *http.Request, lock bool) (int64, string, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, "", err
	}
	sql := `SELECT status FROM consignments WHERE id = $1 AND seller_id = $2`
	if lock {
		sql += ` FOR UPDATE`
	}
	var status string
	if err := q.QueryRow(ctx, sql, id, currentUser(r).ID).Scan(&status); err != nil {
		return 0, "", err
	}
	return id, status, nil
}

func (s *Server) handleMyConsignments(w http.ResponseWriter, r *http.Request) {
	list, err := s.listConsignments(r.Context(), `WHERE c.seller_id = $1`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	for _, c := range list {
		c.sellerView()
	}
	writeJSON(w, 200, map[string]any{"consignments": list})
}

func (s *Server) handleMyConsignment(w http.ResponseWriter, r *http.Request) {
	id, _, err := s.ownConsignment(r.Context(), s.db, r, false)
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.loadConsignment(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, c.sellerView())
}

const maxSellerPhotos = 10

func (s *Server) handleConsignPhoto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, status, err := s.ownConsignment(ctx, s.db, r, false)
	if err != nil {
		fail(w, err)
		return
	}
	if status != "applied" {
		fail(w, badRequest("photos can be added only while the application is open"))
		return
	}
	path, err := s.readImage(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, status, err = s.ownConsignment(ctx, tx, r, true); err != nil {
			return err
		}
		if status != "applied" {
			return badRequest("photos can be added only while the application is open")
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM consignment_files WHERE consignment_id = $1 AND slot = 'seller_photo'`, id).Scan(&n); err != nil {
			return err
		}
		if n >= maxSellerPhotos {
			return badRequest("up to %d photos", maxSellerPhotos)
		}
		_, err := tx.Exec(ctx, `INSERT INTO consignment_files (consignment_id, slot, path) VALUES ($1, 'seller_photo', $2)`, id, path)
		return err
	})
	if err != nil {
		s.removeUpload(path)
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"path": path})
}

func (s *Server) handleConsignRespond(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action       string `json:"action"`
		CounterCents *int   `json:"counter_cents"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	u := currentUser(r)
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		id, status, err := s.ownConsignment(ctx, tx, r, true)
		if err != nil {
			return err
		}
		need, to := "price_proposed", ""
		switch in.Action {
		case "accept":
			to = "listed"
		case "counter":
			to = "countered"
		case "decline":
			to = "return_requested"
		case "withdraw":
			need, to = "listed", "return_requested"
		default:
			return badRequest("action must be accept, counter, decline or withdraw")
		}
		if status != need {
			if need == "listed" {
				return badRequest("only a listed PC can be withdrawn")
			}
			return badRequest("there is no price to answer right now")
		}
		note := ""
		if in.Action == "counter" {
			if in.CounterCents == nil || *in.CounterCents < 100 || *in.CounterCents > 10_000_000 {
				return badRequest("enter your price")
			}
			if _, err := tx.Exec(ctx, `UPDATE consignments SET counter_cents = $2 WHERE id = $1 AND NOT counter_used`, id, *in.CounterCents); err != nil {
				return err
			}
			note = "counter " + strconv.Itoa(*in.CounterCents) + " cents"
		}
		return s.moveConsignment(ctx, tx, id, to, u, note)
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---------------------------------------------------------------------------
// staff routes

func (s *Server) handleAdminConsignments(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	where, args := "", []any{}
	if status != "" {
		if !consignStatuses[status] {
			fail(w, badRequest("unknown status"))
			return
		}
		where, args = `WHERE c.status = $1`, []any{status}
	}
	list, err := s.listConsignments(r.Context(), where, args...)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"consignments": list})
}

func (s *Server) handleAdminConsignment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.loadConsignment(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	var cpu, gpu int64
	if c.CPUID != nil {
		cpu = int64(*c.CPUID)
	}
	if c.GPUID != nil {
		gpu = int64(*c.GPUID)
	}
	c.PriceRefs = &priceRefsJSON{}
	c.PriceRefs.UsedGPUCents, c.PriceRefs.NewPC = s.priceRefs(r.Context(), cpu, gpu)
	writeJSON(w, 200, c)
}

// handleAdminConsignMove moves a consignment, first saving the fields the move needs.
func (s *Server) handleAdminConsignMove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		To                 string  `json:"to"`
		Note               string  `json:"note"`
		IntakeInstructions *string `json:"intake_instructions"`
		ArrivalCondition   *string `json:"arrival_condition"`
		ProposedCents      *int    `json:"proposed_cents"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 2000 {
		fail(w, badRequest("note is too long"))
		return
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM consignments WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		text := func(p *string, max int, col string) error {
			if p == nil {
				return nil
			}
			v := strings.TrimSpace(*p)
			if len([]rune(v)) > max {
				return badRequest("%s is too long", strings.ReplaceAll(col, "_", " "))
			}
			_, err := tx.Exec(ctx, `UPDATE consignments SET `+col+` = $2 WHERE id = $1`, id, v)
			return err
		}
		switch in.To {
		case "accepted_for_intake":
			if err := text(in.IntakeInstructions, 2000, "intake_instructions"); err != nil {
				return err
			}
		case "rejected":
			if err := text(&in.Note, 2000, "review_note"); err != nil {
				return err
			}
		case "received":
			if err := text(in.ArrivalCondition, 2000, "arrival_condition"); err != nil {
				return err
			}
		case "price_proposed":
			if status == "tested" && in.ProposedCents == nil {
				return badRequest("a proposed price is needed")
			}
			if in.ProposedCents != nil {
				if status != "tested" {
					return badRequest("declining a counter keeps the proposed price")
				}
				if *in.ProposedCents < 100 || *in.ProposedCents > 10_000_000 {
					return badRequest("proposed price must be between $1 and $100,000")
				}
				if _, err := tx.Exec(ctx, `UPDATE consignments SET proposed_cents = $2 WHERE id = $1`, id, *in.ProposedCents); err != nil {
					return err
				}
			}
		}
		return s.moveConsignment(ctx, tx, id, in.To, currentUser(r), in.Note)
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

type testResult struct {
	Pass *bool  `json:"pass"`
	Note string `json:"note"`
}

func (s *Server) handleAdminConsignSheet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		CPUID          *int                       `json:"cpu_id"`
		GPUID          *int                       `json:"gpu_id"`
		RAMGB          *int                       `json:"ram_gb"`
		StorageGB      *int                       `json:"storage_gb"`
		Grade          *string                    `json:"grade"`
		ConditionNotes string                     `json:"condition_notes"`
		Tests          map[string]json.RawMessage `json:"tests"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	checkModel := func(p *int, kind string) error {
		if p == nil {
			return nil
		}
		var k string
		err := s.db.QueryRow(ctx, `SELECT kind FROM hw_models WHERE id = $1`, *p).Scan(&k)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && k != kind) {
			return badRequest("pick a %s from the hardware list", strings.ToUpper(kind))
		}
		return err
	}
	if err := checkModel(in.CPUID, "cpu"); err != nil {
		fail(w, err)
		return
	}
	if err := checkModel(in.GPUID, "gpu"); err != nil {
		fail(w, err)
		return
	}
	if in.RAMGB != nil && (*in.RAMGB < 1 || *in.RAMGB > 1024) {
		fail(w, badRequest("RAM must be 1 to 1024 GB"))
		return
	}
	if in.StorageGB != nil && (*in.StorageGB < 1 || *in.StorageGB > 100000) {
		fail(w, badRequest("storage must be 1 to 100000 GB"))
		return
	}
	if in.Grade != nil && *in.Grade == "" {
		in.Grade = nil
	}
	if in.Grade != nil && *in.Grade != "A" && *in.Grade != "B" && *in.Grade != "C" {
		fail(w, badRequest("grade must be A, B or C"))
		return
	}
	in.ConditionNotes = strings.TrimSpace(in.ConditionNotes)
	if len([]rune(in.ConditionNotes)) > 2000 {
		fail(w, badRequest("condition notes are too long"))
		return
	}
	tests := map[string]*testResult{}
	for k, raw := range in.Tests {
		if !slices.Contains(testKeys, k) {
			fail(w, badRequest("unknown test %q", k))
			return
		}
		if isNull(raw) {
			if k != "wifi" {
				fail(w, badRequest("test %s needs pass or fail", k))
				return
			}
			tests[k] = nil
			continue
		}
		var tr testResult
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&tr); err != nil || tr.Pass == nil {
			fail(w, badRequest("test %s needs pass (true or false) and a note", k))
			return
		}
		tr.Note = strings.TrimSpace(tr.Note)
		if len([]rune(tr.Note)) > 500 {
			fail(w, badRequest("test %s note is too long", k))
			return
		}
		tests[k] = &tr
	}
	testsJSON, _ := json.Marshal(tests)
	tag, err := s.db.Exec(ctx, `UPDATE consignments SET cpu_id = $2, gpu_id = $3, ram_gb = $4, storage_gb = $5, grade = $6,
		condition_notes = $7, tests = $8, updated_at = now() WHERE id = $1 AND status = 'testing'`,
		id, in.CPUID, in.GPUID, in.RAMGB, in.StorageGB, in.Grade, in.ConditionNotes, testsJSON)
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM consignments WHERE id = $1)`, id).Scan(&exists)
		if !exists {
			fail(w, notFound())
		} else {
			fail(w, badRequest("the test sheet can be changed only while testing"))
		}
		return
	}
	ok(w)
}

func (s *Server) handleAdminConsignFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	slot := r.PathValue("slot")
	if !staffSlots[slot] {
		fail(w, notFound())
		return
	}
	ctx := r.Context()
	var status string
	if err := s.db.QueryRow(ctx, `SELECT status FROM consignments WHERE id = $1`, id).Scan(&status); err != nil {
		fail(w, err)
		return
	}
	if status != "testing" {
		fail(w, badRequest("files can be added only while testing"))
		return
	}
	path, err := s.readImage(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	var old string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT status FROM consignments WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		if status != "testing" {
			return badRequest("files can be added only while testing")
		}
		err := tx.QueryRow(ctx, `DELETE FROM consignment_files WHERE consignment_id = $1 AND slot = $2 RETURNING path`, id, slot).Scan(&old)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO consignment_files (consignment_id, slot, path) VALUES ($1, $2, $3)`, id, slot, path)
		return err
	})
	if err != nil {
		s.removeUpload(path)
		fail(w, err)
		return
	}
	s.removeUpload(old)
	writeJSON(w, 200, map[string]string{"path": path})
}

// ---------------------------------------------------------------------------
// files

// readImage reads the multipart field "file" and stores it with saveImage.
func (s *Server) readImage(w http.ResponseWriter, r *http.Request) (string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return "", badRequest("upload an image")
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		return "", badRequest("upload an image")
	}
	defer f.Close()
	return s.saveImage(f)
}

// removeUpload deletes a stored file by its public path; missing files are fine.
func (s *Server) removeUpload(path string) {
	if !strings.HasPrefix(path, "/uploads/") {
		return
	}
	_ = os.Remove(filepath.Join(s.cfg.UploadDir, filepath.Base(path)))
}
