package auth_test

import (
	"testing"
)

// E-AC36 (BR23): the login of an account with the flag answers must_change_password true in the user, and
// the session bootstrap (GET /api/auth/me) answers it too. An account without the flag answers false.
func TestE_AC36_LoginAndMeReturnTheMustChangePasswordFlag(t *testing.T) {
	e := newEnv(t)
	flagged := e.account("flagged")
	free := e.account("free")
	mustExec(t, e.pool, `UPDATE accounts SET must_change_password = true WHERE id = 'flagged'`)

	for _, tc := range []struct {
		email string
		want  bool
	}{{flagged, true}, {free, false}} {
		session := e.login(tc.email)
		user := session["user"].(map[string]any)
		if got, present := user["must_change_password"]; !present || got != tc.want {
			t.Fatalf("login of %s: must_change_password = %v (present %v), want %v", tc.email, got, present, tc.want)
		}
		rec := e.get("/api/auth/me", withBearer(str(t, session, "accessToken")))
		if rec.Code != 200 {
			t.Fatalf("GET /api/auth/me = %d: %s", rec.Code, rec.Body.String())
		}
		account := dataOf(t, rec)["account"].(map[string]any)
		if got, present := account["must_change_password"]; !present || got != tc.want {
			t.Fatalf("me of %s: must_change_password = %v (present %v), want %v", tc.email, got, present, tc.want)
		}
	}
}
