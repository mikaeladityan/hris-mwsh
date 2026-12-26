package rbac_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

const stampRoute = "/api/app/rbac/divisions"

// stampAheadOfClock puts the stamp R of the system account one minute ahead of the Postgres clock. R comes from the
// database clock and the test reads the stored value back (CODE r1 S), so the expectations follow the stored precision.
func (e *env) stampAheadOfClock() time.Time {
	e.t.Helper()
	var r time.Time
	if err := e.pool.QueryRow(context.Background(),
		`UPDATE accounts SET sessions_revoked_at = clock_timestamp() + interval '1 minute' WHERE id = $1 RETURNING sessions_revoked_at`,
		e.superID).Scan(&r); err != nil {
		e.t.Fatal(err)
	}
	return r.UTC()
}

// tokenIssuedAt is a real access token of the system account with a live family and the given `iat` (CODE r1 R).
func (e *env) tokenIssuedAt(iat time.Time) string {
	e.t.Helper()
	const family = "famstamprbac"
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, e.superID, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: e.superID, Role: "r", IsSystem: true, Email: "superadmin@test.local", Fid: family},
		auth.IssueOptions{IssuedAt: iat},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// login opens a device session through the shared login path and returns its access token and its `iat`.
func (e *env) login() (token string, iat time.Time) {
	e.t.Helper()
	ctx := context.Background()
	row, err := devicesession.Account(ctx, e.pool, e.superID)
	if err != nil {
		e.t.Fatal(err)
	}
	issuer := devicesession.Issuer{Tokens: e.tokens, AccessTTL: 15 * time.Minute}
	session, err := issuer.Open(ctx, e.pool, row, devicesession.OpenInput{
		Now: time.Now(), Limits: authsettings.Limits{IdleDays: 7, AbsoluteDays: 90},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	claims, err := e.tokens.DecryptAccess(session.AccessToken)
	if err != nil || claims.IssuedAt == nil {
		e.t.Fatalf("the login token: %+v, %v", claims, err)
	}
	return session.AccessToken, claims.IssuedAt.UTC()
}

// SR-AC1: the rbac stamp writer (role change and assignment) stores at least the previous stamp + 1 ms. A real token
// issued at R + 1 ms passes before the stamp and answers 401 after it.
func TestSRAC1_RbacStampAdvancesPastAStampAheadOfTheClock(t *testing.T) {
	e := newEnv(t)
	r := e.stampAheadOfClock()
	tok := e.tokenIssuedAt(r.Add(time.Millisecond)) // issued after R
	wantStatus(t, e.do(http.MethodGet, stampRoute, tok, nil), 200)

	n, err := store.New(e.pool).StampAccountRevocation(context.Background(), e.superID)
	if err != nil || n != 1 {
		t.Fatalf("stamp rows = %d, err = %v", n, err)
	}

	var stamp time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = $1`, e.superID).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if want := r.Add(time.Millisecond); !stamp.UTC().Equal(want) {
		t.Fatalf("stamp = %s, want %s (R + 1 ms)", stamp.UTC().Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	wantError(t, e.do(http.MethodGet, stampRoute, tok, nil), 401, "UnauthorizedError", "")
}

// SR-BR1, clock side (QA F4): from a stamp in the past the rbac writer stores the Postgres clock, not the previous stamp
// + 1 ms and not an older value. The stored stamp lies between two clock reads that surround the writer.
func TestSRBR1_RbacStampFollowsTheClockFromAStampInThePast(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE accounts SET sessions_revoked_at = clock_timestamp() - interval '1 hour' WHERE id = $1`, e.superID); err != nil {
		t.Fatal(err)
	}
	var before, after, stamp time.Time
	if err := e.pool.QueryRow(ctx, `SELECT clock_timestamp()::timestamptz(3)`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	if n, err := store.New(e.pool).StampAccountRevocation(ctx, e.superID); err != nil || n != 1 {
		t.Fatalf("stamp rows = %d, err = %v", n, err)
	}

	if err := e.pool.QueryRow(ctx, `SELECT clock_timestamp()::timestamptz(3)`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT sessions_revoked_at FROM accounts WHERE id = $1`, e.superID).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if stamp.Before(before) || stamp.After(after) {
		t.Fatalf("stamp = %s, want between %s and %s", stamp.UTC().Format(time.RFC3339Nano), before.UTC().Format(time.RFC3339Nano), after.UTC().Format(time.RFC3339Nano))
	}
}

// SR-AC2: a login after the rbac stamp, with the clock still below R, issues `iat` = stamp + 1 ms = R + 2 ms, and that
// token answers 200 on a protected route.
func TestSRAC2_RbacStampThenLoginIatIsAboveTheStamp(t *testing.T) {
	e := newEnv(t)
	r := e.stampAheadOfClock()
	if _, err := store.New(e.pool).StampAccountRevocation(context.Background(), e.superID); err != nil {
		t.Fatal(err)
	}

	tok, iat := e.login()

	if want := r.Add(2 * time.Millisecond); !iat.Equal(want) {
		t.Fatalf("iat = %s, want %s (R + 2 ms)", iat.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	wantStatus(t, e.do(http.MethodGet, stampRoute, tok, nil), 200)
}
