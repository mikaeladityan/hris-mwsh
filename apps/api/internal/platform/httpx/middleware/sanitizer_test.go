package middleware_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func sanitized() http.Handler { return httpx.Chain(ok(), middleware.Sanitize()) }

// O-F1 (a): a NUL byte in a query value never reaches Postgres text.
func TestSanitizeRefusesANulByteInAQueryValue(t *testing.T) {
	rec := serve(sanitized(), get("/x?search=a%00b&page=1"))

	wantError(t, rec, 400, "AppError", "INVALID_INPUT", "Invalid query parameter: search")
}

// O-F1 (b): a query value over 2000 characters is refused, 2000 passes.
func TestSanitizeRefusesAQueryValueOver2000Characters(t *testing.T) {
	wantError(t, serve(sanitized(), get("/x?search="+strings.Repeat("a", 2001))), 400, "AppError", "INVALID_INPUT", "Query parameter too long: search")

	if rec := serve(sanitized(), get("/x?search="+strings.Repeat("a", 2000))); rec.Code != 200 {
		t.Fatalf("2000 characters: status = %d", rec.Code)
	}
}

// The length counts characters, not bytes: 2000 two-byte characters pass.
func TestSanitizeCountsCharactersNotBytes(t *testing.T) {
	if rec := serve(sanitized(), get("/x?search="+strings.Repeat("%C3%A9", 2000))); rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

// O-F1 (c): a write with a known content type passes, any other present type is 415.
func TestSanitizeChecksTheContentTypeOfAWrite(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch} {
		for _, ct := range []string{"text/plain", "application/xml", "application/octet-stream"} {
			rec := serve(sanitized(), request(method, "/x", "{}", "Content-Type", ct))
			wantError(t, rec, 415, "AppError", "UNSUPPORTED_MEDIA_TYPE", "Unsupported content type")
		}
		for _, ct := range []string{"application/json", "application/json; charset=utf-8", "multipart/form-data; boundary=x", "application/x-www-form-urlencoded", "text/csv", "text/csv; charset=utf-8"} {
			if rec := serve(sanitized(), request(method, "/x", "{}", "Content-Type", ct)); rec.Code != 200 {
				t.Fatalf("%s %q: status = %d", method, ct, rec.Code)
			}
		}
		// An absent content type passes: the validator answers it.
		if rec := serve(sanitized(), request(method, "/x", "{}")); rec.Code != 200 {
			t.Fatalf("%s without content type: status = %d", method, rec.Code)
		}
	}
	// A GET and a DELETE never check the content type.
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if rec := serve(sanitized(), request(method, "/x", "", "Content-Type", "text/plain")); rec.Code != 200 {
			t.Fatalf("%s: status = %d", method, rec.Code)
		}
	}
}
