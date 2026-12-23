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

	route("GET "+basePath+"/geofences", h.listGeofences, geofence)
	route("GET "+basePath+"/geofences/{locationId}", h.getGeofence, geofence)
	route("POST "+basePath+"/geofences/{locationId}/versions", h.createGeofenceVersion, geofence, limit)
	route("POST "+basePath+"/geofences/{locationId}/versions/{versionId}/cancel", h.cancelGeofenceVersion, geofence, limit)
	route("GET "+basePath+"/geofence-exceptions", h.listGeofenceExceptions, geofence)
	route("POST "+basePath+"/geofence-exceptions", h.createGeofenceException, geofence, limit)
	route("POST "+basePath+"/geofence-exceptions/{id}/cancel", h.cancelGeofenceException, geofence, limit)
}
