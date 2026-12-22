package organization

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// registerContractTypeRoutes mounts the contract type routes (BR16, BR24). A write needs `master-data:manage`. The
// lookup needs an active session and no key, as the Settings lookups do (S01 exception, BR24). There is no
// `GET /contract-types`: the lookup serves every read (AC43).
func registerContractTypeRoutes(mux *http.ServeMux, d deps.Deps, h handler) {
	manage := middleware.RequirePerm(rbac.MasterDataManage)
	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error) {
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), d.Guard.Authenticate, d.Guard.RequireActive, manage, d.Validate))
	}
	route("POST "+basePath+"/contract-types", h.createContractType)
	route("PATCH "+basePath+"/contract-types/{id}", h.updateContractType)
	route("DELETE "+basePath+"/contract-types/{id}", h.deleteContractType)

	mux.Handle("GET /api/app/organization/lookups/contract-types", httpx.Chain(httpx.Handler(h.lookupContractTypes),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
}
