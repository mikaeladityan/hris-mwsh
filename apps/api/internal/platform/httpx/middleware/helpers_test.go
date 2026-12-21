package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Redis slot of this package (dbtest doc comment lists the slots).
const redisSlot = 4

const (
	testSecret = "test-bff-secret-of-at-least-32-chars"
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "middleware"))
}

func newTokens(t *testing.T) *auth.Tokens {
	t.Helper()
	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// ok answers 200 and echoes the user and client IP that the middleware put in the context.
func ok(extra ...func(r *http.Request) (string, string)) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		out := map[string]string{}
		if u, found := auth.UserFrom(r.Context()); found {
			out["user"] = u.ID
		}
		for _, fn := range extra {
			k, v := fn(r)
			out[k] = v
		}
		httpx.WriteSuccess(w, http.StatusOK, out)
		return nil
	})
}

// serve runs the handler behind httpx.Base, as cmd/api does.
func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	httpx.Base(h).ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

// wantError checks the status, the error class, the code, and (when not "") the message of an error body.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, class, code, message string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	body := decode(t, rec)
	if body["success"] != false || body["error"] != class || body["code"] != code {
		t.Fatalf("body = %v, want %s/%s", body, class, code)
	}
	if message != "" && body["message"] != message {
		t.Fatalf("message = %v, want %q", body["message"], message)
	}
}

func get(path string, headers ...string) *http.Request {
	return request(http.MethodGet, path, "", headers...)
}

func request(method, path, body string, headers ...string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return req
}
