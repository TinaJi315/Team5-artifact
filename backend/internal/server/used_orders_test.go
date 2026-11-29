package server

import (
	"context"
	"fmt"
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

var shipBody = map[string]any{"ship_name": "Bo Buyer", "ship_line1": "2 Queen St", "ship_city": "Ottawa",
	"ship_province": "ON", "ship_postal_code": "K1A 0B1", "ship_phone": "613-555-0101"}

type usedOrderOut struct {
	ID             int64      `json:"id"`
	ConsignmentID  int64      `json:"consignment_id"`
	Status         string     `json:"status"`
	PriceCents     int        `json:"price_cents"`
	TrackingNumber *string    `json:"tracking_number"`
	DeliveredAt    *time.Time `json:"delivered_at"`
	ReturnDeadline *time.Time `json:"return_deadline"`
	Return         *struct {
		Reason       string   `json:"reason"`
		Photos       []string `json:"photos"`
		Decision     string   `json:"decision"`
		DecisionNote string   `json:"decision_note"`
	} `json:"return"`
	Events []struct {
		Status string `json:"status"`
	} `json:"events"`
}

// placeUsedOrder orders a listing and returns the status and the new order id.
func placeUsedOrder(c *client, consignmentID int64) (int, int64) {
	var out struct {
		ID int64 `json:"id"`
	}
	code := c.do("POST", fmt.Sprintf("/api/used/listings/%d/order", consignmentID), shipBody, &out)
	return code, out.ID
}

func usedStatus(c *client, orderID int64, body map[string]any) int {
	return c.do("POST", fmt.Sprintf("/api/admin/used-orders/%d/status", orderID), body, nil)
}

func mustUsedStatus(t *testing.T, c *client, orderID int64, body map[string]any) {
	t.Helper()
	if code := usedStatus(c, orderID, body); code != 200 {
		t.Fatalf("order %d status %v = %d", orderID, body, code)
	}
}

func consignStatusOf(t *testing.T, s *Server, id int64) string {
	t.Helper()
	var st string
	if err := s.db.QueryRow(context.Background(), `SELECT status FROM consignments WHERE id = $1`, id).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func getUsedOrder(t *testing.T, c *client, id int64) usedOrderOut {
	t.Helper()
	var o usedOrderOut
	if code := c.do("GET", fmt.Sprintf("/api/used-orders/%d", id), nil, &o); code != 200 {
		t.Fatalf("GET used order %d = %d", id, code)
	}
	return o
}

// setDelivered moves time: the order now counts as delivered the given number of days ago.
func setDelivered(t *testing.T, s *Server, orderID int64, daysAgo int) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), `UPDATE used_orders SET delivered_at = now() - make_interval(days => $2) WHERE id = $1`,
		orderID, daysAgo); err != nil {
		t.Fatal(err)
	}
}

type usedWorld struct {
	s                    *Server
	staff, seller, buyer *client
	cpu, gpu             int
}

func newUsedWorld(t *testing.T) *usedWorld {
	s := newTestServer(t)
	w := &usedWorld{s: s, staff: asRole(t, s, "staff@x.test", "staff"), seller: s.client(t), buyer: s.client(t)}
	w.seller.register("seller@x.test", "Sam")
	w.buyer.register("buyer@x.test", "Bo")
	w.cpu = mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	w.gpu = mkModel(t, s, "gpu", "RTX 4060", 250)
	return w
}

// delivered lists a PC at 80000, has the buyer order it and staff ship and deliver it.
func (w *usedWorld) delivered(t *testing.T) (cid, oid int64) {
	t.Helper()
	cid = listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	code, oid := placeUsedOrder(w.buyer, cid)
	if code != 201 {
		t.Fatalf("order = %d", code)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "shipped", "tracking_number": "CP123456789CA"})
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "delivered"})
	return cid, oid
}

func requestReturn(c *client, oid int64, reason string) int {
	return c.do("POST", fmt.Sprintf("/api/used-orders/%d/return", oid), map[string]any{"reason": reason}, nil)
}

func decideReturn(c *client, oid int64, body map[string]any) int {
	return c.do("POST", fmt.Sprintf("/api/admin/used-orders/%d/return-decision", oid), body, nil)
}

const goodReason = "The GPU is an RTX 3050, not the RTX 4060 the listing shows."

func TestUsedOrderHappyPath(t *testing.T) {
	w := newUsedWorld(t)
	cid := listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	// a seller can't buy their own PC
	if code, _ := placeUsedOrder(w.seller, cid); code != 400 {
		t.Errorf("own order = %d, want 400", code)
	}
	// address required
	if code := w.buyer.do("POST", fmt.Sprintf("/api/used/listings/%d/order", cid), map[string]any{"ship_name": "Bo"}, nil); code != 400 {
		t.Errorf("no address = %d, want 400", code)
	}
	code, oid := placeUsedOrder(w.buyer, cid)
	if code != 201 {
		t.Fatalf("order = %d", code)
	}
	if st := consignStatusOf(t, w.s, cid); st != "reserved" {
		t.Fatalf("consignment = %s, want reserved", st)
	}
	o := getUsedOrder(t, w.buyer, oid)
	if o.Status != "placed" || o.PriceCents != 80000 || o.ConsignmentID != cid || o.ReturnDeadline != nil {
		t.Fatalf("order = %+v", o)
	}
	if code := usedStatus(w.staff, oid, map[string]any{"status": "shipped"}); code != 400 {
		t.Errorf("ship without tracking = %d, want 400", code)
	}
	if code := usedStatus(w.staff, oid, map[string]any{"status": "delivered"}); code != 400 {
		t.Errorf("placed -> delivered = %d, want 400", code)
	}
	if code := usedStatus(w.buyer, oid, map[string]any{"status": "shipped", "tracking_number": "X"}); code != 403 {
		t.Errorf("buyer moving order = %d, want 403", code)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "shipped", "tracking_number": "CP123456789CA"})
	if st := consignStatusOf(t, w.s, cid); st != "reserved" {
		t.Fatalf("after ship consignment = %s, want reserved", st)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "delivered"})
	if st := consignStatusOf(t, w.s, cid); st != "sold" {
		t.Fatalf("after delivery consignment = %s, want sold", st)
	}
	o = getUsedOrder(t, w.buyer, oid)
	if o.Status != "delivered" || o.DeliveredAt == nil || o.ReturnDeadline == nil || o.TrackingNumber == nil || *o.TrackingNumber != "CP123456789CA" {
		t.Fatalf("delivered order = %+v", o)
	}
	if d := o.ReturnDeadline.Sub(*o.DeliveredAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Errorf("return deadline %v after delivery, want 30 days", d)
	}
	if len(o.Events) != 3 || o.Events[0].Status != "placed" || o.Events[2].Status != "delivered" {
		t.Errorf("events = %+v", o.Events)
	}
	var mine struct {
		Orders []usedOrderOut `json:"orders"`
	}
	if code := w.buyer.do("GET", "/api/used-orders", nil, &mine); code != 200 || len(mine.Orders) != 1 || mine.Orders[0].ID != oid {
		t.Errorf("my orders = %d %+v", code, mine.Orders)
	}
	var adm struct {
		Orders []usedOrderOut `json:"orders"`
	}
	if code := w.staff.do("GET", "/api/admin/used-orders?status=delivered", nil, &adm); code != 200 || len(adm.Orders) != 1 {
		t.Errorf("admin delivered = %d %+v", code, adm.Orders)
	}
	if code := w.staff.do("GET", "/api/admin/used-orders?status=bogus", nil, nil); code != 400 {
		t.Errorf("bad status filter = %d, want 400", code)
	}
	if code := w.buyer.do("GET", "/api/admin/used-orders", nil, nil); code != 403 {
		t.Errorf("buyer admin list = %d, want 403", code)
	}
}

func TestUsedOrderRace(t *testing.T) {
	w := newUsedWorld(t)
	cid := listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	other := w.s.client(t)
	other.register("other@x.test", "Ola")

	start := make(chan struct{})
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, c := range []*client{w.buyer, other} {
		wg.Add(1)
		go func(i int, c *client) {
			defer wg.Done()
			<-start
			codes[i], _ = placeUsedOrder(c, cid)
		}(i, c)
	}
	close(start)
	wg.Wait()
	sort.Ints(codes)
	if codes[0] != 201 || codes[1] != 409 {
		t.Fatalf("statuses = %v, want [201 409]", codes)
	}
	var n int
	if err := w.s.db.QueryRow(context.Background(), `SELECT count(*) FROM used_orders WHERE consignment_id = $1`, cid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("orders = %d, want 1", n)
	}
	if st := consignStatusOf(t, w.s, cid); st != "reserved" {
		t.Errorf("consignment = %s", st)
	}
}

func TestCancelRelists(t *testing.T) {
	w := newUsedWorld(t)
	tid := mkTicket(t, w.buyer, w.cpu, w.gpu, 16, 1000, 90000)
	cid := listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	if n := countNotes(t, w.s, "buyer@x.test", "ticket_match"); n != 1 {
		t.Fatalf("matches = %d", n)
	}
	_ = tid
	code, oid := placeUsedOrder(w.buyer, cid)
	if code != 201 {
		t.Fatalf("order = %d", code)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "cancelled", "note": "buyer asked"})
	if st := consignStatusOf(t, w.s, cid); st != "listed" {
		t.Fatalf("after cancel consignment = %s, want listed", st)
	}
	if n := countNotes(t, w.s, "buyer@x.test", "ticket_match"); n != 1 {
		t.Errorf("matches after relist = %d, want still 1", n)
	}
	if code := usedStatus(w.staff, oid, map[string]any{"status": "shipped", "tracking_number": "X"}); code != 400 {
		t.Errorf("ship a cancelled order = %d, want 400", code)
	}
	second := w.s.client(t)
	second.register("second@x.test", "Sue")
	if code, _ := placeUsedOrder(second, cid); code != 201 {
		t.Fatalf("second order = %d, want 201", code)
	}
	if st := consignStatusOf(t, w.s, cid); st != "reserved" {
		t.Errorf("consignment = %s, want reserved", st)
	}
}

func TestReturnWindow(t *testing.T) {
	w := newUsedWorld(t)
	cid := listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	_, oid := placeUsedOrder(w.buyer, cid)
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "shipped", "tracking_number": "CP1"})
	if code := requestReturn(w.buyer, oid, goodReason); code != 400 {
		t.Errorf("return on shipped = %d, want 400", code)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "delivered"})
	setDelivered(t, w.s, oid, 31)
	if code := requestReturn(w.buyer, oid, goodReason); code != 400 {
		t.Errorf("return 31 days after delivery = %d, want 400", code)
	}
	setDelivered(t, w.s, oid, 2)
	if code := requestReturn(w.buyer, oid, "  "); code != 400 {
		t.Errorf("empty reason = %d, want 400", code)
	}
	if code := requestReturn(w.buyer, oid, "bad"); code != 400 {
		t.Errorf("short reason = %d, want 400", code)
	}
	stranger := w.s.client(t)
	stranger.register("stranger@x.test", "Stu")
	if code := requestReturn(stranger, oid, goodReason); code != 404 {
		t.Errorf("stranger return = %d, want 404", code)
	}
	if code := requestReturn(w.buyer, oid, goodReason); code != 200 {
		t.Fatalf("valid return = %d, want 200", code)
	}
	if code := requestReturn(w.buyer, oid, goodReason); code != 400 {
		t.Errorf("second return = %d, want 400", code)
	}
	o := getUsedOrder(t, w.buyer, oid)
	if o.Status != "return_requested" || o.Return == nil || o.Return.Decision != "pending" || o.Return.Reason != goodReason {
		t.Fatalf("order = %+v return %+v", o, o.Return)
	}

	// photos: non-images refused with nothing kept; images stored
	photos := fmt.Sprintf("/api/used-orders/%d/return/photos", oid)
	if code := w.buyer.upload(photos, "file", "x.png", []byte("not an image at all")); code != 400 {
		t.Errorf("non-image = %d, want 400", code)
	}
	if files, _ := os.ReadDir(w.s.cfg.UploadDir); countReturnFiles(t, w.s, files) != 0 {
		t.Errorf("a refused upload left a file")
	}
	if code := stranger.upload(photos, "file", "x.png", testPNG); code != 404 {
		t.Errorf("stranger photo = %d, want 404", code)
	}
	if code := w.buyer.upload(photos, "file", "x.png", testPNG); code != 200 {
		t.Fatalf("photo = %d", code)
	}
	o = getUsedOrder(t, w.buyer, oid)
	if len(o.Return.Photos) != 1 {
		t.Fatalf("photos = %v", o.Return.Photos)
	}
	if _, err := os.Stat(w.s.cfg.UploadDir + "/" + o.Return.Photos[0][len("/uploads/"):]); err != nil {
		t.Errorf("photo file: %v", err)
	}
}

// countReturnFiles counts upload files not owned by a consignment (the staff test files are).
func countReturnFiles(t *testing.T, s *Server, files []os.DirEntry) int {
	t.Helper()
	n := 0
	for _, f := range files {
		var owned bool
		if err := s.db.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM consignment_files WHERE path = $1)`,
			"/uploads/"+f.Name()).Scan(&owned); err != nil {
			t.Fatal(err)
		}
		if !owned {
			n++
		}
	}
	return n
}

func TestReturnApprovedGoesToTesting(t *testing.T) {
	w := newUsedWorld(t)
	cid, oid := w.delivered(t)
	setDelivered(t, w.s, oid, 2)
	if code := requestReturn(w.buyer, oid, goodReason); code != 200 {
		t.Fatalf("return = %d", code)
	}
	if code := decideReturn(w.buyer, oid, map[string]any{"decision": "approved"}); code != 403 {
		t.Errorf("buyer decides = %d, want 403", code)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "maybe"}); code != 400 {
		t.Errorf("bad decision = %d, want 400", code)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "approved", "note": "send it back"}); code != 200 {
		t.Fatalf("approve = %d", code)
	}
	if o := getUsedOrder(t, w.buyer, oid); o.Status != "return_approved" || o.Return.Decision != "approved" {
		t.Fatalf("after approve = %+v", o)
	}
	if st := consignStatusOf(t, w.s, cid); st != "sold" {
		t.Errorf("before arrival consignment = %s, want sold", st)
	}
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "returned", "note": "arrived"})
	if o := getUsedOrder(t, w.buyer, oid); o.Status != "returned" {
		t.Fatalf("order = %s, want returned", o.Status)
	}
	if st := consignStatusOf(t, w.s, cid); st != "testing" {
		t.Fatalf("consignment = %s, want testing", st)
	}
	payout := fmt.Sprintf("/api/admin/consignments/%d/payout", cid)
	if code := w.staff.do("POST", payout, nil, nil); code != 400 {
		t.Errorf("payout on returned PC = %d, want 400", code)
	}
	// after retest staff send it back to the seller: no payout
	mustMove(t, w.staff, cid, map[string]any{"to": "return_requested", "note": "fails retest"})
	mustMove(t, w.staff, cid, map[string]any{"to": "returned"})
	if st := consignStatusOf(t, w.s, cid); st != "returned" {
		t.Fatalf("consignment = %s, want returned", st)
	}
	if code := w.staff.do("POST", payout, nil, nil); code != 400 {
		t.Errorf("payout on PC sent back = %d, want 400", code)
	}
	var payoutCents *int
	w.s.db.QueryRow(context.Background(), `SELECT payout_cents FROM consignments WHERE id = $1`, cid).Scan(&payoutCents)
	if payoutCents != nil {
		t.Errorf("payout_cents = %d, want NULL", *payoutCents)
	}
}

func TestReturnTestedGoesBackToSeller(t *testing.T) {
	w := newUsedWorld(t)
	cid, oid := w.delivered(t)
	setDelivered(t, w.s, oid, 1)
	requestReturn(w.buyer, oid, goodReason)
	decideReturn(w.staff, oid, map[string]any{"decision": "approved"})
	mustUsedStatus(t, w.staff, oid, map[string]any{"status": "returned"})
	toTested(t, w.s, w.staff, cid, w.cpu, w.gpu)
	if code := staffMove(w.seller, cid, map[string]any{"to": "return_requested"}); code != 403 {
		t.Errorf("seller via admin route = %d, want 403", code)
	}
	mustMove(t, w.staff, cid, map[string]any{"to": "return_requested"})
	mustMove(t, w.staff, cid, map[string]any{"to": "returned"})
	if st := consignStatusOf(t, w.s, cid); st != "returned" {
		t.Fatalf("consignment = %s, want returned", st)
	}
	// and the other way: retested, re-proposed, seller accepts, listed again
	cid2, oid2 := w.delivered(t)
	setDelivered(t, w.s, oid2, 1)
	requestReturn(w.buyer, oid2, goodReason)
	decideReturn(w.staff, oid2, map[string]any{"decision": "approved"})
	mustUsedStatus(t, w.staff, oid2, map[string]any{"status": "returned"})
	toTested(t, w.s, w.staff, cid2, w.cpu, w.gpu)
	mustMove(t, w.staff, cid2, map[string]any{"to": "price_proposed", "proposed_cents": 60000})
	if code := respond(w.seller, cid2, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("re-accept = %d", code)
	}
	if st := consignStatusOf(t, w.s, cid2); st != "listed" {
		t.Fatalf("consignment = %s, want listed", st)
	}
	other := w.s.client(t)
	other.register("other@x.test", "Ola")
	code, oid3 := placeUsedOrder(other, cid2)
	if code != 201 {
		t.Fatalf("reorder after relist = %d, want 201", code)
	}
	if o := getUsedOrder(t, other, oid3); o.PriceCents != 60000 {
		t.Errorf("new price = %d, want 60000", o.PriceCents)
	}
}

func TestReturnDenied(t *testing.T) {
	w := newUsedWorld(t)
	cid, oid := w.delivered(t)
	setDelivered(t, w.s, oid, 2)
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "approved"}); code != 400 {
		t.Errorf("decide with no return = %d, want 400", code)
	}
	requestReturn(w.buyer, oid, goodReason)
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "denied"}); code != 400 {
		t.Errorf("deny without note = %d, want 400", code)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "denied", "note": "  "}); code != 400 {
		t.Errorf("deny with blank note = %d, want 400", code)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "denied", "note": "Photos show the 4060 as listed."}); code != 200 {
		t.Fatalf("deny = %d", code)
	}
	o := getUsedOrder(t, w.buyer, oid)
	if o.Status != "delivered" || o.Return == nil || o.Return.Decision != "denied" || o.Return.DecisionNote != "Photos show the 4060 as listed." {
		t.Fatalf("after deny = %+v return %+v", o, o.Return)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "approved"}); code != 400 {
		t.Errorf("decide twice = %d, want 400", code)
	}
	if st := consignStatusOf(t, w.s, cid); st != "sold" {
		t.Errorf("consignment = %s, want sold", st)
	}
}

type payoutRow struct {
	ConsignmentID int64      `json:"consignment_id"`
	OrderID       int64      `json:"order_id"`
	FinalCents    int        `json:"final_cents"`
	PayoutCents   int        `json:"payout_cents"`
	PayableFrom   *time.Time `json:"payable_from"`
	Payable       bool       `json:"payable"`
	OpenReturn    bool       `json:"open_return"`
}

func payoutList(t *testing.T, c *client) map[int64]payoutRow {
	t.Helper()
	var out struct {
		Payouts []payoutRow `json:"payouts"`
	}
	if code := c.do("GET", "/api/admin/payouts", nil, &out); code != 200 {
		t.Fatalf("payouts = %d", code)
	}
	m := map[int64]payoutRow{}
	for _, p := range out.Payouts {
		m[p.ConsignmentID] = p
	}
	return m
}

func TestPayoutHold(t *testing.T) {
	w := newUsedWorld(t)
	a, oa := w.delivered(t)
	payoutA := fmt.Sprintf("/api/admin/consignments/%d/payout", a)

	setDelivered(t, w.s, oa, 10)
	if code := w.staff.do("POST", payoutA, nil, nil); code != 400 {
		t.Errorf("payout 10 days after delivery = %d, want 400", code)
	}
	p := payoutList(t, w.staff)[a]
	if p.Payable || p.PayableFrom == nil || p.OrderID != oa || p.FinalCents != 80000 || p.PayoutCents != 68000 {
		t.Errorf("payout row = %+v", p)
	}
	if d := time.Until(*p.PayableFrom); d < 19*24*time.Hour || d > 21*24*time.Hour {
		t.Errorf("payable from in %v, want ~20 days", d)
	}

	// a pending return holds the payout even after the window
	setDelivered(t, w.s, oa, 2)
	if code := requestReturn(w.buyer, oa, goodReason); code != 200 {
		t.Fatalf("return = %d", code)
	}
	setDelivered(t, w.s, oa, 31)
	if code := w.staff.do("POST", payoutA, nil, nil); code != 400 {
		t.Errorf("payout with pending return = %d, want 400", code)
	}
	if p := payoutList(t, w.staff)[a]; p.Payable || !p.OpenReturn {
		t.Errorf("pending-return row = %+v", p)
	}

	// no return, window over: paid out
	b, ob := w.delivered(t)
	setDelivered(t, w.s, ob, 31)
	if p := payoutList(t, w.staff)[b]; !p.Payable {
		t.Errorf("row b = %+v, want payable", p)
	}
	if code := w.buyer.do("POST", fmt.Sprintf("/api/admin/consignments/%d/payout", b), nil, nil); code != 403 {
		t.Errorf("buyer payout = %d, want 403", code)
	}
	var out struct {
		PayoutCents int    `json:"payout_cents"`
		Status      string `json:"status"`
	}
	if code := w.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/payout", b), nil, &out); code != 200 {
		t.Fatalf("payout = %d", code)
	}
	if out.PayoutCents != 68000 || out.Status != "payout_recorded" {
		t.Errorf("payout = %+v, want 68000 payout_recorded", out)
	}
	if st := consignStatusOf(t, w.s, b); st != "payout_recorded" {
		t.Errorf("consignment = %s", st)
	}
	var cents *int
	var at *time.Time
	w.s.db.QueryRow(context.Background(), `SELECT payout_cents, payout_recorded_at FROM consignments WHERE id = $1`, b).Scan(&cents, &at)
	if cents == nil || *cents != 68000 || at == nil {
		t.Errorf("stored payout = %v at %v", cents, at)
	}
	if code := w.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/payout", b), nil, nil); code != 400 {
		t.Errorf("second payout = %d, want 400", code)
	}
	if _, ok := payoutList(t, w.staff)[b]; ok {
		t.Errorf("paid-out PC still in the sold list")
	}
	if code := w.staff.do("POST", "/api/admin/consignments/999999/payout", nil, nil); code != 404 {
		t.Errorf("missing consignment payout = %d, want 404", code)
	}
}

func TestUsedOrderOtherUser404(t *testing.T) {
	w := newUsedWorld(t)
	_, oid := w.delivered(t)
	other := w.s.client(t)
	other.register("other@x.test", "Ola")
	if code := other.do("GET", fmt.Sprintf("/api/used-orders/%d", oid), nil, nil); code != 404 {
		t.Errorf("other user GET = %d, want 404", code)
	}
	var mine struct {
		Orders []usedOrderOut `json:"orders"`
	}
	if code := other.do("GET", "/api/used-orders", nil, &mine); code != 200 || len(mine.Orders) != 0 {
		t.Errorf("other user list = %d %+v", code, mine.Orders)
	}
	// the seller never sees the buyer's order either
	if code := w.seller.do("GET", fmt.Sprintf("/api/used-orders/%d", oid), nil, nil); code != 404 {
		t.Errorf("seller GET = %d, want 404", code)
	}
	if code := w.buyer.do("GET", "/api/used-orders/999999", nil, nil); code != 404 {
		t.Errorf("missing order = %d, want 404", code)
	}
	anon := w.s.client(t)
	if code := anon.do("GET", "/api/used-orders", nil, nil); code != 401 {
		t.Errorf("anon list = %d, want 401", code)
	}
}

func TestNoReturnAfterPayout(t *testing.T) {
	w := newUsedWorld(t)
	admin := asRole(t, w.s, "admin@x.test", "admin")
	cid, oid := w.delivered(t)
	setDelivered(t, w.s, oid, 31)
	if code := w.staff.do("POST", fmt.Sprintf("/api/admin/consignments/%d/payout", cid), nil, nil); code != 200 {
		t.Fatalf("payout = %d", code)
	}
	// an admin raises the guarantee, which reopens the window
	if code := admin.do("POST", "/api/admin/settings", map[string]any{"key": "used_guarantee_days", "value": "60"}, nil); code != 200 {
		t.Fatalf("setting = %d", code)
	}
	if code := requestReturn(w.buyer, oid, goodReason); code != 400 {
		t.Errorf("return after payout = %d, want 400", code)
	}
	if st := getUsedOrder(t, w.buyer, oid).Status; st != "delivered" {
		t.Errorf("order = %s, want delivered", st)
	}

	// approving an already open return is guarded too
	if _, err := w.s.db.Exec(context.Background(), `UPDATE used_orders SET status = 'return_requested' WHERE id = $1`, oid); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.db.Exec(context.Background(), `INSERT INTO used_returns (order_id, reason) VALUES ($1, $2)`, oid, goodReason); err != nil {
		t.Fatal(err)
	}
	if code := decideReturn(w.staff, oid, map[string]any{"decision": "approved"}); code != 400 {
		t.Errorf("approve after payout = %d, want 400", code)
	}
	if st := getUsedOrder(t, w.buyer, oid).Status; st != "return_requested" {
		t.Errorf("order = %s, want return_requested", st)
	}
}
