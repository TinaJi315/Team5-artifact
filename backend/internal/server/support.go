package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Support forum: anyone can read, logged in or not. Anyone signed in can post and reply once they have agreed
// to the forum rules (shown by the site; agreeing is stored per account).
// Threads are shared on purpose: one customer's fix helps every owner of the same PC.
// A thread may link one of the poster's own orders or consignments; only staff see the link and the poster's email.
// Staff set "contacted" after reaching the customer, then post the fix and mark it solved.

type threadLink struct {
	Type    string `json:"type"` // shop_order | used_order | consignment
	ID      int64  `json:"id"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

type threadView struct {
	ID            int64       `json:"id"`
	Author        string      `json:"author"`
	Category      string      `json:"category"`
	Title         string      `json:"title"`
	Body          string      `json:"body"`
	Status        string      `json:"status"`
	SolvedReplyID *int64      `json:"solved_reply_id"`
	Replies       int         `json:"replies"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	ReplyList     []replyView `json:"reply_list,omitempty"`

	// staff only: pointers + omitempty so the keys are absent for everyone else
	AuthorEmail *string     `json:"author_email,omitempty"`
	Link        *threadLink `json:"link,omitempty"`

	shopOrderID, usedOrderID, conID *int64
}

type replyView struct {
	ID        int64     `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	IsStaff   bool      `json:"is_staff"`
	CreatedAt time.Time `json:"created_at"`
}

const threadSelect = `SELECT t.id, u.display_name, t.category, t.title, t.body, t.status, t.solved_reply_id,
	(SELECT count(*)::int FROM support_replies r WHERE r.thread_id = t.id), t.created_at, t.updated_at,
	t.shop_order_id, t.used_order_id, t.consignment_id, u.email
	FROM support_threads t JOIN users u ON u.id = t.user_id`

// scanThread also reads the email into AuthorEmail; staffOnly strips staff fields for other viewers.
func scanThread(row pgx.CollectableRow) (threadView, error) {
	var t threadView
	var email string
	err := row.Scan(&t.ID, &t.Author, &t.Category, &t.Title, &t.Body, &t.Status, &t.SolvedReplyID, &t.Replies, &t.CreatedAt, &t.UpdatedAt,
		&t.shopOrderID, &t.usedOrderID, &t.conID, &email)
	t.AuthorEmail = &email
	return t, err
}

// finishThread fills the staff-only fields for staff and removes them for everyone else.
func (s *Server) finishThread(ctx context.Context, t *threadView, staff bool) error {
	if !staff {
		t.AuthorEmail, t.Link = nil, nil
		return nil
	}
	var l threadLink
	var err error
	switch {
	case t.shopOrderID != nil:
		l = threadLink{Type: "shop_order", ID: *t.shopOrderID}
		err = s.db.QueryRow(ctx, `SELECT o.status, p.name || ', ' || (o.price_cents / 100)::text || ' CAD'
			FROM shop_orders o JOIN products p ON p.id = o.product_id WHERE o.id = $1`, l.ID).Scan(&l.Status, &l.Summary)
	case t.usedOrderID != nil:
		l = threadLink{Type: "used_order", ID: *t.usedOrderID}
		err = s.db.QueryRow(ctx, `SELECT status, 'Used PC #' || consignment_id::text || ', ' || (price_cents / 100)::text || ' CAD'
			FROM used_orders WHERE id = $1`, l.ID).Scan(&l.Status, &l.Summary)
	case t.conID != nil:
		l = threadLink{Type: "consignment", ID: *t.conID}
		err = s.db.QueryRow(ctx, `SELECT status, left(description, 80) FROM consignments WHERE id = $1`, l.ID).Scan(&l.Status, &l.Summary)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	t.Link = &l
	return nil
}

func (s *Server) handleSupportList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	search := "%" + strings.TrimSpace(q.Get("q")) + "%"
	category := q.Get("category")
	rows, err := s.db.Query(r.Context(), threadSelect+`
		WHERE ($1 = '' OR t.category = $1) AND (t.title ILIKE $2 OR t.body ILIKE $2)
		ORDER BY t.updated_at DESC LIMIT 100`, category, search)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, scanThread)
	if err != nil {
		fail(w, err)
		return
	}
	staff := isStaff(currentUser(r))
	for i := range list {
		if err := s.finishThread(r.Context(), &list[i], staff); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"threads": list})
}

func (s *Server) handleSupportCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Category      string `json:"category"`
		Title         string `json:"title"`
		Body          string `json:"body"`
		ShopOrderID   *int64 `json:"shop_order_id"`
		UsedOrderID   *int64 `json:"used_order_id"`
		ConsignmentID *int64 `json:"consignment_id"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	switch in.Category {
	case "tech", "warranty", "order", "consignment":
	default:
		fail(w, badRequest("pick tech help, warranty, order or consignment"))
		return
	}
	if n := len([]rune(in.Title)); n < 5 || n > 150 {
		fail(w, badRequest("title must be 5 to 150 characters"))
		return
	}
	if n := len([]rune(in.Body)); n < 1 || n > 10000 {
		fail(w, badRequest("describe the problem (up to 10000 characters)"))
		return
	}
	links := 0
	for _, p := range []*int64{in.ShopOrderID, in.UsedOrderID, in.ConsignmentID} {
		if p != nil {
			links++
		}
	}
	if links > 1 {
		fail(w, badRequest("link one order or consignment at most"))
		return
	}
	u := currentUser(r)
	var owned bool
	var err error
	switch {
	case in.ShopOrderID != nil:
		err = s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM shop_orders WHERE id = $1 AND user_id = $2)`, *in.ShopOrderID, u.ID).Scan(&owned)
	case in.UsedOrderID != nil:
		err = s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM used_orders WHERE id = $1 AND user_id = $2)`, *in.UsedOrderID, u.ID).Scan(&owned)
	case in.ConsignmentID != nil:
		err = s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM consignments WHERE id = $1 AND seller_id = $2)`, *in.ConsignmentID, u.ID).Scan(&owned)
	default:
		owned = true
	}
	if err != nil {
		fail(w, err)
		return
	}
	if !owned {
		fail(w, notFound())
		return
	}
	var id int64
	if err := s.db.QueryRow(r.Context(), `INSERT INTO support_threads (user_id, category, title, body, shop_order_id, used_order_id, consignment_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		u.ID, in.Category, in.Title, in.Body, in.ShopOrderID, in.UsedOrderID, in.ConsignmentID).Scan(&id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) handleSupportGet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := s.db.Query(r.Context(), threadSelect+` WHERE t.id = $1`, id)
	if err != nil {
		fail(w, err)
		return
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanThread)
	if err != nil {
		fail(w, err)
		return
	}
	rows, err = s.db.Query(r.Context(), `SELECT r.id, u.display_name, r.body, r.is_staff, r.created_at
		FROM support_replies r JOIN users u ON u.id = r.user_id WHERE r.thread_id = $1 ORDER BY r.id`, id)
	if err != nil {
		fail(w, err)
		return
	}
	if t.ReplyList, err = pgx.CollectRows(rows, pgx.RowToStructByPos[replyView]); err != nil {
		fail(w, err)
		return
	}
	if err := s.finishThread(r.Context(), &t, isStaff(currentUser(r))); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleSupportReply(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Body = strings.TrimSpace(in.Body)
	if n := len([]rune(in.Body)); n < 1 || n > 10000 {
		fail(w, badRequest("replies are 1 to 10000 characters"))
		return
	}
	u := currentUser(r)
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `UPDATE support_threads SET updated_at = now() WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFound()
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO support_replies (thread_id, user_id, body, is_staff) VALUES ($1, $2, $3, $4)`,
			id, u.ID, in.Body, isStaff(u))
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]bool{"ok": true})
}

// handleSupportStatus (staff): open | contacted | solved. Solving needs the reply that holds the fix.
// Staff may also move a thread back (solved -> open) to reopen it.
func (s *Server) handleSupportStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Status        string `json:"status"`
		SolvedReplyID *int64 `json:"solved_reply_id"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	switch in.Status {
	case "open", "contacted":
		in.SolvedReplyID = nil
	case "solved":
		if in.SolvedReplyID == nil {
			fail(w, badRequest("pick the reply that explains the fix, so the next person can find it"))
			return
		}
		var ok bool
		if err := s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM support_replies WHERE id = $1 AND thread_id = $2)`,
			*in.SolvedReplyID, id).Scan(&ok); err != nil {
			fail(w, err)
			return
		}
		if !ok {
			fail(w, badRequest("that reply isn't in this thread"))
			return
		}
	default:
		fail(w, badRequest("unknown status"))
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE support_threads SET status = $2, solved_reply_id = $3, updated_at = now() WHERE id = $1`,
		id, in.Status, in.SolvedReplyID)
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

// requireForumRules: signed in and has agreed to the forum rules.
func (s *Server) requireForumRules(h http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		var ok bool
		if err := s.db.QueryRow(r.Context(), `SELECT forum_rules_accepted_at IS NOT NULL FROM users WHERE id = $1`,
			currentUser(r).ID).Scan(&ok); err != nil {
			fail(w, err)
			return
		}
		if !ok {
			writeErr(w, http.StatusForbidden, "agree to the forum rules first")
			return
		}
		h(w, r)
	})
}

// handleAcceptForumRules records that the signed-in account agreed to the forum rules. Agreeing again keeps the first date.
func (s *Server) handleAcceptForumRules(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.Exec(r.Context(), `UPDATE users SET forum_rules_accepted_at = now()
		WHERE id = $1 AND forum_rules_accepted_at IS NULL`, currentUser(r).ID); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}
