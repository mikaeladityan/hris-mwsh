package employee

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// A literal, not basePath + "/import": the route parity test reads the constants of one file only.
const importPath = "/api/app/employee/import"

// routeFunc mounts one route with the chain of Register: authenticate, requireActive, the permission check, the extra
// guards, then the request validator (d.Validate in Register, S01).
type routeFunc func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware)

// registerImportRoutes mounts the import routes (api.md → Import routes; plan T15). An account with the flag "must
// change password" gets 403 PASSWORD_CHANGE_REQUIRED on each of them from RequireActive: none is in the allowlist (BR23).
func registerImportRoutes(route routeFunc, h handler) {
	upload := middleware.RequirePerm(rbac.EmployeeImport)
	either := middleware.RequireAnyPerm(rbac.EmployeeImport, rbac.EmployeeImportApprove)

	route("GET "+importPath+"/config", h.importConfig, upload)
	route("GET "+importPath+"/template", h.importTemplate, upload)
	// The upload has its own limit: the file limit of 5 MiB plus the multipart envelope (S06); the path is in
	// app.uploadPaths, so the global 1 MiB limit does not apply to it.
	route("POST "+importPath+"/batches", h.importUpload, upload,
		middleware.BodyLimit(importUploadBodyLimit, "Ukuran berkas impor melebihi batas"))
	route("GET "+importPath+"/batches", h.importList, either)
	route("GET "+importPath+"/batches/{id}", h.importGet, either)
	route("GET "+importPath+"/batches/{id}/rows", h.importRows, either)

	// The decisions (plan T16). Approve and reject refuse act-as (x-guards: forbid-act-as): an act-as token carries the
	// permissions of the target account, so the guard runs before the permission check and answers ACT_AS_BLOCKED.
	decide := middleware.RequirePerm(rbac.EmployeeImportApprove)
	noActAs := func(perm httpx.Middleware) httpx.Middleware {
		return func(next http.Handler) http.Handler { return middleware.ForbidActAs(perm(next)) }
	}
	body := middleware.BodyLimit(editBodyLimit, "Import decision body exceeds 64 KiB")
	route("POST "+importPath+"/batches/{id}/submit", h.importSubmit, upload, body)
	route("POST "+importPath+"/batches/{id}/approve", h.importApprove, noActAs(decide), body)
	route("POST "+importPath+"/batches/{id}/reject", h.importReject, noActAs(decide), body)
	route("POST "+importPath+"/batches/{id}/cancel", h.importCancel, upload)

	// The one-time credential download (plan T45, BR55): the uploader only, never under act-as. The guard runs before
	// the permission check, as for the decisions.
	route("GET "+importPath+"/batches/{id}/credentials", h.importCredentials, noActAs(upload))
}
