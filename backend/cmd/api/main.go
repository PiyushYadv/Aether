// Command api serves the Aether HTTP API.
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

	"github.com/redis/go-redis/v9"

	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/github"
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

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, DB: cfg.RedisDB})
	defer rdb.Close()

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

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.New(server.Deps{Config: cfg, Store: database.NewStore(pool), Redis: rdb, Cipher: cipher, GitHub: gh, Logger: log}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second, // SSE handlers (Phase 4) extend their own deadline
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
