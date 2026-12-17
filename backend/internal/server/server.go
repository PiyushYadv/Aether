// Package server wires modules into one HTTP handler. It is the only place that
// knows about every module.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	apispec "aether/api"
	"aether/internal/auth"
	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/deployments"
	"aether/internal/github"
	"aether/internal/kube"
	"aether/internal/metrics"
	"aether/internal/platform/crypto"
	"aether/internal/platform/httpx"
	"aether/internal/platform/ratelimit"
	"aether/internal/projects"
)

type Deps struct {
	Config  config.Config
	Store   *database.Store
	Cipher  *crypto.Cipher
	GitHub  github.OAuth // nil disables GitHub sign-in
	Syncer  *deployments.Syncer
	Kube    kube.Reader     // nil without cluster access
	Metrics metrics.Querier // nil without Prometheus
	Logger  *slog.Logger
}

func New(d Deps) chi.Router {
	sessions := auth.NewSessions(d.Store, d.Config.SessionTTL, d.Config.CookieSecure())
	authH := auth.NewHandler(d.Config, d.Store, sessions, d.GitHub, d.Cipher)
	projH := projects.NewHandler(d.Store, func(ctx context.Context, p db.Project) error {
		err := d.Syncer.Undeploy(ctx, p)
		if err == nil || errors.Is(err, auth.ErrNoGitHubToken) {
			return nil // no GitHub token: Aether could never have deployed this project
		}
		if msg := deployments.UndeployProblem(err, p); msg != "" {
			return httpx.Upstream("The project was not deleted, because its app couldn't be removed from the cluster. " + msg)
		}
		return err
	})
	depH := deployments.NewHandler(d.Store, d.Syncer, d.Kube, d.Metrics)
	authLimit := ratelimit.New(30, time.Minute) // per IP: slows down guessing and abuse of sign-in
	apiLimit := ratelimit.New(600, time.Minute) // per user: generous for a dashboard
	syncLimit := ratelimit.New(10, time.Minute) // per user: each "Check now" calls GitHub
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
			r.Use(authLimit.Middleware(ratelimit.ByIP))
			r.Get("/providers", h(authH.Providers))
			r.Get("/github/login", h(authH.GitHubLogin))
			r.Get("/github/callback", h(authH.GitHubCallback))
			if authH.DevLoginEnabled() {
				r.Post("/dev-login", h(authH.DevLogin))
			}
		})

		r.Group(func(r chi.Router) {
			r.Use(sessions.RequireUser, apiLimit.Middleware(byUser))
			r.Post("/auth/logout", h(authH.Logout))
			r.Get("/me", h(authH.Me))
			r.Get("/projects", h(projH.List))
			r.Post("/projects", h(projH.Create))
			r.Route("/projects/{projectID}", func(r chi.Router) {
				r.Use(projH.Middleware)
				r.Get("/", h(projH.Get))
				r.Patch("/", h(projH.Update))
				r.Delete("/", h(projH.Delete))
				r.Get("/workflow", h(depH.Workflow))
				r.Get("/deployments", h(depH.List))
				r.With(syncLimit.Middleware(byUser)).Post("/deployments/sync", h(depH.Sync))
				r.Get("/deployments/{deploymentID}", h(depH.Get))
				r.With(syncLimit.Middleware(byUser)).Post("/deployments/{deploymentID}/rollback", h(depH.Rollback))
				r.Get("/status", h(depH.Status))
				r.Get("/pods/{pod}/logs", h(depH.Logs))
				r.Get("/metrics", h(depH.Metrics))
			})
		})
	})
	return r
}

// readiness reports whether this instance can serve traffic (the database answers).
// Kubernetes stops routing to a pod whose readiness probe fails, without restarting it.
func readiness(d Deps) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.Store.Pool.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"postgres": "unavailable"})
			return nil
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"postgres": "ok"})
		return nil
	}
}
