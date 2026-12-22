package employee

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// The fixed issue codes of a row (BR28). The wizard maps each code to a fixed Indonesian message. An issue holds
// the column and the code only, never the cell value, so no message can repeat what the file said.
const (
	IssueRequired      = "required"
	IssueInvalidEmail  = "invalid_email"
	IssueInvalidDate   = "invalid_date"
	IssueInvalidGender = "invalid_gender"
	IssueFormula       = "formula_injection"
	IssueTooLong       = "too_long"
)

// importMaxCellRunes is the limit of the text columns of employee_import_rows (a CHECK in 00013).
const importMaxCellRunes = 320

// importMaxEmailLength is the longest valid email address (RFC 5321).
const importMaxEmailLength = 254

// ImportIssue is one problem of a row.
type ImportIssue struct {
	Severity contract.EmployeeImportIssueSeverity
	Column   contract.EmployeeImportColumn
	Code     string
}

// ValidateImportRow checks the cells of one row with the pure rules of the create function (BR28): the required
// columns (always, and the Settings list `employee.required_fields` of BR9), the email, date, and gender formats,
// the cell length, and the formula-injection rule. It reads no database, so the master data, the duplicate emails,
// and the Jabatan are checked by the staging service. today is the business date: a birth date after it is invalid.
//
// A cell that starts with `=`, `+`, `-`, `@`, a tab, or a carriage return is an error in every column (AB16, AC55).
// A phone number with a leading `+` is therefore refused: the file writes it as 0812…. The first character is read
// before any trim.
//
// Each problem is one issue; a cell has at most one issue. A message never repeats the cell value.
func ValidateImportRow(row ImportRow, settingsFields []string, today time.Time) []ImportIssue {
	var issues []ImportIssue
	for i, column := range importColumns {
		raw := row.Cells[i]
		code := cellIssue(column.Key, raw, ImportColumnRequired(column, settingsFields), today)
		if code != "" {
			issues = append(issues, ImportIssue{Severity: contract.EmployeeImportIssueSeverityERROR, Column: column.Key, Code: code})
		}
	}
	return issues
}

// cellIssue returns the code of the first problem of one cell, or "".
func cellIssue(key contract.EmployeeImportColumn, raw string, required bool, today time.Time) string {
	if startsFormula(raw) {
		return IssueFormula
	}
	value := strings.TrimSpace(raw)
	if value == "" {
		if required {
			return IssueRequired
		}
		return ""
	}
	if utf8.RuneCountInString(value) > importMaxCellRunes {
		return IssueTooLong
	}
	switch key {
	case contract.EmployeeImportColumnEmail, contract.EmployeeImportColumnPersonalEmail:
		if !validEmail(value) {
			return IssueInvalidEmail
		}
	case contract.EmployeeImportColumnJoinDate:
		if _, ok := parseImportDate(value); !ok {
			return IssueInvalidDate
		}
	case contract.EmployeeImportColumnBirthDate:
		if d, ok := parseImportDate(value); !ok || d.After(today) {
			return IssueInvalidDate
		}
	case contract.EmployeeImportColumnGender:
		if !contract.Gender(strings.ToUpper(value)).Valid() {
			return IssueInvalidGender
		}
	}
	return ""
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
