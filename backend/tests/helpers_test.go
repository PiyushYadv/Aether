// Package tests holds integration tests that run the real HTTP stack against real
// PostgreSQL and Redis (from docker compose). They are skipped if TEST_DATABASE_URL
// is not set; `make test-backend` sets it from .env.
package tests

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/github"
	"aether/internal/platform/crypto"
	"aether/internal/server"
)

const appOrigin = "http://localhost:3000"

type env struct {
	router chi.Router
	t      *testing.T
	srv    *httptest.Server
	pool   *pgxpool.Pool
	rdb    *redis.Client
	cipher *crypto.Cipher
}

func setup(t *testing.T, gh github.OAuth) *env {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; run `make up` and `make test-backend`")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6380"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 15})
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	cipher, _ := crypto.New(key)
	origin, _ := url.Parse(appOrigin)
	cfg := config.Config{
		Env: "development", AppOrigin: origin, DevLogin: true, SessionTTL: time.Hour, TrustProxyHeaders: true,
		EncryptionKey: key,
	}
	h := server.New(server.Deps{
		Config: cfg, Store: database.NewStore(pool), Redis: rdb, Cipher: cipher, GitHub: gh,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{router: h, t: t, srv: srv, pool: pool, rdb: rdb, cipher: cipher}
}

// client is one browser: its own cookie jar, no automatic redirects.
type client struct {
	e    *env
	http *http.Client
	ip   string
}

func (e *env) newClient() *client {
	jar, _ := cookiejar.New(nil)
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return &client{e: e, ip: "10.0." + itoa(int(b[0])) + "." + itoa(int(b[1])), http: &http.Client{
		Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type resp struct {
	Status int
	Body   map[string]any
	Header http.Header
}

func (c *client) do(method, path string, body any, headers ...string) resp {
	c.e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Forwarded-For", c.ip)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	out := resp{Status: res.StatusCode, Header: res.Header}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

func (c *client) login(name string) string {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/auth/dev-login", map[string]string{"login": name})
	if r.Status != 200 {
		c.e.t.Fatalf("dev login %s: %d %v", name, r.Status, r.Body)
	}
	return r.Body["id"].(string)
}

// personalWorkspace returns the ID of the caller's personal workspace.
func (c *client) personalWorkspace() string {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/workspaces", nil)
	for _, w := range r.Body["workspaces"].([]any) {
		ws := w.(map[string]any)
		if ws["is_personal"] == true {
			return ws["id"].(string)
		}
	}
	c.e.t.Fatal("no personal workspace")
	return ""
}

func (c *client) createProject(ws, slug string) string {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/workspaces/"+ws+"/projects", map[string]any{
		"name": "App " + slug, "slug": slug, "repo_full_name": "octo/" + slug, "port": 8080,
	})
	if r.Status != 201 {
		c.e.t.Fatalf("create project: %d %v", r.Status, r.Body)
	}
	return r.Body["id"].(string)
}

func expect(t *testing.T, r resp, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("expected %d, got %d: %v", status, r.Status, r.Body)
	}
}

func errCode(r resp) string {
	if e, ok := r.Body["error"].(map[string]any); ok {
		s, _ := e["code"].(string)
		return s
	}
	return ""
}

func itoa(i int) string { return json.Number(jsonInt(i)).String() }

func jsonInt(i int) string { b, _ := json.Marshal(i); return string(b) }
