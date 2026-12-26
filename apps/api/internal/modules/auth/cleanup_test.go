package auth_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
)

// Ported from refresh-token-cleanup.service.test.ts and refresh-token-cleanup.route.test.ts (issue #341,
// BR14, AC16). Each row expires relative to a fixed run time, so the cutoff is exact to the millisecond.
const (
	day         = 24 * time.Hour
	minute      = time.Minute
	retention   = 30
	cleanFamily = "cleanfam"
)

type row struct {
	name      string
	expiresAt time.Time
	revoked   bool
	replaced  string
}

func runTime() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

func cutoffOf(now time.Time) time.Time { return now.Add(-retention * day) }

func insertRows(t *testing.T, e *env, rows ...row) {
	t.Helper()
	for _, r := range rows {
		var replaced *string
		if r.replaced != "" {
			replaced = &r.replaced
		}
		mustExec(t, e.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, revoked_at, replaced_by_id)
			VALUES ($1::text, $1::text, $2, 'acc', $3::timestamptz AT TIME ZONE 'UTC', CASE WHEN $4::boolean THEN (now() AT TIME ZONE 'UTC') END, $5)`,
			r.name, cleanFamily, r.expiresAt, r.revoked, replaced)
	}
}

func remaining(t *testing.T, e *env) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT jti FROM refresh_tokens WHERE family_id = $1 ORDER BY jti`, cleanFamily)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var jti string
		if err := rows.Scan(&jti); err != nil {
			t.Fatal(err)
		}
		out = append(out, jti)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func cleanup(t *testing.T, e *env, now time.Time) auth.CleanupResult {
	t.Helper()
	res, err := auth.Cleanup(context.Background(), e.pool, now, retention)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func cleanupEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.account("acc")
	return e
}

// AC1
func TestCleanupDeletesARevokedRowThatExpiredBeforeTheCutoff(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	insertRows(t, e, row{name: "old", expiresAt: cutoffOf(now).Add(-minute), revoked: true})

	res := cleanup(t, e, now)

	if res != (auth.CleanupResult{Deleted: 1, Batches: 1}) || len(remaining(t, e)) != 0 {
		t.Fatalf("result = %+v, remaining = %v", res, remaining(t, e))
	}
}

// AC2, AC3, AC4, AC5: rows inside the retention stay; the cutoff itself stays (strictly older rows go).
func TestCleanupKeepsRowsInsideTheRetention(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	cutoff := cutoffOf(now)
	insertRows(t, e,
		row{name: "recent", expiresAt: cutoff.Add(minute)},
		row{name: "edge", expiresAt: cutoff},
		row{name: "live", expiresAt: now.Add(15 * day)},
		// A rotated row that expired inside the retention: reuse detection still reads it (AC5).
		row{name: "rotated", expiresAt: now.Add(-10 * day), revoked: true, replaced: "next-row-id"},
	)

	res := cleanup(t, e, now)

	if res != (auth.CleanupResult{}) {
		t.Fatalf("result = %+v, want nothing deleted", res)
	}
	if got := remaining(t, e); !slices.Equal(got, []string{"edge", "live", "recent", "rotated"}) {
		t.Fatalf("remaining = %v", got)
	}
}

// BR2: only expires_at decides. A never-revoked row that expired long ago goes.
func TestCleanupDeletesALiveRowWhenOnlyItsExpiryIsOldEnough(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	insertRows(t, e, row{name: "stale-live", expiresAt: cutoffOf(now).Add(-day)})

	cleanup(t, e, now)

	if got := remaining(t, e); len(got) != 0 {
		t.Fatalf("remaining = %v", got)
	}
}

// AC7: 30 days is the default retention. 31 days old goes, 29 days old stays.
func TestCleanupUsesTheRetentionItIsGiven(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	insertRows(t, e, row{name: "d31", expiresAt: now.Add(-31 * day)}, row{name: "d29", expiresAt: now.Add(-29 * day)})

	cleanup(t, e, now)

	if got := remaining(t, e); !slices.Equal(got, []string{"d29"}) {
		t.Fatalf("remaining = %v", got)
	}
	res, err := auth.Cleanup(context.Background(), e.pool, now, 7)
	if err != nil || res.Deleted != 1 {
		t.Fatalf("7 day retention: %+v, %v", res, err)
	}
}

// AC12: 2,500 eligible rows go in 3 batches of at most 1,000; the 3 other rows stay.
func TestCleanupDeletesInBatchesOfAThousand(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	cutoff := cutoffOf(now)
	mustExec(t, e.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at)
		SELECT 'e' || lpad(i::text, 4, '0'), 'e' || lpad(i::text, 4, '0'), $1, 'acc', ($2::timestamptz AT TIME ZONE 'UTC') - (i + 1) * interval '1 minute'
		FROM generate_series(0, 2499) AS i`, cleanFamily, cutoff)
	insertRows(t, e,
		row{name: "k1", expiresAt: cutoff.Add(minute)},
		row{name: "k2", expiresAt: cutoff},
		row{name: "k3", expiresAt: now.Add(day)},
	)

	res := cleanup(t, e, now)

	if res != (auth.CleanupResult{Deleted: 2500, Batches: 3}) {
		t.Fatalf("result = %+v", res)
	}
	if got := remaining(t, e); !slices.Equal(got, []string{"k1", "k2", "k3"}) {
		t.Fatalf("remaining = %v", got)
	}
}

func TestCleanupStopsAfterOneBatchWhenExactlyAThousandRowsAreEligible(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	mustExec(t, e.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at)
		SELECT 'b' || i, 'b' || i, $1, 'acc', ($2::timestamptz AT TIME ZONE 'UTC') - (i + 1) * interval '1 minute'
		FROM generate_series(0, 999) AS i`, cleanFamily, cutoffOf(now))

	res := cleanup(t, e, now)

	if res != (auth.CleanupResult{Deleted: 1000, Batches: 1}) {
		t.Fatalf("result = %+v", res)
	}
}

// N1: the cutoff comes from the run time the function receives.
func TestCleanupDerivesTheCutoffFromTheRunTime(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	insertRows(t, e, row{name: "edge", expiresAt: cutoffOf(now)})

	res := cleanup(t, e, now.Add(minute))

	if res != (auth.CleanupResult{Deleted: 1, Batches: 1}) {
		t.Fatalf("result = %+v", res)
	}
}

// refresh-token-cleanup.route.test.ts: the job adds no endpoint, so real tokens go to POST /api/auth/refresh
// before and after a cleanup run (AC6, AB1, AB2, BR2, BR8).
func TestARotatedTokenInsideTheRetentionStillTriggersReuseDetectionAfterCleanup(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.login(e.account("acc")), "refreshToken")
	e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 2 {
		t.Fatalf("rows = %d", n)
	}

	cleanup(t, e, time.Now())
	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})

	wantError(t, rec, 401, "UnauthorizedError", "", "Refresh token reuse detected")
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 2 {
		t.Fatalf("rows after cleanup = %d, want 2", n)
	}
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NOT NULL`); n != 2 {
		t.Fatalf("revoked rows = %d, want 2", n)
	}
}

func TestATokenWhoseRowTheJobDeletedGets401AndNoNewToken(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.login(e.account("acc")), "refreshToken")
	// The PASETO exp is still in the future, so only the row decides. Move the row past the retention.
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = (now() AT TIME ZONE 'UTC') - interval '45 days'`)

	cleanup(t, e, time.Now())
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 0 {
		t.Fatalf("rows after cleanup = %d", n)
	}
	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})

	// SR-BR4: the token reads, the row is gone, so the session ended. The message text stays as the contract says.
	wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED", "Refresh token not recognized")
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 0 {
		t.Fatalf("a new row exists: %d", n)
	}
}

func TestALiveTokenStillRotatesAfterCleanup(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.login(e.account("acc")), "refreshToken")

	cleanup(t, e, time.Now())
	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})

	if rec.Code != 200 {
		t.Fatalf("refresh = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestARevokedTokenInsideTheRetentionIsRefusedAsReuseNotAsUnknown(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.login(e.account("acc")), "refreshToken")
	e.post("/api/auth/logout", map[string]string{"refreshToken": rt})

	cleanup(t, e, time.Now())
	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})

	// The revoked row is inside the retention, so the token is known: the session ended with LOGOUT and the answer says so
	// (SP-BR17). It is not "not recognized", which a deleted row would give.
	wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED", "Session ended")
}
