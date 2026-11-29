package server

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"log"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Seed fills an empty database with demo data. It drives the same HTTP handlers the site uses, so every status
// change leaves its events, notifications, stock log and ticket matches behind; only timestamps are back-dated
// with direct UPDATEs. One random password per account is written to accountsFile and nowhere else.
// Photos are plain solid-colour PNGs written into uploadDir.
func Seed(ctx context.Context, db *pgxpool.Pool, accountsFile, uploadDir string) (err error) {
	var users int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return err
	}
	if users > 0 {
		return errors.New("database not empty")
	}
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return err
	}
	s := New(Config{Addr: "127.0.0.1:0", PublicURL: "http://localhost:3001", UploadDir: uploadDir}, db, nil)

	var models int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM hw_models`).Scan(&models); err != nil {
		return err
	}
	if models == 0 {
		if err := s.SyncModels(ctx); err != nil {
			return fmt.Errorf("sync models: %w", err)
		}
	}

	d := &seeder{ctx: ctx, s: s, h: s.Handler(), uploadDir: uploadDir}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(seedError); ok {
				err = e.error
				return
			}
			panic(r)
		}
	}()
	// the request log would print hundreds of lines for the in-process calls
	logOut := log.Writer()
	log.SetOutput(io.Discard)
	func() {
		defer log.SetOutput(logOut)
		d.run(accountsFile)
	}()
	log.Print("seeded")
	return nil
}

type seedError struct{ error }

type seeder struct {
	ctx       context.Context
	s         *Server
	h         http.Handler
	uploadDir string

	admin, staff, buyer, seller *seedClient
	parts                       map[string]int64
	colour                      int
}

// seedClient is one logged-in session talking to the handler in-process.
type seedClient struct {
	d       *seeder
	cookies []*http.Cookie
}

func (d *seeder) fail(format string, a ...any) { panic(seedError{fmt.Errorf(format, a...)}) }

func (d *seeder) check(err error) {
	if err != nil {
		panic(seedError{err})
	}
}

func (c *seedClient) send(req *http.Request, what string, out any) {
	req.Header.Set("Origin", c.d.s.cfg.PublicURL)
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	c.d.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		replaced := false
		for i, old := range c.cookies {
			if old.Name == ck.Name {
				c.cookies[i], replaced = ck, true
			}
		}
		if !replaced {
			c.cookies = append(c.cookies, ck)
		}
	}
	if rec.Code >= 300 {
		c.d.fail("%s: status %d: %s", what, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if out != nil && rec.Body.Len() > 0 {
		c.d.check(json.Unmarshal(rec.Body.Bytes(), out))
	}
}

// do sends a JSON request; any status of 300 or more stops the seed.
func (c *seedClient) do(method, path string, body, out any) {
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		c.d.check(err)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.send(req, method+" "+path, out)
}

func (c *seedClient) id(method, path string, body any) int64 {
	var out struct {
		ID int64 `json:"id"`
	}
	c.do(method, path, body, &out)
	return out.ID
}

func (c *seedClient) upload(path string, data []byte) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "photo.png")
	c.d.check(err)
	_, err = fw.Write(data)
	c.d.check(err)
	c.d.check(mw.Close())
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.send(req, "POST "+path, nil)
}

func (d *seeder) exec(sql string, args ...any) {
	_, err := d.s.db.Exec(d.ctx, sql, args...)
	d.check(err)
}

// ---------------------------------------------------------------------------
// pictures

var seedPalette = []color.RGBA{
	{0x4f, 0x6d, 0x8f, 0xff}, {0x6b, 0x8f, 0x71, 0xff}, {0xb0, 0x7a, 0x4f, 0xff}, {0x8a, 0x6f, 0xa8, 0xff},
	{0x5f, 0x9e, 0xa0, 0xff}, {0xa8, 0x5f, 0x5f, 0xff}, {0x8f, 0x8f, 0x5f, 0xff}, {0x6f, 0x6f, 0x7f, 0xff},
}

func seedPNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(seedError{err})
	}
	return buf.Bytes()
}

// pic returns the next solid-colour PNG, cycling the palette.
func (d *seeder) pic() []byte {
	d.colour++
	return seedPNG(seedPalette[d.colour%len(seedPalette)])
}

// ---------------------------------------------------------------------------
// accounts

const passwordAlphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func randomPassword() string {
	b := make([]byte, 16)
	for i := range b {
		n, err := crand.Int(crand.Reader, big.NewInt(int64(len(passwordAlphabet))))
		if err != nil {
			panic(seedError{err})
		}
		b[i] = passwordAlphabet[n.Int64()]
	}
	return string(b)
}

func (d *seeder) account(email, name, role, password string) *seedClient {
	c := &seedClient{d: d}
	id := c.id("POST", "/api/auth/register", map[string]string{"email": email, "password": password, "display_name": name})
	if role != "user" {
		d.exec(`UPDATE users SET role = $2 WHERE id = $1`, id, role)
		// the session already exists; the role is read per request, so no re-login is needed
	}
	return c
}

func (d *seeder) model(kind, name string) int {
	var id int
	err := d.s.db.QueryRow(d.ctx, `SELECT id FROM hw_models WHERE kind = $1 AND name = $2 AND score IS NOT NULL`, kind, name).Scan(&id)
	if err != nil {
		d.fail("hardware list has no scored %s %q (run the API once to sync it): %v", kind, name, err)
	}
	return id
}

// ---------------------------------------------------------------------------

var shipAddr = map[string]string{
	"ship_name": "Demo Buyer", "ship_line1": "123 Example Street", "ship_city": "Toronto", "ship_province": "ON",
	"ship_postal_code": "M5V 2T6", "ship_phone": "416-555-0142",
}

func (d *seeder) run(accountsFile string) {
	// accounts
	type acct struct{ email, name, role string }
	list := []acct{
		{"admin@pcstore.test", "Admin User", "admin"},
		{"staff@pcstore.test", "Staff User", "staff"},
		{"buyer@pcstore.test", "Demo Buyer", "user"},
		{"seller@pcstore.test", "Demo Seller", "user"},
	}
	var table strings.Builder
	table.WriteString("# Demo logins\n\nCreated by `pcstore seed`. Local demo data only; keep this file out of git.\n\n| role | email | password |\n|---|---|---|\n")
	clients := map[string]*seedClient{}
	for _, a := range list {
		pw := randomPassword()
		clients[a.role+a.email] = d.account(a.email, a.name, a.role, pw)
		fmt.Fprintf(&table, "| %s | %s | %s |\n", a.role, a.email, pw)
	}
	d.check(os.WriteFile(accountsFile, []byte(table.String()), 0o600))
	d.admin = clients["adminadmin@pcstore.test"]
	d.staff = clients["staffstaff@pcstore.test"]
	d.buyer = clients["userbuyer@pcstore.test"]
	d.seller = clients["userseller@pcstore.test"]

	d.stockAndShop()
	d.usedSide()
	d.support()
}

// ---------------------------------------------------------------------------
// new-PC side

func (d *seeder) stockAndShop() {
	st := d.staff
	cpu14100 := d.model("cpu", "Core i3-14100F")
	gpu5060 := d.model("gpu", "RTX 5060 8GB")
	cpu5600 := d.model("cpu", "Ryzen 5 5600")
	gpu3060 := d.model("gpu", "RTX 3060 12GB")

	// parts: the first seven are the Spark
	type pdef struct {
		name, cat, sku string
		hw             *int
		low            int
		cost           int // what the first supplier charges
		qty            int // bought on the first purchase order
	}
	defs := []pdef{
		{"Intel Core i3-14100F", "cpu", "CPU-14100F", &cpu14100, 2, 12900, 5},
		{"PNY RTX 5060 8GB Dual Fan", "gpu", "GPU-5060-8", &gpu5060, 2, 39900, 2},
		{"T-Force Delta 16GB DDR4 3200 (2x8GB)", "ram", "RAM-D4-16", nil, 2, 4500, 5},
		{"Kingston NV3 1TB", "storage", "SSD-NV3-1T", nil, 2, 6900, 5},
		{"ASRock B760M Pro-A/D4", "motherboard", "MB-B760M-PROA", nil, 2, 12900, 5},
		{"Corsair CX650M", "psu", "PSU-CX650M", nil, 2, 8500, 5},
		{"Lian Li A3-mATX", "case", "CASE-A3-MATX", nil, 2, 8900, 5},
		{"Ryzen 5 5600", "cpu", "CPU-5600", &cpu5600, 1, 11900, 2},
		{"RTX 3060 12GB", "gpu", "GPU-3060-12", &gpu3060, 1, 29900, 1},
		{"32GB DDR4 3200 kit", "ram", "RAM-D4-32", nil, 1, 8900, 3},
		{"500GB SATA SSD", "storage", "SSD-SATA-500", nil, 1, 4500, 6},
		{"B550 ATX motherboard", "motherboard", "MB-B550-ATX", nil, 1, 10900, 2},
		{"550W 80+ Bronze PSU", "psu", "PSU-550B", nil, 1, 6500, 3},
		{"Tower CPU cooler", "cooler", "COOL-TOWER", nil, 2, 2900, 0},
		{"120mm case fan", "other", "FAN-120", nil, 3, 900, 4},
		{"Thermal paste", "other", "PASTE-4G", nil, 2, 700, 0},
	}
	d.parts = map[string]int64{}
	ids := make([]int64, len(defs))
	for i, p := range defs {
		body := map[string]any{"name": p.name, "category": p.cat, "sku": p.sku, "low_level": p.low}
		if p.hw != nil {
			body["hw_model_id"] = *p.hw
		}
		ids[i] = st.id("POST", "/api/admin/parts", body)
		d.parts[p.name] = ids[i]
	}

	// suppliers and their prices
	supA := st.id("POST", "/api/admin/suppliers", map[string]any{"name": "Northern Parts Wholesale", "contact": "orders@northern-parts.example", "notes": "Free shipping over $500. Net 30."})
	supB := st.id("POST", "/api/admin/suppliers", map[string]any{"name": "Maple Components", "contact": "sales@maple-components.example", "notes": "Small orders ship the same day."})
	for i, p := range defs {
		st.do("POST", fmt.Sprintf("/api/admin/suppliers/%d/prices", supA), map[string]any{"part_id": ids[i], "price_cents": p.cost, "lead_days": 5}, nil)
		if i%2 == 1 || p.cat == "cooler" || p.cat == "other" {
			st.do("POST", fmt.Sprintf("/api/admin/suppliers/%d/prices", supB), map[string]any{"part_id": ids[i], "price_cents": p.cost * 103 / 100, "lead_days": 2}, nil)
		}
	}

	// purchase order 1: received in full
	var lines []map[string]any
	for i, p := range defs {
		if p.qty > 0 {
			lines = append(lines, map[string]any{"part_id": ids[i], "qty": p.qty, "unit_cost_cents": p.cost})
		}
	}
	po1 := d.createPO(supA, "First stock for the Spark and spares", lines)
	st.do("POST", fmt.Sprintf("/api/admin/purchase-orders/%d/status", po1.ID), map[string]any{"status": "ordered"}, nil)
	var recv []map[string]any
	for _, l := range po1.Lines {
		recv = append(recv, map[string]any{"line_id": l.ID, "qty": l.Qty})
	}
	st.do("POST", fmt.Sprintf("/api/admin/purchase-orders/%d/receive", po1.ID), map[string]any{"lines": recv}, nil)

	// purchase order 2: ordered, partly received (graphics cards and PSUs still on the way)
	part := func(name string) int64 { return d.parts[name] }
	po2 := d.createPO(supB, "Restock, GPUs on back-order", []map[string]any{
		{"part_id": part("PNY RTX 5060 8GB Dual Fan"), "qty": 4, "unit_cost_cents": 39900 * 103 / 100},
		{"part_id": part("Corsair CX650M"), "qty": 4, "unit_cost_cents": 8500 * 103 / 100},
		{"part_id": part("Tower CPU cooler"), "qty": 6, "unit_cost_cents": 2900 * 103 / 100},
		{"part_id": part("Thermal paste"), "qty": 10, "unit_cost_cents": 700 * 103 / 100},
	})
	st.do("POST", fmt.Sprintf("/api/admin/purchase-orders/%d/status", po2.ID), map[string]any{"status": "ordered"}, nil)
	st.do("POST", fmt.Sprintf("/api/admin/purchase-orders/%d/receive", po2.ID), map[string]any{"lines": []map[string]any{
		{"line_id": po2.Lines[2].ID, "qty": 6}, {"line_id": po2.Lines[3].ID, "qty": 4},
	}}, nil)

	// purchase order 3: draft
	d.createPO(supA, "Draft: more motherboards and cases", []map[string]any{
		{"part_id": part("ASRock B760M Pro-A/D4"), "qty": 5, "unit_cost_cents": 12900},
		{"part_id": part("Lian Li A3-mATX"), "qty": 5, "unit_cost_cents": 8900},
	})

	// the product
	var photos []string
	for i := 0; i < 2; i++ {
		name := fmt.Sprintf("seed-spark-%d.png", i+1)
		d.check(os.WriteFile(filepath.Join(d.uploadDir, name), d.pic(), 0o644))
		photos = append(photos, "/uploads/"+name)
	}
	var bom []map[string]any
	for _, p := range defs[:7] {
		bom = append(bom, map[string]any{"part_id": d.parts[p.name], "qty": 1})
	}
	st.do("POST", "/api/admin/products", map[string]any{
		"slug": "spark", "name": "Spark", "tagline": "Every game at 1080p. Built, tested, ready to play.",
		"price_cents": 98300, "warranty_months": 24, "build_days": 7, "active": true, "photos": photos, "parts": bom,
	}, nil)

	// a part damaged in storage
	st.do("POST", fmt.Sprintf("/api/admin/parts/%d/adjust", part("Corsair CX650M")), map[string]any{"delta": -1, "reason": "Damaged box, unit failed power-on check"}, nil)

	// shop orders: shipped, building, and one waiting on the graphics card
	order := func() int64 {
		return d.buyer.id("POST", "/api/products/spark/order", shipAddr)
	}
	a, b := order(), order()
	move := func(id int64, status, tracking, note string) {
		st.do("POST", fmt.Sprintf("/api/admin/shop-orders/%d/status", id), map[string]any{"status": status, "tracking_number": tracking, "note": note}, nil)
	}
	move(a, "building", "", "Parts picked, build started")
	move(a, "shipped", "CP-DEMO-0001", "Shipped with Canada Post")
	move(b, "building", "", "Build started")
	c := order() // the card is out of stock: stays placed
	d.shiftOrder("shop_orders", "shop_order_events", a, 6, -1)
	d.shiftOrder("shop_orders", "shop_order_events", b, 3, -1)
	d.shiftOrder("shop_orders", "shop_order_events", c, 1, -1)
}

type seedPO struct {
	ID    int64 `json:"id"`
	Lines []struct {
		ID  int64 `json:"id"`
		Qty int   `json:"qty"`
	} `json:"lines"`
}

func (d *seeder) createPO(supplier int64, note string, lines []map[string]any) seedPO {
	var po seedPO
	d.staff.do("POST", "/api/admin/purchase-orders", map[string]any{"supplier_id": supplier, "note": note, "lines": lines}, &po)
	return po
}

// shiftOrder moves an order and its events back in time. deliveredDays < 0 leaves delivered_at alone;
// otherwise delivered_at becomes that many days ago.
func (d *seeder) shiftOrder(table, events string, id int64, days, deliveredDays int) {
	d.exec(fmt.Sprintf(`UPDATE %s SET created_at = created_at - make_interval(days => $2) WHERE id = $1`, table), id, days)
	d.exec(fmt.Sprintf(`UPDATE %s SET created_at = created_at - make_interval(days => $2) WHERE order_id = $1`, events), id, days)
	if deliveredDays >= 0 {
		d.exec(fmt.Sprintf(`UPDATE %s SET delivered_at = now() - make_interval(days => $2) WHERE id = $1`, table), id, deliveredDays)
		d.exec(fmt.Sprintf(`UPDATE %s SET created_at = now() - make_interval(days => $2) WHERE order_id = $1 AND status = 'delivered'`, events), id, deliveredDays)
	}
}

// ---------------------------------------------------------------------------
// used side

type seedSpec struct {
	cpu, gpu          string
	ram, storage      int
	grade, notes      string
	wifi              bool
	description, city string
}

func (d *seeder) move(id int64, body map[string]any) {
	d.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d", id), body, nil)
}

func (d *seeder) apply(desc, city, handoff string, photos int) int64 {
	id := d.seller.id("POST", "/api/consignments", map[string]any{"description": desc, "city": city, "handoff": handoff, "phone": "416-555-0188"})
	for i := 0; i < photos; i++ {
		d.seller.upload(fmt.Sprintf("/api/consignments/%d/photos", id), d.pic())
	}
	return id
}

func (d *seeder) toReceived(id int64) {
	d.move(id, map[string]any{"to": "accepted_for_intake", "intake_instructions": "Drop off at 1 Main St, Mon-Fri 10-5. Bring the power cable."})
	d.move(id, map[string]any{"to": "received", "arrival_condition": "Arrived clean, small scratch on the side panel"})
}

func (d *seeder) toTesting(id int64) {
	d.toReceived(id)
	d.move(id, map[string]any{"to": "testing"})
}

func (d *seeder) toTested(id int64, sp seedSpec) {
	d.toTesting(id)
	pass := func(note string) map[string]any { return map[string]any{"pass": true, "note": note} }
	var wifi any
	if sp.wifi {
		wifi = pass("")
	}
	d.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": d.model("cpu", sp.cpu), "gpu_id": d.model("gpu", sp.gpu), "ram_gb": sp.ram, "storage_gb": sp.storage,
		"grade": sp.grade, "condition_notes": sp.notes,
		"tests": map[string]any{
			"boots": pass(""), "cpu_stress": pass("30 min, no throttling"), "gpu_stress": pass("30 min, stable"),
			"benchmark": pass("within 5% of the usual score"), "storage_health": pass("health 98%"), "ports": pass(""), "wifi": wifi,
		},
	}, nil)
	for _, slot := range []string{"photo_front", "photo_side", "photo_inside", "test_cpu", "test_gpu", "test_benchmark"} {
		d.staff.upload(fmt.Sprintf("/api/admin/consignments/%d/files/%s", id, slot), d.pic())
	}
	d.move(id, map[string]any{"to": "tested"})
}

func (d *seeder) toProposed(id int64, sp seedSpec, cents int) {
	d.toTested(id, sp)
	d.move(id, map[string]any{"to": "price_proposed", "proposed_cents": cents})
}

func (d *seeder) toListed(id int64, sp seedSpec, cents int) {
	d.toProposed(id, sp, cents)
	d.seller.do("POST", fmt.Sprintf("/api/consignments/%d/respond", id), map[string]any{"action": "accept"}, nil)
}

func (d *seeder) order(consignment int64) int64 {
	return d.buyer.id("POST", fmt.Sprintf("/api/used/listings/%d/order", consignment), shipAddr)
}

func (d *seeder) deliver(orderID int64, tracking string) {
	p := fmt.Sprintf("/api/admin/used-orders/%d/status", orderID)
	d.staff.do("POST", p, map[string]any{"status": "shipped", "tracking_number": tracking}, nil)
	d.staff.do("POST", p, map[string]any{"status": "delivered"}, nil)
}

func (d *seeder) usedSide() {
	// buy tickets first, so listing a matching PC notifies the buyer
	d.buyer.do("POST", "/api/used/tickets", map[string]any{
		"min_cpu_id": d.model("cpu", "Ryzen 5 3600"), "min_gpu_id": d.model("gpu", "RX 6600"),
		"min_ram_gb": 16, "min_storage_gb": 500, "max_cents": 70000,
	}, nil)
	d.buyer.do("POST", "/api/used/tickets", map[string]any{
		"min_cpu_id": d.model("cpu", "Ryzen 7 7700"), "min_gpu_id": d.model("gpu", "RTX 4070"),
		"min_ram_gb": 32, "min_storage_gb": 2000, "max_cents": 90000,
	}, nil)

	r5600 := seedSpec{cpu: "Ryzen 5 5600", gpu: "RTX 3060 12GB", ram: 16, storage: 1000, grade: "B", notes: "Light wear on the front panel", wifi: false}
	i5 := seedSpec{cpu: "Core i5-12400F", gpu: "RX 6600", ram: 16, storage: 512, grade: "C", notes: "Scratches on the case, one dust filter missing", wifi: false}
	r7 := seedSpec{cpu: "Ryzen 7 5700X", gpu: "RTX 4060", ram: 32, storage: 1000, grade: "A", notes: "Looks new", wifi: true}

	// every status
	d.apply("Gaming PC, Ryzen and a GTX card, about 4 years old", "Toronto", "dropoff", 2) // applied
	rej := d.apply("Old office PC with integrated graphics", "Ottawa", "ship", 1)
	d.move(rej, map[string]any{"to": "rejected", "note": "We only take PCs with a dedicated graphics card from the last six years."})
	d.toReceived(d.apply("Ryzen 5 3600 with a 1660 Super", "Mississauga", "dropoff", 1)) // received
	d.move(d.apply("Intel i5 build, RX 580", "Hamilton", "ship", 0), map[string]any{"to": "accepted_for_intake", "intake_instructions": "Ship to 1 Main St, Toronto. Pack the GPU separately."})
	d.toTesting(d.apply("Ryzen 5 5600X and an RTX 3060, case with glass side", "Toronto", "dropoff", 2))
	d.toTested(d.apply("Mini-ITX build, Ryzen 5 5600 and 3060", "Toronto", "dropoff", 1), r5600)
	d.toProposed(d.apply("Ryzen 5 5600, 16 GB, RTX 3060 12 GB, 1 TB NVMe", "Toronto", "dropoff", 2), seedSpec{cpu: "Ryzen 5 5600X", gpu: "RTX 3060 12GB", ram: 16, storage: 1000, grade: "B", notes: "Small dent on the top panel", wifi: false}, 59000)

	counter := d.apply("Ryzen 5 3600 with an RTX 3060 12 GB", "Toronto", "ship", 1)
	d.toProposed(counter, seedSpec{cpu: "Ryzen 5 3600", gpu: "RTX 3060 12GB", ram: 16, storage: 512, grade: "B", notes: "Fans a bit loud", wifi: false}, 48000)
	d.seller.do("POST", fmt.Sprintf("/api/consignments/%d/respond", counter), map[string]any{"action": "counter", "counter_cents": 54000}, nil)

	listed1 := d.apply("Ryzen 5 5600, RTX 3060 12 GB, 16 GB RAM, 1 TB NVMe", "Toronto", "dropoff", 2)
	d.toListed(listed1, r5600, 62000) // matches the first ticket
	d.toListed(d.apply("i5 12400F with an RX 6600, budget build", "Toronto", "dropoff", 1), i5, 38000)
	d.toListed(d.apply("Ryzen 7 5700X, RTX 4060, 32 GB RAM, nearly new", "Toronto", "dropoff", 2), r7, 78000)

	reserved := d.apply("Core i5-13400F, RTX 4060, 16 GB", "Toronto", "dropoff", 1)
	d.toListed(reserved, seedSpec{cpu: "Core i5-13400F", gpu: "RTX 4060", ram: 16, storage: 1000, grade: "A", notes: "Looks new", wifi: true}, 69000)
	d.order(reserved) // reserved, order placed

	// sold, inside the guarantee window
	soldNew := d.apply("Ryzen 5 3600, RX 6600, 16 GB, 512 GB SSD", "Toronto", "dropoff", 1)
	d.toListed(soldNew, seedSpec{cpu: "Ryzen 5 3600", gpu: "RX 6600", ram: 16, storage: 512, grade: "B", notes: "Normal wear", wifi: false}, 32000)
	oNew := d.order(soldNew)
	d.deliver(oNew, "CP-DEMO-1001")
	d.shiftOrder("used_orders", "used_order_events", oNew, 7, 3)

	// sold, delivered 40 days ago: payable
	soldOld := d.apply("Ryzen 5 5600X, RTX 3060 12 GB, 16 GB, 1 TB", "Toronto", "dropoff", 1)
	d.toListed(soldOld, seedSpec{cpu: "Ryzen 5 5600X", gpu: "RTX 3060 12GB", ram: 16, storage: 1000, grade: "B", notes: "Normal wear", wifi: false}, 55000)
	oOld := d.order(soldOld)
	d.deliver(oOld, "CP-DEMO-1002")
	d.shiftOrder("used_orders", "used_order_events", oOld, 46, 40)

	// payout recorded
	paid := d.apply("Ryzen 5 5600, RX 6600, 16 GB, 512 GB", "Toronto", "dropoff", 1)
	d.toListed(paid, seedSpec{cpu: "Ryzen 5 5600", gpu: "RX 6600", ram: 16, storage: 512, grade: "B", notes: "Normal wear", wifi: false}, 35000)
	oPaid := d.order(paid)
	d.deliver(oPaid, "CP-DEMO-1003")
	d.shiftOrder("used_orders", "used_order_events", oPaid, 52, 47)
	d.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/payout", paid), nil, nil)

	// sold, return requested
	ret := d.apply("Ryzen 7 5700X, RTX 4060, 32 GB", "Toronto", "dropoff", 1)
	d.toListed(ret, r7, 72000)
	oRet := d.order(ret)
	d.deliver(oRet, "CP-DEMO-1004")
	d.shiftOrder("used_orders", "used_order_events", oRet, 9, 5)
	d.buyer.do("POST", fmt.Sprintf("/api/used-orders/%d/return", oRet), map[string]any{"reason": "The listing says it looks new, but the case has deep scratches and a dented side panel."}, nil)
	d.buyer.upload(fmt.Sprintf("/api/used-orders/%d/return/photos", oRet), d.pic())

	// the seller turns down our price; staff send another one back
	dec := d.apply("Ryzen 5 5600X, RTX 3060, worn case", "Toronto", "dropoff", 1)
	d.toProposed(dec, seedSpec{cpu: "Ryzen 5 5600X", gpu: "RTX 3060 12GB", ram: 16, storage: 512, grade: "C", notes: "Heavy wear", wifi: false}, 40000)
	d.seller.do("POST", fmt.Sprintf("/api/consignments/%d/respond", dec), map[string]any{"action": "decline"}, nil) // return_requested

	back := d.apply("Ryzen 5 2600 build, no graphics card", "Toronto", "ship", 0)
	d.toTesting(back)
	d.move(back, map[string]any{"to": "return_requested", "note": "No dedicated graphics card: can't be tested for gaming"})
	d.move(back, map[string]any{"to": "returned", "note": "Sent back to the seller"})

}

// ---------------------------------------------------------------------------
// support

func (d *seeder) support() {
	var shopA, usedPlaced, listedCon int64
	row := func(sql string, dst *int64) {
		d.check(d.s.db.QueryRow(d.ctx, sql).Scan(dst))
	}
	row(`SELECT id FROM shop_orders WHERE status = 'shipped' ORDER BY id LIMIT 1`, &shopA)
	row(`SELECT id FROM used_orders WHERE status = 'placed' ORDER BY id LIMIT 1`, &usedPlaced)
	row(`SELECT id FROM consignments WHERE status = 'listed' ORDER BY id LIMIT 1`, &listedCon)

	for _, c := range []*seedClient{d.buyer, d.seller, d.staff} {
		c.do("POST", "/api/me/forum-rules", nil, nil)
	}
	reply := func(c *seedClient, thread int64, body string) {
		c.do("POST", fmt.Sprintf("/api/support/%d/replies", thread), map[string]any{"body": body}, nil)
	}
	status := func(thread int64, st string, replyID *int64) {
		d.staff.do("POST", fmt.Sprintf("/api/support/%d/status", thread), map[string]any{"status": st, "solved_reply_id": replyID}, nil)
	}

	// 1. tech, solved
	t1 := d.buyer.id("POST", "/api/support", map[string]any{
		"category": "tech", "title": "No picture on the monitor after first boot", "shop_order_id": shopA,
		"body": "The PC powers on and the fans spin, but the monitor says no signal. I plugged the cable into the motherboard.",
	})
	reply(d.staff, t1, "The display cable goes into the graphics card, the ports lower down on the back. The motherboard ports are for processors with built-in graphics.")
	reply(d.buyer, t1, "That fixed it, thank you.")
	var fix int64
	d.check(d.s.db.QueryRow(d.ctx, `SELECT id FROM support_replies WHERE thread_id = $1 AND is_staff ORDER BY id LIMIT 1`, t1).Scan(&fix))
	status(t1, "solved", &fix)

	// 2. warranty, contacted
	t2 := d.buyer.id("POST", "/api/support", map[string]any{
		"category": "warranty", "title": "Rattling noise from the case fan", "shop_order_id": shopA,
		"body": "A front fan started rattling after two weeks. It is quiet at idle and gets worse under load.",
	})
	status(t2, "contacted", nil)
	reply(d.staff, t2, "Sorry about that. We will send a replacement fan under the 24-month warranty. Can you confirm the shipping address on your order is still right?")

	// 3. order, open
	d.buyer.do("POST", "/api/support", map[string]any{
		"category": "order", "title": "When will my used PC ship?", "used_order_id": usedPlaced,
		"body": "I ordered a used PC a few days ago and the status is still placed. Is there an estimate for shipping?",
	}, nil)

	// 4. consignment, answered
	t4 := d.seller.id("POST", "/api/support", map[string]any{
		"category": "consignment", "title": "Can I change my asking price after it is listed?", "consignment_id": listedCon,
		"body": "My PC is listed. I would like to lower the price a little. Can I do that, and does the fee change?",
	})
	reply(d.staff, t4, "The price is fixed once listed. You can withdraw the PC from the listing and we will send it back, or leave it as it is. The fee percentage was set when it was listed.")
}
