package auth_test

import (
	"testing"
)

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
