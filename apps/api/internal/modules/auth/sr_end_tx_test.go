package auth_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// A session end that a refresh makes commits with its activity entry, its notification row, and its push job
// (SR-BR3, plan 2026-12-26-session-persistence-retro-defects T9). The fault tests create a trigger in the cloned test
// database; production code has no seam for them (plan N3).

const fanoutKind = "notification_push_fanout"

// newPushEnv is an env whose service has a real River insert client and the Settings list that makes GENERAL push.
func newPushEnv(t *testing.T) *env {
	t.Helper()
	cleanup := func(pool *pgxpool.Pool) {
		for _, stmt := range []string{
			`DELETE FROM settings_parameter_versions WHERE parameter_key = 'notification.push_types'`,
			`DELETE FROM settings_parameters WHERE key = 'notification.push_types'`,
			`DELETE FROM river_job WHERE kind IN ('notification_push_fanout', 'notification_push_send')`,
		} {
			mustExec(t, pool, stmt)
		}
	}
	e := newEnvWithDeps(t, func(d *deps.Deps) {
		client, err := jobs.NewInsertOnlyClient(d.Pool)
		if err != nil {
			t.Fatal(err)
		}
		d.Pusher = &notify.Pusher{Jobs: client, Reader: platformsettings.NewReader(), Enabled: true}
	})
	cleanup(e.pool)
	t.Cleanup(func() { cleanup(e.pool) })
	mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('notification.push_types', 'notification', 'Types that push', 'object', '{"type":"object"}'::jsonb, ARRAY['global']::settings_scope_level[], now())`)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('notification.push_types', 'global', '{"types":["GENERAL"]}'::jsonb, '2026-01-01', now())`)
	return e
}

// failInsertsInto makes every INSERT into table fail until the returned function runs (also run at cleanup).
func failInsertsInto(t *testing.T, e *env, table string) (restore func()) {
	t.Helper()
	trigger := "sr_fault_" + table
	mustExec(t, e.pool, `CREATE OR REPLACE FUNCTION sr_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'sr fault injection'; END $$`)
	mustExec(t, e.pool, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON %s FOR EACH ROW EXECUTE FUNCTION sr_fault()`, trigger, table))
	done := false
	restore = func() {
		if done {
			return
		}
		done = true
		mustExec(t, e.pool, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON %s`, trigger, table))
	}
	t.Cleanup(restore)
	return restore
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, q, args...)
}

// reuseState is a rotated session and the instant of a presentation of T1 after the grace.
func reuseState(t *testing.T, e *env) (fam, t1 string, at time.Time) {
	t.Helper()
	base := srBase()
	t1 = str(t, e.liveSession("acc", base), "refreshToken")
	fam = e.familyOf(t1)
	d := base.Add(time.Hour)
	e.rotateAtDecision(t1, attemptX, d, d)
	return fam, t1, d.Add(60*time.Second + time.Millisecond)
}

func (e *env) fanoutNaming(notificationID string) int {
	e.t.Helper()
	return e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1 AND args->'notification_ids' ? $2`, fanoutKind, notificationID)
}

// SR-AC6: the reuse end commits with 1 activity entry, 1 notification row, and 1 fan-out job that names the row.
func TestSRAC6_ReuseEndCommitsEntryNotificationAndPushJobTogether(t *testing.T) {
	e := newPushEnv(t)
	fam, t1, at := reuseState(t, e)

	rec := e.refreshAt(t1, attemptX, at, at)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "Refresh token reuse detected")
	wantSessionEnded(t, e, fam, "REUSE")
	if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE email = 'acc@example.test' AND activity = 'LOGOUT' AND description = 'Session ended by reuse detection'`); n != 1 {
		t.Fatalf("activity entries = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("notification rows = %d, want 1", n)
	}
	id := scanOne[string](t, e.pool, `SELECT id::text FROM notifications WHERE account_id = 'acc'`)
	if n := e.fanoutNaming(id); n != 1 {
		t.Fatalf("fan-out jobs that name the notification = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1`, fanoutKind); n != 1 {
		t.Fatalf("fan-out jobs = %d, want 1", n)
	}
}

// SR-AC7: the fan-out insert fails after the notification row. Everything rolls back, the answer is 500, and a retry
// gives 1 entry, 1 notification row, and 1 job.
func TestSRAC7_FailingPushJobInsertRollsBackTheWholeEnd(t *testing.T) {
	e := newPushEnv(t)
	fam, t1, at := reuseState(t, e)
	restore := failInsertsInto(t, e, "river_job")

	rec := e.refreshAt(t1, attemptX, at, at)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if s := e.session(fam); s.Ended != nil {
		t.Fatalf("session ended with %v after the rollback", s.Reason)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, fam); n != 1 {
		t.Fatalf("live rows of the family = %d, want 1 (T2)", n)
	}
	if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE activity = 'LOGOUT'`); n != 0 {
		t.Fatalf("activity entries = %d after the rollback, want 0", n)
	}
	if n := e.count(`SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 0 {
		t.Fatalf("notification rows = %d after the rollback, want 0", n)
	}
	if n := e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1`, fanoutKind); n != 0 {
		t.Fatalf("fan-out jobs = %d after the rollback, want 0", n)
	}

	restore()
	wantError(t, e.refreshAt(t1, attemptX, at, at), 401, "UnauthorizedError", "SESSION_REUSE", "")

	wantSessionEnded(t, e, fam, "REUSE")
	if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE activity = 'LOGOUT'`); n != 1 {
		t.Fatalf("activity entries after the retry = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("notification rows after the retry = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1`, fanoutKind); n != 1 {
		t.Fatalf("fan-out jobs after the retry = %d, want 1", n)
	}
}

// SR-AC7a: for each reason that a refresh finds, a failing activity insert rolls the end back; a retry writes 1 entry
// that names the reason.
func TestSRAC7a_FailingActivityInsertRollsBackTheEnd(t *testing.T) {
	cases := []struct {
		reason, description string
		// arrange returns the family, the token to present, and the decision instant.
		arrange func(t *testing.T, e *env) (fam, token string, at time.Time)
		code    string
	}{
		{"IDLE", "Session ended by the idle limit", func(t *testing.T, e *env) (string, string, time.Time) {
			base := srBase()
			rt := str(t, e.liveSession("acc", base), "refreshToken")
			fam := e.familyOf(rt)
			mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1 AND revoked_at IS NULL`, fam, base.Add(time.Hour))
			return fam, rt, base.Add(2 * time.Hour)
		}, "SESSION_IDLE_EXPIRED"},
		{"ABSOLUTE", "Session ended by the absolute limit", func(t *testing.T, e *env) (string, string, time.Time) {
			base := srBase()
			rt := str(t, e.liveSession("acc", base), "refreshToken")
			fam := e.familyOf(rt)
			abs := base.Add(2 * time.Hour)
			e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
			e.extendLiveRows(fam, abs.Add(24*time.Hour))
			return fam, rt, abs.Add(time.Millisecond)
		}, "SESSION_ABSOLUTE_EXPIRED"},
		{"ACCOUNT_INACTIVE", "Session ended by an inactive account", func(t *testing.T, e *env) (string, string, time.Time) {
			base := srBase()
			rt := str(t, e.liveSession("acc", base), "refreshToken")
			mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`)
			return e.familyOf(rt), rt, base.Add(time.Minute)
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.reason, func(t *testing.T) {
			e := newEnv(t)
			fam, token, at := c.arrange(t, e)
			restore := failInsertsInto(t, e, "logging_activities")

			rec := e.refreshAt(token, attemptY, at, at)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
			}
			if s := e.session(fam); s.Ended != nil {
				t.Fatalf("session ended with %v after the rollback", s.Reason)
			}
			if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, fam); n != 1 {
				t.Fatalf("live rows of the family = %d, want 1", n)
			}

			restore()
			if rec := e.refreshAt(token, attemptY, at, at); rec.Code != http.StatusUnauthorized {
				t.Fatalf("retry status = %d, want 401: %s", rec.Code, rec.Body.String())
			}

			wantSessionEnded(t, e, fam, c.reason)
			if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE activity = 'LOGOUT' AND description = $1`, c.description); n != 1 {
				t.Fatalf("entries that name %s = %d, want 1", c.reason, n)
			}
			if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE activity = 'LOGOUT'`); n != 1 {
				t.Fatalf("LOGOUT entries = %d, want 1", n)
			}
		})
	}
}
