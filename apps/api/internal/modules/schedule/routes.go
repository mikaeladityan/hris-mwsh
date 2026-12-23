package schedule

import (
	"net/http"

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

// Register mounts the pattern, version, assignment, lookup, roster, and Siklus routes. Each route chains authenticate,
// requireActive, the permission check, the request validator, and the handler, so 401 comes before 403 and 403
// before 422 (S01). Only the start-date lookup has no permission check.
func Register(mux *http.ServeMux, d deps.Deps, opts ...Option) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)
	for _, opt := range opts {
		opt(svc)
	}
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive}
		if perm != nil {
			chain = append(chain, perm)
		}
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
