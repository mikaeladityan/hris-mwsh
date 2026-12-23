package me

import (
	"net/http"
	"testing"
	"time"
)

// expireAbsolute puts the absolute end of the session of the family at the given instant, in the past of the clock. The
// session is not marked ended: nobody refreshed it and the cleanup job did not run yet.
func (e *env) expireAbsolute(family string, at time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE auth_sessions SET started_at = $2, absolute_expires_at = $3 WHERE family_id = $1`,
		family, at.Add(-2*time.Hour), at)
}

// R1 s22-F1, SP-BR13: a session that passed its absolute end but is not marked ended gets no step-up pass. The guard
// reads only a live, unexpired session, so the call answers 403 REAUTH_REQUIRED and changes nothing.
func TestS22_AnExpiredSessionHasNoStepUpPass(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	start := time.Now().UTC().Truncate(time.Millisecond)
	e.stepUp("famA", start)
	e.expireAbsolute("famA", start)
	e.clk.set(start.Add(time.Minute))

	rec := e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famB"), nil)

	wantError(t, rec, 403, "ForbiddenError", "REAUTH_REQUIRED")
	if _, ended := e.sessionEnded("famB"); ended {
		t.Fatal("the session ended on a refused call")
	}
}

// R1 s7-F1, D14: the password entry sets the step-up time only on a live, unexpired session. A session past its absolute
// end answers 401 SESSION_ENDED and keeps its step-up time.
func TestS7_ReauthOnAnExpiredSessionIsRefused(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	start := time.Now().UTC().Truncate(time.Millisecond)
	e.expireAbsolute("famA", start)
	e.clk.set(start.Add(time.Minute))

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": password})

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED")
	if at := scanOne[*time.Time](t, e.pool, `SELECT reauth_at FROM auth_sessions WHERE family_id = 'famA'`); at != nil {
		t.Fatalf("reauth_at = %v on an expired session, want null", at)
	}
}
