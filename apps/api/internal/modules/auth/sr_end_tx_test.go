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
	fam, t1, _, at = reuseStateWithT2(t, e)
	return fam, t1, at
}

// reuseStateWithT2 is reuseState that also returns the refresh token T2 that the rotation issued.
func reuseStateWithT2(t *testing.T, e *env) (fam, t1, t2 string, at time.Time) {
	t.Helper()
	base := srBase()
	t1 = str(t, e.liveSession("acc", base), "refreshToken")
	fam = e.familyOf(t1)
	d := base.Add(time.Hour)
	t2 = e.rotateAtDecision(t1, attemptX, d, d)
	return fam, t1, t2, d.Add(60*time.Second + time.Millisecond)
}

func (e *env) fanoutNaming(notificationID string) int {
	e.t.Helper()
	return e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1 AND args->'notification_ids' ? $2`, fanoutKind, notificationID)
}

// SR-AC6: the reuse end writes 1 activity entry, 1 notification row, and 1 fan-out job that names the row. This test checks
// the counts and the link. SR-AC7 is the atomicity check: a failing write rolls all three back.
func TestSRAC6_ReuseEndCommitsEntryNotificationAndPushJobTogether(t *testing.T) {
	e := newPushEnv(t)
	fam, t1, at := reuseState(t, e)

	rec := e.refreshAt(t1, attemptX, at, at)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "Refresh token reuse detected")
	wantSessionEnded(t, e, fam, "REUSE")
	// CODE r5 F1: count every LOGOUT entry of the account, whatever its description; a later write would show here.
	if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE email = 'acc@example.test' AND activity = 'LOGOUT'`); n != 1 {
		t.Fatalf("LOGOUT entries of the account = %d, want 1", n)
	}
	if desc := scanOne[string](t, e.pool, `SELECT description FROM logging_activities WHERE email = 'acc@example.test' AND activity = 'LOGOUT'`); desc != "Session ended by reuse detection" {
		t.Fatalf("LOGOUT description = %q, want %q", desc, "Session ended by reuse detection")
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

	// QA F1: no write runs after the commit. The ended session row, the activity entry, the notification row, and the
	// fan-out job carry the same transaction id (xmin): one commit wrote all four.
	xmins := map[string]string{
		"auth_sessions":      scanOne[string](t, e.pool, `SELECT xmin::text FROM auth_sessions WHERE family_id = $1`, fam),
		"logging_activities": scanOne[string](t, e.pool, `SELECT xmin::text FROM logging_activities WHERE email = 'acc@example.test' AND activity = 'LOGOUT'`),
		"notifications":      scanOne[string](t, e.pool, `SELECT xmin::text FROM notifications WHERE account_id = 'acc'`),
		"river_job":          scanOne[string](t, e.pool, `SELECT xmin::text FROM river_job WHERE kind = $1`, fanoutKind),
	}
	for table, x := range xmins {
		if x != xmins["auth_sessions"] {
			t.Fatalf("transaction ids differ, the writes are not one commit: %v (%s)", xmins, table)
		}
	}
}

// wantReuseEndWritesNothing checks a reuse end that rolled back: the session lives with T2 and nothing was written.
func wantReuseEndWritesNothing(t *testing.T, e *env, fam, t2 string) {
	t.Helper()
	if s := e.session(fam); s.Ended != nil {
		t.Fatalf("session ended with %v after the rollback", s.Reason)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, fam); n != 1 {
		t.Fatalf("live rows of the family = %d, want 1 (T2)", n)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL AND jti = $2`, fam, e.jtiOf(t2)); n != 1 {
		t.Fatalf("live rows of the family with the T2 JTI = %d, want 1: the live row is not T2", n)
	}
	wantReuseEndRows(t, e, 0)
}

// wantReuseEndRows checks the count of activity entries, notification rows, and fan-out jobs of a reuse end.
func wantReuseEndRows(t *testing.T, e *env, want int) {
	t.Helper()
	if n := e.count(`SELECT count(*)::int FROM logging_activities WHERE activity = 'LOGOUT'`); n != want {
		t.Fatalf("activity entries = %d, want %d", n, want)
	}
	if n := e.count(`SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != want {
		t.Fatalf("notification rows = %d, want %d", n, want)
	}
	if n := e.count(`SELECT count(*)::int FROM river_job WHERE kind = $1`, fanoutKind); n != want {
		t.Fatalf("fan-out jobs = %d, want %d", n, want)
	}
}

// SR-AC7 (and CODE r1 J, O): the reuse end writes its activity entry, its notification row, and its fan-out job. A
// failing insert into any of the three rolls everything back, the answer is 500, T2 stays live, and a retry gives 1 of each.
func TestSRAC7_FailingInsertRollsBackTheWholeReuseEnd(t *testing.T) {
	for _, table := range []string{"river_job", "notifications", "logging_activities"} {
		t.Run(table, func(t *testing.T) {
			e := newPushEnv(t)
			fam, t1, t2, at := reuseStateWithT2(t, e)
			restore := failInsertsInto(t, e, table)

			rec := e.refreshAt(t1, attemptX, at, at)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
			}
			wantReuseEndWritesNothing(t, e, fam, t2)

			restore()
			wantError(t, e.refreshAt(t1, attemptX, at, at), 401, "UnauthorizedError", "SESSION_REUSE", "")

			wantSessionEnded(t, e, fam, "REUSE")
			wantReuseEndRows(t, e, 1)
		})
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
		}, "UNAUTHORIZED"}, // an inactive account gets the default code: the answer does not name the status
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
			wantError(t, e.refreshAt(token, attemptY, at, at), 401, "UnauthorizedError", c.code, "")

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
