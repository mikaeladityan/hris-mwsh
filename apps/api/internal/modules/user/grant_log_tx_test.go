package user_test

import (
	"net/http"
	"slices"
	"testing"
)

// failGrantLog installs a trigger that refuses every act-as grant log row, and removes it at the end of the test.
func (e *env) failGrantLog() {
	e.t.Helper()
	e.exec(`CREATE OR REPLACE FUNCTION fail_grant_log() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure'; END $$`)
	e.exec(`CREATE TRIGGER fail_grant_log BEFORE INSERT ON logging_activities FOR EACH ROW WHEN (NEW.description LIKE 'Act-as grant%') EXECUTE FUNCTION fail_grant_log()`)
	e.t.Cleanup(func() {
		e.exec(`DROP TRIGGER IF EXISTS fail_grant_log ON logging_activities`)
		e.exec(`DROP FUNCTION IF EXISTS fail_grant_log()`)
	})
}

// BR-L1 (act-as grant lines): the grant log lines commit with the grant. Given a forced error on the log insert,
// when a system caller saves or revokes a grant, then the answer is 500, the grant rows stay as they were, and no
// grant log row exists.
func TestGrantLogRowsRollBackWithTheGrant(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	dev := e.token(accSuper, true)

	t.Run("a failed log row rolls back the save", func(t *testing.T) {
		e.exec(`TRUNCATE logging_activities`)
		e.failGrantLog()

		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}), 500)

		if rows := e.grantRows(); len(rows) != 0 {
			t.Fatalf("grant rows = %v, want none", rows)
		}
		if n := queryOne[int](e, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Act-as grant%'`); n != 0 {
			t.Fatalf("grant log rows = %d, want 0", n)
		}
	})

	t.Run("a failed log row rolls back the revoke", func(t *testing.T) {
		e.exec(`DROP TRIGGER IF EXISTS fail_grant_log ON logging_activities`)
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}), 200)
		e.exec(`TRUNCATE logging_activities`)
		e.failGrantLog()

		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 500)

		if rows := e.grantRows(); !slices.Equal(rows, []string{grantD1}) {
			t.Fatalf("grant rows = %v, want [%s]", rows, grantD1)
		}
		if n := queryOne[int](e, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Act-as grant%'`); n != 0 {
			t.Fatalf("grant log rows = %d, want 0", n)
		}
	})
}
