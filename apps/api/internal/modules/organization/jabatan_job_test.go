package organization_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The tests of the Jabatan sync job (T24, BR12, BR13). A job run takes a fixed clock, so a date is a value of the
// test and never the wall clock. Fixtures come from env: the employee account starts on role "role" (J1), the
// Jabatan of the new primary row is "role2" (J2, key employee:read), and the actor "hr" decides the change.

// syncAt returns the job service with a clock fixed at noon of the date.
func (e *env) syncAt(day string) *organization.JabatanSync {
	return organization.NewJabatanSync(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)),
		func() time.Time { return date(day).Add(12 * time.Hour) }, "UTC")
}

func (e *env) runSync(day string) organization.SyncResult {
	e.t.Helper()
	res, err := e.syncAt(day).Run(context.Background())
	if err != nil {
		e.t.Fatalf("sync run on %s: %v", day, err)
	}
	return res
}

// futureChange gives an employee a primary row that is effective today in J1 and a primary row to J2 that starts
// on the date. The actor is "hr". It returns the employee id and the id of the future row.
func (e *env) futureChange(start string) (employeeID, rowID string) {
	e.t.Helper()
	employeeID = e.employee(e.companyA, "ACTIVE")
	e.mustAdd(e.hr(), employeeID, e.input("2026-12-22"))
	in := e.input(start)
	in.DivisionID = div2ID
	rowID = e.mustAdd(e.hr(), employeeID, in)
	return employeeID, rowID
}

func (e *env) roleOf(employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT role_id FROM accounts WHERE id = $1`, e.accountOf(employeeID))
}

func (e *env) sessionsOf(employeeID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, e.accountOf(employeeID))
}

func (e *env) notificationsOf(accountID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1`, accountID)
}

// logLines counts the log lines of the job for one assignment row. The row id is unique; an employee number is not,
// because the log table is not reset between tests.
func (e *env) logLines(rowID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities
		WHERE email = 'system@system.local' AND description LIKE $1`, "%"+rowID+"%")
}

func (e *env) live(rowID string) bool {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE id = $1 AND cancelled_at IS NULL`, rowID) == 1
}

// seedSession gives the account of the employee one refresh token, so a revoke is visible.
func (e *env) seedSession(employeeID string) {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+employeeID, e.accountOf(employeeID), "fam-"+employeeID[:8], time.Hour, false)
}

func TestO_AC17_TheJobAppliesAFuturePrimaryChangeOnItsStartDate(t *testing.T) {
	e := newEnv(t)
	employeeID, _ := e.futureChange("2027-01-01")
	j1, j2 := e.roleOf(employeeID), "role2"
	e.seedSession(employeeID)

	if res := e.runSync("2026-12-31"); res.Applied != 0 || e.roleOf(employeeID) != j1 {
		t.Fatalf("O-AC17: on 2026-12-31 result = %+v role = %s, want no change and %s", res, e.roleOf(employeeID), j1)
	}
	if e.sessionsOf(employeeID) != 1 {
		t.Fatalf("O-AC17: sessions before the start date = %d, want 1", e.sessionsOf(employeeID))
	}
	res := e.runSync("2027-01-01")
	if res.Applied != 1 || e.roleOf(employeeID) != j2 {
		t.Fatalf("O-AC17: on 2027-01-01 result = %+v role = %s, want 1 applied and %s", res, e.roleOf(employeeID), j2)
	}
	// SP-BR12: a Role change keeps the session; only the access tokens end (the stamp), so the person stays signed in.
	if e.sessionsOf(employeeID) != 1 {
		t.Fatalf("O-AC17: sessions after the change = %d, want 1 (kept, SP-BR12)", e.sessionsOf(employeeID))
	}
	if n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, e.accountOf(employeeID)); n != 1 {
		t.Fatal("O-AC17: the revocation time is not stamped, so the old access token would stay valid")
	}
	// A rerun is safe: no candidate differs any more.
	if res := e.runSync("2027-01-01"); res.Applied != 0 {
		t.Fatalf("O-AC17: a second run applied %d, want 0", res.Applied)
	}
}

func TestO_AC17_TheJobLeavesAnEmployeeWithNoPrimaryChangeAlone(t *testing.T) {
	e := newEnv(t)
	employeeID := e.employee(e.companyA, "ACTIVE")
	e.mustAdd(e.hr(), employeeID, e.input("2026-12-22"))
	before := e.roleOf(employeeID)
	if res := e.runSync("2026-12-23"); res.Applied != 0 || res.Rejected != 0 || e.roleOf(employeeID) != before {
		t.Fatalf("O-AC17: result = %+v role = %s, want no change from %s", res, e.roleOf(employeeID), before)
	}
}

// breakJ2 is the cause of AC41: J2 gains a key that the actor "hr" does not hold.
func (e *env) breakJ2() {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE roles SET permissions = ARRAY['employee:read','leave:approve'] WHERE id = 'role2'`)
}

func (e *env) repairJ2() {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE roles SET permissions = ARRAY['employee:read'] WHERE id = 'role2'`)
}

func TestO_AC41_AFailedRecheckKeepsTheRowAndNotifiesTheHolders(t *testing.T) {
	cases := []struct {
		name  string
		cause func(e *env)
	}{
		{"J2 gains a key that the actor lacks", func(e *env) { e.breakJ2() }},
		{"J2 becomes a system Jabatan", func(e *env) {
			mustExec(e.t, e.pool, `UPDATE positions SET is_system = true WHERE id = $1`, posID)
		}},
		{"the actor is deactivated", func(e *env) {
			mustExec(e.t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'hr'`)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			employeeID, rowID := e.futureChange("2027-01-01")
			j1 := e.roleOf(employeeID)
			e.seedSession(employeeID)
			tc.cause(e)
			// "hr2" holds employee:manage and covers company A; the actor "hr" may be suspended, so it is not counted.
			mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('hr2', $1)`, e.companyA)
			hr2Before := e.notificationsOf("hr2")

			res := e.runSync("2027-01-01")
			if res.Applied != 0 || res.Rejected != 1 {
				t.Fatalf("O-AC41: result = %+v, want 0 applied and 1 rejected", res)
			}
			if e.roleOf(employeeID) != j1 {
				t.Fatalf("O-AC41: role = %s, want J1 %s", e.roleOf(employeeID), j1)
			}
			if !e.live(rowID) {
				t.Fatal("O-AC41: the assignment row is not live any more")
			}
			if e.sessionsOf(employeeID) != 1 {
				t.Fatalf("O-AC41: sessions = %d, want 1 (no change, no revoke)", e.sessionsOf(employeeID))
			}
			if got := e.logLines(rowID); got != 1 {
				t.Fatalf("O-AC41: log lines = %d, want 1", got)
			}
			if got := e.notificationsOf("hr2") - hr2Before; got != 1 {
				t.Fatalf("O-AC41: notifications of the holder hr2 = %d, want 1", got)
			}
			// The link opens the employee page of the web app (`/employee/$id`).
			wantPrefix := "/employee/" + employeeID + "#jabatan-" + rowID + "-"
			if got := queryString(t, e.pool, `SELECT link FROM notifications WHERE account_id = 'hr2' ORDER BY created_at DESC LIMIT 1`); !strings.HasPrefix(got, wantPrefix) {
				t.Fatalf("O-AC41: notification link = %q, want prefix %q", got, wantPrefix)
			}

			// A second run the same day sends no second notification and no second log line.
			if res := e.runSync("2027-01-01"); res.Rejected != 1 || res.Applied != 0 {
				t.Fatalf("O-AC41: second run = %+v, want the row to stay rejected", res)
			}
			if got := e.notificationsOf("hr2") - hr2Before; got != 1 {
				t.Fatalf("O-AC41: notifications after the second run = %d, want 1", got)
			}
			if got := e.logLines(rowID); got != 1 {
				t.Fatalf("O-AC41: log lines after the second run = %d, want 1", got)
			}
		})
	}
}

func TestO_AC41_OnlyTheHoldersInTheCompanyScopeAreNotified(t *testing.T) {
	e := newEnv(t)
	e.futureChange("2027-01-01")
	e.breakJ2()
	// hr2 covers company B only: it is out of scope of an employee of company A. hr3 covers company A.
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('hr2', $1)`, e.companyB)
	dbtest.SeedAccount(t, e.pool, "hr3", "ACTIVE", "hrrole")
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('hr3', $1)`, e.companyA)
	e.runSync("2027-01-01")
	if got := e.notificationsOf("hr2"); got != 0 {
		t.Fatalf("O-AC41: holder out of scope got %d notifications, want 0", got)
	}
	if got := e.notificationsOf("hr3"); got != 1 {
		t.Fatalf("O-AC41: holder in scope got %d notifications, want 1", got)
	}
}

// A holder that becomes eligible later the same day gets its own notification; the others get no second one and the
// log line stays one (review o4-F1, BR13).
func TestO_AC41_ALaterHolderOfTheSameDayIsNotifiedOnceAndTheLogLineStaysOne(t *testing.T) {
	e := newEnv(t)
	_, rowID := e.futureChange("2027-01-01")
	e.breakJ2()
	e.covers("hr", e.companyA)
	e.covers("hr2", e.companyA)
	base := map[string]int{"hr": e.notificationsOf("hr"), "hr2": e.notificationsOf("hr2")}

	e.runSync("2027-01-01") // run 1: hr and hr2
	dbtest.SeedAccount(t, e.pool, "hr3", "ACTIVE", "hrrole")
	e.covers("hr3", e.companyA)
	e.runSync("2027-01-01") // run 2: only hr3
	e.runSync("2027-01-01") // run 3: nobody

	for _, acc := range []string{"hr", "hr2"} {
		if got := e.notificationsOf(acc) - base[acc]; got != 1 {
			t.Fatalf("O-AC41: notifications of %s = %d, want 1", acc, got)
		}
	}
	if got := e.notificationsOf("hr3"); got != 1 {
		t.Fatalf("O-AC41: notifications of the later holder hr3 = %d, want 1", got)
	}
	if got := e.logLines(rowID); got != 1 {
		t.Fatalf("O-AC41: log lines = %d, want 1", got)
	}
}

func TestO_AC42_TheJobAppliesTheChangeTheDayAfterTheCauseIsRemoved(t *testing.T) {
	e := newEnv(t)
	employeeID, rowID := e.futureChange("2027-01-01")
	e.seedSession(employeeID)
	e.breakJ2()
	if res := e.runSync("2027-01-01"); res.Rejected != 1 {
		t.Fatalf("O-AC42: first run = %+v, want 1 rejected", res)
	}
	e.repairJ2()
	res := e.runSync("2027-01-02")
	if res.Applied != 1 || e.roleOf(employeeID) != "role2" {
		t.Fatalf("O-AC42: next day result = %+v role = %s, want 1 applied and role2", res, e.roleOf(employeeID))
	}
	if !e.live(rowID) {
		t.Fatal("O-AC42: the row must stay live")
	}
	if e.sessionsOf(employeeID) != 1 {
		t.Fatalf("O-AC42: sessions = %d, want 1 (kept, SP-BR12)", e.sessionsOf(employeeID))
	}
}

func TestO_AC41_ARowWithNoJabatanForThePairIsRejected(t *testing.T) {
	e := newEnv(t)
	employeeID, rowID := e.futureChange("2027-01-01")
	// Remove the Jabatan of the pair after the row was written (BR12 recheck 3).
	mustExec(t, e.pool, `UPDATE accounts SET role_id = 'role' WHERE role_id = 'role2'`)
	mustExec(t, e.pool, `DELETE FROM roles WHERE id = 'role2'`)
	res := e.runSync("2027-01-01")
	if res.Rejected != 1 || e.roleOf(employeeID) != "role" {
		t.Fatalf("O-AC41: result = %+v role = %s, want 1 rejected and role", res, e.roleOf(employeeID))
	}
	if e.logLines(rowID) != 1 {
		t.Fatalf("O-AC41: log lines = %d, want 1", e.logLines(rowID))
	}
}

// TestTheJobWaitsForTheLocksOfAJabatanChange is the held-lock test (D14): a transaction that holds the employee row
// blocks the sync of that employee. The sync result stays consistent after the lock goes.
func TestTheJobWaitsForTheLocksOfAJabatanChange(t *testing.T) {
	e := newEnv(t)
	employeeID, _ := e.futureChange("2027-01-01")
	e.seedSession(employeeID)
	ctx := context.Background()

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	lockAsAChange(t, holder, employeeID, e.accountOf(employeeID))

	type outcome struct {
		res organization.SyncResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := e.syncAt("2027-01-01").Run(ctx)
		done <- outcome{res, err}
	}()

	select {
	case got := <-done:
		t.Fatalf("the sync finished while a Jabatan change held the locks: %+v", got)
	case <-time.After(500 * time.Millisecond):
	}
	if e.roleOf(employeeID) != "role" {
		t.Fatalf("role = %s while the lock is held, want role", e.roleOf(employeeID))
	}
	// The held transaction ends with no change; the sync then takes the locks and applies J2.
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err != nil || got.res.Applied != 1 {
			t.Fatalf("sync after the lock went: %+v, %v, want 1 applied", got.res, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sync did not finish after the lock was released")
	}
	// SP-BR12: the Role changes and the session stays; the stamp ends the access tokens only.
	if e.roleOf(employeeID) != "role2" || e.sessionsOf(employeeID) != 1 {
		t.Fatalf("role = %s sessions = %d, want role2 and 1", e.roleOf(employeeID), e.sessionsOf(employeeID))
	}
}

// lockAsAChange takes the locks of D14 in the order of a Jabatan change: employee row, then the session lock of
// the account, then RBAC_GRANT.
func lockAsAChange(t *testing.T, tx pgx.Tx, employeeID, accountID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, employeeID); err != nil {
		t.Fatal(err)
	}
	if err := accountadmin.LockSessions(ctx, tx, accountID); err != nil {
		t.Fatal(err)
	}
	if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
		t.Fatal(err)
	}
}
