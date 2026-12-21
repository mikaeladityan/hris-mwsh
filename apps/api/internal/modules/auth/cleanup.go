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
}

// Cleanup deletes the refresh token rows that expired more than retentionDays before now, in batches of
// CleanupBatch (BR14). Only expires_at decides: a revoked or rotated row stays until it qualifies, because
// reuse detection reads it until the token expires. The cutoff is computed once per run, and a row that
// expires exactly at the cutoff stays.
func Cleanup(ctx context.Context, db store.DBTX, now time.Time, retentionDays int) (CleanupResult, error) {
	cutoff := pgtype.Timestamp{Time: now.UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour), Valid: true}
	q := store.New(db)
	var res CleanupResult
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
