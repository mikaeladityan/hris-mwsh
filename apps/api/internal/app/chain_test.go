package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withSecret(req *http.Request) *http.Request {
	req.Header.Set("X-BFF-Secret", testSecret)
	return req
}

// S1-F1: the global limiter is in the chain. In production 100 calls pass and the 101st is 429.
// /health stays outside the count.
func TestTheGlobalRateLimiterIsWired(t *testing.T) {
	h := testHandlerEnv(t, nil, "production")
	send := func(path string) *httptest.ResponseRecorder {
		req := withSecret(httptest.NewRequest(http.MethodGet, path, nil))
		req.Header.Set("X-Client-IP", "198.51.100.77")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for range 100 {
		if rec := send("/health"); rec.Code == http.StatusTooManyRequests {
			t.Fatalf("/health is counted: %s", rec.Body.String())
		}
	}
	for i := range 100 {
		if rec := send("/api/auth/me"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("call %d: status = %d: %s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := send("/api/auth/me")

	body := bodyOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || body["code"] != "RATE_LIMIT_EXCEEDED" {
		t.Fatalf("101st call = %d %v, want 429 RATE_LIMIT_EXCEEDED", rec.Code, body)
	}
}

// O-F1: the sanitizer is in the chain. A NUL byte in a query value is 400 before routing, and a
// write with a content type outside the allowed list is 415.
func TestTheSanitizerIsWired(t *testing.T) {
	h := testHandler(t, nil)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, withSecret(httptest.NewRequest(http.MethodGet, "/api/app/users?search=a%00b", nil)))
	body := bodyOf(t, rec)
	if rec.Code != http.StatusBadRequest || body["code"] != "INVALID_INPUT" || body["message"] != "Invalid query parameter: search" {
		t.Fatalf("NUL byte = %d %v", rec.Code, body)
	}

	req := withSecret(httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{}")))
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body = bodyOf(t, rec)
	if rec.Code != http.StatusUnsupportedMediaType || body["code"] != "UNSUPPORTED_MEDIA_TYPE" {
		t.Fatalf("text/plain = %d %v", rec.Code, body)
	}
}

// S1-F3: a route with no limit of its own takes the 1 MiB default. The photo upload keeps its own 6 MiB.
func TestTheDefaultBodyLimitIsWired(t *testing.T) {
	h := testHandler(t, nil)
	twoMiB := strings.Repeat("a", 2<<20)

	req := withSecret(httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(twoMiB)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := bodyOf(t, rec)
	if rec.Code != http.StatusRequestEntityTooLarge || body["error"] != "PayloadTooLargeError" || body["code"] != "PAYLOAD_TOO_LARGE" {
		t.Fatalf("login with 2 MiB = %d %v", rec.Code, body)
	}

	req = withSecret(httptest.NewRequest(http.MethodPost, "/api/app/me/photo", strings.NewReader(twoMiB)))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("photo with 2 MiB and no token = %d, want 401 (the upload keeps its own 6 MiB limit): %s", rec.Code, rec.Body.String())
	}
}
