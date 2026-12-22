package privacynotice

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const basePath = "/api/app/privacy-notice"

// Register mounts the module routes on the mux. Each route chains, in this order: authenticate, requireActive, the
// permission check, the request validator, and the handler. So 401 comes before 403, and 403 before 422 (S01).
//
// The two step routes open for any of the three review keys. The service then checks the key of the current step,
// so a holder of another step key answers 403 (api.md endpoint 7). The two self-service routes of the employee are
// in modules/me.
func Register(mux *http.ServeMux, d deps.Deps) {
	svc := NewService(d.Pool, d.Logger).WithClock(d.Now, d.Config.BusinessTimeZone).WithJobs(d.Jobs).WithPusher(d.Pusher)
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware) {
		chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm, d.Validate}
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	read := middleware.RequirePerm(rbac.PrivacyNoticeRead)
	manage := middleware.RequirePerm(rbac.PrivacyNoticeManage)
	review := middleware.RequireAnyPerm(rbac.PrivacyNoticeReviewSecurity, rbac.PrivacyNoticeReviewLegal, rbac.PrivacyNoticeApprove)

	route("GET "+basePath+"/versions", h.listVersions, read)
	route("POST "+basePath+"/versions", h.createVersion, manage)
	route("GET "+basePath+"/versions/{id}", h.getVersion, read)
	route("PATCH "+basePath+"/versions/{id}", h.updateVersion, manage)
	route("DELETE "+basePath+"/versions/{id}", h.deleteVersion, manage)
	route("POST "+basePath+"/versions/{id}/submit", h.submitVersion, manage)
	route("POST "+basePath+"/versions/{id}/steps/approve", h.approveStep, review)
	route("POST "+basePath+"/versions/{id}/steps/reject", h.rejectStep, review)
}
