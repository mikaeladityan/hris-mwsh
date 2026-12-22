package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
)

// The password period (employee BR37 to BR39). This file and Create and SetStatus are the one writer of the columns
// accounts.default_password_since and accounts.locked_for_default_password_at (plan N5). Every function takes the
// caller's DBTX; the caller holds the account session lock, revokes the sessions when it needs to, and writes the
// activity line.
//
//   - Create starts the period when the account is created ACTIVE with the flag.
//   - SetStatus starts it when the account becomes ACTIVE with the flag and no mark, ends it when the account leaves
//     ACTIVE, and keeps a marked account SUSPENDED.
//   - ClearPeriod ends it at the password change.
//   - LockForDeadline and Reactivate are the two conditional updates of the deadline job and of the re-enable action.

// ErrNotLocked means that the account is not locked for the default password: it is unknown, not SUSPENDED, or has
// no mark. The re-enable action maps it to 409 (employee AC79).
var ErrNotLocked = errors.New("accountadmin: the account is not locked for the default password")

// ClearPeriod ends the running period of an account. Call it before the write that clears the flag
// "must change password": the CHECK of the table needs the flag while a period runs. It is a no-op without a period.
func ClearPeriod(ctx context.Context, d DBTX, accountID string) error {
	if _, err := store.New(d).ClearPasswordPeriod(ctx, accountID); err != nil {
		return fmt.Errorf("accountadmin: clear the password period: %w", err)
	}
	return nil
}

// LockForDeadline suspends an account whose period is at or before cutoff and marks it as locked for the default
// password (BR37). It returns false when no row matched: the password changed, the state changed, or HR re-enabled
// the account in the meantime (D12). The caller revokes the sessions of a true result.
func LockForDeadline(ctx context.Context, d DBTX, accountID string, cutoff time.Time) (bool, error) {
	n, err := store.New(d).LockAccountForDeadline(ctx, store.LockAccountForDeadlineParams{ID: accountID, Cutoff: pgtype.Timestamptz{Time: cutoff, Valid: true}})
	if err != nil {
		return false, fmt.Errorf("accountadmin: lock for the deadline: %w", err)
	}
	return n == 1, nil
}

// Reactivate sets an account that BR37 locked back to ACTIVE, keeps the flag and the password, and starts a new
// period (BR39). It returns ErrNotLocked when no row matched, so a second call or an account suspended by a state
// change gets the 409 of the caller.
func Reactivate(ctx context.Context, d DBTX, accountID string) error {
	n, err := store.New(d).ReactivateLockedAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("accountadmin: reactivate: %w", err)
	}
	if n == 0 {
		return ErrNotLocked
	}
	return nil
}
