package employee

import (
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// ImportTemplateVersion is the version of the column list (BR26). A batch stores the version that it used. Raise it
// when the list changes in a way that breaks an old file: a removed or renamed column, or a new required one.
// Version 2 is the list of 27 columns of the r2 revision.
const ImportTemplateVersion = 2

// ImportMaxFileBytes is the file limit of the import: 5 MiB. It is a fixed security limit (S06, BR24), not a
// business value, so it is not a Settings parameter.
const ImportMaxFileBytes = 5 << 20

// ImportColumn is one column of the import file (BR26).
type ImportColumn struct {
	// Key is the header name. The generated enum contract.EmployeeImportColumn holds the same values.
	Key contract.EmployeeImportColumn
	// Required is true for a column that the create function always needs. Such a header must be in the file.
	Required bool
	// Example is the made-up value of the `#CONTOH` row of the template. The example of an optional column may be empty.
	Example string
}

// importColumns is the one ordered column list (BR26, AC53). The parser, the validator, the template builder, and
// the config response all read it. The order is the order of the template header and of the spec enum
// EmployeeImportColumn in packages/contract/openapi/components/employee.yaml; the archtest
// internal/archtest/import_columns_test.go compares the two. A column is never a password, id, state, or account
// column. The employee number is the optional NIP (BR42). To add a column, add it here and in the spec enum, then
// raise ImportTemplateVersion when an old file breaks.
var importColumns = []ImportColumn{
	{Key: contract.EmployeeImportColumnCompanyCode, Required: true, Example: "MDL"},
	{Key: contract.EmployeeImportColumnEmployeeNumber, Example: ""},
	{Key: contract.EmployeeImportColumnFullName, Required: true, Example: "Budi Santoso"},
	{Key: contract.EmployeeImportColumnPreferredName, Example: "Budi"},
	{Key: contract.EmployeeImportColumnEmail, Example: "budi.santoso@contoh.co.id"},
	{Key: contract.EmployeeImportColumnJoinDate, Required: true, Example: "2027-01-04"},
	{Key: contract.EmployeeImportColumnResignDate, Example: ""},
	{Key: contract.EmployeeImportColumnBirthDate, Example: "1990-05-01"},
	{Key: contract.EmployeeImportColumnBirthPlace, Example: "Jakarta"},
	{Key: contract.EmployeeImportColumnGender, Example: "MALE"},
	{Key: contract.EmployeeImportColumnReligion, Example: "ISLAM"},
	{Key: contract.EmployeeImportColumnMaritalStatus, Example: "SINGLE"},
	{Key: contract.EmployeeImportColumnBloodType, Example: "A"},
	{Key: contract.EmployeeImportColumnNik, Example: "0000000000000000"},
	{Key: contract.EmployeeImportColumnPhone, Example: "081234567890"},
	{Key: contract.EmployeeImportColumnPersonalEmail, Example: "budi.pribadi@contoh.co.id"},
	{Key: contract.EmployeeImportColumnAddressIdCard, Example: "Jalan Contoh 1"},
	{Key: contract.EmployeeImportColumnAddressResidential, Example: "Jalan Contoh 1"},
	{Key: contract.EmployeeImportColumnDivision, Required: true, Example: "Operasional"},
	{Key: contract.EmployeeImportColumnPosition, Required: true, Example: "Staf"},
	{Key: contract.EmployeeImportColumnLocationCode, Required: true, Example: "JKT01"},
	{Key: contract.EmployeeImportColumnEmployeeType, Required: true, Example: "TETAP"},
	{Key: contract.EmployeeImportColumnWorkArrangement, Required: true, Example: "WFO"},
	{Key: contract.EmployeeImportColumnManagerNumber},
	{Key: contract.EmployeeImportColumnGrade, Example: "G3"},
	{Key: contract.EmployeeImportColumnEmployeeClass, Example: "A"},
	{Key: contract.EmployeeImportColumnJobLevel, Example: "Staff"},
}

// ImportColumns returns a copy of the ordered column list.
func ImportColumns() []ImportColumn { return slices.Clone(importColumns) }

// ImportHeader returns the header row of the template: the keys of the list in order.
func ImportHeader() []string {
	out := make([]string, len(importColumns))
	for i, c := range importColumns {
		out[i] = string(c.Key)
	}
	return out
}

// importColumnIndex returns the position of a header name in the list, or -1 for an unknown name.
func importColumnIndex(name string) int {
	return slices.IndexFunc(importColumns, func(c ImportColumn) bool { return string(c.Key) == name })
}

// importColumnAt returns the position of a column key in the list. The key is a value of the generated enum, so
// it is always in the list; a missing key is a bug of the list and panics at first use.
func importColumnAt(key contract.EmployeeImportColumn) int {
	i := importColumnIndex(string(key))
	if i < 0 {
		panic("employee import: column " + string(key) + " is not in the column list")
	}
	return i
}

// ImportColumnRequired reports whether the column is required in a file: always, or because the Settings list
// `employee.required_fields` names it (BR9, BR27). The names of that list equal the column keys that it may hold.
func ImportColumnRequired(c ImportColumn, settingsFields []string) bool {
	return c.Required || slices.Contains(settingsFields, string(c.Key))
}
