package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

// RegisterWithLinks mounts the auth routes with an account link writer that has a fixed clock, so a test decides the
// redeem at `expires_at - 1 ms` and at `expires_at` (AA-AC7).
func RegisterWithLinks(mux *http.ServeMux, d deps.Deps, links *accountlink.Links) {
	registerWith(mux, d, platformauth.VerifyPassword, links)
}

// RegisterWithDecisionClock mounts the auth routes with a given decision clock for the refresh (SR-BR2). A test uses it
// to make the decision time unlike the database clock. A nil clock keeps the production read.
func RegisterWithDecisionClock(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error), decide func(context.Context, devicesession.DBTX) (time.Time, error)) {
	registerAll(mux, d, verify, accountlink.New(), decide)
}

// RegisterWithRefreshHook is RegisterWithDecisionClock that also returns a setter. The hook it sets runs in a refresh
// after the first read of the token row and before the account lock (SR-AC8). A nil hook removes it.
func RegisterWithRefreshHook(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error), decide func(context.Context, devicesession.DBTX) (time.Time, error)) func(hook func(context.Context)) {
	svc := registerAll(mux, d, verify, accountlink.New(), decide)
	return func(hook func(context.Context)) { svc.afterFirstRead = hook }
}

// RegisterWithVerifier mounts the auth routes with a given password check. A test uses it to count the checks of
// a login (employee AC89). The check belongs to the service of that mount, so no package state changes.
func RegisterWithVerifier(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error)) {
	register(mux, d, verify)
}
