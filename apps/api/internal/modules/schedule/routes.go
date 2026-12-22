package schedule

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/schedule"

// Register mounts the pattern, version, assignment, and lookup routes. Each route chains authenticate,
// requireActive, the permission check, the request validator, and the handler, so 401 comes before 403 and 403
// before 422 (S01). The roster routes are added by the roster track.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := handler{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm, d.Validate}
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.ScheduleRead)
	manage := middleware.RequirePerm(rbac.ScheduleManage)
	route("GET "+basePath+"/patterns", h.listPatterns, read)
	route("POST "+basePath+"/patterns", h.createPattern, manage)
	route("GET "+basePath+"/patterns/{id}", h.getPattern, read)
	route("PATCH "+basePath+"/patterns/{id}", h.updatePattern, manage)
	route("POST "+basePath+"/patterns/{id}/versions", h.createVersion, manage)
	route("PATCH "+basePath+"/patterns/{id}/versions/{version_id}", h.updateVersion, manage)
	route("POST "+basePath+"/patterns/{id}/versions/{version_id}/cancel", h.cancelVersion, manage)
	route("GET "+basePath+"/assignments", h.listAssignments, read)
	route("POST "+basePath+"/assignments", h.createAssignment, manage)
	route("POST "+basePath+"/assignments/{id}/end", h.endAssignment, manage)
	route("POST "+basePath+"/assignments/{id}/cancel", h.cancelAssignment, manage)
	route("GET "+basePath+"/lookups/employees", h.lookupEmployees, manage)
	route("GET "+basePath+"/lookups/pattern-defaults", h.lookupPatternDefaults, manage)
}
