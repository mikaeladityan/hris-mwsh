package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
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

// RegisterWithRefreshHook mounts the auth routes with a given decision clock for the refresh (SR-BR2) and returns a
// setter. A test uses the clock to make the decision time unlike the database clock; a nil clock keeps the production
// read. The hook that the setter sets runs in a refresh after the first read of the token row and before the account
// lock (SR-AC8). A nil hook removes it. This mount replaces the decision clock: a test of the production wiring mounts
// the routes with Register instead.
func RegisterWithRefreshHook(mux *http.ServeMux, d deps.Deps, verify func(hash, plain string) (bool, error), decide func(context.Context, devicesession.DBTX) (time.Time, error)) func(hook func(context.Context)) {
	svc := registerAll(mux, d, verify, accountlink.New(), decide)
	return func(hook func(context.Context)) { svc.afterFirstRead = hook }
}

// RecordEndInTx runs `recordEnd` in the given transaction for an end with the reason `ended`, as a refresh does after it
// ended a session. A test uses it for an account that is gone, which no refresh route can reach (SR-BR3).
func RecordEndInTx(ctx context.Context, d deps.Deps, tx pgx.Tx, accountID, ended string, at time.Time) error {
	svc := newService(d)
	return svc.recordEnd(ctx, tx, accountID, refreshState{ended: ended, at: at})
}
