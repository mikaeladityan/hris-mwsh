package calendar_test

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// C-AC65, BR8: the expiry job uses the business zone for its candidate horizon and the zone of each location for the
// decision. 2026-12-30 begins in Jayapura (UTC+9) at 2026-12-29 15:00 UTC. At 14:59 UTC the request stays PENDING;
// at 15:00 UTC, still the 29th in Jakarta (the business date), it expires. A date one day after the business date
// is still a candidate, so the zone east of Jakarta is not missed.
func TestTheExpiryJobDecidesAtTheDayBoundaryOfTheLocation(t *testing.T) {
	e := newNotifyEnv(t, day20, false)
	change := e.mustSubmit(e.add("2026-12-30"))
	later := e.mustSubmit(e.add("2026-12-31"))

	e.clock.set(time.Date(2026, 12, 29, 14, 59, 0, 0, time.UTC))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if e.status(change.ID) != "PENDING" {
		t.Fatalf("at 14:59 UTC status = %s, want PENDING: the 30th has not begun at any location", e.status(change.ID))
	}

	e.clock.set(time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if e.status(change.ID) != "EXPIRED" {
		t.Fatalf("at 15:00 UTC status = %s, want EXPIRED: the 30th began in Jayapura", e.status(change.ID))
	}
	if e.status(later.ID) != "PENDING" {
		t.Fatalf("request of the 31st status = %s, want PENDING", e.status(later.ID))
	}
}

// failEscalationInserts makes every insert into river_job fail until the test ends.
func (e *notifyEnv) failEscalationInserts() {
	e.t.Helper()
	mustExec(e.t, e.pool, `CREATE OR REPLACE FUNCTION cal_test_refuse_job() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'cal_test: job insert refused'; END $$`)
	mustExec(e.t, e.pool, `CREATE TRIGGER cal_test_refuse_job BEFORE INSERT ON river_job FOR EACH ROW EXECUTE FUNCTION cal_test_refuse_job()`)
	e.t.Cleanup(func() {
		mustExec(e.t, e.pool, `DROP TRIGGER IF EXISTS cal_test_refuse_job ON river_job`)
		mustExec(e.t, e.pool, `DROP FUNCTION IF EXISTS cal_test_refuse_job()`)
	})
}

// J02: the escalation job commits with its data. When the insert fails, the submit rolls back: no request, no
// items, no steps, no key, no notification, and no job. A later submit with the same key then works.
func TestAFailedEscalationInsertRollsBackTheSubmit(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	e.failEscalationInserts()
	key := e.key()

	_, err := e.submitAs(e.as(e.hr), key, e.add("2027-03-11"))

	if err == nil {
		t.Fatal("submit succeeded although the job insert failed")
	}
	for _, table := range []string{"calendar_changes", "calendar_change_items", "calendar_change_steps", "notifications"} {
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM `+table); n != 0 {
			t.Fatalf("%s rows = %d, want 0 after the rollback", table, n)
		}
	}
	if e.jobCount("calendar_step_escalation") != 0 || e.notifiedAll(h1.ID) != 0 {
		t.Fatalf("jobs = %d, notifications = %d, want none", e.jobCount("calendar_step_escalation"), e.notifiedAll(h1.ID))
	}
}

// J02: the approval of a step opens the next step and queues its escalation in one transaction. A failed insert
// leaves step 1 WAITING, the request PENDING, and tells nobody.
func TestAFailedEscalationInsertRollsBackTheStepApproval(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	change := e.mustSubmit(e.add("2027-03-11"))
	e.failEscalationInserts()

	if _, err := e.approve(h1, change.ID); err == nil {
		t.Fatal("approval succeeded although the job insert failed")
	}

	if e.status(change.ID) != "PENDING" || e.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("status = %s, steps = %s, want nothing changed", e.status(change.ID), e.steps(change.ID))
	}
	if e.notifiedAll(h2.ID) != 0 {
		t.Fatalf("step 2 holder rows = %d, want 0", e.notifiedAll(h2.ID))
	}
}
