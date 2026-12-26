package devicesession_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

const stampKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// This package needs no Redis slot: it touches only Postgres.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "devicesession"))
}

// stampEnv is one account "acc" whose revocation stamp R is one minute ahead of the Postgres clock, and a protected route
// behind the real Authenticate guard.
type stampEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	tokens *auth.Tokens
	route  http.Handler
	r      time.Time
}

// newStampEnv takes R from the database clock and reads the stored value back (CODE r1 S), so the expectations follow
// the stored precision and not the clock of the Go host.
func newStampEnv(t *testing.T) *stampEnv {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil)
	var r time.Time
	if err := pool.QueryRow(context.Background(),
		`UPDATE accounts SET sessions_revoked_at = clock_timestamp() + interval '1 minute' WHERE id = 'acc' RETURNING sessions_revoked_at`).Scan(&r); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(stampKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tokens})
	ok := httpx.Handler(func(w http.ResponseWriter, _ *http.Request) error {
		httpx.WriteSuccess(w, http.StatusOK, map[string]string{"ok": "yes"})
		return nil
	})
	return &stampEnv{t: t, pool: pool, tokens: tokens, route: httpx.Base(guard.Authenticate(ok)), r: r.UTC()}
}

// status sends one request with the token to the protected route.
func (e *stampEnv) status(token string) int {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.route.ServeHTTP(rec, req)
	return rec.Code
}

// tokenIssuedAt is a real access token of "acc" with a live family and the given `iat` (CODE r1 R).
func (e *stampEnv) tokenIssuedAt(iat time.Time) string {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-famstamp", "acc", "famstamp", time.Hour, false)
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{Sub: "acc", Role: "role", Email: "acc@example.test", Fid: "famstamp"},
		auth.IssueOptions{IssuedAt: iat})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *stampEnv) readStamp() time.Time {
	e.t.Helper()
	var stamp time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT sessions_revoked_at FROM accounts WHERE id = 'acc'`).Scan(&stamp); err != nil {
		e.t.Fatal(err)
	}
	return stamp.UTC()
}

// login opens a device session through the shared login path and returns its access token and its `iat`.
func (e *stampEnv) login() (token string, iat time.Time) {
	e.t.Helper()
	ctx := context.Background()
	row, err := devicesession.Account(ctx, e.pool, "acc")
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

// SR-AC1: the stamp is at least the previous stamp + 1 ms, also while the Postgres clock is below it. A real token issued
// at R + 1 ms passes before the stamp and answers 401 after it.
func TestSRAC1_DevicesessionStampAdvancesPastAStampAheadOfTheClock(t *testing.T) {
	e := newStampEnv(t)
	tok := e.tokenIssuedAt(e.r.Add(time.Millisecond)) // issued after R
	if got := e.status(tok); got != 200 {
		t.Fatalf("before the stamp: status = %d, want 200", got)
	}

	if err := devicesession.Stamp(context.Background(), e.pool, "acc"); err != nil {
		t.Fatal(err)
	}

	if got, want := e.readStamp(), e.r.Add(time.Millisecond); !got.Equal(want) {
		t.Fatalf("stamp = %s, want %s (R + 1 ms)", got.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if got := e.status(tok); got != 401 {
		t.Fatalf("after the stamp: status = %d, want 401 (iat <= stamp)", got)
	}
}

// SR-BR1, clock side (QA F4): from a stamp in the past the writer stores the Postgres clock, not the previous stamp + 1 ms
// and not an older value. The stored stamp lies between two clock reads that surround the writer (millisecond precision).
func TestSRBR1_DevicesessionStampFollowsTheClockFromAStampInThePast(t *testing.T) {
	// No newStampEnv: its stamp is ahead of the clock, and the trigger accounts_sessions_revoked_at_monotonic refuses a
	// lower stamp. The seeded account has no stamp (NULL), so the test sets one in the past.
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil)
	e := &stampEnv{t: t, pool: pool}
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE accounts SET sessions_revoked_at = clock_timestamp() - interval '1 hour' WHERE id = 'acc'`); err != nil {
		t.Fatal(err)
	}
	var past bool
	if err := pool.QueryRow(ctx, `SELECT sessions_revoked_at < clock_timestamp() - interval '59 minutes' FROM accounts WHERE id = 'acc'`).Scan(&past); err != nil || !past {
		t.Fatalf("the stamp is not in the past: %v, %v", past, err)
	}
	var before, after time.Time
	if err := e.pool.QueryRow(ctx, `SELECT clock_timestamp()::timestamptz(3)`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	if err := devicesession.Stamp(ctx, e.pool, "acc"); err != nil {
		t.Fatal(err)
	}

	if err := e.pool.QueryRow(ctx, `SELECT clock_timestamp()::timestamptz(3)`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if got := e.readStamp(); got.Before(before.UTC()) || got.After(after.UTC()) {
		t.Fatalf("stamp = %s, want between %s and %s", got.Format(time.RFC3339Nano), before.UTC().Format(time.RFC3339Nano), after.UTC().Format(time.RFC3339Nano))
	}
}

// SR-AC2: a login while the clock is still below R issues `iat` = stamp + 1 ms = R + 2 ms, and that token answers 200.
func TestSRAC2_LoginIatFollowsTheStampWhileTheClockIsBehind(t *testing.T) {
	e := newStampEnv(t)
	if err := devicesession.Stamp(context.Background(), e.pool, "acc"); err != nil {
		t.Fatal(err)
	}

	tok, iat := e.login()

	if want := e.r.Add(2 * time.Millisecond); !iat.Equal(want) {
		t.Fatalf("iat = %s, want %s (R + 2 ms)", iat.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if got := e.status(tok); got != 200 {
		t.Fatalf("the new token: status = %d, want 200 (iat > stamp)", got)
	}
}
