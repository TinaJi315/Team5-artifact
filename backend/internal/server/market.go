package server

import (
	"context"
	"net/http"
)

// The home page's second-hand market, shown like an order book: open buy tickets by budget (highest first)
// on one side, listed PCs by price (lowest first) on the other. Only counts and prices, never who.

const marketLevels = 5 // price rows per side; everything past them is folded into one "or lower/higher" row

type marketLevel struct {
	Cents int `json:"cents"`
	Count int `json:"count"`
}

type marketSide struct {
	Total  int           `json:"total"`
	Levels []marketLevel `json:"levels"`
	Rest   *marketLevel  `json:"rest"` // Cents = the first price past the shown rows; nil when nothing is left
}

func (s *Server) marketSide(ctx context.Context, q string) (marketSide, error) {
	out := marketSide{Levels: []marketLevel{}}
	rows, err := s.db.Query(ctx, q)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var l marketLevel
		if err := rows.Scan(&l.Cents, &l.Count); err != nil {
			return out, err
		}
		out.Total += l.Count
		switch {
		case len(out.Levels) < marketLevels:
			out.Levels = append(out.Levels, l)
		case out.Rest == nil:
			out.Rest = &l
		default:
			out.Rest.Count += l.Count
		}
	}
	return out, rows.Err()
}

func (s *Server) handleMarket(w http.ResponseWriter, r *http.Request) {
	buyers, err := s.marketSide(r.Context(), `SELECT max_cents, count(*) FROM buy_tickets WHERE status = 'open'
		GROUP BY max_cents ORDER BY max_cents DESC`)
	if err != nil {
		fail(w, err)
		return
	}
	sellers, err := s.marketSide(r.Context(), `SELECT final_cents, count(*) FROM consignments WHERE status = 'listed'
		GROUP BY final_cents ORDER BY final_cents`)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"buyers": buyers, "sellers": sellers})
}
