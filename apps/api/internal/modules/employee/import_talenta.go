package employee

import (
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// talentaColumn is one column of the Talenta export (BR45): the header and the column of the import list that it
// feeds. An empty target means "discard": the cell is read and thrown away; it is never staged, logged, or returned
// (financial data, the age, the second phone, the nationality, and the length of service).
type talentaColumn struct {
	header string
	target contract.EmployeeImportColumn
}

// talentaColumns is the one list of the 35 headers in order, with their targets (README → Import revision r2).
var talentaColumns = []talentaColumn{
	{"Employee ID", contract.EmployeeImportColumnEmployeeNumber},
	{"Full Name", contract.EmployeeImportColumnFullName},
	{"Organization", contract.EmployeeImportColumnDivision},
	{"Job Position", contract.EmployeeImportColumnPosition},
	{"Job Level", contract.EmployeeImportColumnJobLevel},
	{"Join Date", contract.EmployeeImportColumnJoinDate},
	{"Resign Date", contract.EmployeeImportColumnResignDate},
	{"Status Employee", contract.EmployeeImportColumnEmployeeType},
	{"Email", contract.EmployeeImportColumnEmail},
	{"Birth Date", contract.EmployeeImportColumnBirthDate},
	{"Age", ""},
	{"Birth Place", contract.EmployeeImportColumnBirthPlace},
	{"Citizen ID Address", contract.EmployeeImportColumnAddressIdCard},
	{"Residential Address", contract.EmployeeImportColumnAddressResidential},
	{"NPWP", ""},
	{"PTKP Status", ""},
	{"Employee Tax Status", ""},
	{"Bank Name", ""},
	{"Bank Account", ""},
	{"Bank Account Holder", ""},
	{"BPJS Ketenagakerjaan", ""},
	{"BPJS Kesehatan", ""},
	{"NIK (NPWP 16 Digit)", contract.EmployeeImportColumnNik},
	{"Mobile Phone", contract.EmployeeImportColumnPhone},
	{"Phone", ""},
	{"Branch Name", contract.EmployeeImportColumnLocationCode},
	{"Religion", contract.EmployeeImportColumnReligion},
	{"Gender", contract.EmployeeImportColumnGender},
	{"Marital Status", contract.EmployeeImportColumnMaritalStatus},
	{"Blood Type", contract.EmployeeImportColumnBloodType},
	{"Nationality Code", ""},
	{"Length Of Service", ""},
	{"Manager", contract.EmployeeImportColumnManagerNumber},
	{"Grade", contract.EmployeeImportColumnGrade},
	{"Class", contract.EmployeeImportColumnEmployeeClass},
}

// TalentaHeaders returns the 35 headers of the Talenta export in order (BR45, `GET .../import/config`).
func TalentaHeaders() []string {
	out := make([]string, len(talentaColumns))
	for i, c := range talentaColumns {
		out[i] = c.header
	}
	return out
}

// talentaSpec is the header spec of a Talenta export: the 35 headers, all required, in the canonical spelling of
// talentaColumns. The headers match without case and edge spaces, as for the HRIS template (BR60). It has no signed
// column (BR63).
var talentaSpec = csvimport.Spec{Required: TalentaHeaders()}

// chooseImportSpec is the `Spec.Choose` of the employee import (BR69). It returns the Talenta spec when the header
// equals the 35 Talenta headers in order. Any other header keeps the HRIS spec, so the header error names the HRIS
// header list.
func chooseImportSpec(header []string) (csvimport.Spec, bool) {
	if isTalentaHeader(header) {
		return talentaSpec, true
	}
	return csvimport.Spec{}, false
}

// isTalentaHeader reports whether a header row equals the 35 Talenta headers in order, without case and edge spaces.
func isTalentaHeader(header []string) bool {
	if len(header) != len(talentaColumns) {
		return false
	}
	for i, raw := range header {
		if !strings.EqualFold(strings.TrimSpace(raw), talentaColumns[i].header) {
			return false
		}
	}
	return true
}

// talentaPositions returns, for each file position, the index of the target column in the import list, or -1 for
// a discarded column.
func talentaPositions() []int {
	out := make([]int, len(talentaColumns))
	for i, c := range talentaColumns {
		out[i] = -1
		if c.target != "" {
			out[i] = importColumnAt(c.target)
		}
	}
	return out
}
