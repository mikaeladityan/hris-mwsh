package employee

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/employee"

// editBodyLimit caps the body of an edit at 64 KiB.
const editBodyLimit = 64 * 1024

// Register mounts the module routes on the mux. Each route has its method and chains, in this order:
// authenticate, requireActive, the permission check, the request validator, and the handler. So 401 comes
// before 403, and 403 before 422 (S01).
func Register(mux *http.ServeMux, d deps.Deps) {
	svc := newServiceFromDeps(d)
	h := handler{svc: svc}

	route := routeFunc(func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	})

	read := middleware.RequirePerm(rbac.EmployeeRead)
	manage := middleware.RequirePerm(rbac.EmployeeManage)
	route("GET "+basePath+"/form-config", h.getFormConfig, manage)
	route("GET "+basePath+"/employees", h.list, read)
	route("POST "+basePath+"/employees", h.create, manage)
	// The fixed path wins over /employees/{id} in the Go mux. It feeds "Pilih semua hasil filter" (AA-AC19).
	route("GET "+basePath+"/employees/selection", h.selection, manage)
	route("GET "+basePath+"/employees/{id}", h.get, read)
	// A body limit of 64 KiB: the edit has six short fields (S06).
	route("PATCH "+basePath+"/employees/{id}", h.update, manage, middleware.BodyLimit(editBodyLimit, "Employee edit body exceeds 64 KiB"))
	route("GET "+basePath+"/employees/{id}/status-history", h.statusHistory, read)

	// A state change refuses act-as (x-guards: forbid-act-as). ForbidActAs runs before the permission check: an
	// act-as token carries the permissions of the target account, which may lack the key, and the guard must
	// answer ACT_AS_BLOCKED first. The key is its own, so `employee:manage` alone cannot move a state (S14).
	statusChange := middleware.RequirePerm(rbac.EmployeeStatusChange)
	noActAs := func(perm httpx.Middleware) httpx.Middleware {
		return func(next http.Handler) http.Handler { return middleware.ForbidActAs(perm(next)) }
	}
	route("POST "+basePath+"/employees/{id}/status", h.changeStatus, noActAs(statusChange),
		middleware.BodyLimit(editBodyLimit, "Employee status body exceeds 64 KiB"))
	// The reveal needs its own key (BR44). The email set refuses act-as and needs employee:manage (BR56).
	route("GET "+basePath+"/employees/{id}/sensitive", h.getSensitive, middleware.RequirePerm(rbac.EmployeeSensitiveRead))
	route("POST "+basePath+"/employees/{id}/account/email", h.setAccountEmail, noActAs(manage),
		middleware.BodyLimit(editBodyLimit, "Account email body exceeds 64 KiB"))

	// The re-enable of an account that the password deadline disabled: no body, refuses act-as (BR39).
	route("POST "+basePath+"/employees/{id}/account/reactivate", h.reactivateAccount, noActAs(manage))

	// The account link routes refuse act-as (x-guards: forbid-act-as). The issue answer holds a token (AA-AB8).
	route("POST "+basePath+"/employees/{id}/account-link", h.issueAccountLink, noActAs(manage),
		middleware.BodyLimit(editBodyLimit, "Account link body exceeds 64 KiB"))
	route("DELETE "+basePath+"/employees/{id}/account-link", h.voidAccountLink, noActAs(manage))
	// The bulk answer holds tokens (AA-AB8); the Go API has no request body logger, so no log exception list exists.
	route("POST "+basePath+"/account-links/bulk", h.bulkAccountLinks, noActAs(manage),
		middleware.BodyLimit(editBodyLimit, "Account link bulk body exceeds 64 KiB"))
	route("POST "+basePath+"/account-links/preview", h.previewAccountLinks, noActAs(manage),
		middleware.BodyLimit(editBodyLimit, "Account link preview body exceeds 64 KiB"))

	registerImportRoutes(route, h)
}
