package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestWriteSuccessEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.WriteSuccess(rec, http.StatusCreated, map[string]string{"id": "a1"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q", ct)
	}
	body := decode(t, rec)
	if body["status"] != "success" {
		t.Fatalf("status field = %v, want success", body["status"])
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["id"] != "a1" {
		t.Fatalf("data = %v", body["data"])
	}
	if len(body) != 2 {
		t.Fatalf("envelope has extra keys: %v", body)
	}
}

func TestWriteErrorBodyOfAppError(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		class   string
		code    string
		details bool
	}{
		{"not found", httpx.NotFound("", ""), 404, "NotFoundError", "NOT_FOUND", false},
		{"bad request", httpx.BadRequest("", ""), 400, "BadRequestError", "BAD_REQUEST", false},
		{"unauthorized", httpx.Unauthorized("", ""), 401, "UnauthorizedError", "UNAUTHORIZED", false},
		{"forbidden", httpx.Forbidden("", ""), 403, "ForbiddenError", "FORBIDDEN", false},
		{"validation", httpx.Validation("", []map[string]string{{"code": "too_small"}}), 422, "ValidationError", "VALIDATION_ERROR", true},
		{"conflict", httpx.Conflict("", "", nil), 409, "ConflictError", "CONFLICT", false},
		{"too many", httpx.TooManyRequests("", ""), 429, "TooManyRequestsError", "TOO_MANY_REQUESTS", false},
		{"too large", httpx.PayloadTooLarge("", ""), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", false},
		{"storage", httpx.Storage("", ""), 502, "StorageError", "STORAGE_ERROR", false},
		{"custom code", httpx.NotFound("User not found", "USER_NOT_FOUND"), 404, "NotFoundError", "USER_NOT_FOUND", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			httpx.WriteError(rec, req, tc.err)

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			body := decode(t, rec)
			if body["success"] != false {
				t.Fatalf("success = %v, want false", body["success"])
			}
			if body["error"] != tc.class || body["code"] != tc.code {
				t.Fatalf("error/code = %v/%v, want %s/%s", body["error"], body["code"], tc.class, tc.code)
			}
			if msg, _ := body["message"].(string); msg == "" {
				t.Fatal("message is empty")
			}
			if _, has := body["details"]; has != tc.details {
				t.Fatalf("details present = %v, want %v", has, tc.details)
			}
		})
	}
}

func TestWriteErrorUnhandledHidesCause(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	httpx.WriteError(rec, req, errors.New("pq: password authentication failed for user hris"))

	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := decode(t, rec)
	if body["error"] != "InternalServerError" || body["code"] != "INTERNAL_SERVER_ERROR" || body["message"] != "Internal Server Error" {
		t.Fatalf("body = %v", body)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatal("the cause leaked into the body")
	}
}

func TestWriteErrorServiceUnavailableSetsRetryAfter(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	httpx.WriteError(rec, req, httpx.ServiceUnavailable("busy", "BUSY", 7))

	if rec.Code != 503 {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "7" {
		t.Fatalf("Retry-After = %q, want 7", got)
	}
}

func TestWriteErrorWrappedAppError(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	wrapped := errors.Join(errors.New("context"), httpx.Forbidden("no", "NO_PERM"))
	httpx.WriteError(rec, req, wrapped)

	if rec.Code != 403 {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestRequestIDMiddleware(t *testing.T) {
	var seen string
	h := httpx.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = httpx.RequestIDFrom(r.Context())
	}))

	t.Run("generates a UUID", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if !uuidV4.MatchString(seen) || rec.Header().Get("X-Request-Id") != seen {
			t.Fatalf("seen = %q, header = %q", seen, rec.Header().Get("X-Request-Id"))
		}
	})
	t.Run("keeps a safe incoming id", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-Id", "abc-123")
		h.ServeHTTP(rec, req)
		if seen != "abc-123" || rec.Header().Get("X-Request-Id") != "abc-123" {
			t.Fatalf("seen = %q", seen)
		}
	})
	t.Run("replaces an unsafe incoming id", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-Id", "bad id\nforged log line")
		h.ServeHTTP(rec, req)
		if !uuidV4.MatchString(seen) {
			t.Fatalf("seen = %q, want a generated UUID", seen)
		}
	})
}

func TestErrorBodyCarriesRequestID(t *testing.T) {
	h := httpx.RequestID(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.NotFound("", "")
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "req-1")
	h.ServeHTTP(rec, req)

	body := decode(t, rec)
	if body["requestId"] != "req-1" {
		t.Fatalf("requestId = %v", body["requestId"])
	}
}

func TestRecoverTurnsPanicIntoErrorBody(t *testing.T) {
	h := httpx.RequestID(httpx.Recover(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom: secret")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := decode(t, rec)
	if body["code"] != "INTERNAL_SERVER_ERROR" || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestRouterUnknownPathReturnsErrorBody(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.NewRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nope", nil))

	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := decode(t, rec)
	if body["code"] != "NOT_FOUND" || body["success"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestChainRunsMiddlewareOutsideIn(t *testing.T) {
	var order []string
	mk := func(name string) httpx.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	h := httpx.Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
	}), mk("a"), mk("b"))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Join(order, ",") != "a,b,handler" {
		t.Fatalf("order = %v", order)
	}
}

// S1-F11: the request deadline ends a handler with context.DeadlineExceeded, often wrapped by a driver.
// The TypeScript API answered the hono/timeout 504 HttpException, not a 500.
func TestWriteErrorDeadlineExceededIs504WithTheHttpExceptionBody(t *testing.T) {
	for name, err := range map[string]error{
		"bare":    context.DeadlineExceeded,
		"wrapped": fmt.Errorf("user: list: %w", context.DeadlineExceeded),
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			httpx.WriteError(rec, req, err)

			if rec.Code != 504 {
				t.Fatalf("status = %d, want 504", rec.Code)
			}
			body := decode(t, rec)
			if body["error"] != "HttpException" || body["code"] != "HTTP_EXCEPTION" || body["message"] != "Gateway Timeout" || body["success"] != false {
				t.Fatalf("body = %v", body)
			}
		})
	}
}
