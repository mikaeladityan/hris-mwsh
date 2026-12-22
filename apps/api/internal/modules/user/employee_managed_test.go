package user_test

import (
	"net/http"
	"testing"
)

// linkEmployee makes the account the login of an ACTIVE employee (employee BR1, BR13).
func (e *env) linkEmployee(accountID, number string) string {
	e.t.Helper()
	e.exec(`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('co-managed', 'CO', 'Company', now()) ON CONFLICT (id) DO NOTHING`)
	id := queryOne[string](e, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($2, 'co-managed', $1, 'ACTIVE', 'Linked Employee', DATE '2026-01-05', now()) RETURNING id`, accountID, number)
	return id
}

// E-AC23 (BR13): an account that belongs to an employee answers 409 ACCOUNT_MANAGED_BY_EMPLOYEE on a Role
// change, a status change, and a delete. A password reset still succeeds. The same calls on an account with no
// employee succeed, so the 409 comes from the link and not from another rule.
func TestE_AC23_AccountOfAnEmployeeIsManagedFromTheEmployee(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	linked := e.account(1, "ACTIVE", roleRegular, "Linked")
	e.linkEmployee(linked, "CO202601050001")
	free := e.account(2, "ACTIVE", roleRegular, "Free")
	e.refreshToken(linked, "fam-linked")

	t.Run("E-AC23 PATCH role answers 409 and keeps the Role", func(t *testing.T) {
		wantError(t, e.do(http.MethodPatch, base+"/"+linked+"/role", e.superToken(), map[string]any{"role_id": roleOther}), 409, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
		if got := queryOne[string](e, `SELECT role_id FROM accounts WHERE id = $1`, linked); got != roleRegular {
			t.Fatalf("role_id = %s, want %s", got, roleRegular)
		}
	})
	t.Run("E-AC23 PATCH status answers 409 and keeps the status and the sessions", func(t *testing.T) {
		wantError(t, e.do(http.MethodPatch, base+"/"+linked+"/status", e.superToken(), map[string]any{"status": "SUSPENDED"}), 409, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
		if got := queryOne[string](e, `SELECT status::text FROM accounts WHERE id = $1`, linked); got != "ACTIVE" {
			t.Fatalf("status = %s, want ACTIVE", got)
		}
		if e.liveTokens(linked) != 1 {
			t.Fatal("a refused status change revoked the sessions")
		}
	})
	t.Run("E-AC23 DELETE answers 409 and keeps the account, also when it is SUSPENDED", func(t *testing.T) {
		wantError(t, e.do(http.MethodDelete, base+"/"+linked+"/hard", e.superToken(), nil), 409, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
		e.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, linked)
		wantError(t, e.do(http.MethodDelete, base+"/"+linked+"/hard", e.superToken(), nil), 409, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
		if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id = $1`, linked); n != 1 {
			t.Fatalf("the linked account was deleted")
		}
		e.exec(`UPDATE accounts SET status = 'ACTIVE' WHERE id = $1`, linked)
	})
	t.Run("E-AC23 POST reset-password still answers 200", func(t *testing.T) {
		d := data(t, e.do(http.MethodPost, base+"/"+linked+"/reset-password", e.superToken(), map[string]any{"password": "Adm1n$etPass!"}), 200)
		if d["success"] != true {
			t.Fatalf("data = %v", d)
		}
		if queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, linked) == "x" {
			t.Fatal("the password did not change")
		}
	})
	t.Run("positive control: an account with no employee still changes", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPatch, base+"/"+free+"/role", e.superToken(), map[string]any{"role_id": roleOther}), 200)
		wantStatus(t, e.do(http.MethodPatch, base+"/"+free+"/status", e.superToken(), map[string]any{"status": "SUSPENDED"}), 200)
		wantStatus(t, e.do(http.MethodDelete, base+"/"+free+"/hard", e.superToken(), nil), 200)
	})
}

// The list and the detail show the employee of an account (contract: employee_id and employee_number, null for
// an account with no employee).
func TestE_AC23_ListAndDetailReturnTheEmployeeOfAnAccount(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	linked := e.account(1, "ACTIVE", roleRegular, "Linked")
	employeeID := e.linkEmployee(linked, "CO202601050001")
	free := e.account(2, "ACTIVE", roleRegular, "Free")

	detail := data(t, e.do(http.MethodGet, base+"/"+linked, e.superToken(), nil), 200)
	if detail["employee_id"] != employeeID || detail["employee_number"] != "CO202601050001" {
		t.Fatalf("detail employee = %v, %v", detail["employee_id"], detail["employee_number"])
	}
	plain := data(t, e.do(http.MethodGet, base+"/"+free, e.superToken(), nil), 200)
	if v, ok := plain["employee_id"]; !ok || v != nil {
		t.Fatalf("detail employee_id of a free account = %v (present %v), want null", v, ok)
	}
	if v, ok := plain["employee_number"]; !ok || v != nil {
		t.Fatalf("detail employee_number of a free account = %v (present %v), want null", v, ok)
	}

	list := data(t, e.do(http.MethodGet, base+"?take=50", e.superToken(), nil), 200)
	seen := map[string]map[string]any{}
	for _, raw := range list["items"].([]any) {
		item := raw.(map[string]any)
		seen[item["id"].(string)] = item
	}
	if got := seen[linked]; got == nil || got["employee_id"] != employeeID || got["employee_number"] != "CO202601050001" {
		t.Fatalf("list row of the linked account = %v", got)
	}
	if got := seen[free]; got == nil || got["employee_id"] != nil || got["employee_number"] != nil {
		t.Fatalf("list row of the free account = %v", got)
	}
}
