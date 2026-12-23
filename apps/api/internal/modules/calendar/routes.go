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

// The limit of a CSV import preview per account (S15): the preview reads and checks a whole file, so a script that
// uploads in a loop gets 429.
const (
	importPreviewRateMax    = 20
	importPreviewRateWindow = 5 * time.Minute
)

// importPreviewLimiter sets the limiter of the import preview routes. The tests turn it off with NODE_ENV "test".
func importPreviewLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "calendar-import-preview",
		MaxRequests: importPreviewRateMax, Window: importPreviewRateWindow, BlockDuration: importPreviewRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

// importExecuteLimiter sets the limiter of the import execute routes (S15).
func importExecuteLimiter(d deps.Deps) middleware.RateLimitOptions {
	o := importPreviewLimiter(d)
	o.Namespace = "calendar-import-execute"
	return o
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

	// The source CSV import (calendar BR51): template, config, and preview. Each needs `calendar:manage`: `calendar:read`
	// alone gets 403. The preview is multipart with the body limit (S06, S19) and a rate limit (S15), and reads the
	// database only.
	route("GET "+basePath+"/import/source/template", h.getSourceImportTemplate, manage)
	route("GET "+basePath+"/import/source/config", h.getSourceImportConfig, manage)
	route("POST "+basePath+SourceImportPreviewPath, h.previewSourceImport, manage,
		middleware.RateLimit(importPreviewLimiter(d)),
		middleware.BodyLimit(MaxSourceCSVBytes+sourceImportMultipartOverhead, "Berkas CSV terlalu besar"), requireMultipart)

	// The entry CSV import (calendar BR40 to BR53). All routes need `calendar:manage`. The preview and the execute are
	// rate limited (S15), and the preview has a body limit and a path in `uploadPaths` (S06, S19).
	route("GET "+basePath+"/import/entries/config", h.getEntryImportConfig, manage)
	route("GET "+basePath+"/import/entries/template", h.getEntryImportTemplate, manage)
	route("POST "+basePath+EntryImportPreviewPath, h.previewEntryImport, manage,
		middleware.RateLimit(importPreviewLimiter(d)), middleware.BodyLimit(entryImportMaxBody, "Berkas CSV terlalu besar"), requireMultipart)
	route("POST "+basePath+"/import/entries/execute", h.executeEntryImport, manage, middleware.RateLimit(importExecuteLimiter(d)))
	route("GET "+basePath+"/import/entries/status/{import_id}", h.getEntryImportStatus, manage)
}

// SourceImportPreviewPath and EntryImportPreviewPath are the paths of the preview routes under the module base. app.go
// lists the full paths in `uploadPaths` (S06, S19).
const (
	SourceImportPreviewPath = "/import/source/preview"
	EntryImportPreviewPath  = "/import/entries/preview"
)

// UploadPaths are the module routes with a multipart body, for the upload list of the application.
func UploadPaths() []string {
	return []string{basePath + SourceImportPreviewPath, basePath + EntryImportPreviewPath}
}
