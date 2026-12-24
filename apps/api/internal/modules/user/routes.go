// Package user is the user management module: list, read, create, and change a user, plus the
// act-as grant of a user (BR1 of the plan: same routes, codes, and envelope as the TypeScript API).
package user

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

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
	h := &handler{
		pool: d.Pool, activity: activity.New(d.Pool, d.Logger),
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
	route("POST /api/app/users/{id}/reset-password", rbac.UserUpdate, h.resetPassword)
	// x-guards: forbid-act-as. An act-as token carries the permissions of the target, so the guard runs before the
	// permission check and answers ACT_AS_BLOCKED (BR59).
	mux.Handle("POST /api/app/users/{id}/username", httpx.Chain(httpx.Handler(h.setUsername),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.ForbidActAs, middleware.RequirePerm(rbac.UserUpdate), d.Validate))
	route("DELETE /api/app/users/{id}/hard", rbac.UserDelete, h.hardDelete)

	// BR1 of act-as: a system account only (x-guards: system-only), on top of the user keys.
	route("GET /api/app/users/{id}/act-as-grant", rbac.UserRead, h.getGrant, middleware.RequireSystem)
	route("PUT /api/app/users/{id}/act-as-grant", rbac.UserUpdate, h.setGrant, middleware.RequireSystem)
	route("DELETE /api/app/users/{id}/act-as-grant", rbac.UserUpdate, h.revokeGrant, middleware.RequireSystem)
}
