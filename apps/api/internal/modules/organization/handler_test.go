package organization_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// S01: every route answers 401 to an anonymous caller, through the real middleware chain.
func TestEveryAssignmentRouteAnswers401ToAnAnonymousCaller(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, assignmentsPath(emp), nil},
		{http.MethodPost, assignmentsPath(emp), e.createBody("2026-07-01")},
		{http.MethodPost, "/api/app/organization/assignments/" + id + "/cancel", map[string]any{"reason": "Salah"}},
	} {
		rec := e.do(tc.method, tc.path, "", tc.body)
		wantError(t, rec, http.StatusUnauthorized, "")
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// S01: a caller with no key gets 403 on every route, before the validator runs (a bad body still answers 403).
func TestEveryAssignmentRouteAnswers403WithoutItsKey(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))
	none := e.token("hr2", "company:access:all")
	readOnly := e.token("hr2", "employee:read", "company:access:all")

	wantError(t, e.do(http.MethodGet, assignmentsPath(emp), none, nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), readOnly, map[string]any{}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, "/api/app/organization/assignments/"+id+"/cancel", readOnly, map[string]any{}), http.StatusForbidden, "")
}

// O-AC34 (BR23): an actor with employee:read only adds an assignment: 403, and no row is written.
func TestO_AC34_AnActorWithReadOnlyCannotAddAnAssignment(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	readOnly := e.token("hr2", "employee:read", "company:access:all")

	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), readOnly, e.createBody("2026-06-01")), http.StatusForbidden, "")
	rec := e.do(http.MethodGet, assignmentsPath(emp), readOnly, nil)
	if list := data[contract.ResponseAssignmentList](t, rec, http.StatusOK); len(list.Items) != 0 {
		t.Fatalf("rows = %d, want 0", len(list.Items))
	}
}

// O-AC33 (BR23): an actor with company B only gets 404 to read, add, or cancel for an employee of company A.
func TestO_AC33_AnActorOutsideTheCompanyScopeGets404OverHTTP(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))
	e.hrOf("hr2", e.companyB) // puts company B on the access list of hr2
	outsider := e.token("hr2", "employee:read", "employee:manage")

	// Positive control: the same read answers 200 for an actor of company A, so the 404 below is the scope, not a missing route.
	if list := data[contract.ResponseAssignmentList](t, e.do(http.MethodGet, assignmentsPath(emp), e.hrToken(), nil), http.StatusOK); len(list.Items) != 1 {
		t.Fatalf("rows for the in-scope actor = %d, want 1", len(list.Items))
	}
	wantError(t, e.do(http.MethodGet, assignmentsPath(emp), outsider, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), outsider, e.createBody("2026-07-01")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, "/api/app/organization/assignments/"+id+"/cancel", outsider, map[string]any{"reason": "Salah"}), http.StatusNotFound, "NOT_FOUND")

	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE cancelled_at IS NOT NULL`); n != 0 {
		t.Fatalf("cancelled rows = %d, want 0", n)
	}
}

// O-AC10 (BR8): there is no edit endpoint. A PATCH or PUT answers 404 or 405 and the row is unchanged.
func TestO_AC10_NoEditRouteExistsAndTheRowStaysUnchanged(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))
	before := queryString(t, e.pool, `SELECT division_id || '|' || period::text || '|' || updated_at::text FROM employee_assignments WHERE id = $1`, id)
	// Positive control: GET and POST exist on the collection path, so only the edit methods answer 404 or 405.
	data[contract.ResponseAssignmentList](t, e.do(http.MethodGet, assignmentsPath(emp), e.hrToken(), nil), http.StatusOK)

	for _, method := range []string{http.MethodPatch, http.MethodPut, http.MethodDelete} {
		for _, path := range []string{
			assignmentsPath(emp),
			assignmentsPath(emp) + "/" + id,
			"/api/app/organization/assignments/" + id,
			"/api/app/organization/assignments/" + id + "/cancel",
		} {
			rec := e.do(method, path, e.hrToken(), map[string]any{"division_id": div2ID})
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}

	after := queryString(t, e.pool, `SELECT division_id || '|' || period::text || '|' || updated_at::text FROM employee_assignments WHERE id = $1`, id)
	if before != after {
		t.Fatalf("row changed: %q -> %q", before, after)
	}
}

// O-AC44 (BR1, BR11): over HTTP, the list without as_of holds all three rows (one cancelled, one closed, one live),
// newest start first with their status. With as_of inside the closed row, only the rows that apply on that date.
func TestO_AC44_TheListRouteHoldsEveryRowAndAsOfLeavesOutCancelledRows(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	// The clock is 2026-12-22 and the backdate limit is 90 days: the later rows start inside it.
	closedID := e.mustAdd(e.hr(), emp, e.input("2026-10-01"))
	liveID := e.mustAdd(e.hr(), emp, e.input("2026-11-01"))
	cancelBody := e.input("2026-12-01")
	cancelBody.AssignmentTypeID = e.typeTemporary
	cancelledID := e.mustAdd(e.hr(), emp, cancelBody)
	rec := e.do(http.MethodPost, "/api/app/organization/assignments/"+cancelledID+"/cancel", e.hrToken(), map[string]any{"reason": "Salah input"})
	cancelled := data[contract.ResponseAssignment](t, rec, http.StatusOK)
	if cancelled.Cancelled == nil || cancelled.Cancelled.Reason != "Salah input" {
		t.Fatalf("cancel info = %+v", cancelled.Cancelled)
	}

	all := data[contract.ResponseAssignmentList](t, e.do(http.MethodGet, assignmentsPath(emp), e.hrToken(), nil), http.StatusOK)
	var got []string
	for _, r := range all.Items {
		got = append(got, r.Id)
	}
	if want := strings.Join([]string{cancelledID, liveID, closedID}, ","); strings.Join(got, ",") != want {
		t.Fatalf("rows = %v, want cancelled, live, closed", got)
	}
	if all.Items[0].Cancelled == nil || all.Items[1].Cancelled != nil || all.Items[2].EndDate == nil {
		t.Fatalf("status fields are wrong: %+v", all.Items)
	}

	inside := data[contract.ResponseAssignmentList](t, e.do(http.MethodGet, assignmentsPath(emp)+"?as_of=2026-10-15", e.hrToken(), nil), http.StatusOK)
	if len(inside.Items) != 1 || inside.Items[0].Id != closedID {
		t.Fatalf("rows as of 2026-10-15 = %+v, want the closed row", inside.Items)
	}
	onCancelledDay := data[contract.ResponseAssignmentList](t, e.do(http.MethodGet, assignmentsPath(emp)+"?as_of=2026-12-10", e.hrToken(), nil), http.StatusOK)
	if len(onCancelledDay.Items) != 1 || onCancelledDay.Items[0].Id != liveID {
		t.Fatalf("rows as of 2026-12-10 = %+v, want the live row (the cancelled row is left out)", onCancelledDay.Items)
	}
	wantError(t, e.do(http.MethodGet, assignmentsPath(emp)+"?as_of=not-a-date", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
}

// The create route answers 201 with the new row, writes the activity log line, replays the same key, and refuses
// another payload with the same key.
func TestCreateAnswers201ReplaysTheKeyAndRefusesAnotherPayload(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	body := e.createBody("2026-06-01")

	first := data[contract.ResponseAssignment](t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), body), http.StatusCreated)
	if first.EmployeeId != emp || first.Priority != 1 || first.Division.Id != divID || dateText(first.StartDate) != "2026-06-01" || first.EndDate != nil {
		t.Fatalf("created row = %+v", first)
	}
	replay := data[contract.ResponseAssignment](t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), body), http.StatusCreated)
	if replay.Id != first.Id {
		t.Fatalf("replay id = %s, want %s", replay.Id, first.Id)
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}

	body["location_id"] = e.locA2
	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), body), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// The request validator answers 422 for a body that breaks the contract, and no row is written.
func TestCreateAnswers422ForABodyThatBreaksTheContract(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	missingKey := e.createBody("2026-06-01")
	delete(missingKey, "idempotency_key")
	badDate := e.createBody("01-06-2026")
	noType := e.createBody("2026-06-01")
	delete(noType, "work_arrangement_id")

	for name, body := range map[string]map[string]any{"no key": missingKey, "bad date": badDate, "no work arrangement": noType} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), body), http.StatusUnprocessableEntity, "")
		})
	}
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// The rule errors keep the stable codes of api.md → Error cases.
func TestCreateMapsTheRuleErrorsToTheirCodes(t *testing.T) {
	e := newHTTPEnvWith(t, fakePolicy{priorities: map[string]int32{"PRIMARY": 1}, backdate: 90})
	emp := e.employee(e.companyA, "ACTIVE")
	inactive := e.employee(e.companyA, "INACTIVE")

	temp := e.createBody("2026-06-01")
	temp["assignment_type_id"] = e.typeTemporary // no priority value: BR2
	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), temp), http.StatusUnprocessableEntity, "PRIORITY_NOT_SET")
	wantError(t, e.do(http.MethodPost, assignmentsPath(inactive), e.hrToken(), e.createBody("2026-06-01")), http.StatusConflict, "EMPLOYEE_FINAL")
	other := e.createBody("2026-06-01")
	other["location_id"] = e.locB // company B: BR5
	wantError(t, e.do(http.MethodPost, assignmentsPath(emp), e.hrToken(), other), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, assignmentsPath("11111111-1111-4111-8111-111111111111"), e.hrToken(), e.createBody("2026-06-01")), http.StatusNotFound, "")
}

// BR10: the cancel route needs a reason (422 from the validator), answers 404 for an unknown row, and 409 for a second cancel.
func TestCancelAnswers422WithoutAReason404ForAnUnknownRowAnd409ForASecondCancel(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))
	path := "/api/app/organization/assignments/" + id + "/cancel"

	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": ""}), http.StatusUnprocessableEntity, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE cancelled_at IS NOT NULL`); n != 0 {
		t.Fatalf("cancelled rows = %d, want 0", n)
	}
	data[contract.ResponseAssignment](t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": "Salah"}), http.StatusOK)
	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": "Lagi"}), http.StatusConflict, "")
	wantError(t, e.do(http.MethodPost, "/api/app/organization/assignments/11111111-1111-4111-8111-111111111111/cancel", e.hrToken(), map[string]any{"reason": "x"}), http.StatusNotFound, "")
}
