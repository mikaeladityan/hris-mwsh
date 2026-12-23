package schedule

import (
	"net"
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/schedule"

// Option changes the service that Register builds.
type Option func(*Service)

// WithAttendancePort makes Register use the port instead of the default that answers "none" (BR34, plan N6).
// internal/app passes the port of the attendance module.
func WithAttendancePort(p plannedwork.AttendancePort) Option {
	return func(s *Service) { s.WithAttendance(p) }
}

// The limit of an import preview or execute per account (S15): the preview reads and checks a whole file, so a script
// that uploads in a loop gets 429. The numbers equal those of the calendar import. The tests run with NODE_ENV "test",
// which turns the limiter off.
const (
	importRateMax    = 20
	importRateWindow = 5 * time.Minute
	// importIPRateMax is the limit for each client IP, over all accounts (S15). An office shares one IP, so it is
	// three times the limit of an account. The calendar import has only the limit for each account.
	importIPRateMax = 60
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

// importIPLimiter is the limiter of one route for each client IP. The namespace has a suffix of its own.
func importIPLimiter(d deps.Deps, namespace string) middleware.RateLimitOptions {
	o := importLimiter(d, namespace+"-ip")
	o.MaxRequests = importIPRateMax
	o.Identify = clientIdentity
	return o
}

// importLimiter sets the limiter of the import preview and execute routes. Each route has its own namespace, so a
// preview never uses the budget of an execute.
func importLimiter(d deps.Deps, namespace string) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: namespace,
		MaxRequests: importRateMax, Window: importRateWindow, BlockDuration: importRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

// Register mounts the pattern, version, assignment, lookup, roster, and Siklus routes. Each route chains authenticate,
// requireActive, the permission check, the request validator, and the handler, so 401 comes before 403 and 403
// before 422 (S01). Only the start-date lookup has no permission check.
func Register(mux *http.ServeMux, d deps.Deps, opts ...Option) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone).WithJobs(d.Jobs)
	for _, opt := range opts {
		opt(svc)
	}
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive}
		if perm != nil {
			chain = append(chain, perm)
		}
		chain = append(chain, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.ScheduleRead)
	manage := middleware.RequirePerm(rbac.ScheduleManage)
	rosterManage := middleware.RequirePerm(rbac.ScheduleRosterManage)
	rosterApprove := middleware.RequirePerm(rbac.ScheduleRosterApprove)
	rosterLock := middleware.RequirePerm(rbac.ScheduleRosterLock)
	route("GET "+basePath+"/patterns", h.listPatterns, read)
	route("POST "+basePath+"/patterns", h.createPattern, manage)
	route("GET "+basePath+"/patterns/{id}", h.getPattern, read)
	route("PATCH "+basePath+"/patterns/{id}", h.updatePattern, manage)
	route("POST "+basePath+"/patterns/{id}/versions", h.createVersion, manage)
	route("PATCH "+basePath+"/patterns/{id}/versions/{version_id}", h.updateVersion, manage)
	route("POST "+basePath+"/patterns/{id}/versions/{version_id}/cancel", h.cancelVersion, manage)
	route("GET "+basePath+"/assignments", h.listAssignments, read)
	route("POST "+basePath+"/assignments", h.createAssignment, manage)
	// The CSV import of assignments (BR40 to BR45): five routes under the literal segment `import`, which net/http
	// prefers to the wildcard of `/assignments/{id}/end`. Each needs `schedule:manage` (Q-I3). The preview has its own
	// body limit and an entry in `UploadPaths` (S06, S19).
	route("GET "+basePath+"/assignments/import/template", h.getAssignmentImportTemplate, manage)
	route("GET "+basePath+"/assignments/import/config", h.getAssignmentImportConfig, manage)
	route("POST "+basePath+"/assignments/import/preview", h.previewAssignmentImport, manage,
		middleware.RateLimit(importLimiter(d, "schedule-import-preview")),
		middleware.RateLimit(importIPLimiter(d, "schedule-import-preview")),
		middleware.BodyLimit(assignmentImportMaxBody, "Berkas CSV terlalu besar"), requireMultipart)
	route("POST "+basePath+"/assignments/import/execute", h.executeAssignmentImport, manage,
		middleware.RateLimit(importLimiter(d, "schedule-import-execute")),
		middleware.RateLimit(importIPLimiter(d, "schedule-import-execute")))
	route("GET "+basePath+"/assignments/import/status/{import_id}", h.getAssignmentImportStatus, manage)
	route("POST "+basePath+"/assignments/{id}/end", h.endAssignment, manage)
	route("POST "+basePath+"/assignments/{id}/cancel", h.cancelAssignment, manage)
	route("GET "+basePath+"/lookups/employees", h.lookupEmployees, manage)
	route("GET "+basePath+"/lookups/pattern-defaults", h.lookupPatternDefaults, manage)
	// The start-date lookup answers the own data only, so it has no key (BR55, S01 exception of a lookup).
	route("GET "+basePath+"/lookups/start-date", h.lookupStartDate, nil)

	// Rosters. No route edits or deletes one entry, and no route chains submit, approve, and lock (BR16, AB6, AB22).
	route("GET "+basePath+"/rosters", h.listRosters, read)
	route("POST "+basePath+"/rosters", h.createRoster, rosterManage)
	route("GET "+basePath+"/rosters/board", h.getBoard, read)
	route("POST "+basePath+"/rosters/bulk-fill", h.bulkFill, rosterManage)
	route("GET "+basePath+"/rosters/{id}", h.getRoster, read)
	route("PUT "+basePath+"/rosters/{id}/entries", h.saveEntries, rosterManage)
	route("POST "+basePath+"/rosters/{id}/copy-previous", h.copyPrevious, rosterManage)
	route("GET "+basePath+"/rosters/{id}/candidates", h.listCandidates, rosterManage)
	route("POST "+basePath+"/rosters/{id}/submit", h.submitRoster, rosterManage)
	route("POST "+basePath+"/rosters/{id}/return", h.returnRoster, rosterApprove)
	route("POST "+basePath+"/rosters/{id}/approve", h.approveRoster, rosterApprove)
	route("POST "+basePath+"/rosters/{id}/lock", h.lockRoster, rosterLock)
	route("POST "+basePath+"/rosters/{id}/revisions", h.startRevision, rosterLock)
	route("POST "+basePath+"/rosters/{id}/corrections", h.correctEntry, rosterLock)

	// Siklus: no delete route (BR52).
	route("GET "+basePath+"/cycles", h.listCycles, read)
	route("POST "+basePath+"/cycles", h.createCycle, rosterManage)
	route("GET "+basePath+"/cycles/{id}", h.getCycle, read)
	route("PUT "+basePath+"/cycles/{id}", h.replaceCycle, rosterManage)
	route("PATCH "+basePath+"/cycles/{id}", h.updateCycle, rosterManage)
}
