package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "pcstore_session"
const sessionTTL = 30 * 24 * time.Hour

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"` // user | staff | admin
}

type ctxKey struct{}

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(ctxKey{}).(*User)
	return u
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// withUser loads the session's user (if any) into the request context.
// Uploaded files never look at the user, so /uploads/ skips the session lookup.
func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/uploads/") {
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			if u, err := s.userBySession(r.Context(), c.Value); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) userBySession(ctx context.Context, token string) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.email, u.display_name, u.role
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hashToken(token)).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role)
	return u, err
}

func (s *Server) requireUser(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			writeErr(w, http.StatusUnauthorized, "log in first")
			return
		}
		h(w, r)
	}
}

func (s *Server) requireStaff(h http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if !isStaff(currentUser(r)) {
			writeErr(w, http.StatusForbidden, "staff only")
			return
		}
		h(w, r)
	})
}

func isStaff(u *User) bool { return u != nil && (u.Role == "staff" || u.Role == "admin") }

func (s *Server) requireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r).Role != "admin" {
			writeErr(w, http.StatusForbidden, "admins only")
			return
		}
		h(w, r)
	})
}

func (s *Server) startSession(w http.ResponseWriter, ctx context.Context, userID int64) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	exp := time.Now().Add(sessionTTL)
	if _, err := s.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashToken(token), userID, exp); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: exp,
		HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
	return nil
}

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name,omitempty"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := readJSON(r, &c); err != nil {
		fail(w, err)
		return
	}
	c.Email = strings.TrimSpace(c.Email)
	c.DisplayName = strings.TrimSpace(c.DisplayName)
	if _, err := mail.ParseAddress(c.Email); err != nil || strings.ContainsAny(c.Email, " <>") {
		fail(w, badRequest("enter a valid email"))
		return
	}
	if len(c.Password) < 10 || len(c.Password) > 72 {
		fail(w, badRequest("password must be 10 to 72 characters"))
		return
	}
	if n := len([]rune(c.DisplayName)); n < 2 || n > 40 {
		fail(w, badRequest("display name must be 2 to 40 characters"))
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), 12)
	if err != nil {
		fail(w, err)
		return
	}
	var id int64
	err = s.db.QueryRow(r.Context(), `INSERT INTO users (email, display_name, password_hash) VALUES ($1, $2, $3) RETURNING id`,
		c.Email, c.DisplayName, string(hash)).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "ux_users_email") {
			fail(w, badRequest("that email already has an account"))
		} else if strings.Contains(err.Error(), "ux_users_display_name") {
			fail(w, badRequest("that display name is taken"))
		} else {
			fail(w, err)
		}
		return
	}
	if err := s.startSession(w, r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}

// A fixed hash so a login for an unknown email costs the same time as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), 12)

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := readJSON(r, &c); err != nil {
		fail(w, err)
		return
	}
	var id int64
	var hash string
	err := s.db.QueryRow(r.Context(), `SELECT id, password_hash FROM users WHERE lower(email) = lower($1)`,
		strings.TrimSpace(c.Email)).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(c.Password))
		fail(w, apiError{401, "wrong email or password"})
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.Password)) != nil {
		fail(w, apiError{401, "wrong email or password"})
		return
	}
	if err := s.startSession(w, r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]int64{"id": id})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_, _ = s.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode})
	ok(w)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	name, _ := s.setting(r.Context(), "store_name")
	u := currentUser(r)
	if u == nil {
		writeJSON(w, 200, map[string]any{"user": nil, "unread_notifications": 0, "store_name": name})
		return
	}
	var unread int
	var rules bool
	_ = s.db.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL),
		(SELECT forum_rules_accepted_at IS NOT NULL FROM users WHERE id = $1)`, u.ID).Scan(&unread, &rules)
	writeJSON(w, 200, map[string]any{"user": u, "unread_notifications": unread, "forum_rules_accepted": rules, "store_name": name})
}

type notification struct {
	ID        int64          `json:"id"`
	Kind      string         `json:"kind"`
	Payload   map[string]any `json:"payload"`
	Read      bool           `json:"read"`
	CreatedAt time.Time      `json:"created_at"`
}

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, kind, payload, read_at IS NOT NULL, created_at
		FROM notifications WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (notification, error) {
		var n notification
		err := row.Scan(&n.ID, &n.Kind, &n.Payload, &n.Read, &n.CreatedAt)
		return n, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"notifications": list})
}

func (s *Server) handleNotificationsRead(w http.ResponseWriter, r *http.Request) {
	_, err := s.db.Exec(r.Context(), `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`, currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// notify adds an in-app notification inside the caller's transaction.
func (s *Server) notify(ctx context.Context, q pgx.Tx, userID int64, kind string, payload map[string]any) error {
	_, err := q.Exec(ctx, `INSERT INTO notifications (user_id, kind, payload) VALUES ($1, $2, $3)`, userID, kind, payload)
	return err
}

// ---------------------------------------------------------------------------
// admin: users and roles

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, email, display_name, role FROM users ORDER BY id`)
	if err != nil {
		fail(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role)
		return u, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"users": list})
}

func (s *Server) handleAdminUserRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Role != "user" && in.Role != "staff" && in.Role != "admin" {
		fail(w, badRequest("role must be user, staff or admin"))
		return
	}
	if id == currentUser(r).ID && in.Role != "admin" {
		fail(w, badRequest("you cannot remove your own admin role"))
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE users SET role = $2 WHERE id = $1`, id, in.Role)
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
