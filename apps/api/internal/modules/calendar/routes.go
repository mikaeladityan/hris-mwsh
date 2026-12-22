package calendar

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/calendar"

// Register mounts the module routes on the mux. Each route is registered with its method and chains, in this
// order: authenticate, requireActive, the permission check, the request validator, and the handler. So 401 comes
// before 403, and 403 before 422 (S01).
//
// No route writes an entry. An entry changes only when a change request is approved (BR3, C-AC3), so a write on
// `/calendars/{id}/entries` is answered by the router with 405.
func Register(mux *http.ServeMux, d deps.Deps) {
	h := handler{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm, d.Validate}
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.CalendarRead)
	manage := middleware.RequirePerm(rbac.CalendarManage)
	route("GET "+basePath+"/calendars", h.listCalendars, read)
	route("POST "+basePath+"/calendars", h.createCalendar, manage)
	route("GET "+basePath+"/calendars/{id}", h.getCalendar, read)
	route("PATCH "+basePath+"/calendars/{id}", h.updateCalendar, manage)
	route("GET "+basePath+"/calendars/{id}/entries", h.listEntries, read)
	route("GET "+basePath+"/calendars/{id}/assignments", h.listAssignments, read)
	route("POST "+basePath+"/location-assignments", h.createAssignment, manage)
}
