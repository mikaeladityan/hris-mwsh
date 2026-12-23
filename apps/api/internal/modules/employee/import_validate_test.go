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

// validCells are the cells of a row that has no issue, by column key. The optional columns of r2 stay empty.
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
	}
}

type change = map[contract.EmployeeImportColumn]string

// rowWith is a valid row with the given cells replaced.
func rowWith(changes change) employee.ImportRow {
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

func rules(fields ...string) employee.ImportRules {
	return employee.ImportRules{SettingsFields: fields, Today: validateToday}
}

func validate(row employee.ImportRow, fields ...string) []employee.ImportIssue {
	return employee.ValidateImportRow(row, rules(fields...))
}

// issueKeys returns "column:CODE" for each issue, sorted.
func issueKeys(issues []employee.ImportIssue) []string {
	out := make([]string, len(issues))
	for i, is := range issues {
		out[i] = string(is.Column) + ":" + string(is.Code)
	}
	slices.Sort(out)
	return out
}

func TestBR28_AValidRowHasNoIssue(t *testing.T) {
	if issues := validate(rowWith(nil)); len(issues) != 0 {
		t.Fatalf("issues = %v, want none", issueKeys(issues))
	}
}

func TestAC54_ARowWithAnEmptyRequiredFieldAMalformedEmailAndABadJoinDateHasOneIssueForEachAndNoCellValue(t *testing.T) {
	row := rowWith(change{
		contract.EmployeeImportColumnBirthDate: "", // required by Settings
		contract.EmployeeImportColumnEmail:     "rahasia-bukan-email",
		contract.EmployeeImportColumnJoinDate:  "22-12-2026",
	})

	issues := validate(row, "birth_date")

	want := []string{"birth_date:REQUIRED", "email:INVALID_EMAIL", "join_date:INVALID_DATE"}
	if got := issueKeys(issues); !slices.Equal(got, want) {
		t.Fatalf("issues = %v, want %v", got, want)
	}
	dump := fmt.Sprintf("%+v %#v", issues, issues)
	for _, value := range []string{"rahasia-bukan-email", "22-12-2026"} {
		if strings.Contains(dump, value) {
			t.Fatalf("issues %s hold the cell value %q", dump, value)
		}
	}
	for _, is := range issues {
		if !is.Code.Valid() || is.Severity != contract.EmployeeImportIssueSeverityERROR {
			t.Fatalf("issue %+v is not an error with a code of the spec enum", is)
		}
	}
}

// BR9: the field is optional until Settings makes it required. BR46: a resign row needs only the always-required fields.
func TestAC54_ABirthDateIsRequiredOnlyWhenSettingsSaysSoAndNotForAResignRow(t *testing.T) {
	row := rowWith(change{contract.EmployeeImportColumnBirthDate: ""})

	if issues := validate(row); len(issues) != 0 {
		t.Fatalf("with no Settings field: %v, want none", issueKeys(issues))
	}
	if got := issueKeys(validate(row, "birth_date", "gender")); !slices.Equal(got, []string{"birth_date:REQUIRED"}) {
		t.Fatalf("with birth_date required: %v, want birth_date:REQUIRED", got)
	}
	resigned := rowWith(change{contract.EmployeeImportColumnBirthDate: "", contract.EmployeeImportColumnJoinDate: "2020-01-01", contract.EmployeeImportColumnResignDate: "2024-06-30"})
	if issues := validate(resigned, "birth_date", "gender"); len(issues) != 0 {
		t.Fatalf("a resign row: %v, want none (AC95)", issueKeys(issues))
	}
}

func TestAC54_EachAlwaysRequiredColumnReportsRequiredWhenItIsBlank(t *testing.T) {
	for _, c := range employee.ImportColumns() {
		if !c.Required {
			continue
		}
		got := issueKeys(validate(rowWith(change{c.Key: "   "})))
		if want := []string{string(c.Key) + ":REQUIRED"}; !slices.Equal(got, want) {
			t.Fatalf("blank %s: issues = %v, want %v", c.Key, got, want)
		}
	}
}

func TestAC54_TheFormatRules(t *testing.T) {
	type tc struct {
		column contract.EmployeeImportColumn
		value  string
		want   string // the code, or "" for a valid cell
	}
	for _, c := range []tc{
		{contract.EmployeeImportColumnEmail, "a@b.co", ""},
		{contract.EmployeeImportColumnEmail, "nama.belakang+tag@sub.contoh.co.id", ""},
		{contract.EmployeeImportColumnEmail, "a@b", "INVALID_EMAIL"},
		{contract.EmployeeImportColumnEmail, "Budi <a@b.co>", "INVALID_EMAIL"},
		{contract.EmployeeImportColumnEmail, "a@b.co, c@d.co", "INVALID_EMAIL"},
		{contract.EmployeeImportColumnEmail, "@b.co", "FORMULA_CHARACTER"},
		{contract.EmployeeImportColumnEmail, strings.Repeat("a", 250) + "@b.co", "INVALID_EMAIL"},
		{contract.EmployeeImportColumnEmail, "x@no-email.invalid", "EMAIL_RESERVED_DOMAIN"},
		{contract.EmployeeImportColumnEmail, "X@No-Email.Invalid", "EMAIL_RESERVED_DOMAIN"},
		{contract.EmployeeImportColumnPersonalEmail, "bukan email", "INVALID_EMAIL"},
		{contract.EmployeeImportColumnPersonalEmail, "y@no-email.invalid", "EMAIL_RESERVED_DOMAIN"},
		{contract.EmployeeImportColumnJoinDate, "2026-02-28", ""},
		{contract.EmployeeImportColumnJoinDate, "2026-02-30", "INVALID_DATE"},
		{contract.EmployeeImportColumnJoinDate, "22/12/2026", "INVALID_DATE"},
		{contract.EmployeeImportColumnBirthDate, "2026-12-22", ""},
		{contract.EmployeeImportColumnBirthDate, "2026-12-23", "INVALID_DATE"},
		{contract.EmployeeImportColumnFullName, strings.Repeat("x", 321), "TOO_LONG"},
		{contract.EmployeeImportColumnFullName, strings.Repeat("é", 320), ""},
		{contract.EmployeeImportColumnGrade, strings.Repeat("g", 50), ""},
		{contract.EmployeeImportColumnGrade, strings.Repeat("g", 51), "TOO_LONG"}, // AC101
		{contract.EmployeeImportColumnEmployeeClass, strings.Repeat("g", 51), "TOO_LONG"},
		{contract.EmployeeImportColumnJobLevel, strings.Repeat("g", 51), "TOO_LONG"},
		{contract.EmployeeImportColumnNik, "3201010101010001", ""},
		{contract.EmployeeImportColumnNik, "320101010101000", "INVALID_NIK"},
		{contract.EmployeeImportColumnNik, "32010101010100ab", "INVALID_NIK"},
		{contract.EmployeeImportColumnAddressIdCard, strings.Repeat("j", 500), ""},
		{contract.EmployeeImportColumnAddressIdCard, strings.Repeat("j", 501), "TOO_LONG"},
	} {
		got := validate(rowWith(change{c.column: c.value}))
		var code string
		if len(got) > 0 {
			code = string(got[0].Code)
		}
		if code != c.want || len(got) > 1 {
			t.Errorf("%s = %.30q: issues %v, want code %q", c.column, c.value, issueKeys(got), c.want)
		}
	}
}

// AC100 (BR48): a phone is an optional plus and 6 to 19 digits; every other text cell keeps the formula rule.
func TestAC100_ThePhoneRule(t *testing.T) {
	for value, want := range map[string]string{
		"+628123456789":               "",
		"08123456789":                 "",
		"+62 812":                     "INVALID_PHONE",
		"+":                           "INVALID_PHONE",
		"+62812abc":                   "INVALID_PHONE",
		"=1+1":                        "FORMULA_CHARACTER",
		"-62812":                      "FORMULA_CHARACTER",
		"@123456":                     "FORMULA_CHARACTER",
		"+12345":                      "INVALID_PHONE", // 5 digits
		"+" + strings.Repeat("1", 19): "",
		"+" + strings.Repeat("1", 20): "INVALID_PHONE",
		"0812-3456-7890":              "INVALID_PHONE",
	} {
		got := validate(rowWith(change{contract.EmployeeImportColumnPhone: value}))
		var code string
		if len(got) > 0 {
			code = string(got[0].Code)
		}
		if code != want || len(got) > 1 {
			t.Errorf("phone = %q: issues %v, want %q", value, issueKeys(got), want)
		}
	}
	got := issueKeys(validate(rowWith(change{contract.EmployeeImportColumnFullName: "+John"})))
	if want := []string{"full_name:FORMULA_CHARACTER"}; !slices.Equal(got, want) {
		t.Fatalf("full_name +John: %v, want %v", got, want)
	}
}

// AC55, AB16: a cell that starts with = + - or @ is an error, in any column but the phone rule. AC144 (row changed, BR63):
// a leading tab or carriage return is not an error any more: the platform reader trims the cell before the check, and
// the check looks at the trimmed value.
func TestAC55_ACellThatStartsLikeAFormulaIsAnError(t *testing.T) {
	for _, value := range []string{`=HYPERLINK("x")`, "=1+1", "+62812", "-5", "@SUM(A1)"} {
		for _, column := range []contract.EmployeeImportColumn{
			contract.EmployeeImportColumnFullName, contract.EmployeeImportColumnPreferredName,
			contract.EmployeeImportColumnDivision, contract.EmployeeImportColumnManagerNumber, contract.EmployeeImportColumnBirthPlace,
		} {
			issues := validate(rowWith(change{column: value}))
			got := issueKeys(issues)
			if want := []string{string(column) + ":FORMULA_CHARACTER"}; !slices.Equal(got, want) {
				t.Errorf("%s = %q: issues = %v, want %v", column, value, got, want)
			}
		}
	}
}

// AC144 (BR63): a leading tab or carriage return is edge white space. It is no formula start, and the staged value is
// the trimmed text. A minus in the phone stays a formula character.
func TestAC144_ALeadingTabOrCarriageReturnIsEdgeSpace(t *testing.T) {
	for _, value := range []string{"\tBudi", "\rSari"} {
		if issues := validate(rowWith(change{contract.EmployeeImportColumnFullName: value})); len(issues) != 0 {
			t.Errorf("full_name = %q: issues = %v, want none", value, issueKeys(issues))
		}
	}
	if got, want := issueKeys(validate(rowWith(change{contract.EmployeeImportColumnPhone: "-62812345"}))), []string{"phone:FORMULA_CHARACTER"}; !slices.Equal(got, want) {
		t.Fatalf("phone -62812345: %v, want %v", got, want)
	}
}

// AB16 (BR41 review): the tidy step trims the cell, so an edge space must not hide a formula start. The staged
// value and the credential file would hold it.
func TestAB16_AFormulaStartAfterEdgeSpaceIsAnError(t *testing.T) {
	for _, value := range []string{` =HYPERLINK("x")`, "  =1+1", " @SUM(A1)", " -5", "\u00a0=1+1"} {
		issues := validate(rowWith(change{contract.EmployeeImportColumnFullName: value}))
		if got, want := issueKeys(issues), []string{"full_name:FORMULA_CHARACTER"}; !slices.Equal(got, want) {
			t.Errorf("full_name = %q: issues = %v, want %v", value, got, want)
		}
	}
	// A phone with an edge space and a plus is still a phone.
	if issues := validate(rowWith(change{contract.EmployeeImportColumnPhone: " +628123456789 "})); len(issues) != 0 {
		t.Fatalf("phone with edge spaces: %v, want none", issueKeys(issues))
	}
}

func TestAC55_ACharacterInsideTheCellIsNotAFormula(t *testing.T) {
	row := rowWith(change{
		contract.EmployeeImportColumnFullName: "Siti Nur-Aini", contract.EmployeeImportColumnPreferredName: "Nur=Aini @rumah",
	})
	if issues := validate(row); len(issues) != 0 {
		t.Fatalf("issues = %v, want none", issueKeys(issues))
	}
}

// AC85 format part and AC86: the file number has a format and may not have the shape of a generated number.
func TestAC85_TheFileNumberFormat(t *testing.T) {
	for value, want := range map[string]string{
		" 2021000123 ":          "",
		"abc-77":                "",
		"A.B_C/D-1":             "",
		"-5":                    "FORMULA_CHARACTER",
		"A B":                   "INVALID_NUMBER_FORMAT",
		"A@B":                   "INVALID_NUMBER_FORMAT",
		strings.Repeat("A", 41): "INVALID_NUMBER_FORMAT",
		strings.Repeat("A", 40): "",
		".X":                    "INVALID_NUMBER_FORMAT",
	} {
		got := validate(rowWith(change{contract.EmployeeImportColumnEmployeeNumber: value}))
		var code string
		if len(got) > 0 {
			code = string(got[0].Code)
		}
		if code != want || len(got) > 1 {
			t.Errorf("employee_number = %q: issues %v, want %q", value, issueKeys(got), want)
		}
	}
}

func TestAC86_ANumberWithTheShapeOfAGeneratedNumberIsAnError(t *testing.T) {
	r := employee.ImportRules{Today: validateToday, CompanyCodes: []string{"MDL", "FLB"}}
	for value, want := range map[string]string{
		"MDL202612220042": "NUMBER_GENERATED_SHAPE",
		"mdl202612220042": "NUMBER_GENERATED_SHAPE",
		"MDL202613450042": "", // month 13
		"ZZZ202612220042": "", // no company with code ZZZ
		"ABC-77":          "",
	} {
		got := employee.ValidateImportRow(rowWith(change{contract.EmployeeImportColumnEmployeeNumber: value}), r)
		var code string
		if len(got) > 0 {
			code = string(got[0].Code)
		}
		if code != want || len(got) > 1 {
			t.Errorf("employee_number = %q: issues %v, want %q", value, issueKeys(got), want)
		}
	}
}

// BR46: a resign date is a date, and it is not before the join date.
func TestAC95_TheResignDateRule(t *testing.T) {
	ok := rowWith(change{contract.EmployeeImportColumnJoinDate: "2020-01-01", contract.EmployeeImportColumnResignDate: "2024-06-30"})
	if issues := validate(ok); len(issues) != 0 {
		t.Fatalf("a good resign row: %v", issueKeys(issues))
	}
	before := rowWith(change{contract.EmployeeImportColumnJoinDate: "2020-01-01", contract.EmployeeImportColumnResignDate: "2019-12-31"})
	if got := issueKeys(validate(before)); !slices.Equal(got, []string{"resign_date:RESIGN_BEFORE_JOIN"}) {
		t.Fatalf("resign before join: %v", got)
	}
	bad := rowWith(change{contract.EmployeeImportColumnResignDate: "30-06-2024"})
	if got := issueKeys(validate(bad)); !slices.Equal(got, []string{"resign_date:INVALID_DATE"}) {
		t.Fatalf("bad resign date: %v", got)
	}
	// BR46 reads the presence of the Resign Date: an unreadable date gives its own error and no Settings-required error.
	badWithSettings := rowWith(change{contract.EmployeeImportColumnBirthDate: "", contract.EmployeeImportColumnResignDate: "30-06-2024"})
	if got := issueKeys(validate(badWithSettings, "birth_date", "gender")); !slices.Equal(got, []string{"resign_date:INVALID_DATE"}) {
		t.Fatalf("bad resign date with Settings fields: %v, want only resign_date:INVALID_DATE", got)
	}
}

// BR45: a text that matches no entry of a fixed list is a WARNING and the field stays empty.
func TestAC94_AnUnmappedFixedListTextIsAWarningNotAnError(t *testing.T) {
	for column, value := range map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnReligion: "Agnostik", contract.EmployeeImportColumnGender: "Tidak tahu",
		contract.EmployeeImportColumnMaritalStatus: "Rumit", contract.EmployeeImportColumnBloodType: "Z",
	} {
		issues := validate(rowWith(change{column: value}))
		if len(issues) != 1 || issues[0].Severity != contract.EmployeeImportIssueSeverityWARNING || issues[0].Code != contract.EmployeeImportIssueCodeVALUEUNMAPPED || issues[0].Column != column {
			t.Errorf("%s = %q: issues %+v, want one VALUE_UNMAPPED warning", column, value, issues)
		}
	}
	for column, value := range map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnReligion: "Muslim", contract.EmployeeImportColumnGender: "Pria",
		contract.EmployeeImportColumnMaritalStatus: "Single", contract.EmployeeImportColumnBloodType: "A+",
	} {
		if issues := validate(rowWith(change{column: value})); len(issues) != 0 {
			t.Errorf("%s = %q: issues %v, want none", column, value, issueKeys(issues))
		}
	}
}

// BR28: a cell reports one issue even when it breaks two rules.
func TestBR28_ACellReportsOneIssueEvenWhenItBreaksTwoRules(t *testing.T) {
	row := rowWith(change{contract.EmployeeImportColumnEmail: "=" + strings.Repeat("a", 400)})

	if got := issueKeys(validate(row)); !slices.Equal(got, []string{"email:FORMULA_CHARACTER"}) {
		t.Fatalf("issues = %v", got)
	}
}
