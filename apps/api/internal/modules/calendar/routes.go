package calendar

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/calendar"

// The limit of a change submit per account (S15): a script that files requests in a loop gets 429. The numbers are
// fixed here; the process environment has no setting for them.
const (
	submitRateMax    = 20
	submitRateWindow = 5 * time.Minute
)

// submitLimiter sets the limiter of the submit route. The tests run with NODE_ENV "test", which turns it off.
func submitLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "calendar-submit",
		MaxRequests: submitRateMax, Window: submitRateWindow, BlockDuration: submitRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

// The limit of a manual source run per account (S15). The unique index of one active run is the real guard; the limit
// only stops a script from pressing the button in a loop.
const (
	sourceRunRateMax    = 5
	sourceRunRateWindow = 10 * time.Minute
)

// sourceRunLimiter sets the limiter of the manual source run route. The tests turn it off with NODE_ENV "test".
func sourceRunLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "calendar-source-run",
		MaxRequests: sourceRunRateMax, Window: sourceRunRateWindow, BlockDuration: sourceRunRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

// Register mounts the module routes on the mux. Each route is registered with its method and chains, in this
// order: authenticate, requireActive, the permission check, the request validator, and the handler. So 401 comes
// before 403, and 403 before 422 (S01).
//
// No route writes an entry. An entry changes only when a change request is approved (BR3, C-AC3), so a write on
// `/calendars/{id}/entries` is answered by the router with 405.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := handler{svc: NewNotifyingService(d)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.CalendarRead)
	manage := middleware.RequirePerm(rbac.CalendarManage)
	approve := middleware.RequirePerm(rbac.CalendarApprove)
	submitLimit := middleware.RateLimit(submitLimiter(d))
	route("GET "+basePath+"/calendars", h.listCalendars, read)
	route("POST "+basePath+"/calendars", h.createCalendar, manage)
	route("GET "+basePath+"/calendars/{id}", h.getCalendar, read)
	route("PATCH "+basePath+"/calendars/{id}", h.updateCalendar, manage)
	route("GET "+basePath+"/calendars/{id}/entries", h.listEntries, read)
	route("GET "+basePath+"/calendars/{id}/assignments", h.listAssignments, read)
	route("POST "+basePath+"/location-assignments", h.createAssignment, manage)

	// The step key of a request is checked again in the service (BR7); the route key only keeps out accounts that
	// can never decide. The decision routes do not take a rate limit: the conditional update guards them (D12).
	route("GET "+basePath+"/changes", h.listChanges, read)
	route("POST "+basePath+"/changes", h.createChange, manage, submitLimit)
	route("GET "+basePath+"/changes/{id}", h.getChange, read)
	route("POST "+basePath+"/changes/{id}/approve", h.approveChange, approve)
	route("POST "+basePath+"/changes/{id}/reject", h.rejectChange, approve)
	route("POST "+basePath+"/changes/{id}/cancel", h.cancelChange, manage)

	// The source routes read the database only, except the start, which queues a job. No handler calls the holiday
	// source: only the worker does (BR24, C-AC36).
	route("GET "+basePath+"/source/status", h.getSourceStatus, read)
	route("GET "+basePath+"/source/runs", h.listSourceRuns, read)
	route("POST "+basePath+"/source/runs", h.startSourceRun, manage, middleware.RateLimit(sourceRunLimiter(d)))
	route("GET "+basePath+"/source/days", h.listSourceDays, read)
	// The upload: the body is text/csv up to 64 KiB (S06). The type is checked before the validator reads the body.
	route("POST "+basePath+"/source/csv", h.uploadSourceCSV, manage, middleware.BodyLimit(MaxSourceCSVBytes, "Berkas CSV terlalu besar"), requireCSV)
}
