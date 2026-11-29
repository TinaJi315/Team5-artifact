package server

import (
	"context"
	"fmt"
	"testing"
)

type partOut struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	OnHand      int    `json:"on_hand"`
	Reserved    int    `json:"reserved"`
	Available   int    `json:"available"`
	Low         bool   `json:"low"`
	ReorderHint *struct {
		SupplierID int64  `json:"supplier_id"`
		Supplier   string `json:"supplier"`
		PriceCents int    `json:"price_cents"`
		Qty        int    `json:"qty"`
	} `json:"reorder_hint"`
}

func mkPart(t *testing.T, c *client, name, category string, low int) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if code := c.do("POST", "/api/admin/parts", map[string]any{"name": name, "category": category, "low_level": low}, &out); code != 200 && code != 201 {
		t.Fatalf("create part = %d", code)
	}
	return out.ID
}

func mkSupplier(t *testing.T, c *client, name string) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if code := c.do("POST", "/api/admin/suppliers", map[string]any{"name": name}, &out); code != 200 && code != 201 {
		t.Fatalf("create supplier = %d", code)
	}
	return out.ID
}

func getPart(t *testing.T, c *client, id int64) partOut {
	t.Helper()
	var list struct {
		Parts []partOut `json:"parts"`
	}
	if code := c.do("GET", "/api/admin/parts", nil, &list); code != 200 {
		t.Fatalf("list parts = %d", code)
	}
	for _, p := range list.Parts {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("part %d not listed", id)
	return partOut{}
}

func TestPurchaseOrderPartialReceive(t *testing.T) {
	s := newTestServer(t)
	c := asRole(t, s, "staff@x.test", "staff")
	p := mkPart(t, c, "Ryzen 5 7500F", "cpu", 2)
	sup := mkSupplier(t, c, "Acme")
	var po struct {
		ID    int64 `json:"id"`
		Lines []struct {
			ID int64 `json:"id"`
		} `json:"lines"`
	}
	if code := c.do("POST", "/api/admin/purchase-orders", map[string]any{"supplier_id": sup, "lines": []map[string]any{{"part_id": p, "qty": 5, "unit_cost_cents": 15000}}}, &po); code != 201 {
		t.Fatalf("create po = %d", code)
	}
	path := fmt.Sprintf("/api/admin/purchase-orders/%d", po.ID)
	recv := func(q int) int {
		var d struct {
			Lines []struct {
				ID int64 `json:"id"`
			} `json:"lines"`
		}
		c.do("GET", path, nil, &d)
		return c.do("POST", path+"/receive", map[string]any{"lines": []map[string]any{{"line_id": d.Lines[0].ID, "qty": q}}}, nil)
	}
	if code := recv(1); code != 400 {
		t.Fatalf("receive on draft = %d, want 400", code)
	}
	if code := c.do("POST", path+"/status", map[string]any{"status": "ordered"}, nil); code != 200 {
		t.Fatalf("order = %d", code)
	}
	if code := recv(3); code != 200 {
		t.Fatalf("receive 3 = %d", code)
	}
	status := func() string {
		var d struct {
			Status string `json:"status"`
		}
		c.do("GET", path, nil, &d)
		return d.Status
	}
	if got := getPart(t, c, p).OnHand; got != 3 {
		t.Errorf("on_hand = %d, want 3", got)
	}
	if st := status(); st != "ordered" {
		t.Errorf("status = %s, want ordered", st)
	}
	if code := c.do("POST", path+"/status", map[string]any{"status": "cancelled"}, nil); code != 409 && code != 400 {
		t.Errorf("cancel after receipt = %d, want refusal", code)
	}
	if code := recv(2); code != 200 {
		t.Fatalf("receive 2 = %d", code)
	}
	if got := getPart(t, c, p).OnHand; got != 5 {
		t.Errorf("on_hand = %d, want 5", got)
	}
	if st := status(); st != "received" {
		t.Errorf("status = %s, want received", st)
	}
	if code := recv(1); code != 400 {
		t.Errorf("receive again = %d, want 400", code)
	}
	var log struct {
		Log []struct {
			Kind string `json:"kind"`
		} `json:"log"`
	}
	if code := c.do("GET", fmt.Sprintf("/api/admin/parts/%d/log", p), nil, &log); code != 200 {
		t.Fatalf("log = %d", code)
	}
	n := 0
	for _, l := range log.Log {
		if l.Kind == "received" {
			n++
		}
	}
	if n != 2 || len(log.Log) != 2 {
		t.Errorf("log = %+v, want 2 received rows", log.Log)
	}
}

func TestStockNeverNegative(t *testing.T) {
	s := newTestServer(t)
	c := asRole(t, s, "staff@x.test", "staff")
	p := mkPart(t, c, "RAM 16GB", "ram", 2)
	adj := fmt.Sprintf("/api/admin/parts/%d/adjust", p)
	if code := c.do("POST", adj, map[string]any{"delta": 1, "reason": "count"}, nil); code != 200 {
		t.Fatalf("adjust +1 = %d", code)
	}
	if code := c.do("POST", adj, map[string]any{"delta": -2, "reason": "lost"}, nil); code != 400 {
		t.Errorf("adjust -2 = %d, want 400", code)
	}
	if code := c.do("POST", adj, map[string]any{"delta": -1}, nil); code != 400 {
		t.Errorf("adjust without reason = %d, want 400", code)
	}
	if got := getPart(t, c, p).OnHand; got != 1 {
		t.Errorf("on_hand = %d, want 1", got)
	}
	var n int
	s.db.QueryRow(context.Background(), `SELECT count(*) FROM stock_movements WHERE part_id = $1`, p).Scan(&n)
	if n != 1 {
		t.Errorf("movement rows = %d, want 1", n)
	}
}

func TestReorderHint(t *testing.T) {
	s := newTestServer(t)
	c := asRole(t, s, "staff@x.test", "staff")
	p := mkPart(t, c, "PSU 650W", "psu", 2)
	a, b := mkSupplier(t, c, "Alpha"), mkSupplier(t, c, "Beta")
	for sup, price := range map[int64]int{a: 100, b: 90} {
		if code := c.do("POST", fmt.Sprintf("/api/admin/suppliers/%d/prices", sup), map[string]any{"part_id": p, "price_cents": price, "lead_days": 3}, nil); code != 200 {
			t.Fatalf("price = %d", code)
		}
	}
	got := getPart(t, c, p)
	if !got.Low || got.ReorderHint == nil {
		t.Fatalf("part = %+v, want low with hint", got)
	}
	if h := got.ReorderHint; h.SupplierID != b || h.PriceCents != 90 || h.Qty != 4 || h.Supplier != "Beta" {
		t.Errorf("hint = %+v", h)
	}
}

func TestStockStaffOnly(t *testing.T) {
	s := newTestServer(t)
	u := asRole(t, s, "user@x.test", "user")
	if code := u.do("GET", "/api/admin/parts", nil, nil); code != 403 {
		t.Errorf("user list parts = %d, want 403", code)
	}
}

func TestHwModelOnlyOnCpuGpu(t *testing.T) {
	s := newTestServer(t)
	c := asRole(t, s, "staff@x.test", "staff")
	if err := s.SyncModels(context.Background()); err != nil {
		t.Fatal(err)
	}
	var id int
	if err := s.db.QueryRow(context.Background(), `SELECT id FROM hw_models WHERE kind = 'cpu' LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if code := c.do("POST", "/api/admin/parts", map[string]any{"name": "RAM", "category": "ram", "hw_model_id": id, "low_level": 2}, nil); code != 400 {
		t.Errorf("ram with hw_model = %d, want 400", code)
	}
	if code := c.do("POST", "/api/admin/parts", map[string]any{"name": "CPU", "category": "cpu", "hw_model_id": id, "low_level": 2}, nil); code != 200 && code != 201 {
		t.Errorf("cpu with hw_model = %d, want ok", code)
	}
}

func TestPOReceiveAppliesInPartOrder(t *testing.T) {
	s := newTestServer(t)
	c := asRole(t, s, "staff@x.test", "staff")
	p1 := mkPart(t, c, "Ryzen 5 7500F", "cpu", 2)
	p2 := mkPart(t, c, "RTX 4060", "gpu", 2)
	sup := mkSupplier(t, c, "Acme")
	var po struct {
		ID    int64 `json:"id"`
		Lines []struct {
			ID     int64 `json:"id"`
			PartID int64 `json:"part_id"`
		} `json:"lines"`
	}
	// lines are created higher part first
	if code := c.do("POST", "/api/admin/purchase-orders", map[string]any{"supplier_id": sup, "lines": []map[string]any{
		{"part_id": p2, "qty": 2, "unit_cost_cents": 100}, {"part_id": p1, "qty": 2, "unit_cost_cents": 100}}}, &po); code != 201 {
		t.Fatalf("create po = %d", code)
	}
	path := fmt.Sprintf("/api/admin/purchase-orders/%d", po.ID)
	c.do("POST", path+"/status", map[string]any{"status": "ordered"}, nil)
	c.do("GET", path, nil, &po)
	var lines []map[string]any
	for _, l := range po.Lines { // request order: higher part first
		lines = append(lines, map[string]any{"line_id": l.ID, "qty": 2})
	}
	if p1 > p2 {
		lines[0], lines[1] = lines[1], lines[0]
	}
	if code := c.do("POST", path+"/receive", map[string]any{"lines": lines}, nil); code != 200 {
		t.Fatalf("receive = %d", code)
	}
	rows, err := s.db.Query(context.Background(), `SELECT part_id FROM stock_movements WHERE kind = 'received' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		got = append(got, id)
	}
	if len(got) != 2 || got[0] > got[1] {
		t.Errorf("received movements in part order %v, want ascending", got)
	}
}
