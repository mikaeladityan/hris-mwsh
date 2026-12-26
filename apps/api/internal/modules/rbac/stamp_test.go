package rbac_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

// stampAheadOfClock seeds one account whose revocation stamp R is one minute ahead of the Postgres clock.
func stampAheadOfClock(t *testing.T) (*pgxpool.Pool, time.Time) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil)
	r := time.Now().UTC().Add(time.Minute).Truncate(time.Millisecond)
	dbtest.SetSessionsRevokedAt(t, pool, "acc", r)
	return pool, r
}

func tokenRevokedAt(t *testing.T, pool *pgxpool.Pool, iat time.Time) bool {
	t.Helper()
	state, err := dbstore.New(pool).ReadAuthState(context.Background(), dbstore.ReadAuthStateParams{
		AccountID: "acc", IssuedAt: pgtype.Timestamptz{Time: iat, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return state.Revoked
}

// SR-AC1: the rbac stamp writer (role change and assignment) stores at least the previous stamp + 1 ms.
func TestSRAC1_RbacStampAdvancesPastAStampAheadOfTheClock(t *testing.T) {
	pool, r := stampAheadOfClock(t)

	n, err := store.New(pool).StampAccountRevocation(context.Background(), "acc")
	if err != nil || n != 1 {
		t.Fatalf("stamp rows = %d, err = %v", n, err)
	}

	var stamp time.Time
	if err := pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = 'acc'`).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if want := r.Add(time.Millisecond); !stamp.UTC().Equal(want) {
		t.Fatalf("stamp = %s, want %s (R + 1 ms)", stamp.UTC().Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if !tokenRevokedAt(t, pool, r.Add(time.Millisecond)) {
		t.Fatal("the token issued at R + 1 ms is not revoked; want 401 (iat <= stamp)")
	}
}

// SR-AC2: a login after the rbac stamp, with the clock still below R, issues `iat` = stamp + 1 ms and passes.
func TestSRAC2_RbacStampThenLoginIatIsAboveTheStamp(t *testing.T) {
	pool, r := stampAheadOfClock(t)
	if _, err := store.New(pool).StampAccountRevocation(context.Background(), "acc"); err != nil {
		t.Fatal(err)
	}

	iat, err := devicesession.IssuedAt(context.Background(), pool, "acc", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if want := r.Add(2 * time.Millisecond); !iat.UTC().Equal(want) {
		t.Fatalf("iat = %s, want %s (R + 2 ms)", iat.UTC().Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if tokenRevokedAt(t, pool, iat) {
		t.Fatal("the new token is revoked; want it to pass (iat > stamp)")
	}
}
