// Package auth is the sign-in module: login, refresh rotation with reuse detection, logout, the
// session bootstrap (`/api/auth/me`), and the refresh-token cleanup job.
package auth

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// defaultCORSOrigins is the default of CORS_ORIGINS in the TypeScript API.
const defaultCORSOrigins = "http://localhost:3001,http://localhost:3002"

// Register mounts the auth routes on mux. Every route is public except /me, which needs a valid access
// token and runs no active-account check (the operation says so: x-permission "-"). Refresh and logout
// run the origin guard (x-guards: origin).
//
// Chain per route: [body limit, rate limit, origin guard,] authenticate, validator, handler. The
// validator never runs before the 401 of authenticate or the 403 of the origin guard.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := &handler{svc: newService(d), cfg: d.Config, cookieDomain: os.Getenv("COOKIE_DOMAIN")}
	origin := originGuard(d.Config.Env, allowedOrigins())
	sessionBody := middleware.BodyLimit(maxSessionBody, "Auth request body exceeds 16 KiB")
	refreshLimit := middleware.RateLimit(middleware.RateLimitOptions{
		Redis:          d.Redis,
		Tokens:         d.Tokens,
		Namespace:      "auth-refresh",
		MaxRequests:    60,
		Window:         time.Minute,
		BlockDuration:  120 * time.Second,
		Enabled:        d.Config.Env != "test",
		EnableBlocking: d.Config.IsProduction(),
		EnableLogging:  d.Config.IsProduction(),
		Identify:       h.refreshIdentity,
	})

	mux.Handle("POST /api/auth/login", httpx.Chain(httpx.Handler(h.login), d.Validate))
	mux.Handle("POST /api/auth/refresh", httpx.Chain(httpx.Handler(h.refresh), sessionBody, refreshLimit, origin, d.Validate))
	mux.Handle("POST /api/auth/logout", httpx.Chain(httpx.Handler(h.logout), sessionBody, origin, d.Validate))
	mux.Handle("GET /api/auth/me", httpx.Chain(httpx.Handler(h.me), d.Guard.Authenticate, d.Validate))
}

func allowedOrigins() []string {
	raw := os.Getenv("CORS_ORIGINS")
	if raw == "" {
		raw = defaultCORSOrigins
	}
	var out []string
	for _, o := range strings.Split(raw, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// originGuard refuses a request whose Origin header is present and not allowed (x-guards: origin).
// A missing Origin passes: the BFF calls the API from the server and sends none, and the BFF
// credential middleware, which runs first, authenticates the caller (ADR 0033, BR3, BR5).
// Development and test pass.
func originGuard(env string, allowed []string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			if env == "development" || env == "test" {
				next.ServeHTTP(w, r)
				return nil
			}
			origin := r.Header.Get("Origin")
			if origin != "" && !slices.Contains(allowed, origin) {
				return httpx.Forbidden("Origin not allowed", "")
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}
