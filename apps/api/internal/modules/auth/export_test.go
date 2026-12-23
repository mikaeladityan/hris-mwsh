package auth

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

// RegisterWithVerifier mounts the auth routes with a given password check. A test uses it to count the checks of
// a login (employee AC89). The check belongs to the service of that mount, so no package state changes.
func RegisterWithVerifier(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error)) {
	register(mux, d, verify)
}
