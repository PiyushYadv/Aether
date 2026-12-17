// Command api serves the Aether HTTP API and runs its background loops.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"aether/internal/auth"
	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/deployments"
	"aether/internal/github"
	"aether/internal/kube"
	"aether/internal/metrics"
	"aether/internal/platform/crypto"
	"aether/internal/platform/logging"
	"aether/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel, !cfg.IsDevelopment())
	slog.SetDefault(log)

	// ctx is cancelled on Ctrl-C or SIGTERM (what Kubernetes sends before stopping a pod).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.MigrateOnStart {
		if _, err := database.Migrate(ctx, pool); err != nil {
			return err
		}
		log.Info("migrations applied")
	}
	store := database.NewStore(pool)

	cipher, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	var gh github.OAuth
	if cfg.GitHubConfigured() {
		gh = github.NewOAuthClient(cfg.GitHub.ClientID, cfg.GitHub.ClientSecret, cfg.GitHub.WebBaseURL, cfg.GitHub.APIBaseURL)
	} else {
		log.Warn("GITHUB_CLIENT_ID/SECRET not set: GitHub sign-in disabled")
	}
	if cfg.DevLogin {
		log.Warn("development login is ENABLED; never use this configuration outside a laptop")
	}

	// The project owner's GitHub token reads workflow runs. Without a GitHub App
	// configured nobody has a token, and the poller records that on each project.
	tokens := auth.NewTokens(store, cipher, gh)
	syncer := deployments.NewSyncer(store, tokens, github.NewActionsClient(cfg.GitHub.APIBaseURL), log)

	// Deploying needs both a GitOps repository (to commit image tags to) and read-only
	// access to the cluster (to see whether the rollout worked). With either missing,
	// builds stay "built" and the dashboard says why.
	var kubeReader kube.Reader
	var prom metrics.Querier
	if cfg.K8sAPIURL != "" {
		if c, err := kube.NewClient(cfg.K8sAPIURL, cfg.K8sTokenFile, cfg.K8sCAFile); err != nil {
			log.Warn("Kubernetes access not available: deploys disabled (run `make cluster-up`)", "err", err)
		} else {
			kubeReader = c
			// Charts come from Prometheus, reached through the same API server and token.
			if cfg.PrometheusService != "" {
				if p, err := metrics.NewPrometheus(c, cfg.PrometheusService); err != nil {
					log.Warn("metrics disabled", "err", err)
				} else {
					prom = p
				}
			}
		}
	}
	syncer.SetGitOps(deployments.GitOps{Repo: cfg.GitOpsRepo, Branch: cfg.GitOpsBranch}, kubeReader != nil)
	if syncer.DeploysEnabled() {
		log.Info("deploys enabled", "gitops_repo", cfg.GitOpsRepo, "kubernetes", cfg.K8sAPIURL)
	} else if cfg.GitOpsRepo == "" {
		log.Warn("GITOPS_REPO not set: built images are not deployed")
	}

	// Background loops: goroutines with a ticker, stopped by ctx on shutdown.
	go every(ctx, cfg.SyncInterval, syncer.SyncAll)
	if kubeReader != nil {
		watcher := deployments.NewWatcher(store, kubeReader, cfg.RolloutTimeout, log)
		go every(ctx, 5*time.Second, watcher.CheckAll)
	}
	go every(ctx, time.Hour, func(ctx context.Context) {
		n, err := store.Q.DeleteExpiredSessions(ctx)
		if err != nil {
			log.Error("session cleanup failed", "err", err)
			return
		}
		log.Info("expired sessions removed", "count", n)
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.New(server.Deps{Config: cfg, Store: store, Cipher: cipher, GitHub: gh, Syncer: syncer, Kube: kubeReader, Metrics: prom, Logger: log}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down: draining in-flight requests")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

// every runs fn now and then on each tick until ctx is cancelled.
func every(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		fn(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
