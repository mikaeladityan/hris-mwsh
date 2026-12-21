package activitylog

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Register mounts the routes of the module. Each route chains authenticate → requireActive →
// requirePerm → request validator → handler, so 401 comes before 403 and 403 before 422 (T8).
func Register(mux *http.ServeMux, d deps.Deps) {
	c := newController(d)
	protected := func(perm string, h func(http.ResponseWriter, *http.Request) error) http.Handler {
		return httpx.Chain(httpx.Handler(h), d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(perm), d.Validate)
	}
	mux.Handle("GET /api/app/activity-logs", protected(rbac.ActivityLogRead, c.list))
	mux.Handle("POST /api/app/activity-logs/clean", protected(rbac.ActivityLogClean, c.clean))
	mux.Handle("GET /api/app/activity-logs/clean/{jobId}", protected(rbac.ActivityLogClean, c.cleanStatus))
}
