package auth_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// Ported from auth.login-lock.test.ts (code review be r2, r2a-F1, D14): login creates its refresh token under
// the account session lock and reads the account again first. A test transaction holds the lock, so the order of
// the calls is the order in which they queue. The user module owns the real suspend (T12); suspendLikeUserModule
// takes the same lock and writes the same rows.

const lockNamespace = 7302001

// holdLock opens a transaction that holds the account session lock until the test calls release.
func holdLock(t *testing.T, e *env, accountID string) (tx pgx.Tx) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2))`, lockNamespace, accountID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

// waitForWaiters blocks until `count` sessions queue on the advisory lock namespace of the account sessions.
func waitForWaiters(t *testing.T, e *env, count int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND classid = $1
			  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, lockNamespace)
		if n >= count {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("fewer than %d sessions wait on the account session lock", count)
}

// inBackground runs fn on another goroutine and returns its result when the test calls the returned function.
func inBackground[T any](fn func() T) func() T {
	var wg sync.WaitGroup
	var out T
	wg.Add(1)
	go func() {
		defer wg.Done()
		out = fn()
	}()
	return func() T { wg.Wait(); return out }
}

func (e *env) loginInBackground(email string) func() *httptest.ResponseRecorder {
	return inBackground(func() *httptest.ResponseRecorder {
		return e.post("/api/auth/login", map[string]string{"email": email, "password": password})
	})
}

// suspendLikeUserModule suspends the account under the account lock, stamps the revocation time, and revokes its refresh rows.
func (e *env) suspendLikeUserModule(accountID string) func() error {
	return inBackground(func() error {
		ctx := context.Background()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, sql := range []string{
			`SELECT pg_advisory_xact_lock(7302001, hashtext('` + accountID + `'))`,
			`UPDATE accounts SET status = 'SUSPENDED', sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id = '` + accountID + `'`,
			`UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE account_id = '` + accountID + `' AND revoked_at IS NULL`,
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	})
}

func TestASuspendThatCommitsWhileLoginWaitsLeavesNoRefreshToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	tx := holdLock(t, e, "acc")

	result := e.loginInBackground(email)
	waitForWaiters(t, e, 1) // login passed the slow password check and now waits for the lock
	if _, err := tx.Exec(context.Background(), `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	wantError(t, result(), 401, "UnauthorizedError", "", "Invalid credentials")
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 0 {
		t.Fatalf("%d refresh rows", n)
	}
}

func TestAPasswordChangeThatCommitsWhileLoginWaitsGivesNoToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	newHash, err := platformauth.HashPassword("Another1!")
	if err != nil {
		t.Fatal(err)
	}
	tx := holdLock(t, e, "acc")

	result := e.loginInBackground(email)
	waitForWaiters(t, e, 1)
	if _, err := tx.Exec(context.Background(), `UPDATE accounts SET password = $1 WHERE id = 'acc'`, newHash); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	wantError(t, result(), 401, "UnauthorizedError", "", "Invalid credentials")
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 0 {
		t.Fatalf("%d refresh rows", n)
	}
}

func TestLoginFirstThenASuspendLeavesNoLiveToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	tx := holdLock(t, e, "acc")

	login := e.loginInBackground(email)
	waitForWaiters(t, e, 1)
	suspend := e.suspendLikeUserModule("acc")
	waitForWaiters(t, e, 2)
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	if rec := login(); rec.Code != 200 {
		t.Fatalf("login = %d: %s", rec.Code, rec.Body.String())
	}
	if err := suspend(); err != nil {
		t.Fatal(err)
	}
	if all, live := countTokens(t, e.pool, `account_id = 'acc'`), countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); all != 1 || live != 0 {
		t.Fatalf("rows = %d, live = %d, want 1 and 0", all, live)
	}
}

func TestASuspendFirstThenLoginIsRefusedAndCreatesNoToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	tx := holdLock(t, e, "acc")

	suspend := e.suspendLikeUserModule("acc")
	waitForWaiters(t, e, 1)
	login := e.loginInBackground(email)
	waitForWaiters(t, e, 2)
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	if err := suspend(); err != nil {
		t.Fatal(err)
	}
	wantError(t, login(), 401, "UnauthorizedError", "", "Invalid credentials")
	if n := countTokens(t, e.pool, `account_id = 'acc'`); n != 0 {
		t.Fatalf("%d refresh rows", n)
	}
}

func TestAnActiveAccountStillLogsInAndTheClaimsComeFromTheRowReadUnderTheLock(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	data := e.login(email)

	user := data["user"].(map[string]any)
	if user["email"] != email || user["status"] != "ACTIVE" || user["role"] != "staffrole" || user["is_system"] != false {
		t.Fatalf("user = %v", user)
	}
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("live rows = %d", n)
	}
}

// auth.access-revocation.test.ts, "ordering under the account session lock": a logout with the token that a
// refresh rotated under the lock ends the family (r5-g1-F1), and a refresh that read the old Role before a
// waiting role change gets a token that the role change ends (L168).
func TestALogoutWithATokenARefreshRotatedUnderTheLockEndsTheFamily(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	tx := holdLock(t, e, "acc")

	// The refresh queues first and wins the lock; the logout read the token as current before it queued.
	refresh := inBackground(func() *httptest.ResponseRecorder {
		return e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})
	})
	waitForWaiters(t, e, 1)
	logout := inBackground(func() *httptest.ResponseRecorder {
		return e.post("/api/auth/logout", map[string]string{"refreshToken": rt})
	})
	waitForWaiters(t, e, 2)
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	refreshed, loggedOut := refresh(), logout()

	if refreshed.Code != 200 || loggedOut.Code != 200 {
		t.Fatalf("refresh = %d, logout = %d", refreshed.Code, loggedOut.Code)
	}
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("%d live rows after the logout", n)
	}
	access := str(t, dataOf(t, refreshed), "accessToken")
	if rec := e.get("/api/auth/me", withBearer(access)); rec.Code != 401 {
		t.Fatalf("the rotated access token still works: %d", rec.Code)
	}
}

func TestARefreshThatReadTheOldRoleBeforeAWaitingRoleChangeGetsATokenTheChangeEnds(t *testing.T) {
	e := newEnv(t)
	rank := 20
	dbtest.SeedPosition(t, e.pool, "staff2", &rank, false)
	dbtest.SeedRole(t, e.pool, "otherrole", "unit", "staff2", nil)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	tx := holdLock(t, e, "acc")

	refresh := inBackground(func() *httptest.ResponseRecorder {
		return e.post("/api/auth/refresh", map[string]string{"refreshToken": rt})
	})
	waitForWaiters(t, e, 1)
	change := inBackground(func() error {
		ctx := context.Background()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, sql := range []string{
			`SELECT pg_advisory_xact_lock(7302001, hashtext('acc'))`,
			`UPDATE accounts SET role_id = 'otherrole', sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id = 'acc'`,
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	})
	waitForWaiters(t, e, 2)
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	refreshed := refresh()
	if err := change(); err != nil {
		t.Fatal(err)
	}

	if refreshed.Code != 200 {
		t.Fatalf("refresh = %d: %s", refreshed.Code, refreshed.Body.String())
	}
	access := str(t, dataOf(t, refreshed), "accessToken")
	if claims, _ := e.tokens.DecryptAccess(access); claims.Role != "staffrole" {
		t.Fatalf("the refreshed token names role %q, want the old role", claims.Role)
	}
	if rec := e.get("/api/auth/me", withBearer(access)); rec.Code != 401 {
		t.Fatalf("the token of the old role still works: %d", rec.Code)
	}
	fresh := e.login(email)
	if claims, _ := e.tokens.DecryptAccess(str(t, fresh, "accessToken")); claims.Role != "otherrole" {
		t.Fatalf("a new login names role %q", claims.Role)
	}
	if rec := e.get("/api/auth/me", withBearer(str(t, fresh, "accessToken"))); rec.Code != 200 {
		t.Fatalf("the new token = %d %s", rec.Code, rec.Body.String())
	}
}
