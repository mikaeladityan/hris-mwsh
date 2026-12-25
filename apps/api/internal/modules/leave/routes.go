package leave

import (
	"errors"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// basePath is the prefix of every route of the module (api.md). The two self-service routes sit under
// basePath + "/me/" and carry no permission key (S01, BSEC001, plan N12).
const basePath = "/api/app/leave"

// writeBodyLimit bounds a JSON write body (S06).
const writeBodyLimit = 64 << 10

// Services are the objects that the routes need besides the process dependencies of deps.Deps. internal/app builds them
// (plan T65). The type routes (T40) add their services here.
type Services struct {
	Balances *Balances
}

// validate names the first dependency that is missing. Register panics on this error at start.
func (s Services) validate() error {
	if s.Balances == nil {
		return errors.New("leave: the balance service is missing")
	}
	return nil
}

// Register checks the wiring and mounts the routes of the module. Each route chains Authenticate, RequireActive,
// RequirePerm, the body limit where the route has one, and Validate, in this order, so 401 comes before 403, and 403
// before 413 and 422 (S01). The two /me/ routes drop RequirePerm only: the handler reads the employee from the token.
func Register(mux *http.ServeMux, d deps.Deps, services Services) {
	if err := services.validate(); err != nil {
		panic(err)
	}
	h := handler{balances: services.Balances}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	// The /me/ routes are the S01 exception: exactly these two method and path pairs have no RequirePerm.
	noPerm := func(next http.Handler) http.Handler { return next }
	route("GET "+basePath+"/me/balances", h.myBalances, noPerm)
	route("GET "+basePath+"/me/ledger", h.myLedger, noPerm)

	read := middleware.RequirePerm(rbac.LeaveBalanceRead)
	route("GET "+basePath+"/balances", h.listBalances, read)
	route("GET "+basePath+"/balances/{employee_id}", h.getBalance, read)
	route("GET "+basePath+"/balances/{employee_id}/ledger", h.employeeLedger, read)
	route("GET "+basePath+"/lookups/employees", h.lookupEmployees, read)

	// The adjustment refuses act-as (x-guards forbid-act-as). The guard runs where the permission check would run.
	adjust := func(next http.Handler) http.Handler {
		return middleware.ForbidActAs(middleware.RequirePerm(rbac.LeaveBalanceAdjust)(next))
	}
	limit := middleware.BodyLimit(writeBodyLimit, "Leave request body exceeds 64 KiB")
	route("POST "+basePath+"/balances/{employee_id}/adjustments", h.adjustBalance, adjust, limit)
}
