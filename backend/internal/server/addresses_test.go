package server

import (
	"fmt"
	"testing"
)

func TestAddressBook(t *testing.T) {
	s := newTestServer(t)
	anon := s.client(t)
	if code := anon.do("GET", "/api/addresses", nil, nil); code != 401 {
		t.Fatalf("logged out list = %d", code)
	}
	u := s.client(t)
	u.register("addr@x.test", "Addy")
	other := s.client(t)
	other.register("other@x.test", "Otto")

	var list struct {
		Addresses []struct {
			ID   int64  `json:"id"`
			Name string `json:"ship_name"`
			City string `json:"ship_city"`
		} `json:"addresses"`
	}
	u.do("GET", "/api/addresses", nil, &list)
	if len(list.Addresses) != 0 {
		t.Fatalf("new account has %d addresses", len(list.Addresses))
	}

	home := map[string]any{"ship_name": " Addy Lee ", "ship_line1": "1 Main St", "ship_city": "Toronto", "ship_province": "ON", "ship_postal_code": "M5V 1A1"}
	var made struct {
		ID   int64  `json:"id"`
		Name string `json:"ship_name"`
	}
	if code := u.do("POST", "/api/addresses", home, &made); code != 201 {
		t.Fatalf("create = %d", code)
	}
	if made.Name != "Addy Lee" {
		t.Errorf("name not trimmed: %q", made.Name)
	}
	if code := u.do("POST", "/api/addresses", map[string]any{"ship_name": "No city"}, nil); code != 400 {
		t.Fatalf("missing fields = %d", code)
	}

	path := fmt.Sprintf("/api/addresses/%d", made.ID)
	home["ship_city"] = "Ottawa"
	if code := u.do("PUT", path, home, nil); code != 200 {
		t.Fatalf("update = %d", code)
	}
	u.do("GET", "/api/addresses", nil, &list)
	if len(list.Addresses) != 1 || list.Addresses[0].City != "Ottawa" {
		t.Fatalf("after update: %+v", list.Addresses)
	}

	// someone else's address is invisible and untouchable
	other.do("GET", "/api/addresses", nil, &list)
	if len(list.Addresses) != 0 {
		t.Fatal("other account sees my address")
	}
	if code := other.do("PUT", path, home, nil); code != 404 {
		t.Fatalf("other update = %d", code)
	}
	if code := other.do("DELETE", path, nil, nil); code != 404 {
		t.Fatalf("other delete = %d", code)
	}

	if code := u.do("DELETE", path, nil, nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
	u.do("GET", "/api/addresses", nil, &list)
	if len(list.Addresses) != 0 {
		t.Fatal("address not deleted")
	}

	for i := 0; i < maxAddresses; i++ {
		if code := u.do("POST", "/api/addresses", home, nil); code != 201 {
			t.Fatalf("create %d = %d", i, code)
		}
	}
	if code := u.do("POST", "/api/addresses", home, nil); code != 400 {
		t.Fatalf("over the limit = %d", code)
	}
}
