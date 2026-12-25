// Package user is the user management module: list, read, create, and change a user, plus the
// act-as grant of a user (BR1 of the plan: same routes, codes, and envelope as the TypeScript API).
package user

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// linkBodyLimit caps the body of an issue at 64 KiB: the body holds one id (S06).
const linkBodyLimit = 64 * 1024

// Register mounts the user routes on the mux. The chain of each route is authenticate, requireActive, the
// permission key, the extra guards of the operation, the request validator, then the handler, so 401 comes
// before 403 and 403 before 422 (T8).
func Register(mux *http.ServeMux, d deps.Deps) {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	zone, err := time.LoadLocation(d.Config.BusinessTimeZone)
	if err != nil {
		zone = time.UTC
	}
	writer := activity.New(d.Pool, d.Logger)
	h := &handler{
		pool: d.Pool, activity: writer,
		links: &linkService{
			pool: d.Pool, activity: writer, links: accountlink.New(), limiter: accountlink.NewLimiter(d.Redis),
			reader: settings.NewReader(), pusher: d.Pusher, now: d.Now,
		},
		policy: hrsettings.NewPolicy(settings.NewReader()), now: now, zone: zone,
	}
	route := func(pattern, perm string, fn func(http.ResponseWriter, *http.Request) error, guards ...httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(perm)}
		chain = append(chain, guards...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	route("GET /api/app/users", rbac.UserRead, h.list)
	route("GET /api/app/users/role-options", rbac.UserRead, h.listRoleOptions)
	route("GET /api/app/users/{id}", rbac.UserRead, h.get)
	route("POST /api/app/users", rbac.UserCreate, h.create)
	route("PATCH /api/app/users/{id}/profile", rbac.UserUpdate, h.updateProfile)
	route("PATCH /api/app/users/{id}/role", rbac.UserUpdate, h.changeRole)
	route("PATCH /api/app/users/{id}/status", rbac.UserUpdate, h.changeStatus)
	// x-guards: forbid-act-as. An act-as token carries the permissions of the target, so the guard runs before the
	// permission check and answers ACT_AS_BLOCKED (BR59).
	mux.Handle("POST /api/app/users/{id}/username", httpx.Chain(httpx.Handler(h.setUsername),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.ForbidActAs, middleware.RequirePerm(rbac.UserUpdate), d.Validate))
	route("DELETE /api/app/users/{id}/hard", rbac.UserDelete, h.hardDelete)

	// The account link routes refuse act-as (x-guards: forbid-act-as), before the permission check. They need
	// `user:update`, never `user:create` (UA-BR2). The issue answer holds a token (AA-AB8). The route
	// `POST /users/{id}/reset-password` is retired (UA-AC2): it has no pattern, so the mux answers 404.
	noActAs := func(perm string) httpx.Middleware {
		check := middleware.RequirePerm(perm)
		return func(next http.Handler) http.Handler { return middleware.ForbidActAs(check(next)) }
	}
	linkRoute := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, guards ...httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, noActAs(rbac.UserUpdate)}
		chain = append(chain, guards...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}
	linkRoute("POST /api/app/users/{id}/access-link", h.issueAccessLink, middleware.BodyLimit(linkBodyLimit, "Account link body exceeds 64 KiB"))
	linkRoute("DELETE /api/app/users/{id}/access-link", h.voidAccessLink)

	// BR1 of act-as: a system account only (x-guards: system-only), on top of the user keys.
	route("GET /api/app/users/{id}/act-as-grant", rbac.UserRead, h.getGrant, middleware.RequireSystem)
	route("PUT /api/app/users/{id}/act-as-grant", rbac.UserUpdate, h.setGrant, middleware.RequireSystem)
	route("DELETE /api/app/users/{id}/act-as-grant", rbac.UserUpdate, h.revokeGrant, middleware.RequireSystem)
}
