package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------------------
// public listings: only staff-tested specs and staff photos, never seller fields

type usedListing struct {
	ID             int64           `json:"id"`
	CPU            string          `json:"cpu"`
	GPU            string          `json:"gpu"`
	RAMGB          int             `json:"ram_gb"`
	StorageGB      int             `json:"storage_gb"`
	Grade          string          `json:"grade"`
	ConditionNotes string          `json:"condition_notes"`
	Tests          json.RawMessage `json:"tests"`
	Photos         []string        `json:"photos"`
	PriceCents     int             `json:"price_cents"`
	ListedAt       *time.Time      `json:"listed_at"`
	GuaranteeDays  int             `json:"guarantee_days"`
	Status         string          `json:"status"` // "listed" or "reserved"
}

const listingSelect = `
	SELECT c.id, cpu.name, gpu.name, c.ram_gb, c.storage_gb, c.grade, c.condition_notes, c.tests,
	       COALESCE((SELECT array_agg(f.path ORDER BY f.id) FROM consignment_files f
	                 WHERE f.consignment_id = c.id AND (f.slot LIKE 'photo\_%' OR f.slot LIKE 'test\_%')), '{}'),
	       c.final_cents, c.listed_at, c.status
	FROM consignments c
	JOIN hw_models cpu ON cpu.id = c.cpu_id
	JOIN hw_models gpu ON gpu.id = c.gpu_id `

func (s *Server) scanListings(ctx context.Context, sql string, args ...any) ([]usedListing, error) {
	days, err := s.guaranteeDays(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (usedListing, error) {
		l := usedListing{GuaranteeDays: days}
		err := row.Scan(&l.ID, &l.CPU, &l.GPU, &l.RAMGB, &l.StorageGB, &l.Grade, &l.ConditionNotes, &l.Tests,
			&l.Photos, &l.PriceCents, &l.ListedAt, &l.Status)
		return l, err
	})
}

func (s *Server) guaranteeDays(ctx context.Context) (int, error) {
	return s.settingInt(ctx, "used_guarantee_days")
}

func (s *Server) handleUsedListings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	num := func(key string) (*int, error) {
		v := q.Get(key)
		if v == "" {
			return nil, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, badRequest("%s must be a number", key)
		}
		return &n, nil
	}
	var f [4]*int
	for i, k := range []string{"min_gpu_score", "min_cpu_score", "min_ram_gb", "max_cents"} {
		v, err := num(k)
		if err != nil {
			fail(w, err)
			return
		}
		f[i] = v
	}
	list, err := s.scanListings(r.Context(), listingSelect+`
		WHERE c.status = 'listed'
		  AND ($1::int IS NULL OR gpu.score >= $1) AND ($2::int IS NULL OR cpu.score >= $2)
		  AND ($3::int IS NULL OR c.ram_gb >= $3) AND ($4::int IS NULL OR c.final_cents <= $4)
		ORDER BY c.listed_at DESC, c.id DESC`, f[0], f[1], f[2], f[3])
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"listings": list})
}

func (s *Server) handleUsedListing(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.scanListings(r.Context(), listingSelect+`WHERE c.id = $1 AND c.status IN ('listed','reserved')`, id)
	if err != nil {
		fail(w, err)
		return
	}
	if len(list) == 0 {
		fail(w, notFound())
		return
	}
	writeJSON(w, 200, list[0])
}

// ---------------------------------------------------------------------------
// buy tickets and matching

// matchSQL finds (ticket, consignment) pairs among listed consignments. Storage gets 5% slack so a 960 GB
// drive counts as 1 TB. Best first: strongest GPU, then CPU, then cheapest.
const matchSQL = `
	SELECT b.id, c.id, b.user_id, cpu.name, gpu.name, c.ram_gb, c.storage_gb, c.final_cents
	FROM buy_tickets b
	JOIN hw_models bc ON bc.id = b.min_cpu_id
	JOIN hw_models bg ON bg.id = b.min_gpu_id
	JOIN consignments c ON c.status = 'listed' AND c.seller_id <> b.user_id
	JOIN hw_models cpu ON cpu.id = c.cpu_id
	JOIN hw_models gpu ON gpu.id = c.gpu_id
	WHERE b.status = 'open'
	  AND ($1::bigint IS NULL OR b.id = $1) AND ($2::bigint IS NULL OR c.id = $2)
	  AND cpu.score >= bc.score AND gpu.score >= bg.score
	  AND c.ram_gb >= b.min_ram_gb AND c.storage_gb >= b.min_storage_gb * 0.95
	  AND c.final_cents <= b.max_cents
	ORDER BY gpu.score DESC, cpu.score DESC, c.final_cents`

// recordMatches stores new (ticket, consignment) pairs and notifies the buyer, once per pair ever.
func (s *Server) recordMatches(ctx context.Context, tx pgx.Tx, ticketID, consignmentID *int64) error {
	rows, err := tx.Query(ctx, matchSQL, ticketID, consignmentID)
	if err != nil {
		return err
	}
	type m struct {
		TicketID, ConsignmentID, BuyerID int64
		CPU, GPU                         string
		RAM, Storage, Price              int
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[m])
	if err != nil {
		return err
	}
	for _, x := range found {
		tag, err := tx.Exec(ctx, `INSERT INTO ticket_matches (ticket_id, consignment_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			x.TicketID, x.ConsignmentID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		title := fmt.Sprintf("%s · %s · %dGB · %dGB storage", x.CPU, x.GPU, x.RAM, x.Storage)
		if err := s.notify(ctx, tx, x.BuyerID, "ticket_match", map[string]any{
			"ticket_id": x.TicketID, "consignment_id": x.ConsignmentID, "title": title, "price_cents": x.Price}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MinCPUID     int `json:"min_cpu_id"`
		MinGPUID     int `json:"min_gpu_id"`
		MinRAMGB     int `json:"min_ram_gb"`
		MinStorageGB int `json:"min_storage_gb"`
		MaxCents     int `json:"max_cents"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.MinRAMGB < 1 || in.MinRAMGB > 512 || in.MinStorageGB < 1 || in.MinStorageGB > 32000 {
		fail(w, badRequest("pick a RAM and storage size"))
		return
	}
	if in.MaxCents < 5000 || in.MaxCents > 2000000 {
		fail(w, badRequest("max price must be between $50 and $20,000"))
		return
	}
	var valid bool
	if err := s.db.QueryRow(r.Context(), `SELECT
		EXISTS (SELECT 1 FROM hw_models WHERE id = $1 AND kind = 'cpu' AND score IS NOT NULL) AND
		EXISTS (SELECT 1 FROM hw_models WHERE id = $2 AND kind = 'gpu' AND score IS NOT NULL)`, in.MinCPUID, in.MinGPUID).Scan(&valid); err != nil {
		fail(w, err)
		return
	}
	if !valid {
		fail(w, badRequest("pick a CPU and GPU from the list"))
		return
	}
	var id int64
	err := pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `INSERT INTO buy_tickets (user_id, min_cpu_id, min_gpu_id, min_ram_gb, min_storage_gb, max_cents)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			currentUser(r).ID, in.MinCPUID, in.MinGPUID, in.MinRAMGB, in.MinStorageGB, in.MaxCents).Scan(&id); err != nil {
			return err
		}
		return s.recordMatches(r.Context(), tx, &id, nil)
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) handleMyTickets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT b.id, b.min_cpu_id, bc.name, b.min_gpu_id, bg.name, b.min_ram_gb, b.min_storage_gb,
		b.max_cents, b.status, b.created_at,
		(SELECT count(*)::int FROM ticket_matches m JOIN consignments c ON c.id = m.consignment_id
		 WHERE m.ticket_id = b.id AND c.status = 'listed')
		FROM buy_tickets b JOIN hw_models bc ON bc.id = b.min_cpu_id JOIN hw_models bg ON bg.id = b.min_gpu_id
		WHERE b.user_id = $1 ORDER BY b.id DESC`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	type ticket struct {
		ID           int64     `json:"id"`
		MinCPUID     int       `json:"min_cpu_id"`
		MinCPU       string    `json:"min_cpu"`
		MinGPUID     int       `json:"min_gpu_id"`
		MinGPU       string    `json:"min_gpu"`
		MinRAMGB     int       `json:"min_ram_gb"`
		MinStorageGB int       `json:"min_storage_gb"`
		MaxCents     int       `json:"max_cents"`
		Status       string    `json:"status"`
		CreatedAt    time.Time `json:"created_at"`
		Matches      int       `json:"matches"`
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ticket])
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"tickets": out})
}

// ownTicket 404s when the ticket is not the caller's.
func (s *Server) ownTicket(r *http.Request) (int64, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, err
	}
	var owner int64
	if err := s.db.QueryRow(r.Context(), `SELECT user_id FROM buy_tickets WHERE id = $1`, id).Scan(&owner); err != nil {
		return 0, err // no rows: fail() answers 404
	}
	if owner != currentUser(r).ID {
		return 0, notFound()
	}
	return id, nil
}

func (s *Server) handleTicketMatches(w http.ResponseWriter, r *http.Request) {
	id, err := s.ownTicket(r)
	if err != nil {
		fail(w, err)
		return
	}
	// currently listed matches, best first
	list, err := s.scanListings(r.Context(), listingSelect+`
		JOIN ticket_matches m ON m.consignment_id = c.id AND m.ticket_id = $1
		WHERE c.status = 'listed' ORDER BY gpu.score DESC, cpu.score DESC, c.final_cents`, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"listings": list})
}

func (s *Server) handleCloseTicket(w http.ResponseWriter, r *http.Request) {
	id, err := s.ownTicket(r)
	if err != nil {
		fail(w, err)
		return
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE buy_tickets SET status = 'closed' WHERE id = $1`, id); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---------------------------------------------------------------------------
// used orders
//
// Lock order: the used_orders row first, then the consignment (moveConsignment locks it FOR UPDATE). Placing an
// order is the one exception: there is no order row yet, so the conditional consignment update is the only lock.

var usedOrderStatuses = map[string]bool{"placed": true, "shipped": true, "delivered": true, "return_requested": true,
	"return_approved": true, "returned": true, "cancelled": true}

// usedStaffNext is what staff may do on the status route. Returns are opened by the buyer and decided on their own route.
var usedStaffNext = map[string][]string{
	"placed":          {"shipped", "cancelled"},
	"shipped":         {"delivered"},
	"return_approved": {"returned"},
}

// consignForOrder is the consignment move that goes with an order move (system steps).
var consignForOrder = map[string]string{"cancelled": "listed", "delivered": "sold", "returned": "testing"}

const maxReturnPhotos = 10

func (s *Server) handleUsedOrder(w http.ResponseWriter, r *http.Request) {
	cid, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in shipTo
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := in.normalize(); err != nil {
		fail(w, err)
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	var sellerID int64
	var status string
	if err := s.db.QueryRow(ctx, `SELECT seller_id, status FROM consignments WHERE id = $1`, cid).Scan(&sellerID, &status); err != nil {
		fail(w, err)
		return
	}
	if status != "listed" && status != "reserved" {
		fail(w, notFound())
		return
	}
	if sellerID == u.ID {
		fail(w, badRequest("you can't order your own PC"))
		return
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// the guard: only one buyer gets the row out of listed
		var price int
		err := tx.QueryRow(ctx, `UPDATE consignments SET status = 'reserved', updated_at = now()
			WHERE id = $1 AND status = 'listed' RETURNING final_cents`, cid).Scan(&price)
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict("already reserved")
		} else if err != nil {
			return err
		}
		if err := s.logConsignStep(ctx, tx, cid, sellerID, "reserved", nil, "ordered"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO used_orders (user_id, consignment_id, price_cents, ship_name, ship_line1, ship_line2,
			ship_city, ship_province, ship_postal_code, ship_phone) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			u.ID, cid, price, in.Name, in.Line1, in.Line2, in.City, in.Province, in.PostalCode, in.Phone).Scan(&id); err != nil {
			if isUnique(err) {
				return conflict("already reserved")
			}
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO used_order_events (order_id, status, user_id) VALUES ($1, 'placed', $2)`, id, u.ID); err != nil {
			return err
		}
		return s.notify(ctx, tx, u.ID, "used_order", map[string]any{"order_id": id, "status": "placed"})
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

type usedReturnJSON struct {
	Reason       string     `json:"reason"`
	Photos       []string   `json:"photos"`
	Decision     string     `json:"decision"`
	DecisionNote string     `json:"decision_note"`
	CreatedAt    time.Time  `json:"created_at"`
	DecidedAt    *time.Time `json:"decided_at"`
}

type usedOrderJSON struct {
	ID             int64           `json:"id"`
	UserID         int64           `json:"user_id,omitempty"`
	Customer       string          `json:"customer,omitempty"`
	ConsignmentID  int64           `json:"consignment_id"`
	Title          string          `json:"title"`
	Status         string          `json:"status"`
	PriceCents     int             `json:"price_cents"`
	Ship           shipTo          `json:"ship"`
	Carrier        string          `json:"carrier"`
	TrackingNumber *string         `json:"tracking_number"`
	CreatedAt      time.Time       `json:"created_at"`
	DeliveredAt    *time.Time      `json:"delivered_at"`
	ReturnDeadline *time.Time      `json:"return_deadline"`
	Return         *usedReturnJSON `json:"return"`
	Events         []eventJSON     `json:"events,omitempty"`
}

// usedTitleSQL is a used PC's one-line title from consignment c and its cpu/gpu hw_models rows.
const usedTitleSQL = `concat_ws(' · ', cpu.name, gpu.name, c.ram_gb || 'GB', c.storage_gb || 'GB storage')`

// usedOrderSelect never selects anything about the seller.
const usedOrderSelect = `SELECT o.id, o.user_id, u.display_name, o.consignment_id, ` + usedTitleSQL + `,
	o.status, o.price_cents, o.ship_name, o.ship_line1, o.ship_line2, o.ship_city, o.ship_province, o.ship_postal_code,
	o.ship_phone, o.carrier, o.tracking_number, o.created_at, o.delivered_at,
	ur.reason, ur.photos, ur.decision, ur.decision_note, ur.created_at, ur.decided_at
	FROM used_orders o JOIN users u ON u.id = o.user_id JOIN consignments c ON c.id = o.consignment_id
	LEFT JOIN hw_models cpu ON cpu.id = c.cpu_id LEFT JOIN hw_models gpu ON gpu.id = c.gpu_id
	LEFT JOIN used_returns ur ON ur.order_id = o.id `

// returnDeadline is the end of the guarantee: delivery plus the guarantee days.
func returnDeadline(deliveredAt time.Time, days int) time.Time {
	return deliveredAt.AddDate(0, 0, days)
}

func (s *Server) queryUsedOrders(ctx context.Context, where string, args ...any) ([]usedOrderJSON, error) {
	days, err := s.guaranteeDays(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, usedOrderSelect+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (usedOrderJSON, error) {
		var o usedOrderJSON
		var reason, decision, note *string
		var photos []string
		var rCreated *time.Time
		var rDecided *time.Time
		if err := row.Scan(&o.ID, &o.UserID, &o.Customer, &o.ConsignmentID, &o.Title, &o.Status, &o.PriceCents,
			&o.Ship.Name, &o.Ship.Line1, &o.Ship.Line2, &o.Ship.City, &o.Ship.Province, &o.Ship.PostalCode, &o.Ship.Phone,
			&o.Carrier, &o.TrackingNumber, &o.CreatedAt, &o.DeliveredAt,
			&reason, &photos, &decision, &note, &rCreated, &rDecided); err != nil {
			return o, err
		}
		if o.DeliveredAt != nil {
			d := returnDeadline(*o.DeliveredAt, days)
			o.ReturnDeadline = &d
		}
		if reason != nil {
			if photos == nil {
				photos = []string{}
			}
			o.Return = &usedReturnJSON{Reason: *reason, Photos: photos, Decision: *decision, DecisionNote: *note,
				CreatedAt: *rCreated, DecidedAt: rDecided}
		}
		return o, nil
	})
}

func (s *Server) handleMyUsedOrders(w http.ResponseWriter, r *http.Request) {
	list, err := s.queryUsedOrders(r.Context(), `WHERE o.user_id = $1 ORDER BY o.id DESC`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		list[i].UserID, list[i].Customer = 0, ""
	}
	writeJSON(w, 200, map[string]any{"orders": list})
}

func (s *Server) handleMyUsedOrder(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.queryUsedOrders(r.Context(), `WHERE o.id = $1 AND o.user_id = $2`, id, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	if len(list) == 0 {
		fail(w, notFound())
		return
	}
	o := list[0]
	o.UserID, o.Customer = 0, ""
	if o.Events, err = loadEvents(r.Context(), s.db, "used_order_events", "order_id", id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, o)
}

// lockMyUsedOrder row-locks one of the caller's orders; others get 404.
func lockMyUsedOrder(ctx context.Context, tx pgx.Tx, id, userID int64) (status string, deliveredAt *time.Time, err error) {
	err = tx.QueryRow(ctx, `SELECT status, delivered_at FROM used_orders WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID).
		Scan(&status, &deliveredAt)
	return status, deliveredAt, err
}

func (s *Server) handleUsedReturn(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	u := currentUser(r)
	ctx := r.Context()
	days, err := s.guaranteeDays(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, deliveredAt, err := lockMyUsedOrder(ctx, tx, id, u.ID)
		if err != nil {
			return err
		}
		if status != "delivered" || deliveredAt == nil {
			return badRequest("a return can be opened only on a delivered order")
		}
		if !time.Now().Before(returnDeadline(*deliveredAt, days)) {
			return badRequest("the %d-day guarantee is over; faults after it go through support", days)
		}
		// order lock first, then consignment lock (same order as everywhere else)
		var cstatus string
		if err := tx.QueryRow(ctx, `SELECT c.status FROM consignments c JOIN used_orders o ON o.consignment_id = c.id
			WHERE o.id = $1 FOR UPDATE OF c`, id).Scan(&cstatus); err != nil {
			return err
		}
		if cstatus != "sold" {
			return badRequest("the seller has already been paid; please contact support")
		}
		if n := len([]rune(in.Reason)); n < 10 || n > 2000 {
			return badRequest("describe how the PC differs from the listing (10 to 2000 characters)")
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM used_returns WHERE order_id = $1)`, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return badRequest("a return was already requested for this order")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO used_returns (order_id, reason) VALUES ($1, $2)`, id, in.Reason); err != nil {
			return err
		}
		return s.moveUsedOrder(ctx, tx, id, u.ID, "return_requested", "", &u.ID)
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// moveUsedOrder sets an (already locked) order's status, writes the event and notifies the buyer.
func (s *Server) moveUsedOrder(ctx context.Context, tx pgx.Tx, id, buyerID int64, to, note string, by *int64) error {
	if _, err := tx.Exec(ctx, `UPDATE used_orders SET status = $2 WHERE id = $1`, id, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO used_order_events (order_id, status, note, user_id) VALUES ($1, $2, $3, $4)`,
		id, to, note, by); err != nil {
		return err
	}
	return s.notify(ctx, tx, buyerID, "used_order", map[string]any{"order_id": id, "status": to, "note": note})
}

func (s *Server) handleUsedReturnPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	check := func(q querier, lock string) error {
		var decision string
		err := q.QueryRow(ctx, `SELECT ur.decision FROM used_orders o JOIN used_returns ur ON ur.order_id = o.id
			WHERE o.id = $1 AND o.user_id = $2`+lock, id, u.ID).Scan(&decision)
		if errors.Is(err, pgx.ErrNoRows) {
			var mine bool
			if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM used_orders WHERE id = $1 AND user_id = $2)`, id, u.ID).Scan(&mine); err != nil {
				return err
			}
			if !mine {
				return notFound()
			}
			return badRequest("open a return first")
		} else if err != nil {
			return err
		}
		if decision != "pending" {
			return badRequest("photos can be added only while the return is open")
		}
		return nil
	}
	if err := check(s.db, ""); err != nil {
		fail(w, err)
		return
	}
	path, err := s.readImage(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, _, err := lockMyUsedOrder(ctx, tx, id, u.ID); err != nil {
			return err
		}
		if err := check(tx, ""); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE used_returns SET photos = photos || jsonb_build_array($2::text)
			WHERE order_id = $1 AND jsonb_array_length(photos) < $3`, id, path, maxReturnPhotos)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return badRequest("up to %d photos", maxReturnPhotos)
		}
		return nil
	})
	if err != nil {
		s.removeUpload(path)
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"path": path})
}

// ---------------------------------------------------------------------------
// used orders: staff

func (s *Server) handleAdminUsedOrders(w http.ResponseWriter, r *http.Request) {
	var list []usedOrderJSON
	var err error
	if st := r.URL.Query().Get("status"); st != "" {
		if !usedOrderStatuses[st] {
			fail(w, badRequest("unknown status"))
			return
		}
		list, err = s.queryUsedOrders(r.Context(), `WHERE o.status = $1 ORDER BY o.id`, st)
	} else {
		list, err = s.queryUsedOrders(r.Context(), `ORDER BY o.id DESC LIMIT 500`)
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"orders": list})
}

// lockUsedOrder row-locks an order for staff.
func lockUsedOrder(ctx context.Context, tx pgx.Tx, id int64) (status string, buyerID, consignmentID int64, err error) {
	err = tx.QueryRow(ctx, `SELECT status, user_id, consignment_id FROM used_orders WHERE id = $1 FOR UPDATE`, id).
		Scan(&status, &buyerID, &consignmentID)
	return
}

func (s *Server) handleAdminUsedOrderStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Status         string `json:"status"`
		Note           string `json:"note"`
		TrackingNumber string `json:"tracking_number"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Note, in.TrackingNumber = strings.TrimSpace(in.Note), strings.TrimSpace(in.TrackingNumber)
	if len([]rune(in.Note)) > 2000 || len([]rune(in.TrackingNumber)) > 100 {
		fail(w, badRequest("note or tracking number is too long"))
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		cur, buyerID, cid, err := lockUsedOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if !slices.Contains(usedStaffNext[cur], in.Status) {
			return badRequest("cannot move an order from %s to %s", strings.ReplaceAll(cur, "_", " "), strings.ReplaceAll(in.Status, "_", " "))
		}
		switch in.Status {
		case "shipped":
			if in.TrackingNumber == "" {
				return badRequest("tracking number is required to ship")
			}
			if _, err := tx.Exec(ctx, `UPDATE used_orders SET tracking_number = $2 WHERE id = $1`, id, in.TrackingNumber); err != nil {
				return err
			}
		case "delivered":
			if _, err := tx.Exec(ctx, `UPDATE used_orders SET delivered_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
		}
		if err := s.moveUsedOrder(ctx, tx, id, buyerID, in.Status, in.Note, &u.ID); err != nil {
			return err
		}
		if to, ok := consignForOrder[in.Status]; ok {
			return s.moveConsignment(ctx, tx, cid, to, nil, "order "+strings.ReplaceAll(in.Status, "_", " "))
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) handleAdminReturnDecision(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.Decision != "approved" && in.Decision != "denied":
		fail(w, badRequest("decision must be approved or denied"))
		return
	case in.Decision == "denied" && in.Note == "":
		fail(w, badRequest("say why the return is denied"))
		return
	case len([]rune(in.Note)) > 2000:
		fail(w, badRequest("note is too long"))
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		cur, buyerID, cid, err := lockUsedOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE used_returns SET decision = $2, decision_note = $3, decided_at = now()
			WHERE order_id = $1 AND decision = 'pending'`, id, in.Decision, in.Note)
		if err != nil {
			return err
		}
		if cur != "return_requested" || tag.RowsAffected() == 0 {
			return badRequest("there is no open return on this order")
		}
		to := "return_approved"
		if in.Decision == "approved" {
			var cstatus string
			if err := tx.QueryRow(ctx, `SELECT status FROM consignments WHERE id = $1 FOR UPDATE`, cid).Scan(&cstatus); err != nil {
				return err
			}
			if cstatus != "sold" {
				return badRequest("the seller has already been paid; please contact support")
			}
		}
		if in.Decision == "denied" {
			to = "delivered" // back to delivered; the guarantee clock is not reset
		}
		return s.moveUsedOrder(ctx, tx, id, buyerID, to, in.Note, &u.ID)
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---------------------------------------------------------------------------
// payouts (records only; held until the guarantee is over and no return is open)

type payoutJSON struct {
	ConsignmentID    int64      `json:"consignment_id"`
	Status           string     `json:"status"`
	Title            string     `json:"title"`
	SellerName       string     `json:"seller_name"`
	SellerEmail      string     `json:"seller_email"`
	OrderID          *int64     `json:"order_id"`
	OrderStatus      *string    `json:"order_status"`
	FinalCents       int        `json:"final_cents"`
	FeePercent       int        `json:"fee_percent"`
	FeeCents         int        `json:"fee_cents"`
	PayoutCents      int        `json:"payout_cents"`
	DeliveredAt      *time.Time `json:"delivered_at"`
	PayableFrom      *time.Time `json:"payable_from"`
	OpenReturn       bool       `json:"open_return"`
	Payable          bool       `json:"payable"`
	PayoutRecordedAt *time.Time `json:"payout_recorded_at"`
}

// handleAdminPayouts lists sold consignments (default) or, with ?status=payout_recorded, the payouts already recorded.
func (s *Server) handleAdminPayouts(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "sold"
	}
	if status != "sold" && status != "payout_recorded" {
		fail(w, badRequest("status must be sold or payout_recorded"))
		return
	}
	ctx := r.Context()
	days, err := s.guaranteeDays(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := s.db.Query(ctx, `SELECT c.id, c.status, `+usedTitleSQL+`,
		u.display_name, u.email, o.id, o.status, c.final_cents, c.fee_percent, COALESCE(c.payout_cents, 0), o.delivered_at,
		COALESCE(EXISTS (SELECT 1 FROM used_returns ur WHERE ur.order_id = o.id AND ur.decision = 'pending'), false),
		c.payout_recorded_at
		FROM consignments c JOIN users u ON u.id = c.seller_id
		LEFT JOIN hw_models cpu ON cpu.id = c.cpu_id LEFT JOIN hw_models gpu ON gpu.id = c.gpu_id
		LEFT JOIN used_orders o ON o.consignment_id = c.id AND o.status NOT IN ('cancelled','returned')
		WHERE c.status = $1 ORDER BY o.delivered_at NULLS LAST, c.id`, status)
	if err != nil {
		fail(w, err)
		return
	}
	now := time.Now()
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (payoutJSON, error) {
		var p payoutJSON
		var final, fee *int
		var stored int
		if err := row.Scan(&p.ConsignmentID, &p.Status, &p.Title, &p.SellerName, &p.SellerEmail, &p.OrderID, &p.OrderStatus,
			&final, &fee, &stored, &p.DeliveredAt, &p.OpenReturn, &p.PayoutRecordedAt); err != nil {
			return p, err
		}
		if final != nil && fee != nil {
			p.FinalCents, p.FeePercent = *final, *fee
			p.FeeCents = feeCents(*final, *fee)
			p.PayoutCents = *final - p.FeeCents
		}
		if p.Status == "payout_recorded" {
			p.PayoutCents = stored
		}
		if p.DeliveredAt != nil {
			from := returnDeadline(*p.DeliveredAt, days)
			p.PayableFrom = &from
		}
		p.Payable = p.Status == "sold" && p.OrderStatus != nil && *p.OrderStatus == "delivered" && p.PayableFrom != nil &&
			!now.Before(*p.PayableFrom) && !p.OpenReturn
		return p, nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"payouts": out})
}

func (s *Server) handleAdminPayout(w http.ResponseWriter, r *http.Request) {
	cid, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM consignments WHERE id = $1)`, cid).Scan(&exists); err != nil {
		fail(w, err)
		return
	}
	if !exists {
		fail(w, notFound())
		return
	}
	days, err := s.guaranteeDays(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	var payout int
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// lock order: the live order first, then the consignment
		var oid int64
		var ostatus string
		var deliveredAt *time.Time
		err := tx.QueryRow(ctx, `SELECT id, status, delivered_at FROM used_orders
			WHERE consignment_id = $1 AND status NOT IN ('cancelled','returned') FOR UPDATE`, cid).Scan(&oid, &ostatus, &deliveredAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return badRequest("only a sold PC can be paid out")
		} else if err != nil {
			return err
		}
		var cstatus string
		var final, fee *int
		if err := tx.QueryRow(ctx, `SELECT status, final_cents, fee_percent FROM consignments WHERE id = $1 FOR UPDATE`, cid).
			Scan(&cstatus, &final, &fee); err != nil {
			return err
		}
		if cstatus != "sold" || final == nil || fee == nil {
			return badRequest("only a sold PC can be paid out")
		}
		if ostatus != "delivered" || deliveredAt == nil {
			return badRequest("the order has an open return")
		}
		if from := returnDeadline(*deliveredAt, days); time.Now().Before(from) {
			return badRequest("the payout is held until %s", from.Format("2006-01-02"))
		}
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM used_returns WHERE order_id = $1 AND decision = 'pending')`, oid).Scan(&open); err != nil {
			return err
		}
		if open {
			return badRequest("the order has an open return")
		}
		payout = *final - feeCents(*final, *fee)
		if _, err := tx.Exec(ctx, `UPDATE consignments SET payout_cents = $2, payout_recorded_at = now() WHERE id = $1`, cid, payout); err != nil {
			return err
		}
		return s.moveConsignment(ctx, tx, cid, "payout_recorded", nil, fmt.Sprintf("payout %d cents", payout))
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"consignment_id": cid, "payout_cents": payout, "status": "payout_recorded"})
}
