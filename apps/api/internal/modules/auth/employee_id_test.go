package auth_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// AC51, BR26 (contract side): /auth/me answers employee_id as null for an account with no employee (never an empty
// string), and as the employee id for an account that an employee owns.
func TestAC51_MeAnswersTheEmployeeIDOrNull(t *testing.T) {
	e := newEnv(t)
	dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees CASCADE`)
	mustExec(t, e.pool, `DELETE FROM companies WHERE code = 'AUTHEMP'`)
	free := e.account("free")
	owned := e.account("owned")
	company := scanOne[string](t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('AUTHEMP', 'AUTHEMP', now()) RETURNING id`)
	employee := scanOne[string](t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('EMP202601010001', $1, 'owned', 'ACTIVE', 'Pegawai Satu', '2026-01-01', now()) RETURNING id`, company)

	account := func(email string) map[string]any {
		t.Helper()
		data := e.login(email)
		rec := e.get("/api/auth/me", withBearer(str(t, data, "accessToken")))
		if rec.Code != 200 {
			t.Fatalf("me: status = %d: %s", rec.Code, rec.Body.String())
		}
		return dataOf(t, rec)["account"].(map[string]any)
	}
	got, ok := account(free)["employee_id"]
	if !ok || got != nil {
		t.Fatalf("employee_id without an employee = %v (present %v), want null", got, ok)
	}
	if got := account(owned)["employee_id"]; got != employee {
		t.Fatalf("employee_id = %v, want %s", got, employee)
	}
}
