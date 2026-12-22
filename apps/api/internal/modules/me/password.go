package me

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// changePassword is the revocation site of the password: the new hash, the end of every refresh token, and the
// account revocation time (BR3, ADR 0010) are one transaction under the account session lock (D14). The slow hash
// runs before the lock.
//
// The new password passes the policy first (checkNewPassword, 422). The result says whether this change cleared
// the flag "must change password" (the first-login change, BR23); the handler logs a different line for it.
// The change ends the password period (BR37) before it clears the flag: the period has one writer, accountadmin
// (plan N5), and the CHECK of the table needs the flag while a period runs.
func (s *service) changePassword(ctx context.Context, accountID, current, next string) (firstLogin bool, err error) {
	if err := checkNewPassword(next, s.defaultPassword); err != nil {
		return false, err
	}
	newHash, err := platformauth.HashPassword(next)
	if err != nil {
		return false, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, accountID); err != nil {
			return err
		}
		stored, err := q.GetAccountPassword(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return accountNotFound()
		}
		if err != nil {
			return err
		}
		if valid, _ := platformauth.VerifyPassword(stored.Password, current); !valid {
			return httpx.Unauthorized("Current password is incorrect", "")
		}
		firstLogin = stored.MustChangePassword
		if err := accountadmin.ClearPeriod(ctx, tx, accountID); err != nil {
			return err
		}
		if err := q.SetAccountPassword(ctx, store.SetAccountPasswordParams{ID: accountID, Password: newHash}); err != nil {
			return err
		}
		if err := q.RevokeAccountRefreshTokens(ctx, accountID); err != nil {
			return err
		}
		_, err = q.StampAccountRevocation(ctx, accountID)
		return err
	})
	if err != nil {
		return false, err
	}
	return firstLogin, nil
}
