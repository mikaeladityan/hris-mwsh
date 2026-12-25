package overtime

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// basePath is the prefix of every route of the module (docs/modules/overtime/api.md). The four self-service routes sit
// under basePath + "/me/" and carry no permission key (N12, BSEC001).
const basePath = "/api/app/overtime"

const (
	// writeBodyLimit is the size limit of a request body. Every body of this module is a few fields (S06).
	writeBodyLimit = 64 << 10
	// writeRatePerMinute is the bucket of the writing routes of one account (S15). The contract lists 429 for them.
	writeRatePerMinute = 60
	writeRateWindow    = time.Minute
)

// Register mounts the routes of the module. Each route chains Authenticate, RequireActive, RequirePerm, the guards and
// limits of the route, and Validate, in this order, so 401 comes before 403, and 403 before 413 and 422 (S01). The four
// /me/orders routes drop RequirePerm only: the handler reads the employee from the token (N12). Every writing route
// refuses an act-as token (x-guards forbid-act-as).
func Register(mux *http.ServeMux, d deps.Deps, svc *Service) {
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	limit := middleware.BodyLimit(writeBodyLimit, "Overtime request body exceeds 64 KiB")
	// One shared bucket for each account. The limiter is off in the test environment.
	rate := middleware.RateLimit(middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "overtime-write", MaxRequests: writeRatePerMinute, Window: writeRateWindow,
		Enabled: d.Config.Env != "test",
	})
	// noPerm is the chain slot of a /me/ route. A read of the own rows needs no key and no guard.
	noPerm := func(next http.Handler) http.Handler { return next }
	// keyed is a writing route with one key: ForbidActAs runs where the permission check runs, before the limits.
	keyed := func(key string) httpx.Middleware {
		perm := middleware.RequirePerm(key)
		return func(next http.Handler) http.Handler { return middleware.ForbidActAs(perm(next)) }
	}

	route("GET "+basePath+"/me/orders", h.listOwnOrders, noPerm)
	route("GET "+basePath+"/me/orders/{id}", h.getOwnOrder, noPerm)
	route("POST "+basePath+"/me/orders/{id}/accept", h.acceptOwnOrder, middleware.ForbidActAs, rate, limit)
	route("POST "+basePath+"/me/orders/{id}/decline", h.declineOwnOrder, middleware.ForbidActAs, rate, limit)

	orderRead := middleware.RequireAnyPerm(rbac.OvertimeOrderCreate, rbac.OvertimeOrderApprove, rbac.OvertimeRead)
	route("GET "+basePath+"/orders", h.listOrders, orderRead)
	route("GET "+basePath+"/orders/{id}", h.getOrder, orderRead)
	route("POST "+basePath+"/orders/preview", h.previewOrder, keyed(rbac.OvertimeOrderCreate), rate, limit)
	route("POST "+basePath+"/orders", h.createOrder, keyed(rbac.OvertimeOrderCreate), rate, limit)
	route("POST "+basePath+"/orders/{id}/cancel", h.cancelOrder, keyed(rbac.OvertimeOrderCreate), rate, limit)
	route("GET "+basePath+"/lookups/employees", h.lookupEmployees, middleware.RequirePerm(rbac.OvertimeOrderCreate))

	realizationRead := middleware.RequireAnyPerm(rbac.OvertimeVerify, rbac.OvertimeRead)
	route("GET "+basePath+"/realizations", h.listRealizations, realizationRead)
	route("GET "+basePath+"/realizations/{id}", h.getRealization, realizationRead)
	route("POST "+basePath+"/realizations/{id}/verifications", h.verifyRealization, keyed(rbac.OvertimeVerify), rate, limit)

	route("GET "+basePath+"/holiday-work", h.listHolidayWork, middleware.RequireAnyPerm(rbac.OvertimeHolidayWorkValidate, rbac.OvertimeRead))
	route("POST "+basePath+"/holiday-work/{id}/decisions", h.decideHolidayWork, keyed(rbac.OvertimeHolidayWorkValidate), rate, limit)
}
