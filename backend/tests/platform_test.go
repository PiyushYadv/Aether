package tests

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	apispec "aether/api"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/jobs"
)

func TestHealthAndReadiness(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	expect(t, c.do("GET", "/healthz", nil), 200)
	r := c.do("GET", "/readyz", nil)
	expect(t, r, 200)
	if r.Body["postgres"] != "ok" || r.Body["redis"] != "ok" {
		t.Fatalf("readiness: %v", r.Body)
	}
	r = c.do("GET", "/api/v1/nope", nil)
	expect(t, r, 404)
	if r.Header.Get("X-Request-Id") == "" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing request ID or security headers")
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	e := setup(t, nil)
	res, err := database.Migrate(context.Background(), e.pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Fatalf("second migration run applied %d migrations", len(res))
	}
}

func TestCleanupSessionsJob(t *testing.T) {
	e := setup(t, nil)
	c := e.newClient()
	c.login("alice")
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at)
		SELECT 'expired-hash'::bytea, id, now() - interval '1 hour' FROM users LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	h := &jobs.Handlers{Q: db.New(e.pool), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for i := 0; i < 2; i++ { // running twice must be harmless (at-least-once delivery)
		if err := h.CleanupSessions(ctx, nil); err != nil {
			t.Fatal(err)
		}
	}
	var expired, live int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE expires_at <= now()), count(*) FILTER (WHERE expires_at > now()) FROM sessions`).Scan(&expired, &live)
	if expired != 0 || live != 1 {
		t.Fatalf("expired=%d live=%d", expired, live)
	}
	expect(t, c.do("GET", "/api/v1/me", nil), 200)
}

// TestOpenAPIMatchesRouter fails when a route is added without documenting it (or a
// documented route disappears), so the published contract cannot drift from the code.
func TestOpenAPIMatchesRouter(t *testing.T) {
	e := setup(t, nil)
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(apispec.Spec, &spec); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for path, ops := range spec.Paths {
		for method := range ops {
			if method == "parameters" {
				continue
			}
			documented[strings.ToUpper(method)+" /api/v1"+path] = true
		}
	}
	routed := map[string]bool{}
	err := chi.Walk(e.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.ReplaceAll(route, "/*/", "/")
		route = strings.TrimSuffix(route, "/")
		if strings.HasPrefix(route, "/api/v1") {
			routed[method+" "+route] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var missing, stale []string
	for r := range routed {
		if !documented[r] {
			missing = append(missing, r)
		}
	}
	for d := range documented {
		if !routed[d] {
			stale = append(stale, d)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 || len(stale) > 0 {
		t.Fatalf("OpenAPI drift.\n  routes not in openapi.yaml: %v\n  documented but not routed: %v", missing, stale)
	}
}
