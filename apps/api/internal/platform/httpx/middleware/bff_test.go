package middleware_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func clientIPEcho() http.Handler {
	return ok(func(r *http.Request) (string, string) { return "ip", middleware.ClientIPFrom(r.Context()) })
}

func bffChain(h http.Handler) http.Handler {
	return httpx.Chain(h, middleware.BFFCredential(testSecret), middleware.ClientIP())
}

// AC4: a call without the BFF credential gets 401.
func TestBFFCredentialRefusesACallWithoutTheSecret(t *testing.T) {
	called := false
	h := middleware.BFFCredential(testSecret)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	for name, headers := range map[string][]string{
		"no header":      nil,
		"empty header":   {middleware.HeaderBFFSecret, ""},
		"wrong secret":   {middleware.HeaderBFFSecret, testSecret + "x"},
		"prefix only":    {middleware.HeaderBFFSecret, testSecret[:10]},
		"authorization":  {"Authorization", "Bearer " + testSecret},
		"another header": {"X-Api-Key", testSecret},
	} {
		rec := serve(h, get("/api/app/users", headers...))
		wantError(t, rec, 401, "UnauthorizedError", "UNAUTHORIZED", "")
		if called {
			t.Fatalf("%s: the handler ran", name)
		}
	}
}

func TestBFFCredentialPassesTheRightSecret(t *testing.T) {
	rec := serve(bffChain(clientIPEcho()), get("/x", middleware.HeaderBFFSecret, testSecret))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
}

// ADR 0031 §8: the credential check runs before any other work, so an unknown path without it is 401, not 404.
func TestBFFCredentialRunsBeforeRouting(t *testing.T) {
	router := httpx.NewRouter()
	router.Handle("GET /api/known", ok())
	edge := httpx.Chain(router, middleware.BFFCredential(testSecret))

	wantError(t, serve(edge, get("/api/unknown")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, serve(edge, request(http.MethodPost, "/api/known", "")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	if rec := serve(edge, get("/api/unknown", middleware.HeaderBFFSecret, testSecret)); rec.Code != 404 {
		t.Fatalf("with the secret an unknown path is 404, got %d", rec.Code)
	}
}

func TestBFFCredentialRejectsAnEmptyConfiguredSecret(t *testing.T) {
	// A misconfigured empty secret must not turn the check into "empty header matches".
	h := middleware.BFFCredential("")(ok())
	wantError(t, serve(h, get("/x")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, serve(h, get("/x", middleware.HeaderBFFSecret, "")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
}

// AC8, BR7: the IP in the context is the IP that the BFF sent. A browser X-Forwarded-For is ignored.
func TestClientIPComesFromTheBFFHeaderOnly(t *testing.T) {
	cases := []struct {
		name    string
		headers []string
		want    string
	}{
		{"BFF header", []string{middleware.HeaderClientIP, "203.0.113.9"}, "203.0.113.9"},
		{"BFF header ipv6", []string{middleware.HeaderClientIP, "2001:db8::1"}, "2001:db8::1"},
		// S1-F8: a zone would pass the 45-character column of refresh_tokens.ip and split the rate buckets.
		{"BFF header ipv6 with a zone", []string{middleware.HeaderClientIP, "fe80::1%eth0"}, "fe80::1"},
		{"spoofed X-Forwarded-For alone", []string{"X-Forwarded-For", "1.2.3.4"}, "192.0.2.1"},
		{"spoofed X-Forwarded-For beside the BFF header", []string{"X-Forwarded-For", "1.2.3.4", middleware.HeaderClientIP, "203.0.113.9"}, "203.0.113.9"},
		{"other forwarding headers", []string{"X-Real-IP", "5.6.7.8", "Forwarded", "for=9.9.9.9"}, "192.0.2.1"},
		{"BFF header is not an IP", []string{middleware.HeaderClientIP, "1.2.3.4, 5.6.7.8"}, "192.0.2.1"},
		{"BFF header is junk", []string{middleware.HeaderClientIP, "<script>"}, "192.0.2.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			headers := append([]string{middleware.HeaderBFFSecret, testSecret}, tc.headers...)
			rec := serve(bffChain(clientIPEcho()), get("/x", headers...))
			if rec.Code != 200 {
				t.Fatalf("status = %d", rec.Code)
			}
			data := decode(t, rec)["data"].(map[string]any)
			if data["ip"] != tc.want {
				t.Fatalf("ip = %v, want %v", data["ip"], tc.want)
			}
		})
	}
}

// BR7: the client IP header counts only after the credential check. A chain without it ignores the header.
func TestClientIPIgnoresTheHeaderWithoutTheCredentialCheck(t *testing.T) {
	h := httpx.Chain(clientIPEcho(), middleware.ClientIP())
	rec := serve(h, get("/x", middleware.HeaderClientIP, "203.0.113.9"))
	data := decode(t, rec)["data"].(map[string]any)
	if data["ip"] != "192.0.2.1" {
		t.Fatalf("ip = %v, want the socket address", data["ip"])
	}
}

func TestClientIPFromEmptyContext(t *testing.T) {
	if got := middleware.ClientIPFrom(get("/x").Context()); got != "" {
		t.Fatalf("ip = %q, want empty", got)
	}
}
