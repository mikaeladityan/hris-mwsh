// Package rbac is the RBAC module: Division, Position, Role, and account assignment
// (ADR 0031 §2). Layers: routes → handler → service → store.
package rbac

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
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
	h := handler{svc: NewService(d.Pool, d.Logger)}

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
	route("POST "+basePath+"/divisions", h.createDivision, divisionManage)
	route("PATCH "+basePath+"/divisions/{id}", h.updateDivision, divisionManage)
	route("PATCH "+basePath+"/divisions/{id}/visibility", h.changeDivisionVisibility, divisionManage)
	route("DELETE "+basePath+"/divisions/{id}/hard", h.hardDeleteDivision, divisionManage)

	// Position. The Role form creates a Position inline, so role:manage may create (spec §8).
	positionManage := middleware.RequirePerm(rbac.SystemPositionManage)
	route("GET "+basePath+"/positions", h.listPositions, read)
	route("POST "+basePath+"/positions", h.createPosition, middleware.RequireAnyPerm(rbac.SystemPositionManage, rbac.SystemRoleManage))
	route("PUT "+basePath+"/positions/order", h.reorderPositions, positionManage, limit)
	route("PATCH "+basePath+"/positions/{id}", h.updatePosition, positionManage)
	route("DELETE "+basePath+"/positions/{id}", h.deletePosition, positionManage)

	// Role.
	roleManage := middleware.RequirePerm(rbac.SystemRoleManage)
	route("GET "+basePath+"/roles", h.listRoles, read)
	route("GET "+basePath+"/roles/{id}", h.getRole, read)
	route("POST "+basePath+"/roles", h.createRole, roleManage)
	route("PUT "+basePath+"/roles/{id}/permissions", h.updateRolePermissions, roleManage, limit)
	route("DELETE "+basePath+"/roles/{id}", h.deleteRole, roleManage)

	route("GET "+basePath+"/permissions", h.listPermissions, read)

	// Account data needs account:assign; the RBAC read keys are not enough (spec §7).
	accountAssign := middleware.RequirePerm(rbac.SystemAccountAssign)
	route("GET "+basePath+"/accounts", h.listAccounts, accountAssign)
	route("PATCH "+basePath+"/accounts/{id}/role", h.assignAccountRole, accountAssign)
	// Company access list (ADR 0035 §2): same key as the Role assignment (D2).
	route("GET "+basePath+"/accounts/{id}/companies", h.getAccountCompanies, accountAssign)
	route("PUT "+basePath+"/accounts/{id}/companies", h.replaceAccountCompanies, accountAssign, limit)
}
