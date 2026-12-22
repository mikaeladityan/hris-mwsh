package employee

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const importPath = basePath + "/import"

// routeFunc mounts one route with the chain of Register: authenticate, requireActive, the permission check, the extra
// guards, then the request validator (S01).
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
}
