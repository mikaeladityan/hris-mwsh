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
	protected := func(h func(http.ResponseWriter, *http.Request) error, perms ...string) http.Handler {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive}
		for _, perm := range perms {
			chain = append(chain, middleware.RequirePerm(perm))
		}
		return httpx.Chain(httpx.Handler(h), append(chain, d.Validate)...)
	}
	mux.Handle("GET /api/app/activity-logs", protected(c.list, rbac.ActivityLogRead))
	// BR-L6: the clean deletes the rows of every company, so it needs company:access:all after its own key.
	mux.Handle("POST /api/app/activity-logs/clean", protected(c.clean, rbac.ActivityLogClean, rbac.CompanyAccessAll))
	mux.Handle("GET /api/app/activity-logs/clean/{jobId}", protected(c.cleanStatus, rbac.ActivityLogClean, rbac.CompanyAccessAll))
}
