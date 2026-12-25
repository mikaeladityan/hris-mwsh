package leave

import (
	"errors"
	"net"
	"net/http"
	"time"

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

// The limit of an adjustment upload preview or execute per account and per client IP (S15): a preview reads and checks a
// whole file, so a script that uploads in a loop gets 429. The numbers equal those of the schedule import. The tests run
// with the environment "test", which turns the limiter off.
const (
	importRateMax    = 20
	importRateWindow = 5 * time.Minute
	importIPRateMax  = 60
)

// Services are the objects that the routes need besides the process dependencies of deps.Deps. internal/app builds them
// (plan T65).
type Services struct {
	Balances     *Balances
	Types        *TypeAdmin
	Importer     *AdjustImporter
	ImportRunner *AdjustImportRunner
}

// validate names the first dependency that is missing. Register panics on this error at start.
func (s Services) validate() error {
	switch {
	case s.Balances == nil:
		return errors.New("leave: the balance service is missing")
	case s.Types == nil:
		return errors.New("leave: the type service is missing")
	case s.Importer == nil:
		return errors.New("leave: the adjustment importer is missing")
	case s.ImportRunner == nil:
		return errors.New("leave: the adjustment import runner is missing")
	}
	return nil
}

// writeGuard refuses an act-as session first, then checks the key (guard `forbid-act-as`). An act-as session gets 403
// ACT_AS_BLOCKED whatever its keys are: this is the order of every other module, and the runtime guard walk of
// internal/parity (TestGuards) sends an act-as token that holds no key (plan T65, found when the module mounted).
func writeGuard(perm string) httpx.Middleware {
	require := middleware.RequirePerm(perm)
	return func(next http.Handler) http.Handler { return middleware.ForbidActAs(require(next)) }
}

// typeWriteGuard guards the four type writes. The all-company access (data rule 9) is checked in the service.
// adjustImportGuard guards the preview and the execute of the adjustment upload.
var (
	typeWriteGuard    = writeGuard(rbac.MasterDataManage)
	adjustImportGuard = writeGuard(rbac.LeaveBalanceAdjust)
)

// clientIdentity is the bucket of the per-IP limiter: the client IP that the BFF middleware stored, else the socket
// address. It never reads the account, so many accounts on one IP share the bucket.
func clientIdentity(r *http.Request) (string, bool) {
	if ip := middleware.ClientIPFrom(r.Context()); ip != "" {
		return "ip:" + ip, true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "ip:" + host, true
}

// importLimiters are the account limiter and the client IP limiter of one route. Each route has its own namespace, so a
// preview never uses the budget of an execute.
func importLimiters(d deps.Deps, namespace string) []httpx.Middleware {
	account := middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: namespace,
		MaxRequests: importRateMax, Window: importRateWindow, BlockDuration: importRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
	ip := account
	ip.Namespace, ip.MaxRequests, ip.Identify = namespace+"-ip", importIPRateMax, clientIdentity
	return []httpx.Middleware{middleware.RateLimit(account), middleware.RateLimit(ip)}
}

// Register checks the wiring and mounts the routes of the module. Each route chains Authenticate, RequireActive,
// RequirePerm, the body limit where the route has one, and Validate, in this order, so 401 comes before 403, and 403
// before 413 and 422 (S01). The two /me/ routes drop RequirePerm only: the handler reads the employee from the token.
func Register(mux *http.ServeMux, d deps.Deps, services Services) {
	if err := services.validate(); err != nil {
		panic(err)
	}
	h := handler{balances: services.Balances, types: services.Types, importer: services.Importer, runner: services.ImportRunner}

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

	// The adjustment upload (BR16 to BR18). The key is the adjust key. The history and the status show the own runs only.
	// Preview and execute refuse act-as and have a limiter (S15). Only the preview takes a file, so only it raises the cap.
	importAdjust := middleware.RequirePerm(rbac.LeaveBalanceAdjust)
	route("GET "+basePath+"/adjustment-imports", h.importHistory, importAdjust)
	route("GET "+basePath+"/adjustment-imports/template", h.importTemplate, importAdjust)
	route("GET "+basePath+"/adjustment-imports/{import_id}/status", h.importStatus, importAdjust)
	route("POST "+basePath+"/adjustment-imports/preview", h.importPreview, adjustImportGuard, append(importLimiters(d, "leave-import-preview"),
		middleware.BodyLimit(importBodyLimit, "Ukuran berkas impor melebihi batas"), requireMultipart)...)
	route("POST "+basePath+"/adjustment-imports/execute", h.importExecute, adjustImportGuard, append(importLimiters(d, "leave-import-execute"), limit)...)

	// The leave types of Data Master (BR11, BR12). Every route needs `master-data:manage`, not a leave key. The four
	// writes also refuse act-as, and the service refuses a token without the access to all companies.
	manage := middleware.RequirePerm(rbac.MasterDataManage)
	route("GET "+basePath+"/types", h.listTypes, manage)
	route("GET "+basePath+"/types/{id}", h.getType, manage)
	route("POST "+basePath+"/types", h.createType, typeWriteGuard, limit)
	route("PATCH "+basePath+"/types/{id}", h.updateType, typeWriteGuard, limit)
	route("POST "+basePath+"/types/{id}/activate", h.activateType, typeWriteGuard, limit)
	route("POST "+basePath+"/types/{id}/deactivate", h.deactivateType, typeWriteGuard, limit)
}
