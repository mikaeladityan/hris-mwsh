package placement_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// O-AC1: a change closes the previous row at the new start date (exclusive end); a read as of a date returns the row of that date.
func TestO_AC1_ChangeClosesThePreviousRowAndKeepsTheHistory(t *testing.T) {
	e := newEnvAt(t, date("2026-07-15").Add(12*time.Hour), defaultPolicy())
	emp := e.employee(e.companyA)
	first := e.mustAdd(func() placement.AddInput { in := e.input(emp, "2026-01-01"); return in }())

	change := e.input(emp, "2026-07-01")
	change.DivisionID = "div2"
	second := e.mustAdd(change)

	if second.ClosedID != first.ID {
		t.Fatalf("closed id = %q, want %q", second.ClosedID, first.ID)
	}
	if got := queryString(t, e.pool, `SELECT upper(period)::text FROM employee_assignments WHERE id = $1`, first.ID); got != "2026-07-01" {
		t.Fatalf("first row ends on %s, want 2026-07-01 (exclusive end)", got)
	}
	for asOf, want := range map[string]string{"2026-03-01": "div", "2026-07-01": "div2"} {
		got := queryString(t, e.pool, `SELECT division_id FROM employee_assignments
			WHERE employee_id = $1 AND cancelled_at IS NULL AND period @> $2::date`, emp, asOf)
		if got != want {
			t.Fatalf("as of %s the division is %s, want %s", asOf, got, want)
		}
	}
	if first.TypeCode != placement.PrimaryTypeCode || first.Priority != 1 {
		t.Fatalf("added = %+v, want type %s with priority 1", first, placement.PrimaryTypeCode)
	}
}

// O-AC2 (BR3): two parallel requests for the same start date give one success and one 409.
func TestO_AC2_ParallelFirstPrimaryAssignmentsGiveOneSuccessAndOne409(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.add(e.input(emp, "2026-01-01"))
		}()
	}
	close(start)
	wg.Wait()

	ok, conflicts := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantApp(t, err, http.StatusConflict, placement.CodeAssignmentOverlap)
		conflicts++
	}
	if ok != 1 || conflicts != 1 {
		t.Fatalf("successes = %d, conflicts = %d; want 1 and 1", ok, conflicts)
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// O-AC3 (BR2, BR3): temporary and business travel have the same priority 2; their overlap answers 409.
func TestO_AC3_SamePriorityOfTwoTypesAnswers409(t *testing.T) {
	policy := fakePolicy{priorities: map[string]int32{"PRIMARY": 1, "TEMPORARY": 2, "BUSINESS_TRAVEL": 2}, backdate: 90}
	e := newEnvAt(t, date("2026-03-10").Add(12*time.Hour), policy)
	emp := e.employee(e.companyA)

	temp := e.input(emp, "2026-03-01")
	temp.AssignmentTypeID = e.typeTemporary
	temp.EndsOn = ptr(date("2026-04-01"))
	e.mustAdd(temp)

	travel := e.input(emp, "2026-03-15")
	travel.AssignmentTypeID = e.typeTravel
	travel.EndsOn = ptr(date("2026-03-20"))
	_, err := e.add(travel)
	wantApp(t, err, http.StatusConflict, placement.CodeAssignmentOverlap)

	// Positive control: with different priorities the same dates are accepted.
	other := newEnvAt(t, date("2026-03-10").Add(12*time.Hour), defaultPolicy())
	emp = other.employee(other.companyA)
	temp = other.input(emp, "2026-03-01")
	temp.AssignmentTypeID = other.typeTemporary
	temp.EndsOn = ptr(date("2026-04-01"))
	other.mustAdd(temp)
	travel = other.input(emp, "2026-03-15")
	travel.AssignmentTypeID = other.typeTravel
	travel.EndsOn = ptr(date("2026-03-20"))
	other.mustAdd(travel)
}

// O-AC5 (BR2): a type with no priority value answers 422 and writes no row.
func TestO_AC5_ATypeWithoutPriorityAnswers422(t *testing.T) {
	policy := fakePolicy{priorities: map[string]int32{"PRIMARY": 1}, backdate: 90}
	e := newEnvAt(t, date("2026-12-22").Add(12*time.Hour), policy)
	emp := e.employee(e.companyA)

	in := e.input(emp, "2026-12-01")
	in.AssignmentTypeID = e.typeTemporary
	_, err := e.add(in)

	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodePriorityNotSet)
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// O-AC6 (BR5): a location of another company answers 422.
func TestO_AC6_ALocationOfAnotherCompanyAnswers422(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)

	in := e.input(emp, "2026-12-01")
	in.LocationID = e.locB
	_, err := e.add(in)

	wantApp(t, err, http.StatusUnprocessableEntity, "")
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	// Positive control: the location of the company of the employee is accepted.
	e.mustAdd(e.input(emp, "2026-12-01"))
}

// O-AC7 (BR6): a manager cycle and a self manager answer 422. The check looks at dates: a chain that never
// shares a date with the new row is no cycle.
func TestO_AC7_ManagerCycleAndSelfManagerAnswer422(t *testing.T) {
	e := newEnvAt(t, date("2026-03-10").Add(12*time.Hour), defaultPolicy())
	e1 := e.employee(e.companyA)
	e2 := e.employee(e.companyA)
	e3 := e.employee(e.companyA)

	toE2 := e.input(e1, "2026-01-01")
	toE2.ManagerID = &e2
	e.mustAdd(toE2) // E1 reports to E2

	cycle := e.input(e2, "2026-06-01")
	cycle.ManagerID = &e1
	_, err := e.add(cycle)
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeManagerCycle)

	self := e.input(e3, "2026-06-01")
	self.ManagerID = &e3
	_, err = e.add(self)
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeManagerCycle)

	// Positive control: E3 under E2 is no cycle.
	under := e.input(e3, "2026-06-01")
	under.ManagerID = &e2
	e.mustAdd(under)

	// Dates: E4 reports to E5 only in January; E5 reporting to E4 from March shares no date with it.
	e4 := e.employee(e.companyA)
	e5 := e.employee(e.companyA)
	january := e.input(e4, "2026-01-01")
	january.ManagerID = &e5
	january.EndsOn = ptr(date("2026-02-01"))
	e.mustAdd(january)
	march := e.input(e5, "2026-03-01")
	march.ManagerID = &e4
	e.mustAdd(march)
	// The same loop from January is a cycle.
	loop := e.input(e5, "2026-01-15")
	loop.ManagerID = &e4
	loop.AssignmentTypeID = e.typeTemporary
	loop.EndsOn = ptr(date("2026-01-20"))
	_, err = e.add(loop)
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeManagerCycle)
}

// O-AC8 (BR6, A1): a manager of another company answers 422.
func TestO_AC8_AManagerOfAnotherCompanyAnswers422(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	outsider := e.employee(e.companyB)

	in := e.input(emp, "2026-12-01")
	in.ManagerID = &outsider
	_, err := e.add(in)

	wantApp(t, err, http.StatusUnprocessableEntity, "")
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// O-AC9 (BR7): a soft-deleted division and a deactivated work arrangement answer 422; an old row keeps its division.
func TestO_AC9_InactiveReferencesAnswer422AndOldRowsKeepTheirs(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)

	old := e.input(emp, "2026-12-01")
	old.DivisionID = "div2"
	oldRow := e.mustAdd(old)

	mustExec(t, e.pool, `UPDATE divisions SET deleted_at = now() WHERE id = 'div2'`)
	change := e.input(emp, "2026-12-10")
	change.DivisionID = "div2"
	_, err := e.add(change)
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeInactiveReference)
	if got := queryString(t, e.pool, `SELECT division_id FROM employee_assignments WHERE id = $1`, oldRow.ID); got != "div2" {
		t.Fatalf("old row division = %s, want div2", got)
	}

	off := e.item("work_arrangement", "TEST_WA_OFF", false)
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM reference_list_items WHERE id = $1`, off) })
	inactive := e.input(emp, "2026-12-10")
	inactive.WorkArrangementID = off
	_, err = e.add(inactive)
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeInactiveReference)

	// Positive control: an active division and work arrangement are accepted.
	e.mustAdd(e.input(emp, "2026-12-10"))
}

// O-AC11 (BR9): with N = 90 and today 2026-12-22, a change starting 2026-09-23 is accepted and 2026-09-22 answers 422.
func TestO_AC11_BackdateLimitIs90DaysBack(t *testing.T) {
	e := newEnv(t)
	accepted := e.employee(e.companyA)
	refused := e.employee(e.companyA)
	for _, emp := range []string{accepted, refused} {
		e.mustAdd(e.input(emp, "2026-01-01"))
	}

	e.mustAdd(e.input(accepted, "2026-09-23"))

	_, err := e.add(e.input(refused, "2026-09-22"))
	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeBackdateLimit)
	if n := e.rowCount(refused); n != 1 {
		t.Fatalf("rows = %d, want 1 (the first row only)", n)
	}
	if got := queryString(t, e.pool, `SELECT upper_inf(period)::text FROM employee_assignments WHERE employee_id = $1`, refused); got != "true" {
		t.Fatal("the refused request changed the first row")
	}
}

// O-AC38 (BR9): the first assignment of an employee may start on any past date.
func TestO_AC38_TheFirstAssignmentMayStartInThePast(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)

	e.mustAdd(e.input(emp, "2020-01-01"))

	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// O-AC39 (BR9): a change that starts before the start date of the row that it closes answers 422 and changes nothing.
func TestO_AC39_AChangeBeforeTheClosedRowStartAnswers422(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	e.mustAdd(e.input(emp, "2026-12-01"))

	// The row starts 2026-12-01; the change starts 2026-11-20, inside the backdate limit.
	_, err := e.add(e.input(emp, "2026-11-20"))

	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeBackdateLimit)
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if got := queryString(t, e.pool, `SELECT upper_inf(period)::text FROM employee_assignments WHERE employee_id = $1`, emp); got != "true" {
		t.Fatal("the refused request closed the row")
	}
}

// BR14 (O-AC15 at the shared code): a final employee answers 409 and no row is written.
func TestAddRefusesAFinalEmployee(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	mustExec(t, e.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, emp)

	_, err := e.add(e.input(emp, "2026-12-01"))

	wantApp(t, err, http.StatusConflict, placement.CodeEmployeeFinal)
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func TestAddAnswers404ForAnUnknownEmployee(t *testing.T) {
	e := newEnv(t)

	_, err := e.add(e.input("no-such-employee", "2026-12-01"))

	wantApp(t, err, http.StatusNotFound, "")
}

// BR1: an end date at or before the start date answers 422.
func TestAddRefusesAnEndDateThatIsNotAfterTheStart(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)

	in := e.input(emp, "2026-12-01")
	in.EndsOn = ptr(date("2026-12-01"))
	_, err := e.add(in)

	wantApp(t, err, http.StatusUnprocessableEntity, placement.CodeEndDateRule)
}

// L381: a transaction that holds the employee row lock blocks Add until it ends.
func TestAddWaitsForTheEmployeeRowLock(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	ctx := context.Background()

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, emp); err != nil {
		t.Fatal(err)
	}

	e.wantBlockedUntilRelease(e.input(emp, "2026-12-01"), func() { _ = holder.Commit(ctx) })
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1 after the lock ended", n)
	}
}

// L381: a transaction that holds the company advisory lock blocks an Add with a manager until it ends.
func TestAddWaitsForTheCompanyAdvisoryLock(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	manager := e.employee(e.companyA)
	ctx := context.Background()

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if err := placement.LockCompany(ctx, holder, e.companyA); err != nil {
		t.Fatal(err)
	}

	in := e.input(emp, "2026-12-01")
	in.ManagerID = &manager
	e.wantBlockedUntilRelease(in, func() { _ = holder.Commit(ctx) })
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1 after the lock ended", n)
	}

	// An Add without a manager takes no company lock: it does not wait while another transaction holds it.
	holder2, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder2.Rollback(ctx) }()
	if err := placement.LockCompany(ctx, holder2, e.companyA); err != nil {
		t.Fatal(err)
	}
	other := e.employee(e.companyA)
	e.mustAdd(e.input(other, "2026-12-01"))
}

// wantBlockedUntilRelease starts Add in a goroutine, proves that it does not finish while the lock is held,
// calls release, and proves that Add then succeeds.
func (e *env) wantBlockedUntilRelease(in placement.AddInput, release func()) {
	e.t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := e.add(in)
		done <- err
	}()
	select {
	case err := <-done:
		e.t.Fatalf("Add finished while the lock was held (err = %v)", err)
	case <-time.After(500 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			e.t.Fatalf("Add after the release: %v", err)
		}
	case <-time.After(10 * time.Second):
		e.t.Fatal("Add did not finish after the lock was released")
	}
}
