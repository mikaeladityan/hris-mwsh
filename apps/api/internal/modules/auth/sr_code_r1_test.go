package auth_test

import (
	"context"
	"testing"
)

// CODE r1 B, SR-BR4: a readable token whose refresh row is gone answers SESSION_ENDED only for an active account. A
// suspended or missing account answers 401 with no session code, before and after the lock.
func TestCodeR1B_RowGoneAnswersByAccountStatus(t *testing.T) {
	cases := []struct {
		name, account, code string
	}{
		{"active", `SELECT 1`, "SESSION_ENDED"},
		{"inactive", `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`, "UNAUTHORIZED"},
		{"missing", `DELETE FROM accounts WHERE id = 'acc'`, "UNAUTHORIZED"},
	}
	for _, c := range cases {
		// Each delete is scoped to the family of the test (CODE r1 M).
		deleteRows := func(t *testing.T, e *env, fam string) {
			mustExec(t, e.pool, `DELETE FROM refresh_tokens WHERE family_id = $1`, fam)
			mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = $1`, fam)
			mustExec(t, e.pool, c.account)
		}
		t.Run(c.name+" before the lock", func(t *testing.T) {
			e := newEnv(t)
			rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
			deleteRows(t, e, e.familyOf(rt))

			wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", c.code, "Refresh token not recognized")
		})
		t.Run(c.name+" after the lock", func(t *testing.T) {
			e := newEnv(t)
			rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
			// The hook runs between the first read and the lock; the first read already passed. The lock path reads again.
			fam := e.familyOf(rt)
			e.setRefreshHook(func(context.Context) { deleteRows(t, e, fam) })

			wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", c.code, "Refresh token not recognized")
		})
	}
}

// CODE r1 A, SR-BR2: the push settings version of a REUSE end is picked by the decision date, not the host date.
// The version starts on the decision day; the host clock reads the day before.
func TestCodeR1A_ReuseEndPicksThePushVersionByTheDecisionDate(t *testing.T) {
	e := newPushEnv(t)
	fam, t1, at := reuseState(t, e)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'notification.push_types'`)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('notification.push_types', 'global', '{"types":["GENERAL"]}'::jsonb, $1::date, now())`, at.Format("2006-01-02"))
	host := at.AddDate(0, 0, -1)

	rec := e.refreshAt(t1, attemptX, at, host)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "Refresh token reuse detected")
	wantSessionEnded(t, e, fam, "REUSE")
	if n := e.count(`SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("notification rows = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1`, fanoutKind); n != 1 {
		t.Fatalf("fan-out jobs = %d, want 1", n)
	}
}
