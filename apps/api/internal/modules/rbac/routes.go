// Package rbac is the RBAC module: Division, Position, Role, and account assignment
// (ADR 0031 §2). Layers: routes → handler → service → store.
package rbac

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// rbacReadKeys: spec §8. Any RBAC key opens the RBAC read endpoints. These responses hold no Account
// data; the Account list has its own key.
var rbacReadKeys = []string{
	rbac.SystemDivisionManage,
	rbac.SystemPositionManage,
	rbac.SystemRoleManage,
	rbac.SystemAccountAssign,
}

// rbacBodyLimit caps the RBAC array bodies (Role permissions, Position order) at 64 KiB.
const (
	rbacBodyLimit        = 64 * 1024
	rbacBodyLimitMessage = "RBAC request body exceeds 64 KiB"
)

const basePath = "/api/app/rbac"

// Register mounts the module routes on the mux. Each route is registered with its method (a pattern
// without a method would answer 405 for a wrong method) and chains, in this order: authenticate,
// requireActive, the permission check, the body limit where the operation has one, the request
// validator, and the handler. So 401 comes before 403, and 403 before 413 and 422.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := handler{svc: NewService(d.Pool, d.Logger, hrsettings.NewPolicy(settings.NewReader()), d.Now, businessZone(d)).WithJobs(d.Jobs)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}
	read := middleware.RequireAnyPerm(rbacReadKeys...)
	limit := middleware.BodyLimit(rbacBodyLimit, rbacBodyLimitMessage)

	// Division. "/tree" is a more specific pattern than "/{id}", so it needs no registration order.
	route("GET "+basePath+"/divisions", h.listDivisions, read)
	route("GET "+basePath+"/divisions/tree", h.divisionTree, read)
	route("GET "+basePath+"/divisions/{id}", h.getDivision, read)
	divisionManage := middleware.RequirePerm(rbac.SystemDivisionManage)
	// BR-R4: a write of Division, Position, Role, or Role permissions changes a global value, so it needs
	// company:access:all after the manage key. The chain stays Authenticate, RequireActive, RequirePerm,
	// RequirePerm, Validate. Assign and the company access list keep their own key (AC-R7).
	allCompanies := middleware.RequirePerm(rbac.CompanyAccessAll)
	route("POST "+basePath+"/divisions", h.createDivision, divisionManage, allCompanies)
	route("PATCH "+basePath+"/divisions/{id}", h.updateDivision, divisionManage, allCompanies)
	route("PATCH "+basePath+"/divisions/{id}/visibility", h.changeDivisionVisibility, divisionManage, allCompanies)
	route("DELETE "+basePath+"/divisions/{id}/hard", h.hardDeleteDivision, divisionManage, allCompanies)

	// Position. The Role form creates a Position inline, so role:manage may create (spec §8).
	positionManage := middleware.RequirePerm(rbac.SystemPositionManage)
	route("GET "+basePath+"/positions", h.listPositions, read)
	route("POST "+basePath+"/positions", h.createPosition, middleware.RequireAnyPerm(rbac.SystemPositionManage, rbac.SystemRoleManage), allCompanies)
	route("PUT "+basePath+"/positions/order", h.reorderPositions, positionManage, allCompanies, limit)
	route("PATCH "+basePath+"/positions/{id}", h.updatePosition, positionManage, allCompanies)
	route("DELETE "+basePath+"/positions/{id}", h.deletePosition, positionManage, allCompanies)

	// Import of divisions and positions (BR9 to BR12, AC17). Each list needs its own manage key and then
	// `company:access:all`, like its manual write: a division key does not open the position routes, and the reverse.
	// Only the preview takes a file, so only it raises the body cap. The static `import` segment has more segments than
	// `/divisions/{id}` and `/positions/{id}`, and the methods differ from the `PATCH` and `DELETE` of those routes.
	importBody := middleware.BodyLimit(importBodyLimit, "Ukuran berkas impor melebihi batas")
	route("GET "+basePath+"/divisions/import/template", h.importTemplate(importDivisions), divisionManage, allCompanies)
	route("POST "+basePath+"/divisions/import/preview", h.importPreview(importDivisions), divisionManage, allCompanies, importBody)
	route("POST "+basePath+"/divisions/import/execute", h.importExecute(importDivisions), divisionManage, allCompanies)
	route("GET "+basePath+"/divisions/import/status/{import_id}", h.importStatus(importDivisions), divisionManage, allCompanies)
	route("GET "+basePath+"/positions/import/template", h.importTemplate(importPositions), positionManage, allCompanies)
	route("POST "+basePath+"/positions/import/preview", h.importPreview(importPositions), positionManage, allCompanies, importBody)
	route("POST "+basePath+"/positions/import/execute", h.importExecute(importPositions), positionManage, allCompanies)
	route("GET "+basePath+"/positions/import/status/{import_id}", h.importStatus(importPositions), positionManage, allCompanies)

	// Role.
	roleManage := middleware.RequirePerm(rbac.SystemRoleManage)
	route("GET "+basePath+"/roles", h.listRoles, read)
	route("GET "+basePath+"/roles/{id}", h.getRole, read)
	route("POST "+basePath+"/roles", h.createRole, roleManage, allCompanies)
	route("PUT "+basePath+"/roles/{id}/permissions", h.updateRolePermissions, roleManage, allCompanies, limit)
	route("DELETE "+basePath+"/roles/{id}", h.deleteRole, roleManage, allCompanies)

	route("GET "+basePath+"/permissions", h.listPermissions, read)

	// Account data needs account:assign; the RBAC read keys are not enough (spec §7).
	accountAssign := middleware.RequirePerm(rbac.SystemAccountAssign)
	route("GET "+basePath+"/accounts", h.listAccounts, accountAssign)
	route("PATCH "+basePath+"/accounts/{id}/role", h.assignAccountRole, accountAssign)
	// Company access list (ADR 0035 §2): same key as the Role assignment (D2).
	route("GET "+basePath+"/accounts/{id}/companies", h.getAccountCompanies, accountAssign)
	route("PUT "+basePath+"/accounts/{id}/companies", h.replaceAccountCompanies, accountAssign, limit)
}
