package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// CleanupBatch is the most rows one delete removes (the batch size of the TypeScript job).
const CleanupBatch = 1000

// SessionRetentionDays is how long an ended device session row stays (SP-BR21). It is a code invariant and does not
// follow the token retention of the environment.
const SessionRetentionDays = 30

// CleanupResult is what one run of Cleanup did.
type CleanupResult struct {
	Deleted int
	Batches int
	// SessionsEnded is the number of device sessions that the run marked ended (IDLE or ABSOLUTE): nobody refreshed them again.
	SessionsEnded int
	// SessionsDeleted is the number of ended device session rows that the run deleted.
	SessionsDeleted int
	// LinksDeleted is the number of ended account link rows that the run deleted (AA-BR19).
	LinksDeleted int
}

// AccountLinkRetentionDays is how long a used, voided, or expired account link row stays after it ends (AA-BR19, D11).
// It is a code invariant, not a Settings key.
const AccountLinkRetentionDays = 30

// Cleanup is the daily job of the auth tables. In this order it:
//  1. marks the device sessions that expired with no refresh as ended (IDLE, ABSOLUTE), so the list never shows them
//     (SP-BR21). It runs first, because it reads the refresh rows that step 3 may delete;
//  2. deletes the device session rows that ended more than SessionRetentionDays before now, in batches of CleanupBatch
//     (SP-BR21, D11);
//  3. deletes the account link rows that ended more than AccountLinkRetentionDays before now, in batches of
//     CleanupBatch (AA-BR19);
//  4. deletes the refresh token rows that expired more than retentionDays before now, in batches of CleanupBatch
//     (BR14). Only expires_at decides: a revoked or rotated row stays until it qualifies, because reuse detection
//     reads it until the token expires.
//
// The cutoff is computed once per run, and a row that ends or expires exactly at the cutoff stays.
func Cleanup(ctx context.Context, pool *pgxpool.Pool, now time.Time, retentionDays int) (CleanupResult, error) {
	cutoffTime := now.UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	q := store.New(pool)
	var res CleanupResult

	// D14 (R1 s0-F1, s3-F1): a session is marked ended per account, under the lock of refresh and every revocation. A
	// refresh that renewed the family first is seen, and the session stays live. An ended session never lives again, so
	// the delete below needs no lock.
	accounts, err := q.ListAccountsWithExpiredAuthSessions(ctx, pgtype.Timestamptz{Time: now, Valid: true})
	if err != nil {
		return res, fmt.Errorf("auth: list accounts with expired sessions: %w", err)
	}
	for _, accountID := range accounts {
		var ended int64
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			tq := store.New(tx)
			if err := tq.LockAccountSessions(ctx, accountID); err != nil {
				return err
			}
			var err error
			ended, err = tq.EndExpiredAuthSessions(ctx, store.EndExpiredAuthSessionsParams{
				Now: pgtype.Timestamptz{Time: now, Valid: true}, AccountID: accountID,
			})
			return err
		})
		if err != nil {
			return res, fmt.Errorf("auth: end expired sessions: %w", err)
		}
		// Count only a transaction that committed: a failed commit rolled the sessions back (R2 r2-00-F1).
		res.SessionsEnded += int(ended)
	}

	// SP-BR21: the session retention is 30 days whatever the token retention is (retro s0-F1, s3-F3).
	sessionCutoff := pgtype.Timestamptz{Time: now.UTC().Add(-time.Duration(SessionRetentionDays) * 24 * time.Hour), Valid: true}
	for {
		n, err := q.DeleteEndedAuthSessions(ctx, store.DeleteEndedAuthSessionsParams{Cutoff: sessionCutoff, BatchSize: CleanupBatch})
		if err != nil {
			return res, fmt.Errorf("auth: delete ended sessions: %w", err)
		}
		res.SessionsDeleted += int(n)
		if n < CleanupBatch {
			break
		}
	}

	// AA-BR19: the ended account link rows, in batches. A live row never matches (the query repeats the guard).
	linkCutoff := pgtype.Timestamptz{Time: now.UTC().Add(-AccountLinkRetentionDays * 24 * time.Hour), Valid: true}
	for {
		n, err := q.DeleteEndedAccountLinks(ctx, store.DeleteEndedAccountLinksParams{Cutoff: linkCutoff, BatchSize: CleanupBatch})
		if err != nil {
			return res, fmt.Errorf("auth: delete ended account links: %w", err)
		}
		res.LinksDeleted += int(n)
		if n < CleanupBatch {
			break
		}
	}

	cutoff := pgtype.Timestamp{Time: cutoffTime, Valid: true}
	for {
		n, err := q.DeleteExpiredRefreshTokens(ctx, store.DeleteExpiredRefreshTokensParams{Cutoff: cutoff, BatchSize: CleanupBatch})
		if err != nil {
			return res, fmt.Errorf("auth: delete expired refresh tokens: %w", err)
		}
		if n == 0 {
			return res, nil
		}
		res.Deleted += int(n)
		res.Batches++
		if n < CleanupBatch {
			return res, nil
		}
	}
}
