package server

import (
	"context"
	"testing"
)

type marketOut struct {
	Buyers  marketSide `json:"buyers"`
	Sellers marketSide `json:"sellers"`
}

func TestMarketBook(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	seller := s.client(t)
	seller.register("seller@x.test", "Sam")
	buyer := s.client(t)
	buyer.register("buyer@x.test", "Bo")
	cpu := mkModel(t, s, "cpu", "Ryzen 5 7500F", 200)
	gpu := mkModel(t, s, "gpu", "RTX 5060", 300)

	// buyers: 7 open tickets over 6 budgets, plus one closed that must not count
	for _, c := range []int{70000, 70000, 65000, 60000, 55000, 50000, 45000} {
		mkTicket(t, buyer, cpu, gpu, 16, 500, c)
	}
	closed := mkTicket(t, buyer, cpu, gpu, 16, 500, 99000)
	if _, err := s.db.Exec(context.Background(), `UPDATE buy_tickets SET status='closed' WHERE id=$1`, closed); err != nil {
		t.Fatal(err)
	}
	// sellers: two listed PCs, plus one only tested (not for sale)
	listedPC(t, s, staff, seller, cpu, gpu, 16, 500, 72000)
	listedPC(t, s, staff, seller, cpu, gpu, 16, 500, 80000)
	other := consignApply(t, seller)
	toTesting(t, staff, other)

	var m marketOut
	if code := s.client(t).do("GET", "/api/used/market", nil, &m); code != 200 {
		t.Fatalf("market = %d", code)
	}
	if m.Buyers.Total != 7 || len(m.Buyers.Levels) != 5 {
		t.Fatalf("buyers = %+v", m.Buyers)
	}
	if l := m.Buyers.Levels[0]; l.Cents != 70000 || l.Count != 2 {
		t.Fatalf("top buyer level = %+v", l)
	}
	if m.Buyers.Rest == nil || m.Buyers.Rest.Cents != 45000 || m.Buyers.Rest.Count != 1 {
		t.Fatalf("buyer rest = %+v", m.Buyers.Rest)
	}
	if m.Sellers.Total != 2 || len(m.Sellers.Levels) != 2 || m.Sellers.Levels[0].Cents != 72000 || m.Sellers.Rest != nil {
		t.Fatalf("sellers = %+v", m.Sellers)
	}
}

func TestPartPricesWithoutTracker(t *testing.T) {
	s := newTestServer(t)
	var out struct {
		Prices []partPrice `json:"prices"`
	}
	if code := s.client(t).do("GET", "/api/parts/prices?ids=1,2", nil, &out); code != 200 || out.Prices == nil || len(out.Prices) != 0 {
		t.Fatalf("prices = %d %+v", code, out.Prices)
	}
	if code := s.client(t).do("GET", "/api/parts/prices?ids=x", nil, nil); code != 400 {
		t.Fatalf("bad id = %d", code)
	}
}
