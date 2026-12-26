package devicesession_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

// This package needs no Redis slot: it touches only Postgres.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "devicesession"))
}

// futureStamp seeds one account whose revocation stamp R is one minute ahead of the Postgres clock.
// R has the stored precision (milliseconds).
func futureStamp(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil)
	r := time.Now().UTC().Add(time.Minute).Truncate(time.Millisecond)
	dbtest.SetSessionsRevokedAt(t, pool, "acc", r)
	return r
}

func readStamp(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	var stamp time.Time
	if err := pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = 'acc'`).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	return stamp.UTC()
}

// tokenRevoked asks the guard query whether an access token with this `iat` is revoked.
func tokenRevoked(t *testing.T, pool *pgxpool.Pool, iat time.Time) bool {
	t.Helper()
	state, err := dbstore.New(pool).ReadAuthState(context.Background(), dbstore.ReadAuthStateParams{
		AccountID: "acc", IssuedAt: pgtype.Timestamptz{Time: iat, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return state.Revoked
}

// SR-AC1: the stamp is at least the previous stamp + 1 ms, also while the Postgres clock is below it.
func TestSRAC1_DevicesessionStampAdvancesPastAStampAheadOfTheClock(t *testing.T) {
	pool := dbtest.Pool(t)
	r := futureStamp(t, pool)
	tokenIat := r.Add(time.Millisecond) // issued after R

	if err := devicesession.Stamp(context.Background(), pool, "acc"); err != nil {
		t.Fatal(err)
	}

	if got, want := readStamp(t, pool), r.Add(time.Millisecond); !got.Equal(want) {
		t.Fatalf("stamp = %s, want %s (R + 1 ms)", got.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if !tokenRevoked(t, pool, tokenIat) {
		t.Fatal("the token issued at R + 1 ms is not revoked; want 401 (iat <= stamp)")
	}
}

// SR-AC2: a login while the clock is still below R issues `iat` = stamp + 1 ms, and that token passes.
func TestSRAC2_LoginIatFollowsTheStampWhileTheClockIsBehind(t *testing.T) {
	pool := dbtest.Pool(t)
	r := futureStamp(t, pool)
	if err := devicesession.Stamp(context.Background(), pool, "acc"); err != nil {
		t.Fatal(err)
	}

	iat, err := devicesession.IssuedAt(context.Background(), pool, "acc", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if want := r.Add(2 * time.Millisecond); !iat.UTC().Equal(want) {
		t.Fatalf("iat = %s, want %s (R + 2 ms)", iat.UTC().Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if tokenRevoked(t, pool, iat) {
		t.Fatal("the new token is revoked; want it to pass (iat > stamp)")
	}
}
