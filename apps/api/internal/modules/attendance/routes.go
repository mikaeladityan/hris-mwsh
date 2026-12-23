package attendance

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

// basePath is the prefix of every route of the module (api.md). The self-service routes sit under
// basePath + "/me/" and carry no permission key (A13, BSEC001).
const basePath = "/api/app/attendance"

// Register checks the wiring and mounts the routes of the module. A missing dependency panics at start: a module that
// serves a punch without its privacy reader or its readers must not run (D8).
//
// The task T9 mounts no route. The routes arrive with the tasks of their layer: the geofence routes (T10), the
// self-service routes (T14), the HR routes (T15, T16), and the export (T19). Each route chains Authenticate,
// RequireActive, RequirePerm, and Validate (S01); the /me/ routes drop RequirePerm only (A13).
func Register(_ *http.ServeMux, _ deps.Deps, services Services) {
	if err := services.validate(); err != nil {
		panic(err)
	}
}

var _ = basePath
