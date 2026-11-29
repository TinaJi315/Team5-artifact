package server

import (
	"context"
	"testing"
)

func TestSyncModelsWithoutTracker(t *testing.T) {
	s := newTestServer(t)
	if err := s.SyncModels(context.Background()); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Models []struct {
			Name  string `json:"name"`
			Score *int   `json:"score"`
		} `json:"models"`
	}
	find := func(kind, name string) (int, bool) {
		list.Models = nil
		if code := s.client(t).do("GET", "/api/hw-models?kind="+kind, nil, &list); code != 200 {
			t.Fatalf("hw-models %s = %d", kind, code)
		}
		for _, m := range list.Models {
			if m.Name == name && m.Score != nil {
				return *m.Score, true
			}
		}
		return 0, false
	}
	if sc, ok := find("gpu", "RTX 5060 8GB"); !ok || sc <= 0 {
		t.Errorf("RTX 5060 8GB missing or unscored: %d %v", sc, ok)
	}
	if _, ok := find("cpu", "Ryzen 5 7500F"); !ok {
		t.Error("Ryzen 5 7500F missing")
	}
	// running again is harmless and an admin edit survives
	staff := asRole(t, s, "staff@x.test", "staff")
	if code := staff.do("POST", "/api/admin/hw-models", map[string]any{"kind": "gpu", "name": "RTX 5060 8GB", "score": 9999}, nil); code != 200 {
		t.Fatalf("admin set = %d", code)
	}
	if err := s.SyncModels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sc, _ := find("gpu", "RTX 5060 8GB"); sc != 9999 {
		t.Errorf("admin score lost: %d", sc)
	}
	if code := s.client(t).do("GET", "/api/hw-models?kind=ram", nil, nil); code != 400 {
		t.Errorf("bad kind = %d", code)
	}
}
