package announcement

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const basePath = "/api/app/announcement"

// versionPath is a const so the parity test can read the transition patterns.
const versionPath = basePath + "/announcements/{id}/versions/{number}"

// writeBodyLimit caps the body of a draft write: the text is at most 20,000 characters, and a list of 1,000 ids is
// about 40 KiB. 256 KiB leaves room for the largest valid body (S06).
const writeBodyLimit = 256 * 1024

// Register mounts the HR routes of the module. Each route has its method and chains, in this order: authenticate,
// requireActive, the permission check, the body limit where the route has one, the request validator, and the
// handler. So 401 comes before 403, and 403 before 413 and 422 (S01).
func Register(mux *http.ServeMux, d deps.Deps, reader *settings.Reader) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, reader).WithJobs(d.Jobs)
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}
	// A route that changes data refuses act-as (x-guards: forbid-act-as, DD5). The guard runs before the permission
	// check: an act-as token carries the keys of the target account, and the answer must be ACT_AS_BLOCKED first.
	noActAs := func(perm httpx.Middleware) httpx.Middleware {
		return func(next http.Handler) http.Handler { return middleware.ForbidActAs(perm(next)) }
	}

	read := middleware.RequirePerm(rbac.AnnouncementRead)
	manage := middleware.RequirePerm(rbac.AnnouncementManage)
	limit := middleware.BodyLimit(writeBodyLimit, "Announcement request body exceeds 256 KiB")

	route("GET "+basePath+"/announcements", h.list, read)
	route("POST "+basePath+"/announcements", h.create, noActAs(manage), limit)
	route("GET "+basePath+"/announcements/{id}", h.get, read)
	route("POST "+basePath+"/announcements/{id}/versions", h.createCorrection, noActAs(manage))
	route("GET "+basePath+"/announcements/{id}/versions/{number}", h.getVersion, read)
	route("PATCH "+basePath+"/announcements/{id}/versions/{number}", h.update, noActAs(manage), limit)
	route("DELETE "+basePath+"/announcements/{id}/versions/{number}", h.deleteVersion, noActAs(manage))
	route("GET "+basePath+"/announcements/{id}/versions/{number}/recipients", h.recipients, read)

	// Transitions need the publish key (BR24). The key depends on manage in the catalog, but the check is literal.
	publish := noActAs(middleware.RequirePerm(rbac.AnnouncementPublish))
	route("POST "+versionPath+"/publish", h.publish, publish, limit)
	route("POST "+versionPath+"/schedule", h.schedule, publish, limit)
	route("POST "+versionPath+"/cancel-schedule", h.cancelSchedule, publish)
	route("POST "+versionPath+"/expire", h.expire, publish, limit)
	route("POST "+versionPath+"/archive", h.archive, publish, limit)

	route("GET "+basePath+"/audience-count", h.audienceCount, manage)
	route("GET "+basePath+"/employee-lookup", h.employeeLookup, manage)
	route("GET "+basePath+"/form-config", h.formConfig, manage)
}
