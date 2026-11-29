package server

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

var testShipTo = map[string]any{
	"ship_name": "Ann Buyer", "ship_line1": "1 Main St", "ship_city": "Toronto",
	"ship_province": "ON", "ship_postal_code": "M5V 1A1",
}

// shopFixture makes a CPU and a GPU part with the given on_hand and a product using one of each.
func shopFixture(t *testing.T, c *client, cpuOn, gpuOn int) (cpu, gpu int64, slug string) {
	t.Helper()
	cpu = mkPart(t, c, "Ryzen 5 7500F", "cpu", 0)
	gpu = mkPart(t, c, "RTX 4060", "gpu", 0)
	for id, n := range map[int64]int{cpu: cpuOn, gpu: gpuOn} {
		if n > 0 {
			if code := c.do("POST", fmt.Sprintf("/api/admin/parts/%d/adjust", id), map[string]any{"delta": n, "reason": "count"}, nil); code != 200 {
				t.Fatalf("adjust = %d", code)
			}
		}
	}
	var out struct {
		ID int64 `json:"id"`
	}
	code := c.do("POST", "/api/admin/products", map[string]any{
		"slug": "starter", "name": "Starter PC", "tagline": "Good for 1080p", "price_cents": 129900, "active": true,
		"parts": []map[string]any{{"part_id": cpu, "qty": 1}, {"part_id": gpu, "qty": 1}},
	}, &out)
	if code != 201 {
		t.Fatalf("create product = %d", code)
	}
	return cpu, gpu, "starter"
}

func placeOrder(t *testing.T, u *client, slug string) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if code := u.do("POST", "/api/products/"+slug+"/order", testShipTo, &out); code != 201 {
		t.Fatalf("order = %d", code)
	}
	return out.ID
}

func setStatus(c *client, id int64, body map[string]any) int {
	return c.do("POST", fmt.Sprintf("/api/admin/shop-orders/%d/status", id), body, nil)
}

func availability(t *testing.T, c *client, slug string) string {
	t.Helper()
	var p struct {
		Availability string `json:"availability"`
		BuildDays    int    `json:"build_days"`
	}
	if code := c.do("GET", "/api/products/"+slug, nil, &p); code != 200 {
		t.Fatalf("product = %d", code)
	}
	return p.Availability
}

func TestShopOrderReserveBuildShip(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	cpu, gpu, slug := shopFixture(t, staff, 2, 1)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	b := s.client(t)
	b.register("b@x.test", "Bob")

	if got := availability(t, b, slug); got != "in_stock" {
		t.Fatalf("before order availability = %s", got)
	}
	id := placeOrder(t, a, slug)
	if p := getPart(t, staff, cpu); p.Reserved != 1 || p.OnHand != 2 {
		t.Errorf("cpu = %+v", p)
	}
	if p := getPart(t, staff, gpu); p.Reserved != 1 || p.OnHand != 1 {
		t.Errorf("gpu = %+v", p)
	}
	if got := availability(t, b, slug); got != "built_to_order" {
		t.Errorf("availability = %s, want built_to_order", got)
	}
	if code := setStatus(staff, id, map[string]any{"status": "building"}); code != 200 {
		t.Fatalf("building = %d", code)
	}
	if p := getPart(t, staff, cpu); p.OnHand != 1 || p.Reserved != 0 {
		t.Errorf("cpu after build = %+v", p)
	}
	if p := getPart(t, staff, gpu); p.OnHand != 0 || p.Reserved != 0 {
		t.Errorf("gpu after build = %+v", p)
	}
	if code := setStatus(staff, id, map[string]any{"status": "shipped"}); code != 400 {
		t.Errorf("ship without tracking = %d, want 400", code)
	}
	if code := setStatus(staff, id, map[string]any{"status": "shipped", "tracking_number": "CA123"}); code != 200 {
		t.Errorf("ship = %d", code)
	}
	if code := setStatus(staff, id, map[string]any{"status": "delivered"}); code != 200 {
		t.Errorf("deliver = %d", code)
	}
	var o struct {
		Status string `json:"status"`
		Events []struct {
			Status string `json:"status"`
		} `json:"events"`
	}
	if code := a.do("GET", fmt.Sprintf("/api/shop-orders/%d", id), nil, &o); code != 200 {
		t.Fatalf("get order = %d", code)
	}
	if o.Status != "delivered" || len(o.Events) != 4 {
		t.Errorf("order = %+v, want delivered with 4 events", o)
	}
	var list struct {
		Orders []struct {
			ID int64 `json:"id"`
		} `json:"orders"`
	}
	a.do("GET", "/api/shop-orders", nil, &list)
	if len(list.Orders) != 1 {
		t.Errorf("my orders = %d", len(list.Orders))
	}
	var n struct {
		Notifications []struct {
			Kind string `json:"kind"`
		} `json:"notifications"`
	}
	a.do("GET", "/api/notifications", nil, &n)
	count := 0
	for _, x := range n.Notifications {
		if x.Kind == "shop_order" {
			count++
		}
	}
	if count < 4 {
		t.Errorf("shop_order notifications = %d, want >= 4", count)
	}
}

func TestBuildBlockedWhenShort(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	cpu, gpu, slug := shopFixture(t, staff, 2, 0)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	id := placeOrder(t, a, slug)

	var list struct {
		Orders []struct {
			ID             int64 `json:"id"`
			WaitingOnParts bool  `json:"waiting_on_parts"`
		} `json:"orders"`
	}
	if code := staff.do("GET", "/api/admin/shop-orders?status=placed", nil, &list); code != 200 {
		t.Fatalf("list = %d", code)
	}
	if len(list.Orders) != 1 || !list.Orders[0].WaitingOnParts {
		t.Errorf("list = %+v, want one waiting order", list.Orders)
	}
	var e struct {
		Error string `json:"error"`
	}
	code := staff.do("POST", fmt.Sprintf("/api/admin/shop-orders/%d/status", id), map[string]any{"status": "building"}, &e)
	if code != 400 || !strings.Contains(e.Error, "RTX 4060") {
		t.Errorf("building = %d %q, want 400 naming the GPU", code, e.Error)
	}
	if p := getPart(t, staff, cpu); p.OnHand != 2 || p.Reserved != 1 {
		t.Errorf("cpu = %+v", p)
	}
	if p := getPart(t, staff, gpu); p.OnHand != 0 || p.Reserved != 1 {
		t.Errorf("gpu = %+v", p)
	}
}

func TestCancelPlacedReleases(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	cpu, _, slug := shopFixture(t, staff, 2, 1)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	id := placeOrder(t, a, slug)
	if code := setStatus(staff, id, map[string]any{"status": "cancelled", "note": "changed mind"}); code != 200 {
		t.Fatalf("cancel = %d", code)
	}
	if p := getPart(t, staff, cpu); p.Reserved != 0 || p.OnHand != 2 {
		t.Errorf("cpu = %+v", p)
	}
	var n int
	err := s.db.QueryRow(context.Background(), `SELECT count(*) FROM stock_movements WHERE part_id=$1 AND kind='released' AND d_reserved=-1 AND shop_order_id=$2`, cpu, id).Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("released rows = %d, err %v", n, err)
	}
}

func TestShopOrderOtherUser404(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	_, _, slug := shopFixture(t, staff, 1, 1)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	b := s.client(t)
	b.register("b@x.test", "Bob")
	id := placeOrder(t, a, slug)
	if code := b.do("GET", fmt.Sprintf("/api/shop-orders/%d", id), nil, nil); code != 404 {
		t.Errorf("other user = %d, want 404", code)
	}
}

func TestBadTransition(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	_, _, slug := shopFixture(t, staff, 1, 1)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	id := placeOrder(t, a, slug)
	if code := setStatus(staff, id, map[string]any{"status": "delivered"}); code != 400 {
		t.Errorf("placed->delivered = %d, want 400", code)
	}
}

func TestOrderNeedsAddress(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	_, _, slug := shopFixture(t, staff, 1, 1)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	if code := a.do("POST", "/api/products/"+slug+"/order", map[string]any{"ship_name": "Ann"}, nil); code != 400 {
		t.Errorf("incomplete address = %d, want 400", code)
	}
	anon := s.client(t)
	if code := anon.do("POST", "/api/products/"+slug+"/order", testShipTo, nil); code != 401 {
		t.Errorf("anonymous order = %d, want 401", code)
	}
}

// Reserved can never go below zero: a released/consumed movement past zero is refused.
func TestMovementCannotUnderflowReserved(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	cpu := mkPart(t, staff, "Ryzen 5 7500F", "cpu", 0)
	staff.do("POST", fmt.Sprintf("/api/admin/parts/%d/adjust", cpu), map[string]any{"delta": 3, "reason": "count"}, nil)
	for _, m := range []movement{
		{PartID: cpu, Kind: "released", DReserved: -1},
		{PartID: cpu, Kind: "consumed", DOnHand: -1, DReserved: -1},
	} {
		err := pgx.BeginFunc(context.Background(), s.db, func(tx pgx.Tx) error {
			return applyMovement(context.Background(), tx, m)
		})
		ae, ok := err.(apiError)
		if !ok || ae.status != 400 {
			t.Errorf("%s with nothing reserved: err = %v, want 400", m.Kind, err)
		}
	}
	if p := getPart(t, staff, cpu); p.OnHand != 3 || p.Reserved != 0 {
		t.Errorf("part changed: %+v", p)
	}
}

func TestBOMEditAfterOrder(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	cpu, gpu, slug := shopFixture(t, staff, 3, 3)
	gpu2 := mkPart(t, staff, "RTX 4070", "gpu", 0)
	staff.do("POST", fmt.Sprintf("/api/admin/parts/%d/adjust", gpu2), map[string]any{"delta": 3, "reason": "count"}, nil)
	a := s.client(t)
	a.register("a@x.test", "Ann")
	o1 := placeOrder(t, a, slug)
	o2 := placeOrder(t, a, slug)

	var prods struct {
		Products []struct {
			ID int64 `json:"id"`
		} `json:"products"`
	}
	staff.do("GET", "/api/admin/products", nil, &prods)
	if code := staff.do("POST", "/api/admin/products", map[string]any{
		"id": prods.Products[0].ID, "slug": slug, "name": "Starter PC", "price_cents": 129900, "active": true,
		"parts": []map[string]any{{"part_id": cpu, "qty": 2}, {"part_id": gpu2, "qty": 1}},
	}, nil); code != 200 {
		t.Fatalf("edit product = %d", code)
	}
	if code := setStatus(staff, o1, map[string]any{"status": "cancelled"}); code != 200 {
		t.Fatalf("cancel = %d", code)
	}
	if p := getPart(t, staff, gpu); p.Reserved != 1 {
		t.Errorf("old gpu reserved = %d, want 1 (second order)", p.Reserved)
	}
	if p := getPart(t, staff, gpu2); p.Reserved != 0 {
		t.Errorf("new gpu reserved = %d, want 0", p.Reserved)
	}
	if p := getPart(t, staff, cpu); p.Reserved != 1 {
		t.Errorf("cpu reserved = %d, want 1", p.Reserved)
	}
	if code := setStatus(staff, o2, map[string]any{"status": "building"}); code != 200 {
		t.Fatalf("build = %d", code)
	}
	if p := getPart(t, staff, gpu); p.OnHand != 2 || p.Reserved != 0 {
		t.Errorf("old gpu = %+v, want on_hand 2 reserved 0", p)
	}
	if p := getPart(t, staff, gpu2); p.OnHand != 3 || p.Reserved != 0 {
		t.Errorf("new gpu = %+v, want untouched", p)
	}
	if p := getPart(t, staff, cpu); p.OnHand != 2 || p.Reserved != 0 {
		t.Errorf("cpu = %+v, want on_hand 2 (qty 1 consumed)", p)
	}
}
