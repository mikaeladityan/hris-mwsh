package organization_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

const unknownID = "11111111-1111-4111-8111-111111111111"

func contractsPath(employeeID string) string {
	return "/api/app/organization/employees/" + employeeID + "/contracts"
}

func contractCancelPath(id string) string {
	return "/api/app/organization/contracts/" + id + "/cancel"
}

// contractBody is the JSON body of a contract add with a fresh key and number. last is a date text or nil.
func contractBody(typeID, start string, last any) map[string]any {
	return map[string]any{
		"idempotency_key": newKey(), "contract_type_id": typeID, "contract_number": "C-" + newKey()[30:],
		"start_date": start, "last_day": last,
	}
}

// S01: every contract route answers 401 to an anonymous caller, through the real middleware chain.
func TestEveryContractRouteAnswers401ToAnAnonymousCaller(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, contractsPath(emp), nil},
		{http.MethodPost, contractsPath(emp), contractBody(other, "2027-01-01", nil)},
		{http.MethodPost, contractCancelPath(id), map[string]any{"reason": "Salah"}},
	} {
		wantError(t, e.do(tc.method, tc.path, "", tc.body), http.StatusUnauthorized, "")
	}
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts = %d, want 1", n)
	}
}

// S01: a caller without the key gets 403 on every route, before the validator runs (a bad body still answers 403).
func TestEveryContractRouteAnswers403WithoutItsKey(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))
	none := e.token("hr2", "company:access:all")
	readOnly := e.token("hr2", "employee:read", "company:access:all")

	wantError(t, e.do(http.MethodGet, contractsPath(emp), none, nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, contractsPath(emp), none, map[string]any{}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, contractsPath(emp), readOnly, map[string]any{}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, contractCancelPath(id), readOnly, map[string]any{}), http.StatusForbidden, "")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts = %d, want 1", n)
	}
}

// O-AC34 (BR23): an actor with employee:read only adds a contract: 403 and no row. The same actor reads the list.
func TestO_AC34_AnActorWithReadOnlyCannotAddAContract(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	readOnly := e.token("hr2", "employee:read", "company:access:all")

	wantError(t, e.do(http.MethodPost, contractsPath(emp), readOnly, contractBody(other, "2026-12-01", nil)), http.StatusForbidden, "")
	list := data[contract.ResponseContractList](t, e.do(http.MethodGet, contractsPath(emp), readOnly, nil), http.StatusOK)
	if len(list.Items) != 0 {
		t.Fatalf("rows = %d, want 0", len(list.Items))
	}
}

// O-AC33 (BR23): an actor with company B only gets 404 to read, add, or cancel for an employee of company A.
func TestO_AC33_AnActorOutsideTheCompanyScopeGets404OnContractsOverHTTP(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))
	e.hrOf("hr2", e.companyB)
	outsider := e.token("hr2", "employee:read", "employee:manage")

	// Positive control: the same read answers 200 for an actor of company A.
	if list := data[contract.ResponseContractList](t, e.do(http.MethodGet, contractsPath(emp), e.hrToken(), nil), http.StatusOK); len(list.Items) != 1 {
		t.Fatalf("rows for the in-scope actor = %d, want 1", len(list.Items))
	}
	wantError(t, e.do(http.MethodGet, contractsPath(emp), outsider, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, contractsPath(emp), outsider, contractBody(other, "2027-01-01", nil)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, contractCancelPath(id), outsider, map[string]any{"reason": "Salah"}), http.StatusNotFound, "NOT_FOUND")

	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_contracts WHERE cancelled_at IS NOT NULL`); n != 0 {
		t.Fatalf("cancelled rows = %d, want 0", n)
	}
}

// O-AC24 over HTTP (BR17): C1 runs 2026-01-01 to 2026-12-31. C2 from 2026-12-01 answers 409 CONTRACT_OVERLAP.
// C2 from 2027-01-01 answers 201 with the new row.
func TestO_AC24_TheCreateRouteAnswers409ForAnOverlapAnd201ForTheNextDay(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	first := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2026-01-01", "2026-12-31")), http.StatusCreated)
	if first.EmployeeId != emp || first.ContractType.Id != fixed || first.ContractType.Name != "PKWT" ||
		string(first.Category) != "FIXED_TERM" || dateText(first.StartDate) != "2026-01-01" ||
		first.LastDay == nil || dateText(*first.LastDay) != "2026-12-31" || first.Cancelled != nil {
		t.Fatalf("created row = %+v", first)
	}

	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2026-12-01", "2027-06-30")), http.StatusConflict, "CONTRACT_OVERLAP")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts after the 409 = %d, want 1", n)
	}
	second := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2027-01-01", "2027-06-30")), http.StatusCreated)
	if dateText(second.StartDate) != "2027-01-01" {
		t.Fatalf("second row = %+v", second)
	}
}

// O-AC25 over HTTP (BR17): a FIXED_TERM contract with no end date answers 422 END_DATE_RULE, and a PERMANENT contract
// with an end date answers the same. A default_months type fills the end date (O-AC26).
func TestO_AC25_TheCreateRouteAppliesTheEndDateRuleOfTheCategory(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	permanent := e.contractTypeRow("PKWTT", "PERMANENT", nil)
	twelve := e.contractTypeRow("PKWT 12", "FIXED_TERM", ptr(12))

	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2026-01-01", nil)), http.StatusUnprocessableEntity, "END_DATE_RULE")
	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(permanent, "2026-01-01", "2026-12-31")), http.StatusUnprocessableEntity, "END_DATE_RULE")
	if n := e.liveContracts(emp); n != 0 {
		t.Fatalf("rows after two refusals = %d, want 0", n)
	}
	filled := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(twelve, "2026-01-01", nil)), http.StatusCreated)
	if filled.LastDay == nil || dateText(*filled.LastDay) != "2026-12-31" {
		t.Fatalf("last day = %v, want 2026-12-31", filled.LastDay)
	}
}

// The create route keeps the stable codes of api.md for the other rule errors.
func TestTheContractCreateRouteMapsTheRuleErrorsToTheirCodes(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	inactiveEmp := e.employee(e.companyA, "INACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	off := e.contractTypeRow("Off", "OTHER", nil)
	mustExec(t, e.pool, `UPDATE contract_types SET active = false WHERE id = $1`, off)

	wantError(t, e.do(http.MethodPost, contractsPath(inactiveEmp), e.hrToken(), contractBody(fixed, "2026-12-01", "2026-12-31")), http.StatusConflict, "EMPLOYEE_FINAL")
	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(off, "2026-12-01", nil)), http.StatusUnprocessableEntity, "INACTIVE_REFERENCE")
	wantError(t, e.do(http.MethodPost, contractsPath(unknownID), e.hrToken(), contractBody(fixed, "2026-12-01", "2026-12-31")), http.StatusNotFound, "")

	// BR19 over HTTP: A holds 1461 days, B of 367 days passes the limit of five years.
	data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2024-01-01", "2027-12-31")), http.StatusCreated)
	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2028-01-01", "2029-01-01")), http.StatusUnprocessableEntity, "FIXED_TERM_LIMIT")
	data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2028-01-01", "2028-12-31")), http.StatusCreated)
}

// BR9 over HTTP: a later contract more than N days back answers 422 BACKDATE_LIMIT.
func TestTheContractCreateRouteAnswers422BackdateLimit(t *testing.T) {
	e := newHTTPEnv(t) // clock 2026-12-22, N = 90
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(other, "2020-01-01", "2020-12-31")), http.StatusCreated)

	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(other, "2026-09-22", "2026-12-31")), http.StatusUnprocessableEntity, "BACKDATE_LIMIT")
}

// The create route answers 201, replays the same key, and refuses another payload with the same key (S11).
func TestTheContractCreateRouteReplaysTheKeyAndRefusesAnotherPayload(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	body := contractBody(fixed, "2026-01-01", "2026-12-31")

	first := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), body), http.StatusCreated)
	replay := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), body), http.StatusCreated)
	if replay.Id != first.Id {
		t.Fatalf("replay id = %s, want %s", replay.Id, first.Id)
	}
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	body["contract_number"] = "OTHER-NUMBER"
	wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), body), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// The request validator answers 422 for a body that breaks the contract, and no row is written.
func TestTheContractCreateRouteAnswers422ForABodyThatBreaksTheContract(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	missingKey := contractBody(other, "2026-12-01", nil)
	delete(missingKey, "idempotency_key")
	badDate := contractBody(other, "01-12-2026", nil)
	longNumber := contractBody(other, "2026-12-01", nil)
	longNumber["contract_number"] = strings.Repeat("N", 101)
	noNumber := contractBody(other, "2026-12-01", nil)
	delete(noNumber, "contract_number")
	extra := contractBody(other, "2026-12-01", nil)
	extra["category"] = "PERMANENT"
	badType := contractBody("not-a-guid", "2026-12-01", nil)

	for name, body := range map[string]map[string]any{
		"no key": missingKey, "bad date": badDate, "number too long": longNumber, "no number": noNumber,
		"extra field": extra, "type is not a GUID": badType,
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), body), http.StatusUnprocessableEntity, "")
		})
	}
	if n := e.liveContracts(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// O-AC40 over HTTP (BR20): a new contract closes the open one the day before. The list shows the new last day.
func TestO_AC40_TheCreateRouteClosesTheOpenContractTheDayBefore(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	permanent := e.contractTypeRow("PKWTT", "PERMANENT", nil)
	other := e.contractTypeRow("Lain", "OTHER", nil)
	c1 := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(permanent, "2026-12-01", nil)), http.StatusCreated)
	c2 := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(other, "2026-12-22", nil)), http.StatusCreated)

	list := data[contract.ResponseContractList](t, e.do(http.MethodGet, contractsPath(emp), e.hrToken(), nil), http.StatusOK)
	if len(list.Items) != 2 || list.Items[0].Id != c2.Id || list.Items[1].Id != c1.Id {
		t.Fatalf("list = %+v, want [c2, c1]", list.Items)
	}
	if list.Items[0].LastDay != nil || list.Items[1].LastDay == nil || dateText(*list.Items[1].LastDay) != "2026-12-21" {
		t.Fatalf("last days = %v / %v, want none / 2026-12-21", list.Items[0].LastDay, list.Items[1].LastDay)
	}
}

// O-AC13 for a contract (BR10): a cancelled row stays in the list with its reason, applies to no date, and does not
// block the correct row for the same period. The cancel route needs a reason, answers 404 for an unknown row, and
// 409 for a second cancel.
func TestO_AC13_ACancelledContractStaysInTheListAndNeverBlocksTheCorrectRow(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	wrong := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2026-12-01", "2027-05-31")), http.StatusCreated)
	path := contractCancelPath(wrong.Id)

	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": ""}), http.StatusUnprocessableEntity, "")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts after the refused cancels = %d, want 1", n)
	}

	cancelled := data[contract.ResponseContract](t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": "Tanggal salah"}), http.StatusOK)
	if cancelled.Cancelled == nil || cancelled.Cancelled.Reason != "Tanggal salah" {
		t.Fatalf("cancel info = %+v", cancelled.Cancelled)
	}
	wantError(t, e.do(http.MethodPost, path, e.hrToken(), map[string]any{"reason": "Lagi"}), http.StatusConflict, "")
	wantError(t, e.do(http.MethodPost, contractCancelPath(unknownID), e.hrToken(), map[string]any{"reason": "x"}), http.StatusNotFound, "")

	correct := data[contract.ResponseContract](t, e.do(http.MethodPost, contractsPath(emp), e.hrToken(), contractBody(fixed, "2026-12-01", "2026-12-31")), http.StatusCreated)
	list := data[contract.ResponseContractList](t, e.do(http.MethodGet, contractsPath(emp), e.hrToken(), nil), http.StatusOK)
	if len(list.Items) != 2 {
		t.Fatalf("rows = %d, want the cancelled row and the correct row", len(list.Items))
	}
	for _, row := range list.Items {
		if (row.Id == wrong.Id) != (row.Cancelled != nil) {
			t.Fatalf("row %s cancel info = %+v", row.Id, row.Cancelled)
		}
		if row.Id == correct.Id && row.Cancelled != nil {
			t.Fatal("the correct row is cancelled")
		}
	}
}

// O-AC10 and BR20: a contract has no edit endpoint. A PATCH, PUT, or DELETE answers 404 or 405 and the row is unchanged.
func TestNoContractEditRouteExistsAndTheRowStaysUnchanged(t *testing.T) {
	e := newHTTPEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))
	before := queryString(t, e.pool, `SELECT period::text || '|' || updated_at::text FROM employee_contracts WHERE id = $1`, id)
	// Positive control: GET exists on the collection path, so only the edit methods answer 404 or 405.
	data[contract.ResponseContractList](t, e.do(http.MethodGet, contractsPath(emp), e.hrToken(), nil), http.StatusOK)

	for _, method := range []string{http.MethodPatch, http.MethodPut, http.MethodDelete} {
		for _, path := range []string{
			contractsPath(emp), contractsPath(emp) + "/" + id,
			"/api/app/organization/contracts/" + id, contractCancelPath(id),
		} {
			rec := e.do(method, path, e.hrToken(), map[string]any{"contract_number": "X"})
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
	after := queryString(t, e.pool, `SELECT period::text || '|' || updated_at::text FROM employee_contracts WHERE id = $1`, id)
	if before != after {
		t.Fatalf("row changed: %q -> %q", before, after)
	}
}
