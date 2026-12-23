package employee

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
)

// importMaxCellRunes is the limit of the text columns of employee_import_rows (a CHECK in 00013). The addresses
// hold 500 characters, and grade, class, and job level hold 50 (the columns of employees).
const importMaxCellRunes = 320

// importMaxEmailLength is the longest valid email address (RFC 5321).
const importMaxEmailLength = 254

// importPhone is the phone rule of BR48: an optional plus, then 6 to 19 digits (20 characters at most).
var importPhone = regexp.MustCompile(`^\+?[0-9]{6,19}$`)

// importNIK is the NIK of BR44: 16 digits.
var importNIK = regexp.MustCompile(`^[0-9]{16}$`)

// ImportIssue is one problem of a row. The code is a value of the spec enum EmployeeImportIssueCode and the column
// a value of EmployeeImportColumn. An issue never holds the cell value, so no message can repeat what the file said.
type ImportIssue struct {
	Severity contract.EmployeeImportIssueSeverity
	Column   contract.EmployeeImportColumn
	Code     contract.EmployeeImportIssueCode
}

// ImportRules are the values that the pure row checks need besides the row itself.
type ImportRules struct {
	// SettingsFields is the Settings list `employee.required_fields` (BR9).
	SettingsFields []string
	// Today is the business date: a birth date after it is invalid.
	Today time.Time
	// CompanyCodes holds the code of every company, active or not. A file number may not have the shape of a number
	// that one of these codes would generate (BR42). Nil skips that check.
	CompanyCodes []string
}

// ValidateImportRow checks the cells of one row with the pure rules of the create function (BR28):
//
//   - the required columns: always, and the Settings list of BR9 (a resign row needs only the always-required ones,
//     BR46);
//   - the email formats and the reserved domain, the dates (and a resign date not before the join date), the NIK, the
//     phone (BR48), the file number (BR42), and the cell lengths;
//   - the four fixed lists of BR45: a text that matches no entry is a WARNING;
//   - the formula-injection rule: a cell that starts with `=`, `+`, `-`, `@`, a tab, or a carriage return is an error
//     in every column. The one exception is the phone, whose leading plus is judged by the phone rule.
//
// It reads no database, so the master data, the duplicates, the Jabatan, and the manager are checked by the staging
// service. A cell has at most one issue. The first character is read before any trim.
func ValidateImportRow(row ImportRow, r ImportRules) []ImportIssue {
	// BR46: the Resign Date is present. Its own format error is judged by cellIssue, not here.
	resigned := strings.TrimSpace(row.Value(contract.EmployeeImportColumnResignDate)) != ""
	var issues []ImportIssue
	for i, column := range importColumns {
		required := column.Required || (!resigned && ImportColumnRequired(column, r.SettingsFields))
		code, severity := cellIssue(row, column.Key, row.Cells[i], required, r)
		if code != "" {
			issues = append(issues, ImportIssue{Severity: severity, Column: column.Key, Code: code})
		}
	}
	return issues
}

// cellIssue returns the code and severity of the first problem of one cell, or "".
func cellIssue(row ImportRow, key contract.EmployeeImportColumn, raw string, required bool, r ImportRules) (contract.EmployeeImportIssueCode, contract.EmployeeImportIssueSeverity) {
	const fail = contract.EmployeeImportIssueSeverityERROR
	// The staged value is the trimmed cell (and the tidy name), so an edge space must not hide a formula start.
	value := strings.TrimSpace(raw)
	if (startsFormula(raw) || startsFormula(value)) && !(key == contract.EmployeeImportColumnPhone && strings.HasPrefix(value, "+")) {
		return contract.EmployeeImportIssueCodeFORMULACHARACTER, fail
	}
	if value == "" {
		if required {
			return contract.EmployeeImportIssueCodeREQUIRED, fail
		}
		return "", fail
	}
	if utf8.RuneCountInString(value) > importCellLimit(key) {
		return contract.EmployeeImportIssueCodeTOOLONG, fail
	}
	switch key {
	case contract.EmployeeImportColumnEmail, contract.EmployeeImportColumnPersonalEmail:
		if !validEmail(value) {
			return contract.EmployeeImportIssueCodeINVALIDEMAIL, fail
		}
		if accountadmin.IsPlaceholderEmail(value) {
			return contract.EmployeeImportIssueCodeEMAILRESERVEDDOMAIN, fail
		}
	case contract.EmployeeImportColumnJoinDate:
		if _, ok := parseImportDate(value); !ok {
			return contract.EmployeeImportIssueCodeINVALIDDATE, fail
		}
	case contract.EmployeeImportColumnResignDate:
		resign, ok := parseImportDate(value)
		if !ok {
			return contract.EmployeeImportIssueCodeINVALIDDATE, fail
		}
		if join, ok := parseImportDate(strings.TrimSpace(row.Value(contract.EmployeeImportColumnJoinDate))); ok && resign.Before(join) {
			return contract.EmployeeImportIssueCodeRESIGNBEFOREJOIN, fail
		}
	case contract.EmployeeImportColumnBirthDate:
		if d, ok := parseImportDate(value); !ok || d.After(r.Today) {
			return contract.EmployeeImportIssueCodeINVALIDDATE, fail
		}
	case contract.EmployeeImportColumnNik:
		if !importNIK.MatchString(value) {
			return contract.EmployeeImportIssueCodeINVALIDNIK, fail
		}
	case contract.EmployeeImportColumnPhone:
		if !importPhone.MatchString(value) {
			return contract.EmployeeImportIssueCodeINVALIDPHONE, fail
		}
	case contract.EmployeeImportColumnEmployeeNumber:
		number := normalizeFileNumber(value)
		if !fileNumberFormat.MatchString(number) {
			return contract.EmployeeImportIssueCodeINVALIDNUMBERFORMAT, fail
		}
		if accountadmin.HasGeneratedNumberShape(number, r.CompanyCodes) {
			return contract.EmployeeImportIssueCodeNUMBERGENERATEDSHAPE, fail
		}
	case contract.EmployeeImportColumnGender:
		return unmapped(ValueGender, value)
	case contract.EmployeeImportColumnReligion:
		return unmapped(ValueReligion, value)
	case contract.EmployeeImportColumnMaritalStatus:
		return unmapped(ValueMarital, value)
	case contract.EmployeeImportColumnBloodType:
		return unmapped(ValueBlood, value)
	}
	return "", fail
}

// unmapped is the WARNING of a fixed-list text that matches no entry (BR45); the field stays empty.
func unmapped(kind ImportValueKind, value string) (contract.EmployeeImportIssueCode, contract.EmployeeImportIssueSeverity) {
	if _, ok := MapImportValue(kind, value); !ok {
		return contract.EmployeeImportIssueCodeVALUEUNMAPPED, contract.EmployeeImportIssueSeverityWARNING
	}
	return "", contract.EmployeeImportIssueSeverityERROR
}

// importCellLimit is the length limit of a cell in characters: 500 for an address, 50 for grade, class, and job
// level, else 320.
func importCellLimit(key contract.EmployeeImportColumn) int {
	switch key {
	case contract.EmployeeImportColumnAddressIdCard, contract.EmployeeImportColumnAddressResidential:
		return 500
	case contract.EmployeeImportColumnGrade, contract.EmployeeImportColumnEmployeeClass, contract.EmployeeImportColumnJobLevel:
		return 50
	}
	return importMaxCellRunes
}

// startsFormula reports the first character of the raw cell that a spreadsheet reads as a formula (OWASP CSV injection).
func startsFormula(raw string) bool {
	if raw == "" {
		return false
	}
	switch raw[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	}
	return false
}

// parseImportDate reads a date of the exact form YYYY-MM-DD.
func parseImportDate(value string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, value)
	return d, err == nil
}

// validEmail accepts a bare address with a dot in the domain, at most 254 characters, with no display name.
func validEmail(value string) bool {
	if len(value) > importMaxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value {
		return false
	}
	_, domain, _ := strings.Cut(value, "@")
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}
