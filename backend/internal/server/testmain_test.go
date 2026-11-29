package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const testPassword = "correct horse battery"

// newTestServer drops and recreates schema public in the test database, migrates, and returns a server with no tracker.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "postgres:///pcstore_test"
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	return New(Config{Addr: "127.0.0.1:0", PublicURL: "http://localhost:3001", UploadDir: dir}, db, nil)
}

type client struct {
	t       *testing.T
	s       *Server
	h       http.Handler
	cookies []*http.Cookie
}

func (s *Server) client(t *testing.T) *client { return &client{t: t, s: s, h: s.Handler()} }

func (c *client) send(req *http.Request, out any) int {
	req.Header.Set("Origin", c.s.cfg.PublicURL)
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		replaced := false
		for i, old := range c.cookies {
			if old.Name == ck.Name {
				c.cookies[i], replaced = ck, true
			}
		}
		if !replaced {
			c.cookies = append(c.cookies, ck)
		}
	}
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: bad JSON %q: %v", req.Method, req.URL.Path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

// do sends a JSON request and decodes the JSON response into out (may be nil). Returns the status.
func (c *client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.send(req, out)
}

// upload sends a multipart form with one file field.
func (c *client) upload(path, field, filename string, data []byte) int {
	c.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		c.t.Fatal(err)
	}
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return c.send(req, nil)
}

// register creates an account, logs in as it, and returns its id.
func (c *client) register(email, name string) int64 {
	c.t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	code := c.do("POST", "/api/auth/register", map[string]string{"email": email, "password": testPassword, "display_name": name}, &out)
	if code != 201 {
		c.t.Fatalf("register %s: status %d", email, code)
	}
	return out.ID
}

// asRole registers an account with the given role and returns a logged-in client.
func asRole(t *testing.T, s *Server, email, role string) *client {
	t.Helper()
	c := s.client(t)
	id := c.register(email, email[:len(email)-len("@x.test")])
	if _, err := s.db.Exec(context.Background(), `UPDATE users SET role = $2 WHERE id = $1`, id, role); err != nil {
		t.Fatal(err)
	}
	return c
}
