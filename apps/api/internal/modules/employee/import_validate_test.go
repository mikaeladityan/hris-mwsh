package employee_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

var validateToday = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

// validCells are the cells of a row that has no issue, by column key.
func validCells() map[contract.EmployeeImportColumn]string {
	return map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnCompanyCode:     "MDL",
		contract.EmployeeImportColumnFullName:        "Budi Santoso",
		contract.EmployeeImportColumnPreferredName:   "Budi",
		contract.EmployeeImportColumnEmail:           "budi.santoso@contoh.co.id",
		contract.EmployeeImportColumnJoinDate:        "2027-01-04",
		contract.EmployeeImportColumnBirthDate:       "1990-05-01",
		contract.EmployeeImportColumnGender:          "MALE",
		contract.EmployeeImportColumnPhone:           "081234567890",
		contract.EmployeeImportColumnPersonalEmail:   "budi.pribadi@contoh.co.id",
		contract.EmployeeImportColumnDivision:        "Operasional",
		contract.EmployeeImportColumnPosition:        "Staf",
		contract.EmployeeImportColumnLocationCode:    "JKT01",
		contract.EmployeeImportColumnEmployeeType:    "TETAP",
		contract.EmployeeImportColumnWorkArrangement: "WFO",
		contract.EmployeeImportColumnManagerNumber:   "",
	}
}

// rowWith is a valid row with the given cells replaced.
func rowWith(changes map[contract.EmployeeImportColumn]string) employee.ImportRow {
	cells := validCells()
	for k, v := range changes {
		cells[k] = v
	}
	row := employee.ImportRow{Number: 1}
	for _, c := range employee.ImportColumns() {
		row.Cells = append(row.Cells, cells[c.Key])
	}
	return row
}

// issueKeys returns "column:code" for each issue, sorted.
func issueKeys(issues []employee.ImportIssue) []string {
	out := make([]string, len(issues))
	for i, is := range issues {
		out[i] = string(is.Column) + ":" + is.Code
	}
	slices.Sort(out)
	return out
}

func TestBR28_AValidRowHasNoIssue(t *testing.T) {
	if issues := employee.ValidateImportRow(rowWith(nil), nil, validateToday); len(issues) != 0 {
		t.Fatalf("issues = %v, want none", issueKeys(issues))
	}
}

func TestAC54_ARowWithAnEmptyRequiredFieldAMalformedEmailAndABadJoinDateHasOneIssueForEachAndNoCellValue(t *testing.T) {
	row := rowWith(map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnBirthDate: "", // required by Settings
		contract.EmployeeImportColumnEmail:     "rahasia-bukan-email",
		contract.EmployeeImportColumnJoinDate:  "22-12-2026",
	})

	issues := employee.ValidateImportRow(row, []string{"birth_date"}, validateToday)

	want := []string{"birth_date:required", "email:invalid_email", "join_date:invalid_date"}
	if got := issueKeys(issues); !slices.Equal(got, want) {
		t.Fatalf("issues = %v, want %v", got, want)
	}
	for _, is := range issues {
		if is.Severity != contract.EmployeeImportIssueSeverityERROR {
			t.Fatalf("issue %+v is not an error", is)
		}
	}
	dump := fmt.Sprintf("%+v %#v", issues, issues)
	for _, value := range []string{"rahasia-bukan-email", "22-12-2026"} {
		if strings.Contains(dump, value) {
			t.Fatalf("issues %s hold the cell value %q", dump, value)
		}
	}
}

// BR9: the field is optional until Settings makes it required.
func TestAC54_ABirthDateIsRequiredOnlyWhenSettingsSaysSo(t *testing.T) {
	row := rowWith(map[contract.EmployeeImportColumn]string{contract.EmployeeImportColumnBirthDate: ""})

	if issues := employee.ValidateImportRow(row, nil, validateToday); len(issues) != 0 {
		t.Fatalf("with no Settings field: %v, want none", issueKeys(issues))
	}
	issues := employee.ValidateImportRow(row, []string{"birth_date", "gender"}, validateToday)
	if got := issueKeys(issues); !slices.Equal(got, []string{"birth_date:required"}) {
		t.Fatalf("with birth_date required: %v, want birth_date:required", got)
	}
}

func TestAC54_EachAlwaysRequiredColumnReportsRequiredWhenItIsBlank(t *testing.T) {
	for _, c := range employee.ImportColumns() {
		if !c.Required {
			continue
		}
		row := rowWith(map[contract.EmployeeImportColumn]string{c.Key: "   "})

		got := issueKeys(employee.ValidateImportRow(row, nil, validateToday))

		if want := []string{string(c.Key) + ":required"}; !slices.Equal(got, want) {
			t.Fatalf("blank %s: issues = %v, want %v", c.Key, got, want)
		}
	}
}

func TestAC54_TheFormatRulesOfEmailDateAndGender(t *testing.T) {
	type tc struct {
		column  contract.EmployeeImportColumn
		value   string
		wantErr string // the code, or "" for a valid cell
	}
	for _, c := range []tc{
		{contract.EmployeeImportColumnEmail, "a@b.co", ""},
		{contract.EmployeeImportColumnEmail, "nama.belakang+tag@sub.contoh.co.id", ""}, // only a leading plus is a formula
		{contract.EmployeeImportColumnEmail, "a@b", "invalid_email"},
		{contract.EmployeeImportColumnEmail, "a b@c.co", "invalid_email"},
		{contract.EmployeeImportColumnEmail, "Budi <a@b.co>", "invalid_email"},
		{contract.EmployeeImportColumnEmail, "a@b.co, c@d.co", "invalid_email"},
		{contract.EmployeeImportColumnEmail, "a@@b.co", "invalid_email"},
		{contract.EmployeeImportColumnEmail, "@b.co", "formula_injection"}, // a leading at sign is read as a formula first
		{contract.EmployeeImportColumnEmail, "a@.co", "invalid_email"},
		{contract.EmployeeImportColumnEmail, strings.Repeat("a", 250) + "@b.co", "invalid_email"},
		{contract.EmployeeImportColumnPersonalEmail, "bukan email", "invalid_email"},
		{contract.EmployeeImportColumnJoinDate, "2026-02-28", ""},
		{contract.EmployeeImportColumnJoinDate, "2026-02-30", "invalid_date"},
		{contract.EmployeeImportColumnJoinDate, "2026-2-5", "invalid_date"},
		{contract.EmployeeImportColumnJoinDate, "22/12/2026", "invalid_date"},
		{contract.EmployeeImportColumnJoinDate, "2026-12-22T00:00:00Z", "invalid_date"},
		{contract.EmployeeImportColumnBirthDate, "1990-05-01", ""},
		{contract.EmployeeImportColumnBirthDate, "2026-12-22", ""},
		{contract.EmployeeImportColumnBirthDate, "2026-12-23", "invalid_date"}, // after today
		{contract.EmployeeImportColumnGender, "male", ""},
		{contract.EmployeeImportColumnGender, "FEMALE", ""},
		{contract.EmployeeImportColumnGender, "laki-laki", "invalid_gender"},
		{contract.EmployeeImportColumnFullName, strings.Repeat("x", 321), "too_long"},
		{contract.EmployeeImportColumnFullName, strings.Repeat("é", 320), ""}, // the limit counts characters
	} {
		got := employee.ValidateImportRow(rowWith(map[contract.EmployeeImportColumn]string{c.column: c.value}), nil, validateToday)
		var code string
		if len(got) > 0 {
			code = got[0].Code
		}
		if code != c.wantErr || len(got) > 1 {
			t.Errorf("%s = %.30q: issues %v, want code %q", c.column, c.value, issueKeys(got), c.wantErr)
		}
	}
}

// AC55, AB16: a cell that starts with = + - @ tab or CR is an error, in any column; nothing is staged as valid.
func TestAC55_ACellThatStartsLikeAFormulaIsAnError(t *testing.T) {
	for _, value := range []string{`=HYPERLINK("x")`, "=1+1", "+62812", "-5", "@SUM(A1)", "\tcmd", "\rcmd"} {
		for _, column := range []contract.EmployeeImportColumn{
			contract.EmployeeImportColumnFullName, contract.EmployeeImportColumnPreferredName, contract.EmployeeImportColumnPhone,
			contract.EmployeeImportColumnDivision, contract.EmployeeImportColumnManagerNumber,
		} {
			issues := employee.ValidateImportRow(rowWith(map[contract.EmployeeImportColumn]string{column: value}), nil, validateToday)

			got := issueKeys(issues)
			if want := []string{string(column) + ":formula_injection"}; !slices.Equal(got, want) {
				t.Errorf("%s = %q: issues = %v, want %v", column, value, got, want)
			}
			if strings.Contains(fmt.Sprintf("%+v", issues), strings.TrimSpace(value)) && strings.TrimSpace(value) != "" {
				t.Errorf("issues hold the cell value %q", value)
			}
		}
	}
}

// The formula rule reads the first character before any trim: a leading tab is a formula even though a trim removes it.
func TestAC55_ALeadingTabIsAFormulaEvenWhenATrimWouldRemoveIt(t *testing.T) {
	row := rowWith(map[contract.EmployeeImportColumn]string{contract.EmployeeImportColumnFullName: "\tBudi"})

	got := issueKeys(employee.ValidateImportRow(row, nil, validateToday))

	if want := []string{"full_name:formula_injection"}; !slices.Equal(got, want) {
		t.Fatalf("issues = %v, want %v", got, want)
	}
}

// A character that is only inside the cell is no formula: names with a dash or an at sign in the middle are fine.
func TestAC55_ACharacterInsideTheCellIsNotAFormula(t *testing.T) {
	row := rowWith(map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnFullName: "Siti Nur-Aini", contract.EmployeeImportColumnPhone: "0812-3456-7890",
		contract.EmployeeImportColumnPreferredName: "Nur=Aini @rumah",
	})

	if issues := employee.ValidateImportRow(row, nil, validateToday); len(issues) != 0 {
		t.Fatalf("issues = %v, want none", issueKeys(issues))
	}
}

// BR28: a row with several problems reports each once, and a cell reports one issue.
func TestBR28_ACellReportsOneIssueEvenWhenItBreaksTwoRules(t *testing.T) {
	row := rowWith(map[contract.EmployeeImportColumn]string{contract.EmployeeImportColumnEmail: "=" + strings.Repeat("a", 400)})

	got := issueKeys(employee.ValidateImportRow(row, nil, validateToday))

	if want := []string{"email:formula_injection"}; !slices.Equal(got, want) {
		t.Fatalf("issues = %v, want %v", got, want)
	}
}
