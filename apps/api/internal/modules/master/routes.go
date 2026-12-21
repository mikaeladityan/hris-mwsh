// Package master holds the master lookups of the user module family. Today it has one: the thin
// list of users for a form selector.
package master

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Register mounts the master routes on the mux. The chain of each route is authenticate, requireActive,
// the permission key, the request validator, then the handler, so 401 comes before 403 and 403 before 422.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := &handler{pool: d.Pool}
	mux.Handle("GET /api/app/master/users", httpx.Chain(httpx.Handler(h.listUsers),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterUserRead), d.Validate))
}
