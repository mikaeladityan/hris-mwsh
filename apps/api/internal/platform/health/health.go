// Package health is GET /health: the probe of the process manager and the load balancer. The
// TypeScript API had it in app.ts. It is outside the contract, and cmd/api mounts it before the BFF
// credential: a local probe has no secret. It tells the status and nothing else. A failed check
// goes to the log, never to the client.
package health

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// Check pings one dependency. A nil error means it answered.
type Check func(ctx context.Context) error

// DefaultTimeout bounds each check, so a hung dependency cannot hang the probe.
const DefaultTimeout = 2 * time.Second

// Options are the dependencies of the handler.
type Options struct {
	Database Check
	Redis    Check
	// Now is the clock for `timestamp` and `uptime`.
	Now func() time.Time
	// Started is the start time of the process, for `uptime`.
	Started time.Time
	// Timeout bounds each check. Zero means DefaultTimeout.
	Timeout time.Duration
}

type healthyBody struct {
	Status    string  `json:"status"`
	Database  bool    `json:"database"`
	Redis     bool    `json:"redis"`
	Timestamp string  `json:"timestamp"`
	RequestID string  `json:"requestId"`
	Uptime    float64 `json:"uptime"`
}

// Handler answers 200 with the status when both checks pass, and 503 "Service Unhealthy" otherwise.
func Handler(o Options) http.Handler {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var dbErr, redisErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); dbErr = run(r.Context(), timeout, o.Database) }()
		go func() { defer wg.Done(); redisErr = run(r.Context(), timeout, o.Redis) }()
		wg.Wait()

		if dbErr != nil {
			slog.ErrorContext(r.Context(), "Database health check failed", "error", dbErr.Error())
		}
		if redisErr != nil {
			slog.ErrorContext(r.Context(), "Redis health check failed", "error", redisErr.Error())
		}
		if dbErr != nil || redisErr != nil {
			httpx.WriteError(w, r, httpx.HTTPException(http.StatusServiceUnavailable, "Service Unhealthy"))
			return
		}

		now := o.Now()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthyBody{
			Status: "healthy", Database: true, Redis: true,
			Timestamp: jsontime.Format(now), RequestID: httpx.RequestIDFrom(r.Context()),
			Uptime: now.Sub(o.Started).Seconds(),
		})
	})
}

func run(ctx context.Context, timeout time.Duration, check Check) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return check(ctx)
}
