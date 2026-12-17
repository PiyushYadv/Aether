// Package server wires modules into one HTTP handler. It is the only place that
// knows about every module; modules know only about the interfaces they need.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	apispec "aether/api"
	"aether/internal/auth"
	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/github"
	"aether/internal/platform/crypto"
	"aether/internal/platform/httpx"
	"aether/internal/platform/ratelimit"
	"aether/internal/projects"
	"aether/internal/workspaces"
)

type Deps struct {
	Config config.Config
	Store  *database.Store
	Redis  *redis.Client
	Cipher *crypto.Cipher
	GitHub github.OAuth // nil disables GitHub sign-in
	Logger *slog.Logger
}

func New(d Deps) chi.Router {
	sessions := auth.NewSessions(d.Store, d.Config.SessionTTL, d.Config.CookieSecure())
	authH := auth.NewHandler(d.Config, d.Store, d.Redis, sessions, d.GitHub, d.Cipher, workspaces.Provisioner{})
	wsH := workspaces.NewHandler(d.Store)
	projH := projects.NewHandler(d.Store, d.Cipher)
	limiter := ratelimit.New(d.Redis)
	byUser := func(r *http.Request) string {
		if u, ok := auth.UserFrom(r.Context()); ok {
			return u.ID.String()
		}
		return ""
	}
	h := httpx.Handle

	r := chi.NewRouter()
	r.Use(httpx.RequestContext(d.Config.TrustProxyHeaders), httpx.AccessLog(d.Logger), httpx.Recover, httpx.SecurityHeaders)
	r.NotFound(h(func(w http.ResponseWriter, r *http.Request) error { return httpx.NotFound("No such route.") }))
	r.MethodNotAllowed(h(func(w http.ResponseWriter, r *http.Request) error {
		return &httpx.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "Method not allowed on this route."}
	}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", h(readiness(d)))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.CheckOrigin(d.Config.Origin()))
		r.Get("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(apispec.Spec)
		})

		r.Route("/auth", func(r chi.Router) {
			r.Use(limiter.Middleware("auth", 30, time.Minute, ratelimit.ByIP))
			r.Get("/providers", h(authH.Providers))
			r.Get("/github/login", h(authH.GitHubLogin))
			r.Get("/github/callback", h(authH.GitHubCallback))
			if authH.DevLoginEnabled() {
				r.Post("/dev-login", h(authH.DevLogin))
			}
		})

		r.Group(func(r chi.Router) {
			r.Use(sessions.RequireUser, limiter.Middleware("api", 600, time.Minute, byUser))
			r.Post("/auth/logout", h(authH.Logout))
			r.Get("/me", h(authH.Me))
			r.Get("/workspaces", h(wsH.List))
			r.Post("/workspaces", h(wsH.Create))

			r.Route("/workspaces/{workspaceID}", func(r chi.Router) {
				r.Use(wsH.Middleware)
				r.Get("/", h(wsH.Get))
				r.Patch("/", h(wsH.Update))
				r.Delete("/", h(wsH.Delete))
				r.Get("/members", h(wsH.ListMembers))
				r.Post("/members", h(wsH.AddMember))
				r.Patch("/members/{userID}", h(wsH.UpdateMember))
				r.Delete("/members/{userID}", h(wsH.RemoveMember))
				r.Get("/audit-events", h(wsH.ListAudit))
				r.Get("/projects", h(projH.List))
				r.Post("/projects", h(projH.Create))

				r.Route("/projects/{projectID}", func(r chi.Router) {
					r.Use(projH.Middleware)
					r.Get("/", h(projH.Get))
					r.Patch("/", h(projH.Update))
					r.Delete("/", h(projH.Delete))
					r.Get("/environments", h(projH.ListEnvironments))
					r.Patch("/environments/{environment}", h(projH.UpdateEnvironment))
					r.Get("/environments/{environment}/variables", h(projH.ListVariables))
					r.Put("/environments/{environment}/variables/{key}", h(projH.PutVariable))
					r.Delete("/environments/{environment}/variables/{key}", h(projH.DeleteVariable))
				})
			})
		})
	})
	return r
}

// readiness reports whether this instance can serve traffic: both stores reachable.
func readiness(d Deps) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		checks := map[string]string{"postgres": "ok", "redis": "ok"}
		status := http.StatusOK
		if err := d.Store.Pool.Ping(ctx); err != nil {
			checks["postgres"], status = "unavailable", http.StatusServiceUnavailable
		}
		if err := d.Redis.Ping(ctx).Err(); err != nil {
			checks["redis"], status = "unavailable", http.StatusServiceUnavailable
		}
		httpx.WriteJSON(w, status, checks)
		return nil
	}
}
