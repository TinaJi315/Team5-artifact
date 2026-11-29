package server

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// movement is one change to a part's stock. Every change goes through applyMovement.
type movement struct {
	PartID                        int64
	Kind                          string
	DOnHand, DReserved            int
	Reason                        string
	UserID, ShopOrderID, POLineID *int64
}

// applyMovement updates parts.on_hand/reserved by the deltas and logs the movement, inside tx.
// It refuses (400) when either value would go below zero.
func applyMovement(ctx context.Context, tx pgx.Tx, m movement) error {
	var name string
	err := tx.QueryRow(ctx, `UPDATE parts SET on_hand = on_hand + $2, reserved = reserved + $3
		WHERE id = $1 AND on_hand + $2 >= 0 AND reserved + $3 >= 0 RETURNING name`,
		m.PartID, m.DOnHand, m.DReserved).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		var n string
		if e := tx.QueryRow(ctx, `SELECT name FROM parts WHERE id = $1`, m.PartID).Scan(&n); e != nil {
			return e // unknown part: ErrNoRows becomes 404
		}
		return badRequest("not enough %s in stock", n)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO stock_movements (part_id, kind, d_on_hand, d_reserved, reason, user_id, shop_order_id, po_line_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		m.PartID, m.Kind, m.DOnHand, m.DReserved, m.Reason, m.UserID, m.ShopOrderID, m.POLineID)
	return err
}

// ---------------------------------------------------------------------------
// parts

type reorderHint struct {
	SupplierID int64  `json:"supplier_id"`
	Supplier   string `json:"supplier"`
	PriceCents int    `json:"price_cents"`
	Qty        int    `json:"qty"`
}

type partJSON struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Category    string       `json:"category"`
	HwModelID   *int         `json:"hw_model_id"`
	SKU         *string      `json:"sku"`
	OnHand      int          `json:"on_hand"`
	Reserved    int          `json:"reserved"`
	LowLevel    int          `json:"low_level"`
	Available   int          `json:"available"`
	Low         bool         `json:"low"`
	ReorderHint *reorderHint `json:"reorder_hint"`
}

func (s *Server) handleAdminParts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT p.id, p.name, p.category, p.hw_model_id, p.sku, p.on_hand, p.reserved, p.low_level,
			sp.supplier_id, sp.sname, sp.price_cents
		FROM parts p
		LEFT JOIN LATERAL (SELECT sp.supplier_id, su.name AS sname, sp.price_cents
			FROM supplier_parts sp JOIN suppliers su ON su.id = sp.supplier_id
			WHERE sp.part_id = p.id ORDER BY sp.price_cents, sp.lead_days, su.id LIMIT 1) sp ON true
		ORDER BY p.category, p.name, p.id`)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (partJSON, error) {
		var p partJSON
		var supID *int64
		var supName *string
		var price *int
		if err := row.Scan(&p.ID, &p.Name, &p.Category, &p.HwModelID, &p.SKU, &p.OnHand, &p.Reserved, &p.LowLevel, &supID, &supName, &price); err != nil {
			return p, err
		}
		p.Available = p.OnHand - p.Reserved
		p.Low = p.Available <= p.LowLevel
		if p.Low && supID != nil {
			p.ReorderHint = &reorderHint{SupplierID: *supID, Supplier: *supName, PriceCents: *price, Qty: p.LowLevel*2 - p.Available}
		}
		return p, nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"parts": out})
}

func (s *Server) handleAdminSetPart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID        *int64  `json:"id"`
		Name      string  `json:"name"`
		Category  string  `json:"category"`
		HwModelID *int    `json:"hw_model_id"`
		SKU       *string `json:"sku"`
		LowLevel  int     `json:"low_level"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		fail(w, badRequest("name is required"))
		return
	}
	switch in.Category {
	case "cpu", "gpu", "ram", "storage", "motherboard", "psu", "case", "cooler", "other":
	default:
		fail(w, badRequest("unknown category"))
		return
	}
	if in.HwModelID != nil && in.Category != "cpu" && in.Category != "gpu" {
		fail(w, badRequest("only cpu and gpu parts can name a hardware model"))
		return
	}
	if in.LowLevel < 0 {
		fail(w, badRequest("low level cannot be negative"))
		return
	}
	if in.SKU != nil {
		v := strings.TrimSpace(*in.SKU)
		if v == "" {
			in.SKU = nil
		} else {
			in.SKU = &v
		}
	}
	if in.HwModelID != nil {
		var kind string
		err := s.db.QueryRow(r.Context(), `SELECT kind FROM hw_models WHERE id = $1`, *in.HwModelID).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && kind != in.Category) {
			fail(w, badRequest("hardware model does not match the category"))
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
	}
	var id int64
	var err error
	status := 201
	if in.ID != nil {
		status = 200
		err = s.db.QueryRow(r.Context(), `UPDATE parts SET name=$2, category=$3, hw_model_id=$4, sku=$5, low_level=$6 WHERE id=$1 RETURNING id`,
			*in.ID, in.Name, in.Category, in.HwModelID, in.SKU, in.LowLevel).Scan(&id)
	} else {
		err = s.db.QueryRow(r.Context(), `INSERT INTO parts (name, category, hw_model_id, sku, low_level) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			in.Name, in.Category, in.HwModelID, in.SKU, in.LowLevel).Scan(&id)
	}
	if isUnique(err) {
		fail(w, conflict("that SKU is already used"))
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, map[string]any{"id": id})
}

func (s *Server) handleAdminAdjust(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		fail(w, badRequest("a reason is required"))
		return
	}
	if in.Delta == 0 {
		fail(w, badRequest("delta cannot be zero"))
		return
	}
	u := currentUser(r)
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		return applyMovement(r.Context(), tx, movement{PartID: id, Kind: "adjusted", DOnHand: in.Delta, Reason: in.Reason, UserID: &u.ID})
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) handleAdminPartLog(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT m.id, m.kind, m.d_on_hand, m.d_reserved, m.reason, m.user_id, u.display_name, m.shop_order_id, m.po_line_id, m.created_at
		FROM stock_movements m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.part_id = $1 ORDER BY m.id DESC`, id)
	if err != nil {
		fail(w, err)
		return
	}
	type row struct {
		ID          int64     `json:"id"`
		Kind        string    `json:"kind"`
		DOnHand     int       `json:"d_on_hand"`
		DReserved   int       `json:"d_reserved"`
		Reason      string    `json:"reason"`
		UserID      *int64    `json:"user_id"`
		User        *string   `json:"user"`
		ShopOrderID *int64    `json:"shop_order_id"`
		POLineID    *int64    `json:"po_line_id"`
		CreatedAt   time.Time `json:"created_at"`
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"log": out})
}

// ---------------------------------------------------------------------------
// suppliers

func (s *Server) handleAdminSuppliers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, contact, notes FROM suppliers ORDER BY name`)
	if err != nil {
		fail(w, err)
		return
	}
	type price struct {
		PartID     int64  `json:"part_id"`
		Part       string `json:"part"`
		PriceCents int    `json:"price_cents"`
		LeadDays   int    `json:"lead_days"`
	}
	type sup struct {
		ID      int64   `json:"id"`
		Name    string  `json:"name"`
		Contact string  `json:"contact"`
		Notes   string  `json:"notes"`
		Prices  []price `json:"prices"`
	}
	out := []*sup{}
	byID := map[int64]*sup{}
	for rows.Next() {
		x := &sup{Prices: []price{}}
		if err := rows.Scan(&x.ID, &x.Name, &x.Contact, &x.Notes); err != nil {
			rows.Close()
			fail(w, err)
			return
		}
		out = append(out, x)
		byID[x.ID] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	pr, err := s.db.Query(r.Context(), `SELECT sp.supplier_id, sp.part_id, p.name, sp.price_cents, sp.lead_days
		FROM supplier_parts sp JOIN parts p ON p.id = sp.part_id ORDER BY p.name`)
	if err != nil {
		fail(w, err)
		return
	}
	defer pr.Close()
	for pr.Next() {
		var sid int64
		var p price
		if err := pr.Scan(&sid, &p.PartID, &p.Part, &p.PriceCents, &p.LeadDays); err != nil {
			fail(w, err)
			return
		}
		if x := byID[sid]; x != nil {
			x.Prices = append(x.Prices, p)
		}
	}
	if err := pr.Err(); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"suppliers": out})
}

func (s *Server) handleAdminSetSupplier(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      *int64 `json:"id"`
		Name    string `json:"name"`
		Contact string `json:"contact"`
		Notes   string `json:"notes"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		fail(w, badRequest("name is required"))
		return
	}
	var id int64
	var err error
	status := 201
	if in.ID != nil {
		status = 200
		err = s.db.QueryRow(r.Context(), `UPDATE suppliers SET name=$2, contact=$3, notes=$4 WHERE id=$1 RETURNING id`, *in.ID, in.Name, in.Contact, in.Notes).Scan(&id)
	} else {
		err = s.db.QueryRow(r.Context(), `INSERT INTO suppliers (name, contact, notes) VALUES ($1,$2,$3) RETURNING id`, in.Name, in.Contact, in.Notes).Scan(&id)
	}
	if isUnique(err) {
		fail(w, conflict("a supplier with that name exists"))
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, map[string]any{"id": id})
}

func (s *Server) handleAdminSupplierPrice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		PartID     int64 `json:"part_id"`
		PriceCents int   `json:"price_cents"`
		LeadDays   int   `json:"lead_days"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.PriceCents <= 0 || in.LeadDays < 0 {
		fail(w, badRequest("price must be positive and lead days cannot be negative"))
		return
	}
	var one int
	if err := s.db.QueryRow(r.Context(), `SELECT 1 FROM suppliers WHERE id = $1`, id).Scan(&one); err != nil {
		fail(w, err)
		return
	}
	if err := s.db.QueryRow(r.Context(), `SELECT 1 FROM parts WHERE id = $1`, in.PartID).Scan(&one); err != nil {
		fail(w, badRequest("unknown part"))
		return
	}
	_, err = s.db.Exec(r.Context(), `INSERT INTO supplier_parts (supplier_id, part_id, price_cents, lead_days) VALUES ($1,$2,$3,$4)
		ON CONFLICT (supplier_id, part_id) DO UPDATE SET price_cents = EXCLUDED.price_cents, lead_days = EXCLUDED.lead_days`,
		id, in.PartID, in.PriceCents, in.LeadDays)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---------------------------------------------------------------------------
// purchase orders

type poLine struct {
	ID            int64  `json:"id"`
	PartID        int64  `json:"part_id"`
	Part          string `json:"part"`
	Qty           int    `json:"qty"`
	UnitCostCents int    `json:"unit_cost_cents"`
	QtyReceived   int    `json:"qty_received"`
}

type poJSON struct {
	ID         int64      `json:"id"`
	SupplierID int64      `json:"supplier_id"`
	Supplier   string     `json:"supplier"`
	Status     string     `json:"status"`
	Note       string     `json:"note"`
	CreatedAt  time.Time  `json:"created_at"`
	OrderedAt  *time.Time `json:"ordered_at"`
	ReceivedAt *time.Time `json:"received_at"`
	TotalCents int        `json:"total_cents"`
	Lines      []poLine   `json:"lines"`
}

const poSelect = `SELECT po.id, po.supplier_id, su.name, po.status, po.note, po.created_at, po.ordered_at, po.received_at,
	COALESCE((SELECT sum(qty * unit_cost_cents) FROM purchase_order_lines WHERE po_id = po.id), 0)
	FROM purchase_orders po JOIN suppliers su ON su.id = po.supplier_id`

func loadPOs(ctx context.Context, q querier, where string, args ...any) ([]*poJSON, error) {
	rows, err := q.Query(ctx, poSelect+where+` ORDER BY po.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []*poJSON{}
	ids := []int64{}
	byID := map[int64]*poJSON{}
	for rows.Next() {
		p := &poJSON{Lines: []poLine{}}
		if err := rows.Scan(&p.ID, &p.SupplierID, &p.Supplier, &p.Status, &p.Note, &p.CreatedAt, &p.OrderedAt, &p.ReceivedAt, &p.TotalCents); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
		ids = append(ids, p.ID)
		byID[p.ID] = p
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return out, nil
	}
	lr, err := q.Query(ctx, `SELECT l.po_id, l.id, l.part_id, p.name, l.qty, l.unit_cost_cents, l.qty_received
		FROM purchase_order_lines l JOIN parts p ON p.id = l.part_id WHERE l.po_id = ANY($1) ORDER BY l.id`, ids)
	if err != nil {
		return nil, err
	}
	defer lr.Close()
	for lr.Next() {
		var poID int64
		var l poLine
		if err := lr.Scan(&poID, &l.ID, &l.PartID, &l.Part, &l.Qty, &l.UnitCostCents, &l.QtyReceived); err != nil {
			return nil, err
		}
		byID[poID].Lines = append(byID[poID].Lines, l)
	}
	return out, lr.Err()
}

func (s *Server) handleAdminPOs(w http.ResponseWriter, r *http.Request) {
	out, err := loadPOs(r.Context(), s.db, ``)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"purchase_orders": out})
}

func (s *Server) handleAdminPO(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	out, err := loadPOs(r.Context(), s.db, ` WHERE po.id = $1`, id)
	if err != nil {
		fail(w, err)
		return
	}
	if len(out) == 0 {
		fail(w, notFound())
		return
	}
	writeJSON(w, 200, out[0])
}

func (s *Server) handleAdminCreatePO(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SupplierID int64  `json:"supplier_id"`
		Note       string `json:"note"`
		Lines      []struct {
			PartID        int64 `json:"part_id"`
			Qty           int   `json:"qty"`
			UnitCostCents int   `json:"unit_cost_cents"`
		} `json:"lines"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if len(in.Lines) == 0 {
		fail(w, badRequest("add at least one line"))
		return
	}
	for _, l := range in.Lines {
		if l.Qty <= 0 || l.UnitCostCents <= 0 {
			fail(w, badRequest("quantity and unit cost must be positive"))
			return
		}
	}
	u := currentUser(r)
	var id int64
	err := pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(r.Context(), `SELECT 1 FROM suppliers WHERE id = $1`, in.SupplierID).Scan(&one); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return badRequest("unknown supplier")
			}
			return err
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO purchase_orders (supplier_id, note, created_by) VALUES ($1,$2,$3) RETURNING id`,
			in.SupplierID, in.Note, u.ID).Scan(&id); err != nil {
			return err
		}
		for _, l := range in.Lines {
			if err := tx.QueryRow(r.Context(), `SELECT 1 FROM parts WHERE id = $1`, l.PartID).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return badRequest("unknown part")
				}
				return err
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO purchase_order_lines (po_id, part_id, qty, unit_cost_cents) VALUES ($1,$2,$3,$4)`,
				id, l.PartID, l.Qty, l.UnitCostCents); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	out, err := loadPOs(r.Context(), s.db, ` WHERE po.id = $1`, id)
	if err != nil || len(out) == 0 {
		fail(w, err)
		return
	}
	writeJSON(w, 201, out[0])
}

func (s *Server) handleAdminPOStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Status != "ordered" && in.Status != "cancelled" {
		fail(w, badRequest("status must be ordered or cancelled"))
		return
	}
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		var cur string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM purchase_orders WHERE id = $1 FOR UPDATE`, id).Scan(&cur); err != nil {
			return err
		}
		switch {
		case in.Status == "ordered" && cur == "draft":
			_, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET status='ordered', ordered_at=now() WHERE id=$1`, id)
			return err
		case in.Status == "cancelled" && (cur == "draft" || cur == "ordered"):
			var got int
			if err := tx.QueryRow(r.Context(), `SELECT COALESCE(sum(qty_received),0) FROM purchase_order_lines WHERE po_id=$1`, id).Scan(&got); err != nil {
				return err
			}
			if got > 0 {
				return conflict("part of this order was already received")
			}
			_, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET status='cancelled' WHERE id=$1`, id)
			return err
		}
		return conflict("cannot change a " + cur + " order to " + in.Status)
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) handleAdminPOReceive(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Lines []struct {
			LineID int64 `json:"line_id"`
			Qty    int   `json:"qty"`
		} `json:"lines"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if len(in.Lines) == 0 {
		fail(w, badRequest("nothing to receive"))
		return
	}
	u := currentUser(r)
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		ctx := r.Context()
		var st string
		if err := tx.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id = $1 FOR UPDATE`, id).Scan(&st); err != nil {
			return err
		}
		if st != "ordered" {
			return badRequest("only an ordered purchase order can be received (this one is %s)", st)
		}
		// Apply lines in part_id order, like shop orders lock parts, so the two cannot deadlock.
		parts := map[int64]int64{}
		for _, l := range in.Lines {
			var p int64
			err := tx.QueryRow(ctx, `SELECT part_id FROM purchase_order_lines WHERE id = $1 AND po_id = $2`, l.LineID, id).Scan(&p)
			if errors.Is(err, pgx.ErrNoRows) {
				return badRequest("line %d is not on this order", l.LineID)
			}
			if err != nil {
				return err
			}
			parts[l.LineID] = p
		}
		sort.SliceStable(in.Lines, func(i, j int) bool { return parts[in.Lines[i].LineID] < parts[in.Lines[j].LineID] })
		for _, l := range in.Lines {
			if l.Qty <= 0 {
				return badRequest("received quantity must be positive")
			}
			var partID int64
			var qty, got int
			err := tx.QueryRow(ctx, `SELECT part_id, qty, qty_received FROM purchase_order_lines WHERE id = $1 AND po_id = $2 FOR UPDATE`, l.LineID, id).Scan(&partID, &qty, &got)
			if errors.Is(err, pgx.ErrNoRows) {
				return badRequest("line %d is not on this order", l.LineID)
			}
			if err != nil {
				return err
			}
			if got+l.Qty > qty {
				return badRequest("line %d: only %d left to receive", l.LineID, qty-got)
			}
			if _, err := tx.Exec(ctx, `UPDATE purchase_order_lines SET qty_received = qty_received + $2 WHERE id = $1`, l.LineID, l.Qty); err != nil {
				return err
			}
			lid := l.LineID
			if err := applyMovement(ctx, tx, movement{PartID: partID, Kind: "received", DOnHand: l.Qty, Reason: "purchase order", UserID: &u.ID, POLineID: &lid}); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='received', received_at=now()
			WHERE id=$1 AND NOT EXISTS (SELECT 1 FROM purchase_order_lines WHERE po_id=$1 AND qty_received < qty)`, id)
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}
