package employee_test

import (
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// The column list of BR26 as the README writes it. The test holds its own copy of the text, so a change of the
// list in code is a visible change of the test.
var wantImportHeader = []string{
	"company_code", "full_name", "preferred_name", "email", "join_date", "birth_date", "gender", "phone",
	"personal_email", "division", "position", "location_code", "employee_type", "work_arrangement", "manager_number",
}

func TestBR26_TheColumnListIsTheOrderedListOfTheReadme(t *testing.T) {
	if got := employee.ImportHeader(); !slices.Equal(got, wantImportHeader) {
		t.Fatalf("header = %v, want %v", got, wantImportHeader)
	}
	columns := employee.ImportColumns()
	if len(columns) != len(wantImportHeader) {
		t.Fatalf("%d columns, want %d", len(columns), len(wantImportHeader))
	}
	for i, c := range columns {
		if string(c.Key) != wantImportHeader[i] {
			t.Fatalf("column %d = %s, want %s", i, c.Key, wantImportHeader[i])
		}
		if !c.Key.Valid() {
			t.Fatalf("column %s is not a value of the spec enum EmployeeImportColumn", c.Key)
		}
	}
}

// AB19: no column can set a password, a number, an id, a state, an account, or a sensitive value.
func TestAB19_TheColumnListHoldsNoPasswordNumberIdStateOrAccountColumn(t *testing.T) {
	for _, forbidden := range []string{"password", "employee_number", "id", "employee_id", "state", "status", "account_id", "role", "salary", "nik"} {
		if slices.Contains(employee.ImportHeader(), forbidden) {
			t.Fatalf("the column list holds %q", forbidden)
		}
	}
}

func TestBR26_TheAlwaysRequiredColumnsAreTheOnesThatTheCreateFunctionNeeds(t *testing.T) {
	var got []string
	for _, c := range employee.ImportColumns() {
		if c.Required {
			got = append(got, string(c.Key))
		}
	}
	want := []string{"company_code", "full_name", "email", "join_date", "division", "position", "location_code", "employee_type", "work_arrangement"}
	if !slices.Equal(got, want) {
		t.Fatalf("always required = %v, want %v", got, want)
	}
}

// BR9, BR27: the Settings list makes more columns required; an unknown name changes nothing.
func TestBR27_TheSettingsListAddsRequiredColumns(t *testing.T) {
	byKey := map[contract.EmployeeImportColumn]employee.ImportColumn{}
	for _, c := range employee.ImportColumns() {
		byKey[c.Key] = c
	}
	fields := []string{"birth_date", "phone", "no_such_field"}

	for key, want := range map[contract.EmployeeImportColumn]bool{
		contract.EmployeeImportColumnBirthDate:     true,
		contract.EmployeeImportColumnPhone:         true,
		contract.EmployeeImportColumnGender:        false,
		contract.EmployeeImportColumnPersonalEmail: false,
		contract.EmployeeImportColumnEmail:         true, // always
		contract.EmployeeImportColumnManagerNumber: false,
	} {
		if got := employee.ImportColumnRequired(byKey[key], fields); got != want {
			t.Fatalf("required(%s) = %v, want %v", key, got, want)
		}
	}
}

func TestBR26_ImportColumnsReturnsACopy(t *testing.T) {
	list := employee.ImportColumns()
	list[0].Key = "changed"

	if got := employee.ImportColumns()[0].Key; got != contract.EmployeeImportColumnCompanyCode {
		t.Fatalf("first column = %s after a caller changed its copy, want company_code", got)
	}
}

func TestBR24_TheFileLimitIsTwoMebibytesAndTheTemplateHasAVersion(t *testing.T) {
	if employee.ImportMaxFileBytes != 2*1024*1024 {
		t.Fatalf("file limit = %d, want 2 MiB", employee.ImportMaxFileBytes)
	}
	if employee.ImportTemplateVersion < 1 {
		t.Fatalf("template version = %d, want 1 or more", employee.ImportTemplateVersion)
	}
}
