// Package jobs defines background tasks run by the worker process through Asynq.
//
// Asynq delivers tasks at least once: a worker crash after doing the work but before
// acknowledging it means the task runs again. Every handler here must therefore be
// idempotent (safe to run twice). Phase 1 has one maintenance task; deployment tasks
// (GitOps updates, health watching) are added in later phases.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"aether/internal/database/db"
)

const TypeCleanupSessions = "maintenance:cleanup_sessions"

const (
	QueueCritical = "critical"
	QueueDefault  = "default"
	QueueLow      = "low"
)

// Queues gives deployment work priority over maintenance (weights, not strict order).
var Queues = map[string]int{QueueCritical: 6, QueueDefault: 3, QueueLow: 1}

type Handlers struct {
	Q   *db.Queries
	Log *slog.Logger
}

// CleanupSessions deletes expired sessions. Naturally idempotent: a second run finds nothing.
func (h *Handlers) CleanupSessions(ctx context.Context, _ *asynq.Task) error {
	n, err := h.Q.DeleteExpiredSessions(ctx)
	if err != nil {
		return err // Asynq retries with exponential backoff
	}
	h.Log.InfoContext(ctx, "expired sessions removed", "count", n)
	return nil
}

func (h *Handlers) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeCleanupSessions, h.CleanupSessions)
}

// RegisterSchedules adds periodic tasks. asynq.Unique stops duplicates when several
// worker replicas each run a scheduler: only the first enqueue within the window wins.
func RegisterSchedules(s *asynq.Scheduler) error {
	_, err := s.Register("@every 15m", asynq.NewTask(TypeCleanupSessions, nil),
		asynq.Queue(QueueLow), asynq.Unique(14*time.Minute), asynq.MaxRetry(3), asynq.Timeout(time.Minute))
	return err
}
