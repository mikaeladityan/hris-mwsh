// Package settings is the Settings feature module (ADR 0036). Layers: routes → handler → service → store.
// This part holds master data (companies, locations, reference lists) and the lookups. The catalog,
// versions, changes, workflows, and templates follow in their own tasks.
package settings

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/settings"

// Register mounts the module routes on the mux. Each route is registered with its method (a pattern
// without a method would answer 405 for a wrong method) and chains, in this order: authenticate,
// requireActive, the permission check, the request validator, and the handler. So 401 comes before 403,
// and 403 before 422 (S01).
func Register(mux *http.ServeMux, d deps.Deps) {
	h := handler{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	// Catalog, versions, history, and scope targets. The catalog and the history have no write route
	// (BR2, BR20): a write method on those paths is answered 405 by the router. The scope rules (ADR 0035,
	// the scope write rule of flow.md) run in the service.
	read := middleware.RequirePerm(rbac.SettingsRead)
	manage := middleware.RequirePerm(rbac.SettingsManage)
	route("GET "+basePath+"/parameters", h.listParameters, read)
	route("GET "+basePath+"/parameters/{key}", h.getParameter, read)
	route("GET "+basePath+"/parameters/{key}/versions", h.listVersions, read)
	route("GET "+basePath+"/parameters/{key}/impact", h.getImpact, manage)
	route("POST "+basePath+"/parameters/{key}/versions", h.createVersion, manage)
	route("PUT "+basePath+"/parameters/{key}/versions/{versionId}", h.correctVersion, manage)
	route("POST "+basePath+"/parameters/{key}/versions/{versionId}/cancel", h.cancelVersion, manage)
	route("GET "+basePath+"/history", h.listHistory, read)
	route("GET "+basePath+"/scope-targets", h.listScopeTargets, read)

	// Master data. Company-bound rows follow the company scope of the actor in the service (ADR 0035).
	// Creating or deleting a company also needs `company:access:all`, which the service checks (BR27).
	masterData := middleware.RequirePerm(rbac.MasterDataManage)
	route("GET "+basePath+"/companies", h.listCompanies, masterData)
	route("POST "+basePath+"/companies", h.createCompany, masterData)
	route("PATCH "+basePath+"/companies/{id}", h.updateCompany, masterData)
	route("DELETE "+basePath+"/companies/{id}", h.deleteCompany, masterData)

	route("GET "+basePath+"/locations", h.listLocations, masterData)
	route("POST "+basePath+"/locations", h.createLocation, masterData)
	route("PATCH "+basePath+"/locations/{id}", h.updateLocation, masterData)
	route("DELETE "+basePath+"/locations/{id}", h.deleteLocation, masterData)

	route("GET "+basePath+"/reference-lists/{kind}/items", h.listReferenceItems, masterData)
	route("POST "+basePath+"/reference-lists/{kind}/items", h.createReferenceItem, masterData)
	route("PATCH "+basePath+"/reference-lists/{kind}/items/{id}", h.updateReferenceItem, masterData)
	route("DELETE "+basePath+"/reference-lists/{kind}/items/{id}", h.deleteReferenceItem, masterData)

	// Lookups (ADR 0036 decision 8, BR32): the one named exception to S01 and BSEC001. These routes need
	// an active session and no permission key. Each is registered directly, so no helper can hide the
	// missing RequirePerm: the chain is authenticate, requireActive, then the request validator.
	// The pattern is a full literal: the BSEC001 exception of scripts/check-security-quality.ts matches it.
	mux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
	mux.Handle("GET /api/app/settings/lookups/locations", httpx.Chain(httpx.Handler(h.lookupLocations),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
	mux.Handle("GET /api/app/settings/lookups/reference-lists/{kind}", httpx.Chain(httpx.Handler(h.lookupReferenceItems),
		d.Guard.Authenticate, d.Guard.RequireActive, d.Validate))
}
