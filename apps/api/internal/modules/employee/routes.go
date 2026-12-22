package employee

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const basePath = "/api/app/employee"

// Register mounts the module routes on the mux. Each route has its method and chains, in this order:
// authenticate, requireActive, the permission check, the request validator, and the handler. So 401 comes
// before 403, and 403 before 422 (S01).
func Register(mux *http.ServeMux, d deps.Deps) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.NewAccountDefaultPassword, hrsettings.NewPolicy(settings.NewReader()))
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	manage := middleware.RequirePerm(rbac.EmployeeManage)
	route("GET "+basePath+"/form-config", h.getFormConfig, manage)
	route("POST "+basePath+"/employees", h.create, manage)
}
