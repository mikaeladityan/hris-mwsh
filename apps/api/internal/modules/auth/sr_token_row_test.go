package auth_test

import (
	"context"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// A refresh 401 names the reason when the API can tell it (plan 2026-12-26-session-persistence-retro-defects T10;
// docs/modules/auth/README.md SR-BR4, SR-AC8, SR-AC9). A readable token whose rows are gone answers SESSION_ENDED.
// Every other refusal below has no session code: the route answers the default code UNAUTHORIZED.

// wantNoSessionCode checks a 401 with the default code and no session code.
func wantNoSessionCode(t *testing.T, e *env, body map[string]string, message string, opts ...reqOpt) {
	t.Helper()
	wantError(t, e.post("/api/auth/refresh", body, opts...), 401, "UnauthorizedError", "UNAUTHORIZED", message)
}

// SR-AC8: the cleanup deleted the refresh row and the session row. The token still decrypts.
func TestSRAC8_RowGoneBeforeTheLockAnswersSessionEnded(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(rt)
	mustExec(t, e.pool, `DELETE FROM refresh_tokens WHERE family_id = $1`, fam)
	mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, fam)

	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "SESSION_ENDED", "Refresh token not recognized")
}

// SR-AC8: another request or the cleanup deletes the rows after this refresh read the row and before it took the lock.
func TestSRAC8_RowGoneBetweenTheTwoReadsAnswersSessionEnded(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(rt)
	e.setRefreshHook(func(context.Context) {
		mustExec(t, e.pool, `DELETE FROM refresh_tokens WHERE family_id = $1`, fam)
		mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, fam)
	})

	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "SESSION_ENDED", "Refresh token not recognized")
}

// Green guard: the token row lives and the session row is gone.
func TestSRAC8_SessionRowGoneWithALiveTokenRowAnswersSessionEnded(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, e.familyOf(rt))

	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "SESSION_ENDED", "Session ended")
}

// SR-BR4: a live token row with its session row gone, for an inactive account, has no session code.
// A missing account with a live token row cannot exist: refresh_tokens.account_id is ON DELETE CASCADE,
// so the account delete removes the row first (TestSRAC9_AMissingAccountAnswersNoSessionCode covers that path).
func TestSRBR4_SessionRowGoneWithALiveTokenRowOfAnInactiveAccountAnswersNoSessionCode(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, e.familyOf(rt))
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`)

	wantNoSessionCode(t, e, map[string]string{"refreshToken": rt}, "Refresh token not recognized")
}

// SR-AC9: a missing account is no session end. The rows went with the account.
func TestSRAC9_AMissingAccountAnswersNoSessionCode(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM accounts WHERE id = 'acc'`)

	wantNoSessionCode(t, e, map[string]string{"refreshToken": rt}, "Refresh token not recognized")
}

// SR-AC9: no token in the body and no token in the cookie.
func TestSRAC9_NoTokenInBodyOrCookieAnswersNoSessionCode(t *testing.T) {
	e := newEnv(t)
	e.liveSession("acc", nowMS())

	wantNoSessionCode(t, e, map[string]string{}, "Refresh token required")
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("live rows = %d, want 1", n)
	}
	if n := e.liveSessions("acc"); n != 1 {
		t.Fatalf("live sessions = %d, want 1", n)
	}
}

// SR-AC9: a token that does not decrypt.
func TestSRAC9_AnUnreadableTokenAnswersNoSessionCode(t *testing.T) {
	e := newEnv(t)
	e.liveSession("acc", nowMS())

	wantNoSessionCode(t, e, map[string]string{"refreshToken": "v3.local.garbage"}, "Invalid refresh token")
	if n := e.liveSessions("acc"); n != 1 {
		t.Fatalf("live sessions = %d, want 1", n)
	}
}

// SR-AC9: the claims name another account than the row. The row and its session stay live.
func TestSRAC9_AnAccountMismatchAnswersNoSessionCodeAndKeepsTheRow(t *testing.T) {
	e := newEnv(t)
	rtA := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	e.account("other")
	forged := e.forgeRefresh("other", e.jtiOf(rtA), e.familyOf(rtA))

	wantNoSessionCode(t, e, map[string]string{"refreshToken": forged}, "Refresh token not recognized")
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("live rows of the owner = %d, want 1", n)
	}
	if n := e.liveSessions("acc"); n != 1 {
		t.Fatalf("live sessions of the owner = %d, want 1", n)
	}
}

// SR-AC9: the claims name another family than the row. The row and its session stay live.
func TestSRAC9_AFamilyMismatchAnswersNoSessionCodeAndKeepsTheRow(t *testing.T) {
	e := newEnv(t)
	rtA := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	forged := e.forgeRefresh("acc", e.jtiOf(rtA), "ffffffffffffffffffffffffffffffff")

	wantNoSessionCode(t, e, map[string]string{"refreshToken": forged}, "Refresh token not recognized")
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("live rows of the owner = %d, want 1", n)
	}
	if n := e.liveSessions("acc"); n != 1 {
		t.Fatalf("live sessions of the owner = %d, want 1", n)
	}
}

// SR-AC9: the BFF credential check runs before any token check, even for a token that would answer SESSION_ENDED.
func TestSRAC9_ARefusedBFFCredentialAnswers401BeforeTheTokenCheck(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(rt)
	mustExec(t, e.pool, `DELETE FROM refresh_tokens WHERE family_id = $1`, fam)
	mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, fam)

	rec := e.do("POST", "/api/auth/refresh", map[string]string{"refreshToken": rt}, withHeader("X-BFF-Secret", ""))
	wantError(t, rec, 401, "UnauthorizedError", "UNAUTHORIZED", "BFF credential required")
}

// forgeRefresh makes a readable refresh token with the given claims. Its key is the key of the test service.
func (e *env) forgeRefresh(account, jti, family string) string {
	e.t.Helper()
	raw, err := e.tokens.EncryptRefresh(platformauth.RefreshClaims{Sub: account, JTI: jti, FID: family, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		e.t.Fatal(err)
	}
	return raw
}
