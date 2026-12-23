package employee_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// AC51, AC109, AC93 (config part): the config answer holds the one column list in order, the required marks (the
// always-required columns plus `employee.required_fields`), the template version, the limits, and the 35 Talenta
// headers. The web keeps no copy (BR26).
func TestImportConfigHoldsTheColumnListMarksLimitsAndTalentaHeaders(t *testing.T) {
	e := newEnv(t)
	e.setSetting("employee.required_fields", `{"fields":["birth_date","gender"]}`)

	out, err := e.svc.ImportConfig(context.Background())
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	want := employee.ImportColumns()
	if len(out.Columns) != len(want) {
		t.Fatalf("columns = %d, want %d", len(out.Columns), len(want))
	}
	marks := map[contract.EmployeeImportColumn]bool{}
	for i, c := range out.Columns {
		if c.Key != want[i].Key {
			t.Fatalf("column %d = %q, want %q (the order of the list)", i, c.Key, want[i].Key)
		}
		marks[c.Key] = c.Required
	}
	for _, key := range []contract.EmployeeImportColumn{
		contract.EmployeeImportColumnFullName, contract.EmployeeImportColumnJoinDate, contract.EmployeeImportColumnCompanyCode,
		contract.EmployeeImportColumnBirthDate, contract.EmployeeImportColumnGender,
	} {
		if !marks[key] {
			t.Fatalf("column %q is not marked required", key)
		}
	}
	// The email and the employee number are optional (BR42, BR43, AC109); so are the columns the list does not name.
	for _, key := range []contract.EmployeeImportColumn{
		contract.EmployeeImportColumnEmail, contract.EmployeeImportColumnEmployeeNumber,
		contract.EmployeeImportColumnPhone, contract.EmployeeImportColumnPersonalEmail,
	} {
		if marks[key] {
			t.Fatalf("column %q is marked required", key)
		}
	}

	if out.TemplateVersion != employee.ImportTemplateVersion || out.MaxFileBytes != employee.ImportMaxFileBytes {
		t.Fatalf("version = %d, file bytes = %d", out.TemplateVersion, out.MaxFileBytes)
	}
	if out.MaxRows <= 0 || out.MaxNewPositions == nil || *out.MaxNewPositions < 0 {
		t.Fatalf("limits: max rows %d, max new positions %v", out.MaxRows, out.MaxNewPositions)
	}
	if out.TalentaHeaders == nil || len(*out.TalentaHeaders) != 35 {
		t.Fatalf("talenta headers = %v, want 35", out.TalentaHeaders)
	}
	for i, h := range employee.TalentaHeaders() {
		if (*out.TalentaHeaders)[i] != h {
			t.Fatalf("talenta header %d = %q, want %q", i, (*out.TalentaHeaders)[i], h)
		}
	}

	// The max_rows value comes from Settings, not from code (BR19).
	e.setSetting("employee.import.max_rows", "50")
	out, err = e.svc.ImportConfig(context.Background())
	if err != nil || out.MaxRows != 50 {
		t.Fatalf("max rows = %d, err = %v, want 50 after the Settings change", out.MaxRows, err)
	}
}
