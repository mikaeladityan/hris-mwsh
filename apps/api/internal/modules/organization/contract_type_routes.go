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
	// Full literals: the route table test of internal/parity reads the constants of one file only.
	route("POST /api/app/organization/contract-types", h.createContractType)
	route("PATCH /api/app/organization/contract-types/{id}", h.updateContractType)
	route("DELETE /api/app/organization/contract-types/{id}", h.deleteContractType)

	// Contract type import (BR27 to BR30): the same key as the manual write; no company rule, a contract type is global.
	// Only the preview takes a file, so only it raises the body cap. The static `import` segment has more segments than
	// `/contract-types/{id}`, so it clashes with none of the three routes above.
	importBody := middleware.BodyLimit(importBodyLimit, "Ukuran berkas impor melebihi batas")
	mux.Handle("GET /api/app/organization/contract-types/import/template", httpx.Chain(httpx.Handler(h.importTemplate),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), d.Validate))
	mux.Handle("POST /api/app/organization/contract-types/import/preview", httpx.Chain(httpx.Handler(h.importPreview),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), importBody, d.Validate))
	mux.Handle("POST /api/app/organization/contract-types/import/execute", httpx.Chain(httpx.Handler(h.importExecute),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), d.Validate))
	mux.Handle("GET /api/app/organization/contract-types/import/status/{import_id}", httpx.Chain(httpx.Handler(h.importStatus),
		d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), d.Validate))

	mux.Handle("GET /api/app/organization/lookups/contract-types", httpx.Chain(httpx.Handler(h.lookupContractTypes),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
}
