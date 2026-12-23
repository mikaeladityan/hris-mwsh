package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
)

// BackfillResult is what one run of the username backfill did. It holds counts only, never a name (S03).
type BackfillResult struct {
	// Assigned is the number of accounts that got a USERNAME row.
	Assigned int
	// LeftWithout is the number of accounts for which no candidate was free (or the name has fewer than 3 letters):
	// they get no row and keep logging in with the email. HR or the employee sets a username by hand (BR59).
	LeftWithout int
}

// BackfillUsernames gives every account that has no active username its first one (employee BR58 item 8). It
// reads the accounts oldest first, so a name that collides takes the next candidate by creation order, and it calls
// the same UsernameCandidates and AllocateUsername as the live create, so the rule exists once. A second run finds only the
// accounts that were left without a row. The caller owns the transaction.
func BackfillUsernames(ctx context.Context, tx pgx.Tx) (BackfillResult, error) {
	var result BackfillResult
	accounts, err := store.New(tx).ListAccountsForUsernameBackfill(ctx)
	if err != nil {
		return result, fmt.Errorf("username backfill: list accounts: %w", err)
	}
	usernames := accountadmin.NewUsernameStore(tx)
	for _, a := range accounts {
		if _, err := accountadmin.AllocateUsername(ctx, usernames, a.ID, accountadmin.UsernameCandidates(a.FullName)); err != nil {
			if errors.Is(err, accountadmin.ErrUsernameExhausted) || errors.Is(err, accountadmin.ErrUsernameAllocationFailed) {
				// One log line for the account: the id only, never the name (S03).
				slog.WarnContext(ctx, "username backfill: no free username for the account", "account_id", a.ID)
				result.LeftWithout++
				continue
			}
			return result, fmt.Errorf("username backfill: %w", err)
		}
		result.Assigned++
	}
	return result, nil
}

// upUsernameBackfill is the goose Up of 00036. It runs outside the goose transaction, because it needs a pgx
// connection for the sqlc queries: it takes the connection of the pool, opens its own transaction, and commits
// once. The version is recorded after the commit, and the work is safe to run again.
func upUsernameBackfill(ctx context.Context, sqlDB *sql.DB) error {
	var result BackfillResult
	if err := inPgxTx(ctx, sqlDB, func(tx pgx.Tx) error {
		var err error
		result, err = BackfillUsernames(ctx, tx)
		return err
	}); err != nil {
		return err
	}
	slog.InfoContext(ctx, "username backfill done", "assigned", result.Assigned, "left_without_username", result.LeftWithout)
	return nil
}

// downUsernameBackfill deletes every USERNAME row. The 00035 Down drops the table anyway.
func downUsernameBackfill(ctx context.Context, sqlDB *sql.DB) error {
	return inPgxTx(ctx, sqlDB, func(tx pgx.Tx) error {
		return store.New(tx).DeleteUsernameIdentifiers(ctx)
	})
}

// inPgxTx runs fn in one transaction on a pgx connection that comes from the database/sql pool of the runner.
func inPgxTx(ctx context.Context, sqlDB *sql.DB, fn func(tx pgx.Tx) error) error {
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("username backfill: connection: %w", err)
	}
	defer func() { _ = conn.Close() }()
	return conn.Raw(func(driverConn any) error {
		pgxConn := driverConn.(*stdlib.Conn).Conn() //nolint:forcetypeassert // the runner always opens a pgx stdlib connection
		return pgx.BeginFunc(ctx, pgxConn, fn)
	})
}
