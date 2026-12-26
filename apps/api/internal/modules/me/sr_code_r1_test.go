package me

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// SR-AC11, CODE r1 C, SR-BR5: a session whose row is gone while the token still passes the guard (the race of the reauth)
// keeps 401 SESSION_ENDED, with a wrong or a right password.
func TestCodeR1C_ReauthOfAnEndedSessionAnswersSessionEndedWithAnyPassword(t *testing.T) {
	for name, pw := range map[string]string{"wrong password": "WrongPass1!", "right password": password} {
		t.Run(name, func(t *testing.T) {
			e, tokenA := sessionsEnv(t)
			mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = 'famA'`)

			rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": pw})

			wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED")
		})
	}
}

// CODE r1 I: a stored hash that VerifyPassword cannot parse is an internal error, not PASSWORD_INCORRECT.
func TestCodeR1I_ReauthWithABrokenStoredHashAnswers500(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	mustExec(t, e.pool, `UPDATE accounts SET password = 'not-a-phc-hash' WHERE id = 'a1'`)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": password})

	wantError(t, rec, 500, "InternalServerError", "INTERNAL_SERVER_ERROR")
	wantInternalMessage(t, rec)
}

// wantInternalMessage checks the message of the 500 answer of httpx: no detail of the error reaches the client.
func wantInternalMessage(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if m := decode(t, rec)["message"]; m != "Internal Server Error" {
		t.Fatalf("message = %v, want Internal Server Error", m)
	}
}

func TestCodeR1I_ChangePasswordWithABrokenStoredHashAnswers500(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	tok := e.token("a1")
	mustExec(t, e.pool, `UPDATE accounts SET password = 'not-a-phc-hash' WHERE id = 'a1'`)

	rec := e.as(tok, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})

	wantError(t, rec, 500, "InternalServerError", "INTERNAL_SERVER_ERROR")
	wantInternalMessage(t, rec)
}
