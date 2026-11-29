package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// listedPC drives a consignment to listed at the given price, then sets the tested specs directly.
func listedPC(t *testing.T, s *Server, staff, seller *client, cpu, gpu, ram, storage, cents int) int64 {
	t.Helper()
	id := consignApply(t, seller)
	toProposed(t, s, staff, id, cents)
	if _, err := s.db.Exec(context.Background(), `UPDATE consignments SET cpu_id=$2, gpu_id=$3, ram_gb=$4, storage_gb=$5 WHERE id=$1`,
		id, cpu, gpu, ram, storage); err != nil {
		t.Fatal(err)
	}
	if code := respond(seller, id, map[string]any{"action": "accept"}); code != 200 {
		t.Fatalf("accept = %d", code)
	}
	return id
}

func countNotes(t *testing.T, s *Server, email, kind string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(context.Background(), `SELECT count(*) FROM notifications n JOIN users u ON u.id = n.user_id
		WHERE u.email = $1 AND n.kind = $2`, email, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type ticketIn = map[string]any

func mkTicket(t *testing.T, c *client, cpu, gpu, ram, storage, max int) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if code := c.do("POST", "/api/used/tickets", ticketIn{"min_cpu_id": cpu, "min_gpu_id": gpu, "min_ram_gb": ram,
		"min_storage_gb": storage, "max_cents": max}, &out); code != 201 {
		t.Fatalf("create ticket = %d", code)
	}
	return out.ID
}

type matchesOut struct {
	Listings []struct {
		ID         int64 `json:"id"`
		PriceCents int   `json:"price_cents"`
	} `json:"listings"`
}

func TestTicketMatchesListedOnly(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	buyer := s.client(t)
	buyer.register("buyer@x.test", "Bo")
	cpu := mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	gpu5060 := mkModel(t, s, "gpu", "RTX 5060", 300)
	gpu4060 := mkModel(t, s, "gpu", "RTX 4060", 250)

	listed := listedPC(t, s, staff, seller, cpu, gpu5060, 32, 1000, 70000)
	other := consignApply(t, seller)
	toTesting(t, staff, other)
	toTested(t, s, staff, other, cpu, gpu5060) // tested, not listed

	tid := mkTicket(t, buyer, cpu, gpu4060, 16, 1000, 75000)
	var m matchesOut
	if code := buyer.do("GET", fmt.Sprintf("/api/used/tickets/%d/matches", tid), nil, &m); code != 200 {
		t.Fatalf("matches = %d", code)
	}
	if len(m.Listings) != 1 || m.Listings[0].ID != listed || m.Listings[0].PriceCents != 70000 {
		t.Fatalf("matches = %+v, want only %d", m.Listings, listed)
	}
	if n := countNotes(t, s, "buyer@x.test", "ticket_match"); n != 1 {
		t.Errorf("buyer notifications = %d, want 1", n)
	}
	if n := countNotes(t, s, "seller@x.test", "ticket_match"); n != 0 {
		t.Errorf("seller ticket_match notifications = %d, want 0", n)
	}
	var mine struct {
		Tickets []struct {
			ID      int64 `json:"id"`
			Matches int   `json:"matches"`
		} `json:"tickets"`
	}
	buyer.do("GET", "/api/used/tickets", nil, &mine)
	if len(mine.Tickets) != 1 || mine.Tickets[0].Matches != 1 {
		t.Errorf("my tickets = %+v", mine.Tickets)
	}
	// someone else's ticket is 404; own seller's PC never matches own ticket
	if code := seller.do("GET", fmt.Sprintf("/api/used/tickets/%d/matches", tid), nil, nil); code != 404 {
		t.Errorf("other user matches = %d, want 404", code)
	}
	if code := seller.do("POST", fmt.Sprintf("/api/used/tickets/%d/close", tid), nil, nil); code != 404 {
		t.Errorf("other user close = %d, want 404", code)
	}
	if code := buyer.do("POST", fmt.Sprintf("/api/used/tickets/%d/close", tid), nil, nil); code != 200 {
		t.Errorf("close = %d", code)
	}
}

func TestStorageSlack(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	buyer := s.client(t)
	buyer.register("buyer@x.test", "Bo")
	cpu := mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	gpu := mkModel(t, s, "gpu", "RTX 4060", 250)
	ok := listedPC(t, s, staff, seller, cpu, gpu, 16, 960, 60000)
	listedPC(t, s, staff, seller, cpu, gpu, 16, 940, 60000)
	tid := mkTicket(t, buyer, cpu, gpu, 16, 1000, 75000)
	var m matchesOut
	buyer.do("GET", fmt.Sprintf("/api/used/tickets/%d/matches", tid), nil, &m)
	if len(m.Listings) != 1 || m.Listings[0].ID != ok {
		t.Errorf("matches = %+v, want only the 960 GB one (%d)", m.Listings, ok)
	}
}

func TestMatchOnLaterListing(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	buyer := s.client(t)
	buyer.register("buyer@x.test", "Bo")
	cpu := mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	gpu := mkModel(t, s, "gpu", "RTX 4060", 250)
	mkTicket(t, buyer, cpu, gpu, 16, 500, 90000)
	if n := countNotes(t, s, "buyer@x.test", "ticket_match"); n != 0 {
		t.Fatalf("before listing = %d", n)
	}
	id := listedPC(t, s, staff, seller, cpu, gpu, 16, 1000, 80000)
	if n := countNotes(t, s, "buyer@x.test", "ticket_match"); n != 1 {
		t.Fatalf("after listing = %d, want 1", n)
	}
	// reserved then back to listed (a cancelled order): no second notification
	for _, to := range []string{"reserved", "listed"} {
		tx, err := s.db.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.moveConsignment(context.Background(), tx, id, to, nil, ""); err != nil {
			t.Fatalf("move %s: %v", to, err)
		}
		if err := tx.Commit(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := countNotes(t, s, "buyer@x.test", "ticket_match"); n != 1 {
		t.Errorf("after relisting = %d, want still 1", n)
	}
}

func TestListingHidesSeller(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	cpu := mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	gpu := mkModel(t, s, "gpu", "RTX 4060", 250)
	id := consignApply(t, seller)
	seller.upload(fmt.Sprintf("/api/consignments/%d/photos", id), "file", "pc.png", testPNG)
	toTesting(t, staff, id)
	toTested(t, s, staff, id, cpu, gpu)
	anon := s.client(t)
	if code := anon.do("GET", fmt.Sprintf("/api/used/listings/%d", id), nil, nil); code != 404 {
		t.Fatalf("tested detail = %d, want 404", code)
	}
	mustMove(t, staff, id, map[string]any{"to": "price_proposed", "proposed_cents": 80000})
	respond(seller, id, map[string]any{"action": "accept"})

	var raw map[string]any
	if code := anon.do("GET", fmt.Sprintf("/api/used/listings/%d", id), nil, &raw); code != 200 {
		t.Fatalf("detail = %d", code)
	}
	var list struct {
		Listings []map[string]any `json:"listings"`
	}
	if code := anon.do("GET", "/api/used/listings", nil, &list); code != 200 || len(list.Listings) != 1 {
		t.Fatalf("list = %d, %d rows", code, len(list.Listings))
	}
	for _, m := range []map[string]any{raw, list.Listings[0]} {
		for k := range m {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "seller") || strings.Contains(lk, "email") || strings.Contains(lk, "phone") {
				t.Errorf("listing exposes key %q", k)
			}
		}
		if m["status"] != "listed" {
			t.Errorf("status = %v, want listed", m["status"])
		}
		if m["guarantee_days"] != float64(30) || m["price_cents"] != float64(80000) {
			t.Errorf("guarantee/price = %v / %v", m["guarantee_days"], m["price_cents"])
		}
		photos, _ := m["photos"].([]any)
		for _, p := range photos {
			if strings.Contains(fmt.Sprint(p), "seller") {
				t.Errorf("photo %v", p)
			}
		}
		if len(photos) != 3 {
			t.Errorf("photos = %v, want 3 staff files (seller_photo excluded)", photos)
		}
	}
	// filters
	list.Listings = nil
	anon.do("GET", "/api/used/listings?max_cents=70000", nil, &list)
	if len(list.Listings) != 0 {
		t.Errorf("max_cents filter returned %d", len(list.Listings))
	}
	// reserved stays viewable by id, but not in the list
	tx, _ := s.db.Begin(context.Background())
	if err := s.moveConsignment(context.Background(), tx, id, "reserved", nil, ""); err != nil {
		t.Fatal(err)
	}
	tx.Commit(context.Background())
	if code := anon.do("GET", fmt.Sprintf("/api/used/listings/%d", id), nil, nil); code != 200 {
		t.Errorf("reserved detail = %d", code)
	}
	list.Listings = nil
	anon.do("GET", "/api/used/listings", nil, &list)
	if len(list.Listings) != 0 {
		t.Errorf("reserved in list")
	}
}
