package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/health"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

var fixed = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

func ok(context.Context) error { return nil }

func failing(context.Context) error {
	return errors.New("connection refused: 10.0.0.5:5432 password=hunter2")
}

func get(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	return rec
}

func handler(database, redis health.Check) http.Handler {
	return httpx.Base(health.Handler(health.Options{
		Database: database, Redis: redis, Now: func() time.Time { return fixed }, Started: fixed.Add(-90 * time.Second),
	}))
}

// The TypeScript GET /health: both checks pass, 200 with the status, both flags, the time, the request ID, and the uptime.
func TestHealthyAnswers200(t *testing.T) {
	rec := get(handler(ok, ok))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "healthy" || body["database"] != true || body["redis"] != true {
		t.Fatalf("body = %v", body)
	}
	if body["timestamp"] != "2026-12-21T08:00:00.000Z" || body["uptime"] != float64(90) {
		t.Fatalf("timestamp = %v, uptime = %v", body["timestamp"], body["uptime"])
	}
	if id, _ := body["requestId"].(string); id == "" || id != rec.Header().Get("X-Request-Id") {
		t.Fatalf("requestId = %v, header %q", body["requestId"], rec.Header().Get("X-Request-Id"))
	}
}

// A failed check answers 503 "Service Unhealthy" and nothing else: no flag, no error text, no secret.
func TestUnhealthyAnswers503WithoutDetail(t *testing.T) {
	for _, tc := range []struct {
		name            string
		database, redis health.Check
	}{
		{"redis down", ok, failing},
		{"database down", failing, ok},
		{"both down", failing, failing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := get(handler(tc.database, tc.redis))

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["success"] != false || body["message"] != "Service Unhealthy" || body["error"] != "HttpException" {
				t.Fatalf("body = %v", body)
			}
			for _, leak := range []string{"hunter2", "10.0.0.5", "refused", "database", "redis"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Fatalf("the body names %q: %s", leak, rec.Body.String())
				}
			}
		})
	}
}

// A check that hangs must not hang the probe.
func TestAHungCheckTimesOut(t *testing.T) {
	hung := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	h := httpx.Base(health.Handler(health.Options{Database: hung, Redis: ok, Now: time.Now, Started: time.Now(), Timeout: 50 * time.Millisecond}))

	start := time.Now()
	rec := get(h)

	if rec.Code != http.StatusServiceUnavailable || time.Since(start) > 2*time.Second {
		t.Fatalf("status = %d after %v", rec.Code, time.Since(start))
	}
}
