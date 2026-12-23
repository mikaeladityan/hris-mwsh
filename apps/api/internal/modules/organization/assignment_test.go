package organization_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// O-AC4 (BR4): a primary row (priority 1, location L1) and a temporary row (priority 2, L2) [2026-03-01,
// 2026-04-01). As of 2026-03-10 the effective row is the temporary one; as of 2026-04-01 it is the primary.
func TestO_AC4_TheEffectiveAssignmentIsTheOneWithTheHighestPriority(t *testing.T) {
	e := newEnvAt(t, "2026-03-05", defaultPolicy())
	emp := e.employee(e.companyA, "ACTIVE")
	primary := e.mustAdd(e.hr(), emp, e.input("2026-01-01"))
	temp := e.input("2026-03-01")
	temp.AssignmentTypeID, temp.LocationID, temp.EndDate = e.typeTemporary, e.locA2, ptr(date("2026-04-01"))
	tempID := e.mustAdd(e.hr(), emp, temp)

	during, err := e.svc.EffectiveAssignment(e.hr(), emp, ptr(date("2026-03-10")))
	if err != nil || during == nil {
		t.Fatalf("effective on 2026-03-10 = %v, err = %v", during, err)
	}
	if during.Id != tempID || during.Location.Id != e.locA2 || during.Priority != 2 {
		t.Fatalf("effective on 2026-03-10 = row %s, location %s, priority %d; want the temporary row %s at %s, priority 2",
			during.Id, during.Location.Id, during.Priority, tempID, e.locA2)
	}
	after, err := e.svc.EffectiveAssignment(e.hr(), emp, ptr(date("2026-04-01")))
	if err != nil || after == nil {
		t.Fatalf("effective on 2026-04-01 = %v, err = %v", after, err)
	}
	if after.Id != primary || after.Location.Id != e.locA {
		t.Fatalf("effective on 2026-04-01 = row %s at %s; want the primary row %s at %s", after.Id, after.Location.Id, primary, e.locA)
	}
	before, err := e.svc.EffectiveAssignment(e.hr(), emp, ptr(date("2025-12-31")))
	if err != nil || before != nil {
		t.Fatalf("effective before the first row = %v, err = %v; want none", before, err)
	}
}

// O-AC13 (BR10): HR cancels a wrong live row with a reason and adds the correct row for the same period. The
// cancelled row never applies and never blocks an overlap. A cancel without a reason answers 422.
func TestO_AC13_ACancelledRowNeverAppliesAndNeverBlocksTheCorrectRow(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	wrong := e.input("2026-06-01")
	wrong.LocationID = e.locA2
	wrongID := e.mustAdd(e.hr(), emp, wrong)

	_, err := e.svc.CancelAssignment(e.hr(), wrongID, "  ")
	wantApp(t, err, http.StatusUnprocessableEntity, "")
	cancelled, err := e.svc.CancelAssignment(e.hr(), wrongID, "Lokasi salah")
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancelled.Cancelled == nil || cancelled.Cancelled.Reason != "Lokasi salah" {
		t.Fatalf("cancelled = %+v, want the reason", cancelled.Cancelled)
	}
	correctID := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))

	applied, err := e.svc.ListAssignments(e.hr(), emp, ptr(date("2026-06-15")))
	if err != nil {
		t.Fatalf("list as of: %v", err)
	}
	if len(applied) != 1 || applied[0].Id != correctID {
		t.Fatalf("rows on 2026-06-15 = %+v; want only the correct row %s", applied, correctID)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE id = $1 AND cancelled_by_account_id = 'hr'`, wrongID); got != 1 {
		t.Fatalf("the cancel did not store the actor")
	}

	_, err = e.svc.CancelAssignment(e.hr(), wrongID, "Sekali lagi")
	wantApp(t, err, http.StatusConflict, "")
}

// BR10 and D12: two parallel cancels of one row give one success and one 409.
func TestCancelOfTheSameRowInParallelGivesOneSuccessAndOne409(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))

	errs := make([]error, 2)
	done := make(chan struct{})
	start := make(chan struct{})
	for i := range errs {
		go func() {
			<-start
			_, errs[i] = e.svc.CancelAssignment(e.hr(), id, "Salah")
			done <- struct{}{}
		}()
	}
	close(start)
	<-done
	<-done

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantApp(t, err, http.StatusConflict, "")
	}
	if ok != 1 {
		t.Fatalf("successes = %d, want 1", ok)
	}
}

// O-AC14 (BR11): a row used on 2026-03-01 with division D. D is renamed and moved under another parent. A read as of
// 2026-03-01 still returns the id of D.
func TestO_AC14_ARenameAndMoveOfADivisionDoNotChangeAPastRead(t *testing.T) {
	e := newEnvAt(t, "2026-03-05", defaultPolicy())
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-03-01")
	in.DivisionID = divID
	e.mustAdd(e.hr(), emp, in)

	mustExec(t, e.pool, `UPDATE divisions SET name = 'Commerce', slug = 'commerce', parent_id = $1, updated_at = now() WHERE id = $2`, div2ID, divID)

	rows, err := e.svc.ListAssignments(e.hr(), emp, ptr(date("2026-03-01")))
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, err = %v; want 1 row", rows, err)
	}
	if rows[0].Division.Id != divID || rows[0].Division.Name != "Commerce" {
		t.Fatalf("division = %+v, want id %q (the name is the live name)", rows[0].Division, divID)
	}
}

// O-AC15 (BR14): an INACTIVE or CANCELLED employee answers 409 EMPLOYEE_FINAL and no row is written.
func TestO_AC15_AFinalEmployeeAnswers409AndNoRowIsWritten(t *testing.T) {
	for _, status := range []string{"INACTIVE", "CANCELLED"} {
		t.Run(status, func(t *testing.T) {
			e := newEnv(t)
			emp := e.employee(e.companyA, status)
			if status == "CANCELLED" {
				// A CANCELLED employee has no account (employee BR1).
				mustExec(t, e.pool, `UPDATE employees SET account_id = NULL WHERE id = $1`, emp)
			}

			_, err := e.svc.AddAssignment(e.hr(), emp, e.input("2026-01-01"))

			wantApp(t, err, http.StatusConflict, placement.CodeEmployeeFinal)
			if n := e.rowCount(emp); n != 0 {
				t.Fatalf("rows = %d, want 0", n)
			}
			if n := e.requestCount("hr"); n != 0 {
				t.Fatalf("request rows = %d, want 0: a failed request leaves no key row", n)
			}
		})
	}
}

// O-AC15 (BR14): a read of a final employee stays allowed, and so does the cancel of a wrong row.
func TestO_AC15_ReadsOfAFinalEmployeeStayAllowed(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-01-01"))
	mustExec(t, e.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, emp)

	rows, err := e.svc.ListAssignments(e.hr(), emp, nil)

	if err != nil || len(rows) != 1 || rows[0].Id != id {
		t.Fatalf("rows = %+v, err = %v; want the one row", rows, err)
	}
}

// O-AC44 (BR1, BR11): an employee with three rows (one cancelled, one closed, one live). The list without as_of holds
// all three, newest start first, with their status. With as_of inside the closed row, only that row applies.
func TestO_AC44_TheListHoldsEveryRowAndAsOfLeavesOutCancelledRows(t *testing.T) {
	e := newEnvAt(t, "2026-03-05", defaultPolicy())
	emp := e.employee(e.companyA, "ACTIVE")
	closedID := e.mustAdd(e.hr(), emp, e.input("2026-01-01"))
	liveID := e.mustAdd(e.hr(), emp, e.input("2026-02-01")) // closes the first row on 2026-02-01
	cancel := e.input("2026-03-01")
	cancel.AssignmentTypeID = e.typeTemporary
	cancelledID := e.mustAdd(e.hr(), emp, cancel)
	if _, err := e.svc.CancelAssignment(e.hr(), cancelledID, "Salah input"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	all, err := e.svc.ListAssignments(e.hr(), emp, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var got []string
	for _, r := range all {
		got = append(got, r.Id)
	}
	if want := strings.Join([]string{cancelledID, liveID, closedID}, ","); strings.Join(got, ",") != want {
		t.Fatalf("rows = %v, want cancelled, live, closed (newest start first)", got)
	}
	if all[0].Cancelled == nil || all[1].Cancelled != nil || all[2].Cancelled != nil {
		t.Fatalf("cancel status = %v, %v, %v; want only the first row cancelled", all[0].Cancelled, all[1].Cancelled, all[2].Cancelled)
	}
	if all[2].EndDate == nil || dateText(*all[2].EndDate) != "2026-02-01" || all[1].EndDate != nil {
		t.Fatalf("closed row end = %v, live row end = %v; want 2026-02-01 and open", all[2].EndDate, all[1].EndDate)
	}

	inside, err := e.svc.ListAssignments(e.hr(), emp, ptr(date("2026-01-15")))
	if err != nil || len(inside) != 1 || inside[0].Id != closedID {
		t.Fatalf("rows on 2026-01-15 = %+v, err = %v; want the closed row only", inside, err)
	}
	onCancelledDay, err := e.svc.ListAssignments(e.hr(), emp, ptr(date("2026-03-10")))
	if err != nil || len(onCancelledDay) != 1 || onCancelledDay[0].Id != liveID {
		t.Fatalf("rows on 2026-03-10 = %+v, err = %v; want the live row only (the cancelled row is left out)", onCancelledDay, err)
	}
}

// O-AC33 (BR23): an actor with company B only gets 404 to read, add, or cancel for an employee of company A.
func TestO_AC33_AnActorOutsideTheCompanyScopeGets404(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-01-01"))
	outsider := e.hrOf("hr2", e.companyB)

	_, err := e.svc.ListAssignments(outsider, emp, nil)
	wantApp(t, err, http.StatusNotFound, "")
	_, err = e.svc.AddAssignment(outsider, emp, e.input("2026-02-01"))
	wantApp(t, err, http.StatusNotFound, "")
	_, err = e.svc.CancelAssignment(outsider, id, "Salah")
	wantApp(t, err, http.StatusNotFound, "")

	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1: an out-of-scope write changes nothing", n)
	}
	if n := e.requestCount("hr2"); n != 0 {
		t.Fatalf("request rows = %d, want 0", n)
	}
	_, err = e.svc.ListAssignments(e.hr(), "11111111-1111-4111-8111-111111111111", nil)
	wantApp(t, err, http.StatusNotFound, "")
}

// BR23 (S02): one write adds one activity log line in the same transaction, with the employee number, the row id,
// the action, and the field names.
func TestAnAddWritesOneActivityLogLineWithTheEmployeeNumberAndRowId(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")

	id := e.mustAdd(e.hr(), emp, e.input("2026-01-01"))

	var n int
	err := e.pool.QueryRow(e.hr(), `SELECT count(*)::int FROM logging_activities
		WHERE email = 'hr@example.test' AND activity = 'CREATE' AND description LIKE '%' || $1 || '%' AND description LIKE '%' || $2 || '%'`,
		e.numberOf(emp), id).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("log lines = %d, err = %v; want 1 with the number and the row id", n, err)
	}
}

// O-AC16 (BR12): the service calls the Jabatan rule in the transaction of the write. An effective primary change
// to the pair of role2 gives the account role2 and keeps its sessions (SP-BR12): only the access tokens end.
func TestO_AC16_TheServiceAppliesTheJabatanOfAnEffectivePrimaryRow(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	account := e.accountOf(emp)
	dbtest.SeedRefreshToken(t, e.pool, "rt-1", account, "fam-1", time.Hour, false)
	e.mustAdd(e.hr(), emp, e.input("2026-12-01"))
	in := e.input("2026-12-22")
	in.DivisionID = div2ID

	e.mustAdd(e.hr(), emp, in)

	if got := queryString(t, e.pool, `SELECT role_id FROM accounts WHERE id = $1`, account); got != "role2" {
		t.Fatalf("role = %s, want role2", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NOT NULL`, account); n != 0 {
		t.Fatalf("revoked tokens = %d, want 0 (a Role change keeps the session)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); n != 1 {
		t.Fatal("the revocation time is not stamped")
	}
}

// O-AC18 (BR12): a pair with no Jabatan answers 422 and the whole transaction rolls back: the previous live row stays open.
func TestO_AC18_APairWithoutJabatanRollsBackTheCloseOfThePreviousRow(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	e.mustAdd(e.hr(), emp, e.input("2026-12-01"))
	dbtest.SeedDivision(t, e.pool, div3ID, "")
	in := e.input("2026-12-22")
	in.DivisionID = div3ID

	_, err := e.svc.AddAssignment(e.hr(), emp, in)

	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeNoJabatanForPair)
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE employee_id = $1 AND upper_inf(period)`, emp); n != 1 {
		t.Fatalf("open rows = %d, want 1: the close of the previous row must roll back", n)
	}
	if n := e.requestCount("hr"); n != 1 {
		t.Fatalf("request rows = %d, want 1 (the first add only)", n)
	}
}

// O-AC20 (BR13): the actor owns the account of the employee. An effective primary write answers 403 and nothing changes.
func TestO_AC20_TheOwnerOfTheAccountAnswers403AndNothingChanges(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	own := e.accountOf(emp)
	mustExec(t, e.pool, `UPDATE accounts SET role_id = 'hrrole' WHERE id = $1`, own)
	ctx := actorCtx(own, "company:access:all")
	in := e.input("2026-12-22")

	_, err := e.svc.AddAssignment(ctx, emp, in)

	wantApp(t, err, http.StatusForbidden, "")
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if n := e.requestCount(own); n != 0 {
		t.Fatalf("request rows = %d, want 0", n)
	}
}

// BR2: the add stores the priority of the Settings policy, never a value from the body (it has no field for it).
func TestAnAddStoresThePriorityOfThePolicy(t *testing.T) {
	policy := fakePolicy{priorities: map[string]int32{"PRIMARY": 7}, backdate: 90}
	e := newEnvAt(t, "2026-12-22", policy)
	emp := e.employee(e.companyA, "ACTIVE")

	out, err := e.svc.AddAssignment(e.hr(), emp, e.input("2026-12-22"))

	if err != nil || out.Priority != 7 {
		t.Fatalf("priority = %d, err = %v; want 7", out.Priority, err)
	}
}
