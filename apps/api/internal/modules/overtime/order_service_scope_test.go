package overtime

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Service tests of the company scope and the work date of the order create (plan T55, review tobo-r1 slice 14). CI only.

// outsideActor is Ragel after the access to the company of the orders was revoked: the list holds another company.
func (e *orderEnv) outsideActor() Actor {
	return Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{IDs: []string{e.company2}}}
}

// BR15, S05, tobo-r1-s14-F1: a replay after the company access was revoked is a 404. It returns neither the order nor its steps.
func TestOrderReplayAfterAccessRevoked_S05(t *testing.T) {
	e := newOrderEnv(t)
	key := newKey()
	req := e.request(tue, "18:00", "20:00", "")
	if _, err := e.svc.CreateOrder(e.ctx, e.ragel(), key, req); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := e.svc.CreateOrder(e.ctx, e.outsideActor(), key, req)

	appError(t, err, http.StatusNotFound, "")
	if got.Order.ID != "" || len(got.Steps) != 0 {
		t.Fatalf("a revoked replay returned %+v", got)
	}
	// The same key with another body is also a 404, not a 409 that shows the key exists.
	_, err = e.svc.CreateOrder(e.ctx, e.outsideActor(), key, e.request(tue, "18:00", "21:00", ""))
	appError(t, err, http.StatusNotFound, "")
}

// BR15, S05, tobo-r1-s14-F2: a wrong client work date gives the same 404 for an employee out of scope and for a missing
// employee. The 422 WORK_DATE_MISMATCH never shows whether an out-of-scope employee exists.
func TestOrderOutOfScopeHidesEmployee_S05(t *testing.T) {
	e := newOrderEnv(t)
	wrong, _ := time.Parse(time.DateOnly, mon)

	outOfScope := e.request(tue, "18:00", "20:00", "")
	outOfScope.ClientWorkDate = &wrong
	_, errOut := e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), outOfScope)

	missing := outOfScope
	missing.EmployeeID = e.prefix + "missing"
	_, errMissing := e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), missing)

	appError(t, errOut, http.StatusNotFound, "")
	appError(t, errMissing, http.StatusNotFound, "")
	var a, b *httpx.AppError
	if !errors.As(errOut, &a) || !errors.As(errMissing, &b) || a.Status != b.Status || a.Message != b.Message || a.Code != b.Code {
		t.Fatalf("answers differ: %v and %v", errOut, errMissing)
	}
}

// BR1, tobo-r1-s14-F3: on the first day of a placement, 00:30 local time is still the day before in UTC. The order is
// accepted, and the work date is the local date.
func TestOrderWorkDateFirstDayOfPlacement(t *testing.T) {
	e := newOrderEnv(t)
	e.exec(`UPDATE employee_assignments SET period = daterange($2::date, NULL) WHERE employee_id = $1`, e.emp, wed)

	got, err := e.create(e.request(wed, "00:30", "02:00", ""))

	if err != nil {
		t.Fatalf("first day of the placement: %v", err)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != wed {
		t.Fatalf("work date = %s, want %s", got.Order.WorkDate.Time.Format(time.DateOnly), wed)
	}
	// A start before the placement begins is still a 404.
	_, err = e.create(e.request(tue, "18:00", "20:00", ""))
	appError(t, err, http.StatusNotFound, "")
	// tobo-r3-r3-s1-F1: Monday 12:00 UTC is two days before the placement. Its three candidates (Sunday to Tuesday) hold no
	// placement, but the answer is the same 404 as for Tuesday, for the actor in scope and out of scope.
	monday := e.request(mon, "19:00", "20:00", "")
	_, err = e.create(monday)
	appError(t, err, http.StatusNotFound, "")
	_, err = e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), monday)
	appError(t, err, http.StatusNotFound, "")
}

// BR1, tobo-r4-r4-s0-F1: an effective assignment with no location reads in UTC. A located placement that starts the next week
// does not turn that date into a 404. A date before the first assignment of the employee stays a 404.
func TestOrderWorkDateAssignmentWithoutLocationBeforeLaterPlacement(t *testing.T) {
	e := newOrderEnv(t)
	nextMonday := "2027-03-15"
	e.exec(`UPDATE employee_assignments SET period = daterange('2027-03-01', $2::date) WHERE employee_id = $1`, e.emp, nextMonday)
	e.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		SELECT employee_id, assignment_type_id, division_id, position_id, location_id, employee_type_id, work_arrangement_id,
			manager_id, priority, daterange($2::date, NULL), decided_by_account_id, decided_by_name, now()
		FROM employee_assignments WHERE employee_id = $1`, e.emp, nextMonday)
	e.exec(`UPDATE employee_assignments SET location_id = NULL WHERE employee_id = $1 AND upper(period) = $2::date`, e.emp, nextMonday)

	got, err := e.create(e.request(wed, "18:00", "20:00", ""))

	if err != nil {
		t.Fatalf("a date covered by an assignment with no location: %v", err)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != wed {
		t.Fatalf("work date = %s, want %s", got.Order.WorkDate.Time.Format(time.DateOnly), wed)
	}
	// 2027-02-26 lies before the first assignment: the same 404 as before.
	_, err = e.create(e.request("2027-02-26", "18:00", "20:00", ""))
	appError(t, err, http.StatusNotFound, "")
}

// BR1, S05, tobo-r2-r2-s6-F1: a start before the placement begins is a 404 for an actor out of scope too. The first day of the
// placement is a neighbor candidate, and its zone never turns the answer into a 422 that an outsider can see.
func TestOrderBeforePlacementIs404ForEveryActor(t *testing.T) {
	e := newOrderEnv(t)
	e.exec(`UPDATE employee_assignments SET period = daterange($2::date, NULL) WHERE employee_id = $1`, e.emp, wed)
	req := e.request(tue, "18:00", "20:00", "")

	_, err := e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), req)

	appError(t, err, http.StatusNotFound, "")
}

// moveToMakassar ends the Jakarta placement of Reffy on the date and starts a Makassar placement (UTC+8) on it.
func (e *orderEnv) moveToMakassar(from string) {
	e.t.Helper()
	locationID := e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		SELECT company_id, upper($2::text), $2::text, location_type_id, 'Asia/Makassar', now() FROM locations
		WHERE id = (SELECT location_id FROM employee_assignments WHERE employee_id = $1) RETURNING id`, e.emp, e.prefix+"lm")
	e.exec(`UPDATE employee_assignments SET period = daterange('2020-01-01', $2::date) WHERE employee_id = $1`, e.emp, from)
	e.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		SELECT employee_id, assignment_type_id, division_id, position_id, $2, employee_type_id, work_arrangement_id, manager_id,
			priority, daterange($3::date, NULL), decided_by_account_id, decided_by_name, now()
		FROM employee_assignments WHERE employee_id = $1`, e.emp, locationID, from)
}

// BR1, S10, tobo-r2-r2-s6-F2: Tuesday 23:30 in Jakarta is Wednesday 00:30 in Makassar. With the placement moving on Wednesday
// both dates hold, so the server does not choose. The client date picks one; without it the answer is WORK_DATE_MISMATCH.
func TestOrderWorkDateAmbiguousAcrossZoneMove(t *testing.T) {
	e := newOrderEnv(t)
	e.moveToMakassar(wed)
	req := e.request(tue, "23:30", "23:50", "")

	_, err := e.create(req)
	appError(t, err, http.StatusUnprocessableEntity, CodeWorkDateMismatch)

	// An actor out of scope gets the 404, not the 422 (S05).
	_, err = e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), req)
	appError(t, err, http.StatusNotFound, "")

	tuesday, _ := time.Parse(time.DateOnly, tue)
	req.ClientWorkDate = &tuesday
	got, err := e.create(req)
	if err != nil {
		t.Fatalf("create with the client date: %v", err)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != tue {
		t.Fatalf("work date = %s, want %s", got.Order.WorkDate.Time.Format(time.DateOnly), tue)
	}
}
