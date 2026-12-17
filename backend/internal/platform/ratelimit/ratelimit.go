// Package ratelimit implements a fixed-window counter in Redis.
//
// Each (bucket, key, window) gets one Redis key: INCR it, and set its expiry the
// first time it is created. A fixed window allows up to 2x the limit across a window
// boundary; that is acceptable for abuse protection and keeps the algorithm to two
// Redis commands that are easy to reason about. Because the counter lives in Redis,
// the limit holds across all API replicas.
package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"aether/internal/platform/httpx"
)

type Limiter struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Limiter { return &Limiter{rdb: rdb} }

type Result struct {
	Allowed   bool
	Remaining int
	RetryIn   time.Duration
}

func (l *Limiter) Allow(ctx context.Context, bucket, key string, limit int, window time.Duration) (Result, error) {
	now := time.Now()
	windowStart := now.Truncate(window)
	rkey := fmt.Sprintf("rl:%s:%s:%d", bucket, key, windowStart.Unix())
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, rkey)
	pipe.ExpireNX(ctx, rkey, window+time.Second)
	if _, err := pipe.Exec(ctx); err != nil {
		return Result{}, err
	}
	n := int(incr.Val())
	return Result{
		Allowed:   n <= limit,
		Remaining: max(0, limit-n),
		RetryIn:   windowStart.Add(window).Sub(now),
	}, nil
}

// KeyFunc picks what a limit is counted per (an IP, a user ID). An empty key skips limiting.
type KeyFunc func(*http.Request) string

// Middleware enforces the limit. If Redis is unavailable it fails open and logs:
// a Redis outage should degrade abuse protection, not take the whole API down.
func (l *Limiter) Middleware(bucket string, limit int, window time.Duration, keyFn KeyFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			res, err := l.Allow(r.Context(), bucket, key, limit, window)
			if err != nil {
				slog.WarnContext(r.Context(), "rate limiter unavailable, allowing request", "bucket", bucket, "err", err)
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
			if !res.Allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryIn.Seconds())+1))
				httpx.WriteError(w, r, &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "Too many requests. Try again shortly."})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ByIP counts per client IP.
func ByIP(r *http.Request) string {
	if ip := httpx.ClientIP(r.Context()); ip != nil {
		return ip.String()
	}
	return "unknown"
}
