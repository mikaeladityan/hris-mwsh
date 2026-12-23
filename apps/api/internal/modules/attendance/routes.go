package attendance

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// basePath is the prefix of every route of the module (api.md). The self-service routes sit under
// basePath + "/me/" and carry no permission key (A13, BSEC001).
const basePath = "/api/app/attendance"

// Register checks the wiring and mounts the routes of the module. A missing dependency panics at start: a module that
// serves a punch without its privacy reader or its readers must not run (D8).
//
// Each route chains Authenticate, RequireActive, RequirePerm, the body limit where the route has one, and Validate, in
// this order, so 401 comes before 403, and 403 before 413 and 422 (S01). The /me/ routes drop RequirePerm only (A13).
// The routes arrive with the tasks of their layer: the geofence routes (T10), the self-service routes (T14), the HR
// routes (T15, T16), and the export (T19).
func Register(mux *http.ServeMux, d deps.Deps, services Services) {
	if err := services.validate(); err != nil {
		panic(err)
	}
	h := handler{svc: newService(d, services)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	geofence := middleware.RequirePerm(rbac.AttendanceGeofenceManage)
	limit := middleware.BodyLimit(writeBodyLimit, "Attendance request body exceeds 64 KiB")

	// The /me/ routes drop RequirePerm (A13, S01): the handler reads the employee from the token. They refuse act-as
	// (x-guards forbid-act-as): an act-as token must never punch for the target account. The guard runs where the
	// permission check would run, before the limits and the validator.
	self := middleware.ForbidActAs
	// A read of the own rows needs no permission key and no guard: the handler reads the employee from the token.
	noPerm := func(next http.Handler) http.Handler { return next }
	// One shared bucket of punchRatePerMinute requests for each account (BR45). The limiter is off in the test environment.
	rate := middleware.RateLimit(middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "attendance-punch", MaxRequests: punchRatePerMinute, Window: punchRateWindow,
		Enabled: d.Config.Env != "test",
	})
	punchLimit := middleware.BodyLimit(punchBodyLimit, "Attendance punch body exceeds 2 MiB")

	route("GET "+basePath+"/me/today", h.today, noPerm)
	route("GET "+basePath+"/me/history", h.history, noPerm)
	route("GET "+basePath+"/me/punches/{id}/evidence", h.ownEvidence, noPerm)
	route("POST "+basePath+"/me/breaks/start", h.startBreak, self, rate, limit)
	route("POST "+basePath+"/me/breaks/end", h.endBreak, self, rate, limit)
	route("POST "+basePath+"/me/challenges", h.createChallenge, self, rate)
	route("POST "+basePath+"/me/clock-in", h.clockIn, self, rate, punchLimit)
	route("POST "+basePath+"/me/clock-out", h.clockOut, self, rate, punchLimit)

	read := middleware.RequirePerm(rbac.AttendanceRead)
	evidence := middleware.RequirePerm(rbac.AttendanceEvidenceRead)
	route("GET "+basePath+"/records", h.listRecords, read)
	route("GET "+basePath+"/records/{id}", h.getRecord, read)
	route("GET "+basePath+"/records/{id}/evidence", h.getRecordEvidence, evidence)
	// The write routes of HR refuse act-as (x-guards forbid-act-as): the guard runs before the permission check would let a
	// target key through. RequirePerm stays the authority (S01).
	correctPerm := func(next http.Handler) http.Handler {
		return middleware.ForbidActAs(middleware.RequirePerm(rbac.AttendanceCorrect)(next))
	}
	route("POST "+basePath+"/records/{id}/corrections", h.correctRecord, correctPerm, limit)
	route("POST "+basePath+"/absences", h.setAbsence, correctPerm, limit)
	route("GET "+basePath+"/reports/corrections", h.correctionReport, middleware.RequirePerm(rbac.AttendanceAuditRead))
	route("GET "+basePath+"/anomalies", h.listAnomalies, read)
	route("GET "+basePath+"/lookups/employees", h.lookupEmployees, read)

	// The data pull (T19, S18): one shared bucket per account for both routes (S15). The limiter is off in the test environment.
	export := middleware.RequirePerm(rbac.AttendanceExport)
	exportRate := middleware.RateLimit(middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "attendance-export", MaxRequests: exportRatePerMinute, Window: punchRateWindow,
		Enabled: d.Config.Env != "test",
	})
	route("GET "+basePath+"/export", h.exportCSV, export, exportRate)
	route("GET "+basePath+"/export/print", h.exportPrint, export, exportRate)

	route("GET "+basePath+"/geofences", h.listGeofences, geofence)
	route("GET "+basePath+"/geofences/{locationId}", h.getGeofence, geofence)
	route("POST "+basePath+"/geofences/{locationId}/versions", h.createGeofenceVersion, geofence, limit)
	route("POST "+basePath+"/geofences/{locationId}/versions/{versionId}/cancel", h.cancelGeofenceVersion, geofence, limit)
	route("GET "+basePath+"/geofence-exceptions", h.listGeofenceExceptions, geofence)
	route("POST "+basePath+"/geofence-exceptions", h.createGeofenceException, geofence, limit)
	route("POST "+basePath+"/geofence-exceptions/{id}/cancel", h.cancelGeofenceException, geofence, limit)
}
