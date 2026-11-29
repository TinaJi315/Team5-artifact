package server

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestSeed(t *testing.T) {
	s := newTestServer(t)
	ctx := context.Background()
	acc := t.TempDir() + "/acc.md"
	if err := Seed(ctx, s.db, acc, s.cfg.UploadDir); err != nil {
		t.Fatal(err)
	}

	// every status that has a CHECK list is represented
	has := func(table, col string, want ...string) {
		t.Helper()
		for _, w := range want {
			var n int
			if err := s.db.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE `+col+` = $1`, w).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				t.Errorf("%s has no row with %s = %s", table, col, w)
			}
		}
	}
	for st := range consignStatuses {
		has("consignments", "status", st)
	}
	has("shop_orders", "status", "placed", "building", "shipped")
	has("used_orders", "status", "placed", "delivered", "return_requested")
	has("purchase_orders", "status", "draft", "ordered", "received")
	has("support_threads", "status", "solved")
	for _, cat := range []string{"tech", "warranty", "order", "consignment"} {
		has("support_threads", "category", cat)
	}

	count := func(sql string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM products WHERE slug = 'spark' AND price_cents = 98300`); n != 1 {
		t.Errorf("spark products = %d", n)
	}
	if n := count(`SELECT count(*) FROM parts`); n < 15 {
		t.Errorf("parts = %d, want at least 15", n)
	}
	if n := count(`SELECT count(*) FROM parts WHERE on_hand - reserved <= low_level`); n < 2 {
		t.Errorf("low parts = %d, want at least 2", n)
	}
	if n := count(`SELECT count(*) FROM suppliers`); n != 2 {
		t.Errorf("suppliers = %d", n)
	}
	if n := count(`SELECT count(*) FROM buy_tickets`); n != 2 {
		t.Errorf("tickets = %d", n)
	}
	if n := count(`SELECT count(DISTINCT ticket_id) FROM ticket_matches`); n != 1 {
		t.Errorf("tickets with a match = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM used_orders WHERE status = 'delivered' AND delivered_at < now() - interval '35 days'`); n < 1 {
		t.Errorf("payable orders = %d", n)
	}
	// every consignment has events written by moveConsignment, and stock moves are logged
	if n := count(`SELECT count(*) FROM consignments c WHERE NOT EXISTS (SELECT 1 FROM consignment_events e WHERE e.consignment_id = c.id AND e.status = c.status)`); n != 0 {
		t.Errorf("consignments whose status has no event = %d", n)
	}
	if n := count(`SELECT count(*) FROM stock_movements WHERE kind IN ('received','reserved','consumed','adjusted')`); n < 10 {
		t.Errorf("stock movements = %d", n)
	}
	if n := count(`SELECT count(*) FROM hw_models`); n == 0 {
		t.Error("hw_models empty after seed")
	}

	// accounts file: four logins that really work, passwords not stored anywhere else
	b, err := os.ReadFile(acc)
	if err != nil {
		t.Fatal(err)
	}
	pw := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) == 3 && strings.Contains(cells[1], "@pcstore.test") {
			pw[strings.TrimSpace(cells[1])] = strings.TrimSpace(cells[2])
		}
	}
	roles := map[string]string{"admin@pcstore.test": "admin", "staff@pcstore.test": "staff", "buyer@pcstore.test": "user", "seller@pcstore.test": "user"}
	for email, role := range roles {
		if pw[email] == "" {
			t.Fatalf("no password for %s in %q", email, string(b))
		}
		c := s.client(t)
		var me struct {
			User struct {
				Role string `json:"role"`
			} `json:"user"`
		}
		if code := c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": pw[email]}, nil); code != 200 {
			t.Fatalf("login %s = %d", email, code)
		}
		c.do("GET", "/api/me", nil, &me)
		if me.User.Role != role {
			t.Errorf("%s role = %q, want %q", email, me.User.Role, role)
		}
	}

	if err := Seed(ctx, s.db, acc, s.cfg.UploadDir); err == nil || err.Error() != "database not empty" {
		t.Errorf("second Seed = %v, want database not empty", err)
	}
}
