package user

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// setUsernameTx is the HR change of a username (BR59 item 1): no interval, username_changed_at stays. The own account
// answers 403, a protected account 403, and an account outside the company scope 404 (ADR 0035; the scope check comes
// before every 403 rule, as the other User menu writes do). One transaction under the account session lock; every
// session of the target ends.
func (h *handler) setUsernameTx(ctx context.Context, pool *pgxpool.Pool, actor auth.User, id, username string) error {
	if _, err := assertInScope(ctx, pool, actor, id); err != nil {
		return err
	}
	if err := fetchManageable(ctx, store.New(pool), id, actor.ID); err != nil {
		return err
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, store.New(tx), id, actor.ID); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		res, err := accountadmin.SetUsername(ctx, tx, accountadmin.SetUsernameInput{AccountID: id, Username: username})
		if errors.Is(err, accountadmin.ErrNotFound) {
			return errUserNotFound()
		}
		if err != nil {
			return err
		}
		if !res.Changed {
			return nil
		}
		// BR59 item 6: the account id, the way (hr), and no name.
		return logAccountTx(ctx, tx, h.activity, id, activity.Update, "User username changed (hr): "+id)
	})
}

func (h *handler) setUsername(w http.ResponseWriter, r *http.Request) error {
	actor, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestUserUsername](r)
	if err != nil {
		return err
	}
	if err := h.setUsernameTx(r.Context(), h.pool, actor, r.PathValue("id"), body.Username); err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseSuccessFlag{Success: true})
	return nil
}
