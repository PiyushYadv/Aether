// Command worker runs background jobs (Asynq) and periodic schedules.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/hibiken/asynq"

	"aether/internal/config"
	"aether/internal/database"
	"aether/internal/database/db"
	"aether/internal/jobs"
	"aether/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker exited", "err", err)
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

	redisOpt := asynq.RedisClientOpt{Addr: cfg.RedisAddr, DB: cfg.RedisDB}
	srv := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency:     10,
		Queues:          jobs.Queues,
		Logger:          asynqLogger{log},
		ShutdownTimeout: 25e9, // 25s: in-flight tasks finish or are re-queued
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, t *asynq.Task, err error) {
			retried, _ := asynq.GetRetryCount(ctx)
			maxRetry, _ := asynq.GetMaxRetry(ctx)
			log.ErrorContext(ctx, "task failed", "type", t.Type(), "retry", retried, "max_retry", maxRetry, "err", err)
		}),
	})
	mux := asynq.NewServeMux()
	(&jobs.Handlers{Q: db.New(pool), Log: log}).Register(mux)

	sched := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{Logger: asynqLogger{log}})
	if err := jobs.RegisterSchedules(sched); err != nil {
		return err
	}
	if err := srv.Start(mux); err != nil {
		return err
	}
	if err := sched.Start(); err != nil {
		return err
	}
	log.Info("worker started", "queues", jobs.Queues)
	<-ctx.Done()
	log.Info("worker shutting down")
	sched.Shutdown()
	srv.Shutdown()
	return nil
}

// asynqLogger adapts slog to Asynq's logger interface.
type asynqLogger struct{ l *slog.Logger }

func (a asynqLogger) Debug(args ...any) { a.l.Debug(sprint(args)) }
func (a asynqLogger) Info(args ...any)  { a.l.Info(sprint(args)) }
func (a asynqLogger) Warn(args ...any)  { a.l.Warn(sprint(args)) }
func (a asynqLogger) Error(args ...any) { a.l.Error(sprint(args)) }
func (a asynqLogger) Fatal(args ...any) { a.l.Error(sprint(args)); os.Exit(1) }
