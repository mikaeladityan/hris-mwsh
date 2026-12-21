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

// withOrigins sets CORS_ORIGINS as the config holds it (config.Load reads the variable, ADR 0031 §9).
func withOrigins(list string) func(*config.Config) {
	return func(c *config.Config) { c.CORSOrigins = list }
}

// ADR 0033: the BFF calls the API from the server and sends no Origin header; the BFF credential
// authenticates the caller. The guard refuses only an Origin that is present and not allowed.
func TestOriginGuardOnRefreshAndLogoutInProduction(t *testing.T) {
	e := newEnv(t, production, withOrigins("https://hris.example, https://admin.example"))

	for _, path := range []string{"/api/auth/refresh", "/api/auth/logout"} {
		t.Run(path, func(t *testing.T) {
			// No Origin and a valid BFF credential: the call passes the guard.
			rec := e.post(path, map[string]string{})
			if path == "/api/auth/refresh" {
				wantError(t, rec, 401, "UnauthorizedError", "", "Refresh token required")
			} else if rec.Code != 200 {
				t.Fatalf("logout without Origin = %d: %s", rec.Code, rec.Body.String())
			}
			// A foreign Origin is refused.
			wantError(t, e.post(path, map[string]string{}, withHeader("Origin", "https://evil.example")), 403, "ForbiddenError", "FORBIDDEN", "Origin not allowed")
			// An allowed Origin passes.
			if rec := e.post(path, map[string]string{}, withHeader("Origin", "https://admin.example")); rec.Code == 403 {
				t.Fatalf("allowed origin refused: %s", rec.Body.String())
			}
			// No BFF credential: the BFF credential middleware refuses first, whatever the Origin.
			wantError(t, e.post(path, map[string]string{}, withHeader("X-BFF-Secret", "")), 401, "UnauthorizedError", "", "BFF credential required")
			wantError(t, e.post(path, map[string]string{}, withHeader("X-BFF-Secret", ""), withHeader("Origin", "https://evil.example")), 401, "UnauthorizedError", "", "BFF credential required")
		})
	}
}

// The guard runs before the validator, so a foreign Origin never reaches the body check.
func TestOriginGuardRunsBeforeTheValidator(t *testing.T) {
	e := newEnv(t, production, withOrigins("https://hris.example"))
	wantError(t, e.post("/api/auth/refresh", map[string]any{"refreshToken": ""}, withHeader("Origin", "https://evil.example")), 403, "ForbiddenError", "", "Origin not allowed")
}

func TestLoginAndMeNeedNoOrigin(t *testing.T) {
	e := newEnv(t, production, withOrigins("https://hris.example"))
	email := e.account("acc")
	data := e.login(email)
	if rec := e.get("/api/auth/me", withBearer(str(t, data, "accessToken"))); rec.Code != 200 {
		t.Fatalf("me = %d", rec.Code)
	}
}

func TestTheRefreshCookieIsSecureInProduction(t *testing.T) {
	e := newEnv(t, production, func(c *config.Config) { c.CookieDomain = "hris.example" })
	email := e.account("acc")

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password})

	c := cookieOf(rec, "REFRESH-TOKEN")
	if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Domain != "hris.example" {
		t.Fatalf("cookie = %+v", c)
	}
}

// BR1: the refresh limiter allows 60 calls per minute per identity, then blocks the identity.
func TestRefreshLimiterAnswers429AfterSixtyCalls(t *testing.T) {
	e := newEnv(t, production, withOrigins("https://hris.example"))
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
