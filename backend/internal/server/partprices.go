package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// GET /api/parts/prices?ids=3124,2795 — for the home page's part cards: the single cheapest in-stock offer today
// for each price-tracker product id, with the store selling it. Products with no in-stock offer are left out.
// Without a tracker connected the list is empty.

type partPrice struct {
	ID         int    `json:"id"`
	Retailer   string `json:"retailer"`
	PriceCents int    `json:"price_cents"`
	URL        string `json:"url"`
}

func (s *Server) handlePartPrices(w http.ResponseWriter, r *http.Request) {
	var ids []int
	for _, f := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		n, err := strconv.Atoi(f)
		if err != nil || n <= 0 {
			fail(w, badRequest("bad id %q", f))
			return
		}
		ids = append(ids, n)
	}
	if len(ids) == 0 || len(ids) > 20 {
		fail(w, badRequest("give 1 to 20 ids"))
		return
	}
	out := []partPrice{}
	if s.tracker == nil {
		writeJSON(w, 200, map[string]any{"prices": out})
		return
	}
	rows, err := s.tracker.Query(r.Context(), `
		SELECT DISTINCT ON (cp.product_id) cp.product_id, r.name, (cp.price * 100)::int, l.url
		FROM current_prices cp
		JOIN listings l ON l.id = cp.listing_id
		JOIN retailers r ON r.id = cp.retailer_id
		WHERE cp.product_id = ANY($1) AND cp.in_stock AND cp.is_current
		ORDER BY cp.product_id, cp.price`, ids)
	if err != nil {
		fail(w, err)
		return
	}
	if out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[partPrice]); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"prices": out})
}
