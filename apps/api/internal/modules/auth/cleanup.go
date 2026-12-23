package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
)

// CleanupBatch is the most rows one delete removes (the batch size of the TypeScript job).
const CleanupBatch = 1000

// CleanupResult is what one run of Cleanup did.
type CleanupResult struct {
	Deleted int
	Batches int
	// SessionsEnded is the number of device sessions that the run marked ended (IDLE or ABSOLUTE): nobody refreshed them again.
	SessionsEnded int
	// SessionsDeleted is the number of ended device session rows that the run deleted.
	SessionsDeleted int
}

// Cleanup is the daily job of the auth tables. In this order it:
//  1. marks the device sessions that expired with no refresh as ended (IDLE, ABSOLUTE), so the list never shows them
//     (SP-BR21). It runs first, because it reads the refresh rows that step 3 may delete;
//  2. deletes the device session rows that ended more than retentionDays before now (SP-BR21, D11);
//  3. deletes the refresh token rows that expired more than retentionDays before now, in batches of CleanupBatch
//     (BR14). Only expires_at decides: a revoked or rotated row stays until it qualifies, because reuse detection
//     reads it until the token expires.
//
// The cutoff is computed once per run, and a row that ends or expires exactly at the cutoff stays.
func Cleanup(ctx context.Context, db store.DBTX, now time.Time, retentionDays int) (CleanupResult, error) {
	cutoffTime := now.UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	q := store.New(db)
	var res CleanupResult

	ended, err := q.EndExpiredAuthSessions(ctx, pgtype.Timestamptz{Time: now, Valid: true})
	if err != nil {
		return res, fmt.Errorf("auth: end expired sessions: %w", err)
	}
	res.SessionsEnded = int(ended)

	deletedSessions, err := q.DeleteEndedAuthSessions(ctx, pgtype.Timestamptz{Time: cutoffTime, Valid: true})
	if err != nil {
		return res, fmt.Errorf("auth: delete ended sessions: %w", err)
	}
	res.SessionsDeleted = int(deletedSessions)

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
