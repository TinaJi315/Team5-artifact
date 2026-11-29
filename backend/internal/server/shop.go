package server

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------------------
// availability

// shortParts returns the names of BOM parts whose unreserved stock (on_hand - reserved) is below qty.
func shortParts(ctx context.Context, q querier, productID int64) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT p.name FROM product_parts pp JOIN parts p ON p.id = pp.part_id
		WHERE pp.product_id = $1 AND p.on_hand - p.reserved < pp.qty ORDER BY p.name`, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

type orderLine struct {
	PartID int64
	Qty    int
}

// orderLines is what the order reserved, from its own stock movements (not the live parts list).
func orderLines(ctx context.Context, q querier, orderID int64) ([]orderLine, error) {
	rows, err := q.Query(ctx, `SELECT part_id, sum(d_reserved)::int FROM stock_movements
		WHERE shop_order_id = $1 AND kind = 'reserved' GROUP BY part_id ORDER BY part_id`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[orderLine])
}

// orderShort names the reserved parts whose on_hand is below what the order needs.
func orderShort(ctx context.Context, q querier, orderID int64) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT p.name FROM (SELECT part_id, sum(d_reserved) AS qty FROM stock_movements
		WHERE shop_order_id = $1 AND kind = 'reserved' GROUP BY part_id) l JOIN parts p ON p.id = l.part_id
		WHERE p.on_hand < l.qty ORDER BY p.name`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// productAvailable is "in_stock" when every part has unreserved stock, else "built_to_order".
func (s *Server) productAvailable(ctx context.Context, q querier, productID int64) (string, error) {
	short, err := shortParts(ctx, q, productID)
	if err != nil {
		return "", err
	}
	return availabilityLabel(len(short) == 0), nil
}

func availabilityLabel(allInStock bool) string {
	if allInStock {
		return "in_stock"
	}
	return "built_to_order"
}

// ---------------------------------------------------------------------------
// products (public)

type productSpec struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Qty      int    `json:"qty"`
}

type productJSON struct {
	ID            int64           `json:"id"`
	Slug          string          `json:"slug"`
	Name          string          `json:"name"`
	Tagline       string          `json:"tagline"`
	PriceCents    int             `json:"price_cents"`
	WarrantyMonth int             `json:"warranty_months"`
	BuildDays     int             `json:"build_days"`
	Active        bool            `json:"active"`
	Photos        json.RawMessage `json:"photos"`
	Availability  string          `json:"availability,omitempty"`
	Specs         []productSpec   `json:"specs,omitempty"`
}

const productCols = `id, slug, name, tagline, price_cents, warranty_months, build_days, active, photos`

func scanProduct(row pgx.Row) (productJSON, error) {
	var p productJSON
	err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.Tagline, &p.PriceCents, &p.WarrantyMonth, &p.BuildDays, &p.Active, &p.Photos)
	return p, err
}

func scanProductRow(row pgx.CollectableRow) (productJSON, error) { return scanProduct(row) }

func (s *Server) productSpecs(ctx context.Context, id int64) ([]productSpec, error) {
	rows, err := s.db.Query(ctx, `SELECT p.category, p.name, pp.qty FROM product_parts pp JOIN parts p ON p.id = pp.part_id
		WHERE pp.product_id = $1 ORDER BY p.category, p.name`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[productSpec])
}

func (s *Server) handleProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+productCols+` FROM products WHERE active ORDER BY price_cents, id`)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, scanProductRow)
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		if list[i].Availability, err = s.productAvailable(r.Context(), s.db, list[i].ID); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"products": list})
}

func (s *Server) handleProduct(w http.ResponseWriter, r *http.Request) {
	p, err := scanProduct(s.db.QueryRow(r.Context(), `SELECT `+productCols+` FROM products WHERE slug = $1 AND active`, r.PathValue("slug")))
	if err != nil {
		fail(w, err)
		return
	}
	if p.Specs, err = s.productSpecs(r.Context(), p.ID); err != nil {
		fail(w, err)
		return
	}
	if p.Availability, err = s.productAvailable(r.Context(), s.db, p.ID); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, p)
}

// ---------------------------------------------------------------------------
// shop orders

var shopNext = map[string][]string{
	"placed":   {"building", "cancelled"},
	"building": {"shipped", "cancelled"},
	"shipped":  {"delivered"},
}

type shipTo struct {
	Name       string `json:"ship_name"`
	Line1      string `json:"ship_line1"`
	Line2      string `json:"ship_line2"`
	City       string `json:"ship_city"`
	Province   string `json:"ship_province"`
	PostalCode string `json:"ship_postal_code"`
	Phone      string `json:"ship_phone"`
}

// normalize trims every field and checks the required ones. Shared by shop and used orders.
func (a *shipTo) normalize() error {
	for _, f := range []*string{&a.Name, &a.Line1, &a.Line2, &a.City, &a.Province, &a.PostalCode, &a.Phone} {
		*f = strings.TrimSpace(*f)
	}
	if a.Name == "" || a.Line1 == "" || a.City == "" || a.Province == "" || a.PostalCode == "" {
		return badRequest("name, address, city, province and postal code are required")
	}
	return nil
}

func (s *Server) handleProductOrder(w http.ResponseWriter, r *http.Request) {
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
	var id int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var pid int64
		var price int
		var pname string
		if err := tx.QueryRow(ctx, `SELECT id, price_cents, name FROM products WHERE slug = $1 AND active`, r.PathValue("slug")).Scan(&pid, &price, &pname); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO shop_orders (user_id, product_id, price_cents, ship_name, ship_line1, ship_line2, ship_city, ship_province, ship_postal_code, ship_phone)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			u.ID, pid, price, in.Name, in.Line1, in.Line2, in.City, in.Province, in.PostalCode, in.Phone).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT part_id, qty FROM product_parts WHERE product_id = $1 ORDER BY part_id`, pid)
		if err != nil {
			return err
		}
		var bom []movement
		for rows.Next() {
			var m movement
			var qty int
			if err := rows.Scan(&m.PartID, &qty); err != nil {
				rows.Close()
				return err
			}
			m.Kind, m.DReserved, m.Reason, m.ShopOrderID = "reserved", qty, "shop order", &id
			bom = append(bom, m)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, m := range bom {
			if err := applyMovement(ctx, tx, m); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO shop_order_events (order_id, status, user_id) VALUES ($1,'placed',$2)`, id, u.ID); err != nil {
			return err
		}
		return s.notify(ctx, tx, u.ID, "shop_order", map[string]any{"order_id": id, "status": "placed", "product": pname})
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

// eventJSON is one status-history entry of a shop order, used order or consignment.
type eventJSON struct {
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// loadEvents reads an entity's status history, oldest first. table and fkCol are constants from the callers.
func loadEvents(ctx context.Context, q querier, table, fkCol string, id int64) ([]eventJSON, error) {
	rows, err := q.Query(ctx, `SELECT status, note, created_at FROM `+table+` WHERE `+fkCol+` = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[eventJSON])
}

type shopOrderJSON struct {
	ID             int64       `json:"id"`
	UserID         int64       `json:"user_id,omitempty"`
	Customer       string      `json:"customer,omitempty"`
	Product        string      `json:"product"`
	ProductSlug    string      `json:"product_slug"`
	Status         string      `json:"status"`
	PriceCents     int         `json:"price_cents"`
	Ship           shipTo      `json:"ship"`
	Carrier        string      `json:"carrier"`
	TrackingNumber *string     `json:"tracking_number"`
	CreatedAt      time.Time   `json:"created_at"`
	DeliveredAt    *time.Time  `json:"delivered_at"`
	WaitingOnParts *bool       `json:"waiting_on_parts,omitempty"`
	Events         []eventJSON `json:"events,omitempty"`
}

const orderSelect = `SELECT o.id, o.user_id, u.display_name, pr.name, pr.slug, o.status, o.price_cents,
	o.ship_name, o.ship_line1, o.ship_line2, o.ship_city, o.ship_province, o.ship_postal_code, o.ship_phone,
	o.carrier, o.tracking_number, o.created_at, o.delivered_at
	FROM shop_orders o JOIN products pr ON pr.id = o.product_id JOIN users u ON u.id = o.user_id `

func scanOrder(row pgx.CollectableRow) (shopOrderJSON, error) {
	var o shopOrderJSON
	err := row.Scan(&o.ID, &o.UserID, &o.Customer, &o.Product, &o.ProductSlug, &o.Status, &o.PriceCents,
		&o.Ship.Name, &o.Ship.Line1, &o.Ship.Line2, &o.Ship.City, &o.Ship.Province, &o.Ship.PostalCode, &o.Ship.Phone,
		&o.Carrier, &o.TrackingNumber, &o.CreatedAt, &o.DeliveredAt)
	return o, err
}

func (s *Server) queryOrders(ctx context.Context, where string, args ...any) ([]shopOrderJSON, error) {
	rows, err := s.db.Query(ctx, orderSelect+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanOrder)
}

func (s *Server) handleMyShopOrders(w http.ResponseWriter, r *http.Request) {
	list, err := s.queryOrders(r.Context(), `WHERE o.user_id = $1 ORDER BY o.id DESC`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		list[i].UserID, list[i].Customer = 0, ""
	}
	writeJSON(w, 200, map[string]any{"orders": list})
}

func (s *Server) handleMyShopOrder(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.queryOrders(r.Context(), `WHERE o.id = $1 AND o.user_id = $2`, id, currentUser(r).ID)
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
	if o.Events, err = loadEvents(r.Context(), s.db, "shop_order_events", "order_id", id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) handleAdminShopOrders(w http.ResponseWriter, r *http.Request) {
	var list []shopOrderJSON
	var err error
	if st := r.URL.Query().Get("status"); st != "" {
		list, err = s.queryOrders(r.Context(), `WHERE o.status = $1 ORDER BY o.id`, st)
	} else {
		list, err = s.queryOrders(r.Context(), `ORDER BY o.id DESC`)
	}
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		if list[i].Status != "placed" {
			continue
		}
		short, err := orderShort(r.Context(), s.db, list[i].ID)
		if err != nil {
			fail(w, err)
			return
		}
		waiting := len(short) > 0
		list[i].WaitingOnParts = &waiting
	}
	writeJSON(w, 200, map[string]any{"orders": list})
}

func (s *Server) handleAdminShopOrderStatus(w http.ResponseWriter, r *http.Request) {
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
	in.Note = strings.TrimSpace(in.Note)
	in.TrackingNumber = strings.TrimSpace(in.TrackingNumber)
	u := currentUser(r)
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var cur string
		var owner, pid int64
		var pname string
		var tracking *string
		err := tx.QueryRow(ctx, `SELECT o.status, o.user_id, o.product_id, pr.name, o.tracking_number
			FROM shop_orders o JOIN products pr ON pr.id = o.product_id WHERE o.id = $1 FOR UPDATE OF o`, id).Scan(&cur, &owner, &pid, &pname, &tracking)
		if err != nil {
			return err
		}
		if !slices.Contains(shopNext[cur], in.Status) {
			return badRequest("cannot move an order from %s to %s", cur, in.Status)
		}
		// release/consume exactly what this order reserved, whatever the parts list says now
		bom, err := orderLines(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case cur == "placed" && in.Status == "building":
			short, err := orderShort(ctx, tx, id)
			if err != nil {
				return err
			}
			if len(short) > 0 {
				return badRequest("waiting on parts: %s", strings.Join(short, ", "))
			}
			for _, l := range bom {
				if err := applyMovement(ctx, tx, movement{PartID: l.PartID, Kind: "consumed", DOnHand: -l.Qty, DReserved: -l.Qty, Reason: "build started", UserID: &u.ID, ShopOrderID: &id}); err != nil {
					return err
				}
			}
		case cur == "placed" && in.Status == "cancelled":
			for _, l := range bom {
				if err := applyMovement(ctx, tx, movement{PartID: l.PartID, Kind: "released", DReserved: -l.Qty, Reason: "order cancelled", UserID: &u.ID, ShopOrderID: &id}); err != nil {
					return err
				}
			}
		case in.Status == "shipped":
			if in.TrackingNumber == "" {
				return badRequest("tracking number is required to ship")
			}
			tracking = &in.TrackingNumber
		}
		if _, err := tx.Exec(ctx, `UPDATE shop_orders SET status = $2, tracking_number = $3,
			delivered_at = CASE WHEN $2 = 'delivered' THEN now() ELSE delivered_at END WHERE id = $1`, id, in.Status, tracking); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO shop_order_events (order_id, status, note, user_id) VALUES ($1,$2,$3,$4)`, id, in.Status, in.Note, u.ID); err != nil {
			return err
		}
		return s.notify(ctx, tx, owner, "shop_order", map[string]any{"order_id": id, "status": in.Status, "product": pname, "note": in.Note})
	})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// ---------------------------------------------------------------------------
// products (staff)

func (s *Server) handleAdminProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.db.Query(ctx, `SELECT `+productCols+` FROM products ORDER BY id`)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, scanProductRow)
	if err != nil {
		fail(w, err)
		return
	}
	type adminSpec struct {
		PartID int64 `json:"part_id"`
		productSpec
	}
	type adminProduct struct {
		productJSON
		Parts []adminSpec `json:"parts"`
	}
	// every product's parts list in one query; short uses the same rule as shortParts
	type bomRow struct {
		productID int64
		spec      adminSpec
		short     bool
	}
	rows, err = s.db.Query(ctx, `SELECT pp.product_id, pp.part_id, p.category, p.name, pp.qty, p.on_hand - p.reserved < pp.qty
		FROM product_parts pp JOIN parts p ON p.id = pp.part_id ORDER BY pp.product_id, p.category, p.name`)
	if err != nil {
		fail(w, err)
		return
	}
	bom, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (bomRow, error) {
		var b bomRow
		err := row.Scan(&b.productID, &b.spec.PartID, &b.spec.Category, &b.spec.Name, &b.spec.Qty, &b.short)
		return b, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	parts := map[int64][]adminSpec{}
	short := map[int64]bool{}
	for _, b := range bom {
		parts[b.productID] = append(parts[b.productID], b.spec)
		short[b.productID] = short[b.productID] || b.short
	}
	out := []adminProduct{}
	for _, p := range list {
		ap := adminProduct{productJSON: p, Parts: parts[p.ID]}
		if ap.Parts == nil {
			ap.Parts = []adminSpec{}
		}
		ap.Availability = availabilityLabel(!short[p.ID])
		out = append(out, ap)
	}
	writeJSON(w, 200, map[string]any{"products": out})
}

func (s *Server) handleAdminSetProduct(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID             *int64          `json:"id"`
		Slug           string          `json:"slug"`
		Name           string          `json:"name"`
		Tagline        string          `json:"tagline"`
		PriceCents     int             `json:"price_cents"`
		WarrantyMonths *int            `json:"warranty_months"`
		BuildDays      *int            `json:"build_days"`
		Active         bool            `json:"active"`
		Photos         json.RawMessage `json:"photos"`
		Parts          []struct {
			PartID int64 `json:"part_id"`
			Qty    int   `json:"qty"`
		} `json:"parts"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Slug = strings.TrimSpace(in.Slug)
	in.Name = strings.TrimSpace(in.Name)
	if in.Slug == "" || in.Name == "" {
		fail(w, badRequest("slug and name are required"))
		return
	}
	if in.PriceCents <= 0 {
		fail(w, badRequest("price must be positive"))
		return
	}
	warranty, days := 24, 7
	if in.WarrantyMonths != nil {
		warranty = *in.WarrantyMonths
	}
	if in.BuildDays != nil {
		days = *in.BuildDays
	}
	if warranty <= 0 || days <= 0 {
		fail(w, badRequest("warranty and build days must be positive"))
		return
	}
	if len(in.Photos) == 0 || string(in.Photos) == "null" {
		in.Photos = json.RawMessage(`[]`)
	}
	var photos []string
	if err := json.Unmarshal(in.Photos, &photos); err != nil {
		fail(w, badRequest("photos must be a list of strings"))
		return
	}
	seen := map[int64]bool{}
	for _, p := range in.Parts {
		if p.Qty <= 0 || p.PartID <= 0 || seen[p.PartID] {
			fail(w, badRequest("each part needs a unique part_id and a positive qty"))
			return
		}
		seen[p.PartID] = true
	}
	ctx := r.Context()
	status := 201
	var id int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		if in.ID != nil {
			status = 200
			err = tx.QueryRow(ctx, `UPDATE products SET slug=$2, name=$3, tagline=$4, price_cents=$5, warranty_months=$6, build_days=$7, active=$8, photos=$9, updated_at=now()
				WHERE id=$1 RETURNING id`, *in.ID, in.Slug, in.Name, in.Tagline, in.PriceCents, warranty, days, in.Active, in.Photos).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO products (slug, name, tagline, price_cents, warranty_months, build_days, active, photos)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.Slug, in.Name, in.Tagline, in.PriceCents, warranty, days, in.Active, in.Photos).Scan(&id)
		}
		if err != nil {
			return err
		}
		if in.ID != nil && in.Parts != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM product_parts WHERE product_id = $1`, id); err != nil {
				return err
			}
		}
		for _, p := range in.Parts {
			if _, err := tx.Exec(ctx, `INSERT INTO product_parts (product_id, part_id, qty) VALUES ($1,$2,$3)`, id, p.PartID, p.Qty); err != nil {
				return err
			}
		}
		return nil
	})
	switch {
	case isUnique(err):
		fail(w, conflict("that slug is already used"))
	case pgCode(err) == "23503":
		fail(w, badRequest("unknown part"))
	case pgCode(err) == "23514":
		fail(w, badRequest("slug must be lowercase letters, digits and dashes"))
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, status, map[string]any{"id": id})
	}
}
