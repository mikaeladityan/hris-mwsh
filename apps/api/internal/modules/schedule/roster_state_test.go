package schedule_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// quietRules turns the listed WARN rules off in Settings. Call it before the first findings read of the test.
func (e *env) quietRules(codes ...string) {
	e.t.Helper()
	for _, c := range codes {
		e.exec(`UPDATE settings_parameter_versions SET value = jsonb_set(value, ARRAY[$2, 'enabled'], 'false') WHERE parameter_key = $1`, keyConflictRules, c)
	}
}

func (e *env) quietAll() {
	e.t.Helper()
	e.quietRules("EMPTY_SHIFT", "WEEKLY_OFF_COUNT", "MIN_REST", "TIME_ZONE", "PLACEMENT_MISMATCH")
}

func (e *env) submit(roster string, rowVersion int, reasons ...contract.ScheduleWarnReason) (contract.ResponseScheduleRoster, error) {
	if reasons == nil {
		reasons = []contract.ScheduleWarnReason{}
	}
	return e.svc.SubmitRoster(e.ctx, roster, contract.RequestScheduleRosterSubmit{RowVersion: rowVersion, WarnReasons: reasons})
}

func (e *env) status(roster string) string {
	return e.str(`SELECT status::text FROM schedule_rosters WHERE id = $1`, roster)
}

// submitted returns a roster in SUBMITTED with one clean entry for each employee.
func submittedRoster(t testing.TB, employees int) (*env, string, []string) {
	e, roster, first := rosterEnv(t)
	e.quietAll()
	emps := []string{first}
	for i := 1; i < employees; i++ {
		emps = append(emps, e.employee(e.company, e.location, "ACTIVE"))
	}
	var entries []contract.ScheduleEntryInput
	for _, emp := range emps {
		entries = append(entries, ent(emp, "2027-03-09", ptr("I")))
	}
	saved := e.mustSave(roster, 1, entries...)
	if _, err := e.submit(roster, saved.RowVersion); err != nil {
		t.Fatalf("submit: %v", err)
	}
	return e, roster, emps
}

// AC21: a submit with an INACTIVE_EMPLOYEE finding answers 422 BLOCK_FINDINGS, lists it, and the state stays DRAFT.
func TestSubmitRefusesInactiveEmployee(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	e.exec(`UPDATE employees SET status = 'SUSPENDED' WHERE id = $1`, emp)
	saved := e.mustSave(roster, 1, ent(emp, "2027-03-10", ptr("I")))
	_, err := e.submit(roster, saved.RowVersion)
	wantErr(t, err, 422, "BLOCK_FINDINGS")
	if got := e.status(roster); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
}

// AC18: an OVERLAP finding refuses the submit.
func TestSubmitRefusesOverlap(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	e.exec(`INSERT INTO schedule_shifts (version_id, code, name, start_time, end_time, ends_next_day, updated_at)
		SELECT pattern_version_id, 'N', 'Night', '22:00', '09:00', true, now() FROM schedule_rosters WHERE id = $1`, roster)
	saved := e.mustSave(roster, 1, ent(emp, "2027-03-08", ptr("N")), ent(emp, "2027-03-09", ptr("I")))
	_, err := e.submit(roster, saved.RowVersion)
	wantErr(t, err, 422, "BLOCK_FINDINGS")
}

// AC19, AB8, AC85: a fired WARN rule needs a reason. A missing or blank reason answers 422; a reason lets the submit pass
// and is stored with its rule code.
func TestSubmitNeedsReasonForWarn(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietRules("EMPTY_SHIFT", "MIN_REST", "TIME_ZONE", "PLACEMENT_MISMATCH")
	var entries []contract.ScheduleEntryInput
	for _, d := range []string{"08", "09", "10", "11", "12", "13", "14"} {
		entries = append(entries, ent(emp, "2027-03-"+d, ptr("I")))
	}
	saved := e.mustSave(roster, 1, entries...)

	_, err := e.submit(roster, saved.RowVersion)
	wantErr(t, err, 422, "WARN_REASON_REQUIRED")
	_, err = e.submit(roster, saved.RowVersion, contract.ScheduleWarnReason{RuleCode: contract.WEEKLYOFFCOUNT, Reason: "   "})
	wantErr(t, err, 422, "WARN_REASON_REQUIRED")
	if got := e.status(roster); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
	out, err := e.submit(roster, saved.RowVersion, contract.ScheduleWarnReason{RuleCode: contract.WEEKLYOFFCOUNT, Reason: "Toko buka tanpa libur minggu ini"})
	if err != nil {
		t.Fatalf("submit with a reason: %v", err)
	}
	if out.Status != contract.ScheduleRosterStatusSUBMITTED || len(out.WarnReasons) != 1 || out.WarnReasons[0].RuleCode != contract.WEEKLYOFFCOUNT {
		t.Fatalf("roster = %+v", out)
	}
}

// AC24: approve and lock of a DRAFT answer 409 and the state stays DRAFT.
func TestApproveAndLockNeedTheRightState(t *testing.T) {
	e, roster, _ := rosterEnv(t)
	e.quietAll()
	_, err := e.svc.ApproveRoster(e.ctx, roster)
	wantErr(t, err, 409, "INVALID_STATE")
	_, err = e.svc.LockRoster(e.ctx, roster)
	wantErr(t, err, 409, "INVALID_STATE")
	if got := e.status(roster); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
}

// AC23, AB3: two approvers in parallel: one 200, one 409.
func TestApproveInParallel(t *testing.T) {
	e, roster, _ := submittedRoster(t, 1)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.ApproveRoster(e.ctx, roster)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	ok, conflict := 0, 0
	for err := range results {
		if err == nil {
			ok++
			continue
		}
		wantErr(t, err, 409, "INVALID_STATE")
		conflict++
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("ok = %d, conflict = %d, want 1 and 1", ok, conflict)
	}
}

// AB2: the same submit twice in parallel has one effect; the second gets 409.
func TestSubmitInParallel(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	saved := e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.submit(roster, saved.RowVersion)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
			continue
		}
		wantErr(t, err, 409, "INVALID_STATE")
	}
	if ok != 1 {
		t.Fatalf("successful submits = %d, want 1", ok)
	}
}

// AC27: one account that submits and approves leaves two activity rows with that actor.
func TestSameActorSubmitsAndApproves(t *testing.T) {
	e, roster, _ := submittedRoster(t, 1)
	if _, err := e.svc.ApproveRoster(e.ctx, roster); err != nil {
		t.Fatalf("approve: %v", err)
	}
	for _, what := range []string{"diajukan", "disetujui"} {
		n := e.count(`SELECT count(*) FROM logging_activities WHERE email = 'acc@example.test' AND description LIKE $1`, "Roster LA periode 2027-03-08 "+what)
		if n != 1 {
			t.Fatalf("activity rows %q = %d, want 1", what, n)
		}
	}
}

// Return: a SUBMITTED roster goes back to DRAFT with the reason; a blank reason answers 422.
func TestReturnRoster(t *testing.T) {
	e, roster, _ := submittedRoster(t, 1)
	_, err := e.svc.ReturnRoster(e.ctx, roster, contract.RequestScheduleRosterReturn{Reason: " "})
	wantErr(t, err, 422, "VALIDATION_ERROR")
	out, err := e.svc.ReturnRoster(e.ctx, roster, contract.RequestScheduleRosterReturn{Reason: "Perbaiki shift Selasa"})
	if err != nil {
		t.Fatalf("return: %v", err)
	}
	if out.Status != contract.ScheduleRosterStatusDRAFT || out.ReturnReason == nil || *out.ReturnReason != "Perbaiki shift Selasa" {
		t.Fatalf("roster = %+v", out)
	}
}

// AC41, BR33: a lock sets the roster current and sends one notification to each employee. A second lock sends none.
func TestLockNotifiesEachEmployeeOnce(t *testing.T) {
	e, roster, emps := submittedRoster(t, 2)
	if _, err := e.svc.ApproveRoster(e.ctx, roster); err != nil {
		t.Fatalf("approve: %v", err)
	}
	before := e.count(`SELECT count(*) FROM notifications`)
	out, err := e.svc.LockRoster(e.ctx, roster)
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	if out.Status != contract.ScheduleRosterStatusLOCKED || !out.IsCurrent {
		t.Fatalf("roster = %+v, want LOCKED and current", out)
	}
	if got := e.count(`SELECT count(*) FROM notifications`) - before; got != len(emps) {
		t.Fatalf("notifications = %d, want %d", got, len(emps))
	}
	if got := e.count(`SELECT count(*) FROM schedule_roster_notices WHERE roster_id = $1`, roster); got != len(emps) {
		t.Fatalf("notices = %d, want %d", got, len(emps))
	}
	_, err = e.svc.LockRoster(e.ctx, roster)
	wantErr(t, err, 409, "INVALID_STATE")
	if got := e.count(`SELECT count(*) FROM notifications`) - before; got != len(emps) {
		t.Fatalf("notifications after the second lock = %d, want %d", got, len(emps))
	}
}

// L381: a lock waits for the company lock (7_309_002) and for the chain lock (7_309_003).
func TestLockWaitsForLocks(t *testing.T) {
	cases := map[string]func(e *env) (string, []any){
		"company": func(e *env) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309002::int, hashtext($1::text))`, []any{e.company}
		},
		"chain": func(e *env) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309003::int, hashtext($1::text || ':' || $2::date::text))`, []any{e.location, "2027-03-08"}
		},
	}
	for name, lock := range cases {
		t.Run(name, func(t *testing.T) {
			e, roster, _ := submittedRoster(t, 1)
			if _, err := e.svc.ApproveRoster(e.ctx, roster); err != nil {
				t.Fatalf("approve: %v", err)
			}
			tx, err := e.pool.Begin(context.Background())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			sql, args := lock(e)
			if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
				t.Fatalf("hold lock: %v", err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := e.svc.LockRoster(e.ctx, roster)
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("lock finished while the lock was held: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			if err := tx.Rollback(context.Background()); err != nil {
				t.Fatalf("release: %v", err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("lock after release: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("lock did not finish after the release")
			}
		})
	}
}
