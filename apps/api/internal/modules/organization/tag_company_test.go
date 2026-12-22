package organization_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
)

// AC-L12 (BR-L8): each mutating call of the organization module writes its log row in the transaction of the write,
// tagged with the company of the touched employee. A contract type has no company, so its row stays untagged.

// logCompanyOf is the company of the newest log row whose description holds the text ("<none>" for an untagged row).
func logCompanyOf(t testing.TB, e *env, text string) string {
	t.Helper()
	return queryString(t, e.pool, `SELECT COALESCE(company_id, '<none>') FROM logging_activities
		WHERE description LIKE '%' || $1 || '%' ORDER BY id DESC LIMIT 1`, text)
}

func TestACL12_TheAssignmentAddAndCancelRowsCarryTheCompanyOfTheEmployee(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyB, "ACTIVE")
	in := e.input("2026-01-01")
	in.LocationID = e.locB // the location must belong to the company of the employee
	id := e.mustAdd(e.hr(), emp, in)

	if got := logCompanyOf(t, e, id); got != e.companyB {
		t.Fatalf("assignment add row company = %q, want %q", got, e.companyB)
	}
	if _, err := e.svc.CancelAssignment(e.hr(), id, "Salah"); err != nil {
		t.Fatal(err)
	}
	if got := logCompanyOf(t, e, "Penugasan "+id+" karyawan "+e.numberOf(emp)+" dibatalkan"); got != e.companyB {
		t.Fatalf("assignment cancel row company = %q, want %q", got, e.companyB)
	}
}

func TestACL12_TheContractAddAndCancelRowsCarryTheCompanyOfTheEmployee(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyB, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))

	if got := logCompanyOf(t, e, "Kontrak "+id+" karyawan"); got != e.companyB {
		t.Fatalf("contract add row company = %q, want %q", got, e.companyB)
	}
	if _, err := e.svc.CancelContract(e.hr(), id, "Salah"); err != nil {
		t.Fatal(err)
	}
	if got := logCompanyOf(t, e, "Kontrak "+id+" karyawan "+e.numberOf(emp)+" dibatalkan"); got != e.companyB {
		t.Fatalf("contract cancel row company = %q, want %q", got, e.companyB)
	}
}

func TestACL12_AContractTypeWriteLeavesItsRowUntagged(t *testing.T) {
	e := newEnv(t)

	if _, err := e.svc.CreateContractType(e.hr(), organization.ContractTypeInput{Name: "Tipe tanpa company", Category: "OTHER"}); err != nil {
		t.Fatal(err)
	}

	if got := logCompanyOf(t, e, "Tipe tanpa company"); got != "<none>" {
		t.Fatalf("contract type row company = %q, want an untagged row (no company)", got)
	}
}

func TestACL12_TheJabatanSyncRowCarriesTheCompanyOfTheEmployee(t *testing.T) {
	e := newEnv(t)
	employeeID, rowID := e.futureChange("2027-01-01")
	e.seedSession(employeeID)

	if res := e.runSync("2027-01-01"); res.Applied != 1 {
		t.Fatalf("result = %+v, want 1 applied", res)
	}

	want := queryString(t, e.pool, `SELECT company_id FROM employees WHERE id = $1`, employeeID)
	row := queryString(t, e.pool, `SELECT COALESCE(company_id, '<none>') || ' ' || email FROM logging_activities
		WHERE email = 'system@system.local' AND description LIKE '%' || $1 || '%' ORDER BY id DESC LIMIT 1`, rowID)
	if row != want+" system@system.local" {
		t.Fatalf("sync row = %q, want company %q for the system actor", row, want)
	}
}
