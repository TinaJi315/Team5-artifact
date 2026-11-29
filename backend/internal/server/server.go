// Package server is the Team5 HTTP API.
package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// querier is what both pgx.Tx and *pgxpool.Pool provide.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Config struct {
	Addr          string // listen address, e.g. 127.0.0.1:8090
	PublicURL     string // where the site is served, e.g. http://localhost:3001 (used for Origin checks)
	UploadDir     string
	SecureCookies bool
}

type Server struct {
	cfg     Config
	db      *pgxpool.Pool // pcstore
	tracker *pgxpool.Pool // optional price tracker, read only; may be nil
}

func New(cfg Config, db, tracker *pgxpool.Pool) *Server {
	return &Server{cfg: cfg, db: db, tracker: tracker}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// accounts
	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /api/notifications", s.requireUser(s.handleNotifications))
	mux.HandleFunc("POST /api/notifications/read", s.requireUser(s.handleNotificationsRead))

	// hardware list and settings
	mux.HandleFunc("GET /api/hw-models", s.handleModels)
	mux.HandleFunc("GET /api/settings/public", s.handleSettingsPublic)

	// new-PC shop
	mux.HandleFunc("GET /api/products", s.handleProducts)
	mux.HandleFunc("GET /api/products/{slug}", s.handleProduct)
	mux.HandleFunc("POST /api/products/{slug}/order", s.requireUser(s.handleProductOrder))
	// address book
	mux.HandleFunc("GET /api/addresses", s.requireUser(s.handleAddressList))
	mux.HandleFunc("POST /api/addresses", s.requireUser(s.handleAddressCreate))
	mux.HandleFunc("PUT /api/addresses/{id}", s.requireUser(s.handleAddressUpdate))
	mux.HandleFunc("DELETE /api/addresses/{id}", s.requireUser(s.handleAddressDelete))
	mux.HandleFunc("GET /api/shop-orders", s.requireUser(s.handleMyShopOrders))
	mux.HandleFunc("GET /api/shop-orders/{id}", s.requireUser(s.handleMyShopOrder))

	// second-hand: listings and buy tickets
	mux.HandleFunc("GET /api/used/market", s.handleMarket)
	mux.HandleFunc("GET /api/parts/prices", s.handlePartPrices)
	mux.HandleFunc("GET /api/used/listings", s.handleUsedListings)
	mux.HandleFunc("GET /api/used/listings/{id}", s.handleUsedListing)
	mux.HandleFunc("POST /api/used/tickets", s.requireUser(s.handleCreateTicket))
	mux.HandleFunc("GET /api/used/tickets", s.requireUser(s.handleMyTickets))
	mux.HandleFunc("GET /api/used/tickets/{id}/matches", s.requireUser(s.handleTicketMatches))
	mux.HandleFunc("POST /api/used/tickets/{id}/close", s.requireUser(s.handleCloseTicket))

	// second-hand: orders and returns
	mux.HandleFunc("POST /api/used/listings/{id}/order", s.requireUser(s.handleUsedOrder))
	mux.HandleFunc("GET /api/used-orders", s.requireUser(s.handleMyUsedOrders))
	mux.HandleFunc("GET /api/used-orders/{id}", s.requireUser(s.handleMyUsedOrder))
	mux.HandleFunc("POST /api/used-orders/{id}/return", s.requireUser(s.handleUsedReturn))
	mux.HandleFunc("POST /api/used-orders/{id}/return/photos", s.requireUser(s.handleUsedReturnPhoto))

	// second-hand: consignments
	mux.HandleFunc("POST /api/consignments", s.requireUser(s.handleConsignApply))
	mux.HandleFunc("GET /api/consignments", s.requireUser(s.handleMyConsignments))
	mux.HandleFunc("GET /api/consignments/{id}", s.requireUser(s.handleMyConsignment))
	mux.HandleFunc("POST /api/consignments/{id}/photos", s.requireUser(s.handleConsignPhoto))
	mux.HandleFunc("POST /api/consignments/{id}/respond", s.requireUser(s.handleConsignRespond))

	// support forum
	mux.HandleFunc("GET /api/support", s.handleSupportList)
	mux.HandleFunc("POST /api/me/forum-rules", s.requireUser(s.handleAcceptForumRules))
	mux.HandleFunc("POST /api/support", s.requireForumRules(s.handleSupportCreate))
	mux.HandleFunc("GET /api/support/{id}", s.handleSupportGet)
	mux.HandleFunc("POST /api/support/{id}/replies", s.requireForumRules(s.handleSupportReply))
	mux.HandleFunc("POST /api/support/{id}/status", s.requireStaff(s.handleSupportStatus))

	// admin
	mux.HandleFunc("GET /api/admin/users", s.requireAdmin(s.handleAdminUsers))
	mux.HandleFunc("POST /api/admin/users/{id}/role", s.requireAdmin(s.handleAdminUserRole))
	mux.HandleFunc("GET /api/admin/hw-models", s.requireStaff(s.handleAdminModels))
	mux.HandleFunc("POST /api/admin/hw-models", s.requireStaff(s.handleAdminSetModel))
	mux.HandleFunc("GET /api/admin/parts", s.requireStaff(s.handleAdminParts))
	mux.HandleFunc("POST /api/admin/parts", s.requireStaff(s.handleAdminSetPart))
	mux.HandleFunc("POST /api/admin/parts/{id}/adjust", s.requireStaff(s.handleAdminAdjust))
	mux.HandleFunc("GET /api/admin/parts/{id}/log", s.requireStaff(s.handleAdminPartLog))
	mux.HandleFunc("GET /api/admin/suppliers", s.requireStaff(s.handleAdminSuppliers))
	mux.HandleFunc("POST /api/admin/suppliers", s.requireStaff(s.handleAdminSetSupplier))
	mux.HandleFunc("POST /api/admin/suppliers/{id}/prices", s.requireStaff(s.handleAdminSupplierPrice))
	mux.HandleFunc("GET /api/admin/purchase-orders", s.requireStaff(s.handleAdminPOs))
	mux.HandleFunc("POST /api/admin/purchase-orders", s.requireStaff(s.handleAdminCreatePO))
	mux.HandleFunc("GET /api/admin/purchase-orders/{id}", s.requireStaff(s.handleAdminPO))
	mux.HandleFunc("POST /api/admin/purchase-orders/{id}/status", s.requireStaff(s.handleAdminPOStatus))
	mux.HandleFunc("POST /api/admin/purchase-orders/{id}/receive", s.requireStaff(s.handleAdminPOReceive))
	mux.HandleFunc("GET /api/admin/shop-orders", s.requireStaff(s.handleAdminShopOrders))
	mux.HandleFunc("POST /api/admin/shop-orders/{id}/status", s.requireStaff(s.handleAdminShopOrderStatus))
	mux.HandleFunc("GET /api/admin/products", s.requireStaff(s.handleAdminProducts))
	mux.HandleFunc("POST /api/admin/products", s.requireStaff(s.handleAdminSetProduct))
	mux.HandleFunc("GET /api/admin/consignments", s.requireStaff(s.handleAdminConsignments))
	mux.HandleFunc("GET /api/admin/consignments/{id}", s.requireStaff(s.handleAdminConsignment))
	mux.HandleFunc("POST /api/admin/consignments/{id}", s.requireStaff(s.handleAdminConsignMove))
	mux.HandleFunc("POST /api/admin/consignments/{id}/test-sheet", s.requireStaff(s.handleAdminConsignSheet))
	mux.HandleFunc("POST /api/admin/consignments/{id}/files/{slot}", s.requireStaff(s.handleAdminConsignFile))
	mux.HandleFunc("GET /api/admin/used-orders", s.requireStaff(s.handleAdminUsedOrders))
	mux.HandleFunc("POST /api/admin/used-orders/{id}/status", s.requireStaff(s.handleAdminUsedOrderStatus))
	mux.HandleFunc("POST /api/admin/used-orders/{id}/return-decision", s.requireStaff(s.handleAdminReturnDecision))
	mux.HandleFunc("GET /api/admin/payouts", s.requireStaff(s.handleAdminPayouts))
	mux.HandleFunc("POST /api/admin/consignments/{id}/payout", s.requireStaff(s.handleAdminPayout))
	mux.HandleFunc("POST /api/admin/settings", s.requireAdmin(s.handleAdminSetting))

	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", uploadsHandler(s.cfg.UploadDir)))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"ok": "yes"}) })

	return s.logRequests(s.checkOrigin(s.withUser(mux)))
}

// ---------------------------------------------------------------------------
// middleware

// checkOrigin rejects state-changing browser requests from other sites.
// Session cookies are also SameSite=Lax; this is a second layer.
func (s *Server) checkOrigin(next http.Handler) http.Handler {
	allowed, _ := url.Parse(s.cfg.PublicURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			o := r.Header.Get("Origin")
			if o != "" {
				u, err := url.Parse(o)
				if err != nil || allowed == nil || u.Host != allowed.Host || u.Scheme != allowed.Scheme {
					writeErr(w, http.StatusForbidden, "cross-site request refused")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// ---------------------------------------------------------------------------
// helpers

type apiError struct {
	status int
	msg    string
}

func (e apiError) Error() string { return e.msg }

func badRequest(format string, a ...any) error { return apiError{400, fmt.Sprintf(format, a...)} }
func notFound() error                          { return apiError{404, "not found"} }
func forbidden(msg string) error               { return apiError{403, msg} }
func conflict(msg string) error                { return apiError{409, msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// ok writes 200 {"ok":true}.
func ok(w http.ResponseWriter) { writeJSON(w, 200, map[string]bool{"ok": true}) }

// pgCode is the Postgres SQLSTATE of err, or "" when err is not a Postgres error.
func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func isUnique(err error) bool { return pgCode(err) == "23505" }

// fail turns an error into a response. Unknown errors are logged and hidden.
func fail(w http.ResponseWriter, err error) {
	var ae apiError
	switch {
	case errors.As(err, &ae):
		writeErr(w, ae.status, ae.msg)
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, 404, "not found")
	default:
		log.Printf("error: %v", err)
		writeErr(w, 500, "something went wrong")
	}
}

func readJSON(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return badRequest("expected JSON")
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest("invalid JSON: %v", err)
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, notFound()
	}
	return id, nil
}

// ---------------------------------------------------------------------------
// migrations

//go:embed migrations/*.sql
var migrationFS embed.FS

// Migrate applies migrations/*.sql in name order, each once, each in its own transaction.
func Migrate(ctx context.Context, db *pgxpool.Pool) error {
	if _, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	names, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, n := range names {
		var done bool
		if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, n).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		sql, _ := migrationFS.ReadFile(n)
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, n)
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", n, err)
		}
		log.Printf("applied %s", n)
	}
	return nil
}
