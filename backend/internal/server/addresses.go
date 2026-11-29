package server

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Address book: an account's saved shipping addresses, picked at checkout. Orders keep their own copy.

const maxAddresses = 20

type address struct {
	ID int64 `json:"id"`
	shipTo
}

const addressCols = `id, ship_name, ship_line1, ship_line2, ship_city, ship_province, ship_postal_code, ship_phone`

func scanAddress(row pgx.CollectableRow) (address, error) {
	var a address
	err := row.Scan(&a.ID, &a.Name, &a.Line1, &a.Line2, &a.City, &a.Province, &a.PostalCode, &a.Phone)
	return a, err
}

func (s *Server) handleAddressList(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+addressCols+` FROM addresses WHERE user_id = $1 ORDER BY id`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, scanAddress)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"addresses": list})
}

func (s *Server) handleAddressCreate(w http.ResponseWriter, r *http.Request) {
	var in shipTo
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := in.normalize(); err != nil {
		fail(w, err)
		return
	}
	u := currentUser(r)
	var n int
	if err := s.db.QueryRow(r.Context(), `SELECT count(*) FROM addresses WHERE user_id = $1`, u.ID).Scan(&n); err != nil {
		fail(w, err)
		return
	}
	if n >= maxAddresses {
		fail(w, badRequest("you can save up to %d addresses; remove one first", maxAddresses))
		return
	}
	a := address{shipTo: in}
	if err := s.db.QueryRow(r.Context(), `INSERT INTO addresses (user_id, ship_name, ship_line1, ship_line2, ship_city, ship_province, ship_postal_code, ship_phone)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		u.ID, in.Name, in.Line1, in.Line2, in.City, in.Province, in.PostalCode, in.Phone).Scan(&a.ID); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, a)
}

func (s *Server) handleAddressUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in shipTo
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := in.normalize(); err != nil {
		fail(w, err)
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE addresses SET ship_name = $3, ship_line1 = $4, ship_line2 = $5, ship_city = $6,
		ship_province = $7, ship_postal_code = $8, ship_phone = $9, updated_at = now() WHERE id = $1 AND user_id = $2`,
		id, currentUser(r).ID, in.Name, in.Line1, in.Line2, in.City, in.Province, in.PostalCode, in.Phone)
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, notFound())
		return
	}
	writeJSON(w, 200, address{ID: id, shipTo: in})
}

func (s *Server) handleAddressDelete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	tag, err := s.db.Exec(r.Context(), `DELETE FROM addresses WHERE id = $1 AND user_id = $2`, id, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, notFound())
		return
	}
	ok(w)
}
