package server

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
)

// a tiny PNG header is enough for http.DetectContentType
var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)

func mkModel(t *testing.T, s *Server, kind, name string, score int) int {
	t.Helper()
	var id int
	if err := s.db.QueryRow(context.Background(), `INSERT INTO hw_models (kind, name, match_key, score, source)
		VALUES ($1, $2, lower($2), $3, 'admin') RETURNING id`, kind, name, score).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type consignOut struct {
	ID            int64   `json:"id"`
	Status        string  `json:"status"`
	ProposedCents *int    `json:"proposed_cents"`
	CounterCents  *int    `json:"counter_cents"`
	CounterUsed   bool    `json:"counter_used"`
	FinalCents    *int    `json:"final_cents"`
	PriceCents    *int    `json:"price_cents"`
	FeePercent    int     `json:"fee_percent"`
	FeeCents      *int    `json:"fee_cents"`
	PayoutCents   *int    `json:"payout_cents"`
	SellerEmail   string  `json:"seller_email"`
	Phone         *string `json:"phone"`
	Events        []struct {
		Status string `json:"status"`
	} `json:"events"`
	Files []struct {
		Slot string `json:"slot"`
		Path string `json:"path"`
	} `json:"files"`
	PriceRefs *struct {
		UsedGPUCents *int `json:"used_gpu_cents"`
		NewPC        *struct {
			Slug       string `json:"slug"`
			Name       string `json:"name"`
			PriceCents int    `json:"price_cents"`
		} `json:"new_pc"`
	} `json:"price_refs"`
}

func consignApply(t *testing.T, seller *client) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	code := seller.do("POST", "/api/consignments", map[string]any{
		"description": "Ryzen 5 and a 3060 I think", "city": "Toronto", "handoff": "dropoff", "phone": "416-555-0100",
	}, &out)
	if code != 201 {
		t.Fatalf("apply = %d", code)
	}
	return out.ID
}

func staffMove(c *client, id int64, body map[string]any) int {
	return c.do("POST", fmt.Sprintf("/api/admin/consignments/%d", id), body, nil)
}

func mustMove(t *testing.T, c *client, id int64, body map[string]any) {
	t.Helper()
	if code := staffMove(c, id, body); code != 200 {
		t.Fatalf("move %v = %d", body, code)
	}
}

func getConsign(t *testing.T, c *client, path string) consignOut {
	t.Helper()
	var out consignOut
	if code := c.do("GET", path, nil, &out); code != 200 {
		t.Fatalf("GET %s = %d", path, code)
	}
	return out
}

func respond(c *client, id int64, body map[string]any) int {
	return c.do("POST", fmt.Sprintf("/api/consignments/%d/respond", id), body, nil)
}

var fullTests = map[string]any{
	"boots": map[string]any{"pass": true, "note": ""}, "cpu_stress": map[string]any{"pass": true, "note": "30 min"},
	"gpu_stress": map[string]any{"pass": true, "note": ""}, "benchmark": map[string]any{"pass": true, "note": "8000"},
	"storage_health": map[string]any{"pass": true, "note": "98%"}, "ports": map[string]any{"pass": true, "note": ""},
	"wifi": nil,
}

// toTesting takes a fresh application to status testing.
func toTesting(t *testing.T, staff *client, id int64) {
	t.Helper()
	mustMove(t, staff, id, map[string]any{"to": "accepted_for_intake", "intake_instructions": "Drop off at 1 Main St, Mon-Fri 10-5"})
	mustMove(t, staff, id, map[string]any{"to": "received", "arrival_condition": "Clean, small scratch on side panel"})
	mustMove(t, staff, id, map[string]any{"to": "testing"})
}

// toTested fills the sheet and the required files, then moves to tested.
func toTested(t *testing.T, s *Server, staff *client, id int64, cpu, gpu int) {
	t.Helper()
	code := staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": cpu, "gpu_id": gpu, "ram_gb": 16, "storage_gb": 1000, "grade": "B",
		"condition_notes": "light wear", "tests": fullTests,
	}, nil)
	if code != 200 {
		t.Fatalf("test sheet = %d", code)
	}
	for _, slot := range []string{"photo_front", "test_cpu", "test_gpu"} {
		if code := staff.upload(fmt.Sprintf("/api/admin/consignments/%d/files/%s", id, slot), "file", "x.png", testPNG); code != 200 {
			t.Fatalf("upload %s = %d", slot, code)
		}
	}
	mustMove(t, staff, id, map[string]any{"to": "tested"})
}

// toProposed takes a fresh application all the way to price_proposed at the given price.
func toProposed(t *testing.T, s *Server, staff *client, id int64, cents int) {
	t.Helper()
	cpu := mkModel(t, s, "cpu", fmt.Sprintf("Ryzen 5 5600 #%d", id), 100)
	gpu := mkModel(t, s, "gpu", fmt.Sprintf("RTX 3060 #%d", id), 100)
	toTesting(t, staff, id)
	toTested(t, s, staff, id, cpu, gpu)
	mustMove(t, staff, id, map[string]any{"to": "price_proposed", "proposed_cents": cents})
}

func TestConsignmentHappyPath(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	if code := seller.upload(fmt.Sprintf("/api/consignments/%d/photos", id), "file", "pc.png", testPNG); code != 200 {
		t.Fatalf("seller photo = %d", code)
	}

	// staff sees the seller's contact; the list filters by status
	a := getConsign(t, staff, fmt.Sprintf("/api/admin/consignments/%d", id))
	if a.SellerEmail != "seller@x.test" || a.Phone == nil || *a.Phone != "416-555-0100" {
		t.Errorf("admin view seller = %q %v", a.SellerEmail, a.Phone)
	}
	var list struct {
		Consignments []consignOut `json:"consignments"`
	}
	if code := staff.do("GET", "/api/admin/consignments?status=applied", nil, &list); code != 200 || len(list.Consignments) != 1 {
		t.Fatalf("admin list applied = %d, %d rows", code, len(list.Consignments))
	}

	toProposed(t, s, staff, id, 80000)
	// seller photos are closed after applied
	if code := seller.upload(fmt.Sprintf("/api/consignments/%d/photos", id), "file", "pc.png", testPNG); code != 400 {
		t.Errorf("late seller photo = %d, want 400", code)
	}

	c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "price_proposed" || c.FeeCents == nil || *c.FeeCents != 12000 || c.PayoutCents == nil || *c.PayoutCents != 68000 {
		t.Fatalf("seller view = %+v, want fee 12000 payout 68000", c)
	}
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("accept = %d", code)
	}
	c = getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "listed" || c.FeePercent != 15 || c.FinalCents == nil || *c.FinalCents != 80000 {
		t.Errorf("after accept = %+v", c)
	}
	if len(c.Events) != 7 {
		t.Errorf("events = %d, want 7 (applied … listed)", len(c.Events))
	}
	if len(c.Files) != 4 {
		t.Errorf("files = %d, want 4", len(c.Files))
	}
	// fee is frozen once listed
	if code := asRole(t, s, "admin@x.test", "admin").do("POST", "/api/admin/settings", map[string]any{"key": "fee_percent", "value": "20"}, nil); code != 200 {
		t.Fatalf("set fee = %d", code)
	}
	c = getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.FeePercent != 15 || *c.FeeCents != 12000 {
		t.Errorf("fee after setting change = %d%% %d", c.FeePercent, *c.FeeCents)
	}

	var mine struct {
		Consignments []consignOut `json:"consignments"`
	}
	seller.do("GET", "/api/consignments", nil, &mine)
	if len(mine.Consignments) != 1 {
		t.Errorf("my consignments = %d", len(mine.Consignments))
	}
	var n int
	s.db.QueryRow(context.Background(), `SELECT count(*) FROM notifications n JOIN users u ON u.id = n.user_id
		WHERE u.email = 'seller@x.test' AND n.kind = 'consignment'`).Scan(&n)
	if n < 6 {
		t.Errorf("seller consignment notifications = %d", n)
	}
}

func TestTestedNeedsSheet(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	if code := staffMove(staff, id, map[string]any{"to": "accepted_for_intake"}); code != 400 {
		t.Errorf("accept without instructions = %d, want 400", code)
	}
	toTesting(t, staff, id)
	if code := staffMove(staff, id, map[string]any{"to": "tested"}); code != 400 {
		t.Errorf("tested without sheet = %d, want 400", code)
	}
	// sheet but no files is still not enough
	cpu, gpu := mkModel(t, s, "cpu", "Ryzen 5 5600", 100), mkModel(t, s, "gpu", "RTX 3060", 100)
	staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": cpu, "gpu_id": gpu, "ram_gb": 16, "storage_gb": 1000, "grade": "B", "condition_notes": "", "tests": fullTests,
	}, nil)
	if code := staffMove(staff, id, map[string]any{"to": "tested"}); code != 400 {
		t.Errorf("tested without files = %d, want 400", code)
	}
	// a cpu id in the gpu field is refused
	if code := staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": cpu, "gpu_id": cpu, "ram_gb": 16, "storage_gb": 1000, "grade": "B", "condition_notes": "", "tests": fullTests,
	}, nil); code != 400 {
		t.Errorf("gpu_id = cpu = %d, want 400", code)
	}
	// unknown test key refused
	if code := staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": cpu, "gpu_id": gpu, "ram_gb": 16, "storage_gb": 1000, "grade": "B", "condition_notes": "",
		"tests": map[string]any{"smell": map[string]any{"pass": true, "note": ""}},
	}, nil); code != 400 {
		t.Errorf("unknown test key = %d, want 400", code)
	}
}

func TestCounterOnce(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	toProposed(t, s, staff, id, 80000)

	if code := respond(seller, id, map[string]any{"action": "counter", "counter_cents": 90000}); code != 200 {
		t.Fatalf("counter = %d", code)
	}
	c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "countered" || *c.PriceCents != 90000 || *c.FeeCents != 13500 || *c.PayoutCents != 76500 {
		t.Errorf("countered view = %+v", c)
	}
	mustMove(t, staff, id, map[string]any{"to": "price_proposed", "note": "we can't go that high"})
	if c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id)); c.Status != "price_proposed" {
		t.Fatalf("after staff decline = %s", c.Status)
	}
	if code := respond(seller, id, map[string]any{"action": "counter", "counter_cents": 85000}); code != 400 {
		t.Errorf("second counter = %d, want 400", code)
	}
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("accept = %d", code)
	}
	c = getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "listed" || *c.FinalCents != 80000 {
		t.Errorf("after accept = %s final %v", c.Status, c.FinalCents)
	}
	// withdraw, then staff hand it back
	if code := respond(seller, id, map[string]any{"action": "withdraw"}); code != 200 {
		t.Fatalf("withdraw = %d", code)
	}
	mustMove(t, staff, id, map[string]any{"to": "returned"})
}

func TestStaffAcceptsCounter(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	toProposed(t, s, staff, id, 80000)
	if code := respond(seller, id, map[string]any{"action": "counter", "counter_cents": 90000}); code != 200 {
		t.Fatalf("counter = %d", code)
	}
	mustMove(t, staff, id, map[string]any{"to": "listed"})
	c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "listed" || c.FinalCents == nil || *c.FinalCents != 90000 || c.FeePercent != 15 {
		t.Errorf("after staff accept = %+v", c)
	}
}

func TestSellerCannotDoStaffSteps(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	sellerID := seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	if code := staffMove(seller, id, map[string]any{"to": "accepted_for_intake", "intake_instructions": "x"}); code != 403 {
		t.Errorf("seller admin move = %d, want 403", code)
	}
	cpu, gpu := mkModel(t, s, "cpu", "Ryzen 5 5600", 100), mkModel(t, s, "gpu", "RTX 3060", 100)
	toTesting(t, staff, id)
	toTested(t, s, staff, id, cpu, gpu)
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 400 {
		t.Errorf("seller accept while tested = %d, want 400", code)
	}
	// staff cannot answer for the seller
	mustMove(t, staff, id, map[string]any{"to": "price_proposed", "proposed_cents": 80000})
	if code := staffMove(staff, id, map[string]any{"to": "listed"}); code != 403 {
		t.Errorf("staff accept for seller = %d, want 403", code)
	}
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("accept = %d", code)
	}
	// system steps: no person may take them, the system (by == nil) may
	if code := staffMove(staff, id, map[string]any{"to": "reserved"}); code != 403 {
		t.Errorf("staff reserve = %d, want 403", code)
	}
	ctx := context.Background()
	sellerUser := &User{ID: sellerID, Role: "user"}
	staffUser := &User{ID: 1, Role: "staff"}
	for _, u := range []*User{sellerUser, staffUser} {
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.moveConsignment(ctx, tx, id, "reserved", u, "") })
		if err == nil {
			t.Errorf("%s moved listed → reserved", u.Role)
		}
	}
	for _, to := range []string{"reserved", "sold", "payout_recorded"} {
		if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.moveConsignment(ctx, tx, id, to, nil, "") }); err != nil {
			t.Fatalf("system → %s: %v", to, err)
		}
	}
	if code := respond(seller, id, map[string]any{"action": "withdraw"}); code != 400 {
		t.Errorf("withdraw after payout = %d, want 400", code)
	}
}

func TestConsignmentOtherUser404(t *testing.T) {
	s := newTestServer(t)
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	other := s.client(t)
	other.register("other@x.test", "Oli")
	if code := other.do("GET", fmt.Sprintf("/api/consignments/%d", id), nil, nil); code != 404 {
		t.Errorf("other GET = %d, want 404", code)
	}
	if code := respond(other, id, map[string]any{"action": "withdraw"}); code != 404 {
		t.Errorf("other respond = %d, want 404", code)
	}
	if code := other.upload(fmt.Sprintf("/api/consignments/%d/photos", id), "file", "x.png", testPNG); code != 404 {
		t.Errorf("other photo = %d, want 404", code)
	}
	var mine struct {
		Consignments []consignOut `json:"consignments"`
	}
	other.do("GET", "/api/consignments", nil, &mine)
	if len(mine.Consignments) != 0 {
		t.Errorf("other's list = %d", len(mine.Consignments))
	}
}

func TestConsignmentFileRejectsNonImage(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	if code := seller.upload(fmt.Sprintf("/api/consignments/%d/photos", id), "file", "x.txt", []byte("hello")); code != 400 {
		t.Errorf("seller txt = %d, want 400", code)
	}
	toTesting(t, staff, id)
	if code := staff.upload(fmt.Sprintf("/api/admin/consignments/%d/files/photo_front", id), "file", "x.txt", []byte("hello")); code != 400 {
		t.Errorf("staff txt = %d, want 400", code)
	}
	if code := staff.upload(fmt.Sprintf("/api/admin/consignments/%d/files/seller_photo", id), "file", "x.png", testPNG); code != 404 {
		t.Errorf("staff seller_photo slot = %d, want 404", code)
	}
	var n int
	s.db.QueryRow(context.Background(), `SELECT count(*) FROM consignment_files`).Scan(&n)
	if n != 0 {
		t.Errorf("consignment_files rows = %d, want 0", n)
	}
	// replacing a slot keeps one row
	for i := 0; i < 2; i++ {
		if code := staff.upload(fmt.Sprintf("/api/admin/consignments/%d/files/photo_front", id), "file", "x.png", testPNG); code != 200 {
			t.Fatalf("upload = %d", code)
		}
	}
	s.db.QueryRow(context.Background(), `SELECT count(*) FROM consignment_files`).Scan(&n)
	if n != 1 {
		t.Errorf("rows after replace = %d, want 1", n)
	}
}

func TestPriceRefNewPC(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")

	usedCPU, usedGPU := mkModel(t, s, "cpu", "Ryzen 5 5600", 100), mkModel(t, s, "gpu", "RTX 3060", 100)
	weakCPU, weakGPU := mkModel(t, s, "cpu", "Ryzen 3 3100", 50), mkModel(t, s, "gpu", "GTX 1650", 50)
	strongCPU, strongGPU := mkModel(t, s, "cpu", "Ryzen 7 7700", 200), mkModel(t, s, "gpu", "RTX 4070", 200)

	mkProduct := func(slug string, price int, cpuModel, gpuModel int) {
		t.Helper()
		var cp, gp struct {
			ID int64 `json:"id"`
		}
		staff.do("POST", "/api/admin/parts", map[string]any{"name": slug + " cpu", "category": "cpu", "hw_model_id": cpuModel, "low_level": 0}, &cp)
		staff.do("POST", "/api/admin/parts", map[string]any{"name": slug + " gpu", "category": "gpu", "hw_model_id": gpuModel, "low_level": 0}, &gp)
		if code := staff.do("POST", "/api/admin/products", map[string]any{
			"slug": slug, "name": slug, "tagline": "", "price_cents": price, "active": true,
			"parts": []map[string]any{{"part_id": cp.ID, "qty": 1}, {"part_id": gp.ID, "qty": 1}},
		}, nil); code != 201 {
			t.Fatalf("product %s = %d", slug, code)
		}
	}
	mkProduct("weak", 50000, weakCPU, weakGPU)
	// strong GPU but weak CPU does not qualify
	mkProduct("half", 60000, weakCPU, strongGPU)

	id := consignApply(t, seller)
	toTesting(t, staff, id)
	toTested(t, s, staff, id, usedCPU, usedGPU)
	a := getConsign(t, staff, fmt.Sprintf("/api/admin/consignments/%d", id))
	if a.PriceRefs == nil {
		t.Fatal("no price_refs")
	}
	if a.PriceRefs.NewPC != nil {
		t.Errorf("new_pc = %+v, want nil with only weaker products", a.PriceRefs.NewPC)
	}
	if a.PriceRefs.UsedGPUCents != nil {
		t.Errorf("used_gpu_cents = %v without tracker", *a.PriceRefs.UsedGPUCents)
	}

	mkProduct("strong-pricey", 250000, strongCPU, strongGPU)
	mkProduct("equal", 150000, usedCPU, usedGPU)
	a = getConsign(t, staff, fmt.Sprintf("/api/admin/consignments/%d", id))
	if a.PriceRefs.NewPC == nil || a.PriceRefs.NewPC.Slug != "equal" || a.PriceRefs.NewPC.PriceCents != 150000 {
		t.Errorf("new_pc = %+v, want equal at 150000", a.PriceRefs.NewPC)
	}
}

// After a buyer return (sold → testing, a system step) the old price must not come back.
func TestRetestNeedsFreshPrice(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	id := consignApply(t, seller)
	toProposed(t, s, staff, id, 80000)
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("accept = %d", code)
	}
	ctx := context.Background()
	for _, to := range []string{"reserved", "sold", "testing"} {
		if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.moveConsignment(ctx, tx, id, to, nil, "") }); err != nil {
			t.Fatalf("system → %s: %v", to, err)
		}
	}
	c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "testing" || c.ProposedCents != nil || c.CounterCents != nil || c.FinalCents != nil {
		t.Fatalf("after return to testing = %+v, want no prices", c)
	}
	// re-sheet (the sheet stays; save it again) and mark tested
	var cpu, gpu int
	s.db.QueryRow(ctx, `SELECT cpu_id, gpu_id FROM consignments WHERE id = $1`, id).Scan(&cpu, &gpu)
	if code := staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/test-sheet", id), map[string]any{
		"cpu_id": cpu, "gpu_id": gpu, "ram_gb": 16, "storage_gb": 1000, "grade": "C", "condition_notes": "retested", "tests": fullTests,
	}, nil); code != 200 {
		t.Fatalf("re-sheet = %d", code)
	}
	mustMove(t, staff, id, map[string]any{"to": "tested"})
	if code := staffMove(staff, id, map[string]any{"to": "price_proposed"}); code != 400 {
		t.Errorf("propose without price after retest = %d, want 400", code)
	}
	c = getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id))
	if c.Status != "tested" || c.PriceCents != nil || c.ProposedCents != nil || c.FeeCents != nil || c.PayoutCents != nil {
		t.Errorf("seller view after retest = %+v, want no price", c)
	}
	mustMove(t, staff, id, map[string]any{"to": "price_proposed", "proposed_cents": 70000})
	if c := getConsign(t, seller, fmt.Sprintf("/api/consignments/%d", id)); *c.PriceCents != 70000 || c.CounterUsed {
		t.Errorf("new proposal = %v counter_used %v", *c.PriceCents, c.CounterUsed)
	}
}
