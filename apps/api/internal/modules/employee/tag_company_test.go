package employee_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"
)

// AC-L12 (BR-L8): each mutating call of the employee module writes its log row in the transaction of the write,
// tagged with the company of the touched employee.

// logCompany is the company of the newest log row that names the employee id ("<none>" for an untagged row).
func logCompany(t testing.TB, e *env, employeeID string) string {
	t.Helper()
	return queryString(t, e.pool, `SELECT COALESCE(company_id, '<none>') FROM logging_activities
		WHERE description LIKE '%' || $1 || '%' ORDER BY id DESC LIMIT 1`, employeeID)
}

func TestACL12_TheCreateRowCarriesTheCompanyOfTheNewEmployee(t *testing.T) {
	e := newEnv(t)

	out := e.created(e.body())

	want := queryString(t, e.pool, `SELECT company_id FROM employees WHERE id = $1`, out.Id)
	if got := logCompany(t, e, out.Id); got != want || got == "<none>" {
		t.Fatalf("create row company = %q, want %q", got, want)
	}
	if n := e.rows().activity; n != 1 {
		t.Fatalf("%d log rows, want 1 (one company, one row)", n)
	}
}

func TestACL12_TheEditRowCarriesTheCompanyOfTheEmployee(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())

	wantStatus(t, h.patch(h.managerToken(), e.Id, `{"preferred_name":"Bud"}`), http.StatusOK)

	want := queryString(t, h.pool, `SELECT company_id FROM employees WHERE id = $1`, e.Id)
	if got := logCompany(t, h.env, e.Id); got != want || got == "<none>" {
		t.Fatalf("edit row company = %q, want %q", got, want)
	}
}

func TestACL12_TheStatusChangeRowCarriesTheCompanyOfTheEmployee(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())

	h.moved(h.statusToken(), e.Id, "SUSPENDED", h.reason("T_REASON", true))

	want := queryString(t, h.pool, `SELECT company_id FROM employees WHERE id = $1`, e.Id)
	if got := logCompany(t, h.env, e.Id); got != want || got == "<none>" {
		t.Fatalf("status row company = %q, want %q", got, want)
	}
	if got := queryString(t, h.pool, `SELECT description FROM logging_activities ORDER BY id DESC LIMIT 1`); got == "" {
		t.Fatal("no log row")
	}
}

func TestACL12_TheDailyStartRowCarriesTheCompanyOfTheEmployee(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")

	res, err := e.startService(atUTC(2027, 1, 31, 17, 1), &bytes.Buffer{}).StartDue(context.Background())

	if err != nil || res.Started != 1 {
		t.Fatalf("run = %+v, %v, want 1 started", res, err)
	}
	want := queryString(t, e.pool, `SELECT company_id FROM employees WHERE id = $1`, out.Id)
	row := queryString(t, e.pool, `SELECT COALESCE(company_id, '<none>') || ' ' || email FROM logging_activities
		WHERE description LIKE '%' || $1 || '%' ORDER BY id DESC LIMIT 1`, out.Id)
	if row != want+" system@system.local" {
		t.Fatalf("start row = %q, want company %q for the system actor", row, want)
	}
}
