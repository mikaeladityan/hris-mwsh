package auth

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

// RegisterWithLinks mounts the auth routes with an account link writer that has a fixed clock, so a test decides the
// redeem at `expires_at - 1 ms` and at `expires_at` (AA-AC7).
func RegisterWithLinks(mux *http.ServeMux, d deps.Deps, links *accountlink.Links) {
	registerWith(mux, d, platformauth.VerifyPassword, links)
}

// RegisterWithVerifier mounts the auth routes with a given password check. A test uses it to count the checks of
// a login (employee AC89). The check belongs to the service of that mount, so no package state changes.
func RegisterWithVerifier(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error)) {
	register(mux, d, verify)
}
