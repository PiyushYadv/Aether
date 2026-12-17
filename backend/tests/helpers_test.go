// Package tests holds integration tests that run the real HTTP stack against a real
// PostgreSQL (from docker compose). They are skipped if TEST_DATABASE_URL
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

	"aether/internal/auth"
	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/deployments"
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
	cipher *crypto.Cipher
	gh     *fakeActions        // fake GitHub Actions API
	syncer *deployments.Syncer // the same syncer the background loop uses
	store  *database.Store
	kube   *fakeCluster // what the API handlers see as the cluster
	prom   *fakeProm
}

func setup(t *testing.T, gh github.OAuth) *env { t.Helper(); return setupWith(t, gh, true) }

// setupWith(…, false) starts the API without any cluster access.
func setupWith(t *testing.T, gh github.OAuth, withCluster bool) *env {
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

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	cipher, _ := crypto.New(key)
	origin, _ := url.Parse(appOrigin)
	cfg := config.Config{
		Env: "development", AppOrigin: origin, DevLogin: true, SessionTTL: time.Hour, TrustProxyHeaders: true,
		EncryptionKey: key,
	}
	store := database.NewStore(pool)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	actions := newFakeActions(t)
	syncer := deployments.NewSyncer(store, auth.NewTokens(store, cipher, gh), github.NewActionsClient(actions.url()), logger)
	cluster := newFakeCluster()
	deps := server.Deps{Config: cfg, Store: store, Cipher: cipher, GitHub: gh, Syncer: syncer, Logger: logger}
	prom := &fakeProm{}
	if withCluster {
		deps.Kube, deps.Metrics = cluster, prom
	}
	h := server.New(deps)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{router: h, t: t, srv: srv, pool: pool, cipher: cipher, gh: actions, syncer: syncer, store: store, kube: cluster, prom: prom}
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

func (c *client) createProject(slug string) string {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/projects", map[string]any{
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
