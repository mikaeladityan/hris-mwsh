package auth_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
)

// The origin guard of POST /api/auth/refresh and POST /api/auth/logout (src/middleware/origin.ts): outside
// development and test the Origin header must be one of CORS_ORIGINS. The refresh limiter (60 calls per
// minute, 120 s block in production) and the cookie flags of production are part of the same route set.

func production(c *config.Config) { c.Env = "production" }

func TestOriginGuardOnRefreshAndLogoutInProduction(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "https://hris.example, https://admin.example")
	e := newEnv(t, production)

	for _, path := range []string{"/api/auth/refresh", "/api/auth/logout"} {
		t.Run(path, func(t *testing.T) {
			wantError(t, e.post(path, map[string]string{}), 403, "ForbiddenError", "FORBIDDEN", "Origin header required")
			wantError(t, e.post(path, map[string]string{}, withHeader("Origin", "https://evil.example")), 403, "ForbiddenError", "FORBIDDEN", "Origin not allowed")
			// An allowed origin passes the guard; the handler then answers for the missing token.
			rec := e.post(path, map[string]string{}, withHeader("Origin", "https://admin.example"))
			if path == "/api/auth/refresh" {
				wantError(t, rec, 401, "UnauthorizedError", "", "Refresh token required")
			} else if rec.Code != 200 {
				t.Fatalf("logout with an allowed origin = %d", rec.Code)
			}
		})
	}
}

// The guard runs after the rate limit and before the body check, so a bad Origin never reaches the validator.
func TestOriginGuardRunsBeforeTheValidator(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "https://hris.example")
	e := newEnv(t, production)
	wantError(t, e.post("/api/auth/refresh", map[string]any{"refreshToken": ""}), 403, "ForbiddenError", "", "Origin header required")
}

func TestLoginAndMeNeedNoOrigin(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "https://hris.example")
	e := newEnv(t, production)
	email := e.account("acc")
	data := e.login(email)
	if rec := e.get("/api/auth/me", withBearer(str(t, data, "accessToken"))); rec.Code != 200 {
		t.Fatalf("me = %d", rec.Code)
	}
}

func TestTheRefreshCookieIsSecureInProduction(t *testing.T) {
	t.Setenv("COOKIE_DOMAIN", "hris.example")
	e := newEnv(t, production)
	email := e.account("acc")

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password})

	c := cookieOf(rec, "REFRESH-TOKEN")
	if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Domain != "hris.example" {
		t.Fatalf("cookie = %+v", c)
	}
}

// BR1: the refresh limiter allows 60 calls per minute per identity, then blocks the identity.
func TestRefreshLimiterAnswers429AfterSixtyCalls(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "https://hris.example")
	e := newEnv(t, production)
	origin := withHeader("Origin", "https://hris.example")

	for i := range 60 {
		if rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": "v3.local.garbage"}, origin); rec.Code != 401 {
			t.Fatalf("call %d = %d, want 401", i+1, rec.Code)
		}
	}

	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": "v3.local.garbage"}, origin)
	wantError(t, rec, 429, "AppError", "RATE_LIMIT_EXCEEDED", "")
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After header")
	}
	// The block holds for another identity? No: another client IP has its own bucket.
	other := e.post("/api/auth/refresh", map[string]string{"refreshToken": "v3.local.garbage"}, origin, withIP("203.0.113.77"))
	if other.Code != 401 {
		t.Fatalf("another IP = %d, want 401", other.Code)
	}
}

// A body over 16 KiB is refused before it is read (PayloadTooLargeError).
func TestRefreshAndLogoutRefuseABodyOver16KiB(t *testing.T) {
	e := newEnv(t)
	big := map[string]string{"refreshToken": string(make([]byte, 17*1024))}
	for _, path := range []string{"/api/auth/refresh", "/api/auth/logout"} {
		wantError(t, e.post(path, big), 413, "PayloadTooLargeError", "", "")
	}
}
