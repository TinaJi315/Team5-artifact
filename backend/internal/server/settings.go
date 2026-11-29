package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// settingRules validates admin-set values.
var settingRules = map[string]func(string) error{
	"store_name": func(v string) error {
		if n := len([]rune(v)); n < 1 || n > 60 {
			return badRequest("store_name must be 1 to 60 characters")
		}
		return nil
	},
	"fee_percent":         intRange("fee_percent", 0, 50),
	"used_guarantee_days": intRange("used_guarantee_days", 1, 365),
}

func intRange(key string, lo, hi int) func(string) error {
	return func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi || strconv.Itoa(n) != v {
			return badRequest("%s must be a whole number from %d to %d", key, lo, hi)
		}
		return nil
	}
}

func (s *Server) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, key).Scan(&v)
	return v, err
}

// settingInt reads a whole-number setting.
func (s *Server) settingInt(ctx context.Context, key string) (int, error) {
	v, err := s.setting(ctx, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func (s *Server) handleSettingsPublic(w http.ResponseWriter, r *http.Request) {
	name, err := s.setting(r.Context(), "store_name")
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"store_name": name}
	for _, k := range []string{"fee_percent", "used_guarantee_days"} {
		if out[k], err = s.settingInt(r.Context(), k); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleAdminSetting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Value = strings.TrimSpace(in.Value)
	check, known := settingRules[in.Key]
	if !known {
		fail(w, badRequest("unknown setting"))
		return
	}
	if err := check(in.Value); err != nil {
		fail(w, err)
		return
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE settings SET value = $2 WHERE key = $1`, in.Key, in.Value); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}
