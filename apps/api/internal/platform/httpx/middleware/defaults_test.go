package middleware_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func reader() http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		httpx.WriteSuccess(w, 200, map[string]int{"bytes": len(b)})
		return nil
	})
}

// S1-F3: the default cap refuses a body over the limit with the BodyLimit 413 shape.
func TestDefaultBodyLimitRefusesABodyOverTheCap(t *testing.T) {
	h := httpx.Chain(reader(), middleware.DefaultBodyLimit(8, "Request body exceeds 8 bytes"))

	if rec := serve(h, request(http.MethodPost, "/x", "12345678")); rec.Code != 200 {
		t.Fatalf("at the cap: %d", rec.Code)
	}
	wantError(t, serve(h, request(http.MethodPost, "/x", "123456789")), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "Request body exceeds 8 bytes")
}

// A route that sets its own larger limit is on the exempt list and keeps it.
func TestDefaultBodyLimitSkipsAnExemptPath(t *testing.T) {
	h := httpx.Chain(reader(), middleware.DefaultBodyLimit(8, "too large", "/upload"))

	if rec := serve(h, request(http.MethodPost, "/upload", "1234567890123456")); rec.Code != 200 {
		t.Fatalf("exempt path: %d", rec.Code)
	}
	wantError(t, serve(h, request(http.MethodPost, "/other", "1234567890123456")), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "")
}

// S1-F11: every request gets a deadline, and a handler that waits on its context stops at it.
func TestTimeoutSetsTheRequestDeadline(t *testing.T) {
	var deadline time.Time
	var has bool
	probe := httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		deadline, has = r.Context().Deadline()
		httpx.WriteSuccess(w, 200, map[string]bool{"ok": true})
		return nil
	})
	before := time.Now()

	serve(httpx.Chain(probe, middleware.Timeout(time.Minute)), get("/x"))

	if !has || deadline.Before(before.Add(59*time.Second)) || deadline.After(before.Add(61*time.Second)) {
		t.Fatalf("deadline = %v (set %v), want about 60 s from now", deadline, has)
	}
}

func TestTimeoutCancelsASlowHandler(t *testing.T) {
	slow := httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-time.After(5 * time.Second):
			httpx.WriteSuccess(w, 200, nil)
			return nil
		}
	})
	start := time.Now()

	rec := serve(httpx.Chain(slow, middleware.Timeout(50*time.Millisecond)), get("/x"))

	if time.Since(start) > 2*time.Second {
		t.Fatal("the handler ran past the deadline")
	}
	if rec.Code == 200 {
		t.Fatalf("status = %d, want an error", rec.Code)
	}
}
