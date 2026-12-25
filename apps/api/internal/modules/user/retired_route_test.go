package user_test

import (
	"net/http"
	"testing"
)

// UA-AC2 (H06): the route `POST /api/app/users/{id}/reset-password` is retired. It answers 404 with a body and
// without one, and the password and the sessions of the account stay as they were.
func TestUA_AC2_ResetPasswordRouteIsRetired(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	target := e.account(1, "ACTIVE", roleRegular, "Target")
	e.deviceSession(target, "fam-target")
	before := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, target)
	path := base + "/" + target + "/reset-password"

	t.Run("with a body", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPost, path, e.superToken(), map[string]any{"password": strongPassword}), 404)
	})
	t.Run("without a body", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPost, path, e.superToken(), nil), 404)
	})
	t.Run("nothing changed", func(t *testing.T) {
		if got := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, target); got != before {
			t.Fatal("the password changed through a retired route")
		}
		if e.liveTokens(target) != 1 {
			t.Fatal("a retired route revoked the sessions")
		}
		if n := queryOne[int](e, `SELECT count(*)::int FROM auth_sessions WHERE family_id = 'fam-target' AND ended_at IS NULL AND end_reason IS NULL`); n != 1 {
			t.Fatalf("the session of the target ended or got an end reason: %d active rows, want 1", n)
		}
	})
}
