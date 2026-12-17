// Package ratelimit is a fixed-window rate limiter kept in memory.
//
// Each key (an IP address or a user ID) may make at most `limit` requests per window.
// Counters live in this process, so with several API replicas each replica counts
// separately; for one replica on a laptop or a small cluster that is fine, and it keeps
// Redis out of the stack. Old windows are swept once a minute.
package ratelimit

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"aether/internal/platform/httpx"
)

type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu     sync.Mutex
	counts map[string]*bucket
	lastGC time.Time
}

type bucket struct {
	start time.Time
	n     int
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, now: time.Now, counts: map[string]*bucket{}}
}

// Allow records one request for key and reports whether it is within the limit, and
// if not, how long until the window resets.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastGC) > time.Minute {
		for k, b := range l.counts {
			if now.Sub(b.start) >= l.window {
				delete(l.counts, k)
			}
		}
		l.lastGC = now
	}
	b, ok := l.counts[key]
	if !ok || now.Sub(b.start) >= l.window {
		b = &bucket{start: now}
		l.counts[key] = b
	}
	b.n++
	if b.n > l.limit {
		return false, b.start.Add(l.window).Sub(now)
	}
	return true, 0
}

// Middleware applies the limiter to requests, keyed by keyFn. An empty key is not limited.
func (l *Limiter) Middleware(keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if ok, wait := l.Allow(key); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
				httpx.WriteError(w, r, &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited",
					Message: "Too many requests. Try again shortly."})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ByIP keys on the client IP resolved by httpx.RequestContext.
func ByIP(r *http.Request) string {
	if ip := httpx.ClientIP(r.Context()); ip != nil {
		return ip.String()
	}
	return ""
}
