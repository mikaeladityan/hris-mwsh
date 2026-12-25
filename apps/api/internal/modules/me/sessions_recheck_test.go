package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Review fixes of Session persistence (retro s7-F1, s7-F2, s6-F1, s7-F3). The service methods run under the account lock.
// These tests put the account in the state that a request sees after it waited for the lock: a password change or an end
// committed first. They need Postgres and Redis (CI only).

func wantAppError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want *httpx.AppError %d %s", err, status, code)
	}
	if app.Status != status || app.Code != code {
		t.Fatalf("error = %d %q, want %d %q", app.Status, app.Code, status, code)
	}
}

// endCaller makes the state after a password change that committed first: the caller family is ended and a new family
// of the same account is live (SP-BR10).
func (e *env) endCaller(family, replacement string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE auth_sessions SET ended_at = now(), end_reason = 'PASSWORD_CHANGED' WHERE family_id = $1`, family)
	mustExec(e.t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = $1`, family)
	e.seedSession("a1", replacement)
}

// s7-F1: a stale end-others request must end nothing and answer 401. Before the fix it ended the replacement session.
func TestEndOthersAfterPasswordChangeKeepsNewSession(t *testing.T) {
	e, _ := sessionsEnv(t)
	e.endCaller("famA", "famNew")
	e.stepUp("famA", time.Now())

	_, err := newService(e.d).endOtherSessions(context.Background(), "a1", "famA")

	wantAppError(t, err, http.StatusUnauthorized, "SESSION_ENDED")
	if reason, ended := e.sessionEnded("famNew"); ended {
		t.Fatalf("the replacement session ended with %s", reason)
	}
	if n := e.liveRows("famNew"); n != 1 {
		t.Fatalf("live refresh rows of the replacement = %d, want 1", n)
	}
}

// sp-r1-r1-s1-F1: the request starts while the caller session is live and waits for the account lock. A password change
// holds that lock, ends the caller session, makes the replacement, and commits. The request then runs its check under the
// lock: 401 and the replacement stays. A check before the lock, or no check, would end the replacement session.
func TestEndOthersWaitingOnTheLockSeesAPasswordChangeThatCommitsFirst(t *testing.T) {
	e, _ := sessionsEnv(t)
	e.stepUp("famA", time.Now())
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := store.New(tx).LockAccountSessions(ctx, "a1"); err != nil {
		t.Fatal(err)
	}
	// The backend of the holder. Only a backend that THIS transaction blocks counts as the request that waits: an advisory
	// lock wait of another test database in the cluster must not end the polling (retro sp-r2-r2-s0-F1).
	var holderPID int32
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		ended int
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		n, err := newService(e.d).endOtherSessions(ctx, "a1", "famA")
		done <- outcome{n, err}
	}()

	// The caller session is still live while the request waits for the lock.
	deadline := time.Now().Add(5 * time.Second)
	for scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_stat_activity WHERE $1::int = ANY (pg_blocking_pids(pid))`, holderPID) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the request never waited for the lock of the password change")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ended := e.sessionEnded("famA"); ended {
		t.Fatal("the caller session ended before the password change committed")
	}

	if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET ended_at = now(), end_reason = 'PASSWORD_CHANGED' WHERE family_id = 'famA'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = 'famA'`); err != nil {
		t.Fatal(err)
	}
	e.seedSession("a1", "famNew")
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-done:
		wantAppError(t, got.err, http.StatusUnauthorized, "SESSION_ENDED")
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not finish after the password change committed")
	}
	if reason, ended := e.sessionEnded("famNew"); ended {
		t.Fatalf("the replacement session ended with %s", reason)
	}
	if n := e.liveRows("famNew"); n != 1 {
		t.Fatalf("live refresh rows of the replacement = %d, want 1", n)
	}
}

// s7-F1: the end of one session checks the caller under the lock as well.
func TestEndSessionRechecksCallerUnderLock(t *testing.T) {
	e, _ := sessionsEnv(t)
	e.endCaller("famA", "famNew")
	e.stepUp("famA", time.Now())

	_, err := newService(e.d).endSession(context.Background(), "a1", "famA", e.sessionID("famB"))

	wantAppError(t, err, http.StatusUnauthorized, "SESSION_ENDED")
	if _, ended := e.sessionEnded("famB"); ended {
		t.Fatal("the target session ended for a caller that no longer has a session")
	}
}

// s7-F1: the step-up window is read again under the lock. A caller with an old step-up gets 403 and changes nothing.
func TestEndSessionRechecksStepUpUnderLock(t *testing.T) {
	e, _ := sessionsEnv(t)
	e.stepUp("famA", time.Now().Add(-6*time.Minute))
	svc := newService(e.d)

	_, err := svc.endSession(context.Background(), "a1", "famA", e.sessionID("famB"))
	wantAppError(t, err, http.StatusForbidden, "REAUTH_REQUIRED")
	_, err = svc.endOtherSessions(context.Background(), "a1", "famA")
	wantAppError(t, err, http.StatusForbidden, "REAUTH_REQUIRED")

	for _, family := range []string{"famB", "famC"} {
		if _, ended := e.sessionEnded(family); ended {
			t.Fatalf("the session %s ended without a valid step-up", family)
		}
	}
}

// s7-F2: a session whose refresh rows all expired (idle) but whose row is not marked ended gets no step-up.
func TestReauthRejectsSessionWithNoLiveRefreshRow(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = (now() AT TIME ZONE 'UTC') - interval '1 minute' WHERE family_id = 'famA'`)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": password})

	wantStatus(t, rec, 401)
	if at := scanOne[*time.Time](t, e.pool, `SELECT reauth_at FROM auth_sessions WHERE family_id = 'famA'`); at != nil {
		t.Fatalf("reauth_at = %v, want null for a session with no live refresh row", at)
	}
}

// s6-F1, s7-F3: the list has no cap. With 101 live sessions the oldest one is still there, and the current one is marked.
func TestListKeepsEveryLiveSession(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	for i := range 100 {
		e.seedSession("a1", fmt.Sprintf("famBulk%03d", i))
	}
	mustExec(t, e.pool, `UPDATE auth_sessions SET last_seen_at = now() - interval '30 days' WHERE family_id = 'famA'`)

	items := objectOf(t, e.as(tokenA, http.MethodGet, sessionsPath, nil))["items"].([]any)

	if len(items) != 103 {
		t.Fatalf("rows = %d, want 103 (A, B, C, and 100 more)", len(items))
	}
	current := 0
	currentID := ""
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["current"] == true {
			current++
			currentID, _ = item["id"].(string)
		}
	}
	if current != 1 {
		t.Fatalf("current rows = %d, want 1 although the current session is the oldest", current)
	}
	// Retro sp-r1-r1-s1-F2: the one marked row is the session of the caller, not another one.
	if want := e.sessionID("famA"); currentID != want {
		t.Fatalf("the current row is %q, want the caller session %q", currentID, want)
	}
}
