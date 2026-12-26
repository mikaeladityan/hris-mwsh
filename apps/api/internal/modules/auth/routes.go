// Package auth is the sign-in module: login, refresh rotation with reuse detection, logout, the
// session bootstrap (`/api/auth/me`), and the refresh-token cleanup job.
package auth

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// Register mounts the auth routes on mux. Every route is public except /me, which needs a valid access
// token and runs no active-account check (the operation says so: x-permission "-"). Refresh and logout
// run the origin guard (x-guards: origin).
//
// Chain per route: [body limit, rate limit, origin guard,] authenticate, validator, handler. The
// validator never runs before the 401 of authenticate or the 403 of the origin guard.
func Register(mux *http.ServeMux, d deps.Deps) {
	register(mux, d, platformauth.VerifyPassword)
}

// register is Register with the password check of the login service given. A test passes a counting check (AC89).
func register(mux *http.ServeMux, d deps.Deps, verify passwordVerifier) {
	registerWith(mux, d, verify, accountlink.New())
}

// registerWith is register with the account link writer given. A test passes one with a fixed clock (AA-AC7).
func registerWith(mux *http.ServeMux, d deps.Deps, verify passwordVerifier, links *accountlink.Links) {
	registerAll(mux, d, verify, links, nil)
}

// registerAll is registerWith with the decision clock of the refresh given. A nil clock keeps the Postgres clock.
func registerAll(mux *http.ServeMux, d deps.Deps, verify passwordVerifier, links *accountlink.Links, decide func(context.Context, devicesession.DBTX) (time.Time, error)) *service {
	svc := newService(d)
	svc.verify = verify
	svc.links = links
	if decide != nil {
		svc.decide = decide
	}
	h := &handler{svc: svc, cfg: d.Config, cookieDomain: d.Config.CookieDomain}
	origin := originGuard(d.Config.Env, d.Config.AllowedOrigins())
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
	// The redeem is public. Chain: body limit, the IP limiter (429, or 503 with Redis down, before any read), the
	// validator (shape), then the handler (AA-BR6). The route has no Authenticate and no permission.
	mux.Handle("POST /api/auth/link/redeem", httpx.Chain(httpx.Handler(h.redeemLink), sessionBody, linkRedeemLimit(svc.limiter), d.Validate))
	mux.Handle("GET /api/auth/me", httpx.Chain(httpx.Handler(h.me), d.Guard.Authenticate, d.Validate))
	return svc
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
