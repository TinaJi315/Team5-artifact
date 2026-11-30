// Command pcstore runs the Team5 API server.
//
//	pcstore                     migrate, sync CPU/GPU models, serve
//	pcstore make-admin <email>  give an existing account the admin role
//	pcstore seed                load demo data
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pcstore/internal/server"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// listenAddr returns the address to listen on. Render sets $PORT; fall back to $ADDR or the local default.
func listenAddr() string {
	if port := os.Getenv("PORT"); port != "" {
		return "0.0.0.0:" + port
	}
	return env("ADDR", "127.0.0.1:8090")
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres:///pcstore"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := server.Migrate(ctx, db); err != nil {
		log.Fatal(err)
	}

	if len(os.Args) == 3 && os.Args[1] == "make-admin" {
		tag, err := db.Exec(ctx, `UPDATE users SET role = 'admin' WHERE lower(email) = lower($1)`, os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		if tag.RowsAffected() == 0 {
			log.Fatalf("no account with email %s (register on the site first)", os.Args[2])
		}
		log.Printf("%s is now an admin", os.Args[2])
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "seed" {
		if err := server.Seed(ctx, db, "seed-accounts.md", env("UPLOAD_DIR", "uploads")); err != nil {
			log.Fatal(err)
		}
		return
	}

	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: pcstore [make-admin <email> | seed]   (no arguments starts the server)")
		os.Exit(2)
	}

	// Auto-seed on first deploy: if the database is empty, run seed and log the passwords.
	// This is safe because seed refuses to run on a non-empty database.
	if os.Getenv("AUTO_SEED") == "1" {
		var users int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err == nil && users == 0 {
			log.Print("AUTO_SEED: database is empty, running seed...")
			uploadDir := env("UPLOAD_DIR", "uploads")
			accountsFile := "/tmp/seed-accounts.md"
			if err := server.Seed(ctx, db, accountsFile, uploadDir); err != nil {
				log.Printf("AUTO_SEED: seed failed: %v", err)
			} else {
				if data, err := os.ReadFile(accountsFile); err == nil {
					log.Printf("AUTO_SEED: demo accounts created:\n%s", string(data))
				}
				log.Print("AUTO_SEED: seed complete — see demo account passwords in the lines above")
			}
		}
	}

	// The tracker is optional and only read; this also forces read-only transactions.
	var tracker *pgxpool.Pool
	if url := os.Getenv("TRACKER_DATABASE_URL"); url != "" {
		tcfg, err := pgxpool.ParseConfig(url)
		if err != nil {
			log.Fatal(err)
		}
		tcfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
		tracker, err = pgxpool.NewWithConfig(ctx, tcfg)
		if err != nil {
			log.Fatal(err)
		}
		defer tracker.Close()
	}

	cfg := server.Config{
		Addr:          listenAddr(),
		PublicURL:     env("PUBLIC_URL", "http://localhost:3001"),
		UploadDir:     env("UPLOAD_DIR", "uploads"),
		SecureCookies: os.Getenv("SECURE_COOKIES") == "1",
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Fatal(err)
	}
	srv := server.New(cfg, db, tracker)
	if err := srv.SyncModels(ctx); err != nil {
		log.Fatalf("sync models: %v", err)
	}

	hs := &http.Server{Addr: cfg.Addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	log.Printf("Team5 API on http://%s", cfg.Addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
