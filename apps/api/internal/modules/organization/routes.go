package organization

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/organization"

// Register mounts the module routes on the mux. Each route is registered with its method and chains, in this
// order: authenticate, requireActive, the permission check, the request validator, and the handler. So 401 comes
// before 403, and 403 before 422 (S01). policy reads the Settings values of an assignment write (BR25).
//
// There is no edit route for an assignment or a contract (BR8, BR20, AC10): a PATCH or PUT on these paths is
// answered by the router.
func Register(mux *http.ServeMux, d deps.Deps, policy Policy) {
	h := handler{svc: NewService(d.Pool, d.Logger, policy, d.Now, d.Config.BusinessTimeZone).WithJobs(d.Jobs)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm, d.Validate}
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.EmployeeRead)
	manage := middleware.RequirePerm(rbac.EmployeeManage)
	route("GET "+basePath+"/employees/{id}/assignments", h.listAssignments, read)
	route("POST "+basePath+"/employees/{id}/assignments", h.createAssignment, manage)
	route("POST "+basePath+"/assignments/{id}/cancel", h.cancelAssignment, manage)
	route("GET "+basePath+"/employees/{id}/contracts", h.listContracts, read)
	route("POST "+basePath+"/employees/{id}/contracts", h.createContract, manage)
	route("POST "+basePath+"/contracts/{id}/cancel", h.cancelContract, manage)
	route("GET "+basePath+"/contracts/expiring", h.listExpiringContracts, read)
	registerContractTypeRoutes(mux, d, h)

	// The two lookups of BR24 need an active session and no key (S01 exception, as the contract type lookup). Each
	// pattern is a full literal, so the scanner of BSEC001 checks its chain.
	mux.Handle("GET /api/app/organization/lookups/divisions", httpx.Chain(httpx.Handler(h.lookupDivisions),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
	mux.Handle("GET /api/app/organization/lookups/positions", httpx.Chain(httpx.Handler(h.lookupPositions),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
}
