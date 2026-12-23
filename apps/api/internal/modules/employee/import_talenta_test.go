package employee_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// talentaLine is one data row of the Talenta export: one value for each of the 35 headers, in order.
func talentaLine(values map[string]string) string {
	cells := make([]string, 0, 35)
	for _, h := range employee.TalentaHeaders() {
		cells = append(cells, values[h])
	}
	return strings.Join(cells, ",")
}

func talentaHeaderLine(transform func(string) string) string {
	out := make([]string, 0, 35)
	for _, h := range employee.TalentaHeaders() {
		out = append(out, transform(h))
	}
	return strings.Join(out, ",")
}

func TestAC93_TheTalentaHeaderHas35ColumnsInTheOrderOfTheReadme(t *testing.T) {
	h := employee.TalentaHeaders()
	if len(h) != 35 || h[0] != "Employee ID" || h[2] != "Organization" || h[22] != "NIK (NPWP 16 Digit)" || h[34] != "Class" {
		t.Fatalf("headers = %v", h)
	}
}

// AC93, AC139 (row changed: the format comes from `Spec.Choose`, BR69): the format is Talenta when the header equals the
// 35 headers in order, in any case and with edge spaces. The table then holds the canonical Talenta headers.
func TestAC93_ATalentaFileIsDetectedInAnyCaseAndMappedToTheColumnList(t *testing.T) {
	line := talentaLine(map[string]string{
		"Employee ID": "2021000123", "Full Name": "BUDI SANTOSO", "Organization": "Operasional", "Job Position": "Staf",
		"Job Level": "Staff", "Join Date": "2021-01-04", "Resign Date": "", "Status Employee": "Tetap", "Email": "budi@contoh.co.id",
		"Birth Date": "1990-05-01", "Age": "36", "Birth Place": "jakarta", "Citizen ID Address": "Jalan KTP 1",
		"Residential Address": "Jalan Rumah 2", "NPWP": "99.999.999.9-999.000", "PTKP Status": "K/1", "Employee Tax Status": "TK0",
		"Bank Name": "BANKRAHASIA", "Bank Account": "REKRAHASIA42", "Bank Account Holder": "HOLDERRAHASIA",
		"BPJS Ketenagakerjaan": "BPJSTKRAHASIA", "BPJS Kesehatan": "BPJSKESRAHASIA", "NIK (NPWP 16 Digit)": "3201010101010001",
		"Mobile Phone": "081234567890", "Phone": "0211234567", "Branch Name": "Jakarta Pusat", "Religion": "Muslim",
		"Gender": "Pria", "Marital Status": "Single", "Blood Type": "A+", "Nationality Code": "IDN", "Length Of Service": "5",
		"Manager": "MDL202001010001", "Grade": "G3", "Class": "A",
	})
	for name, header := range map[string]string{
		"exact":       talentaHeaderLine(func(s string) string { return s }),
		"upper case":  talentaHeaderLine(strings.ToUpper),
		"lower case":  talentaHeaderLine(strings.ToLower),
		"edge spaces": talentaHeaderLine(func(s string) string { return "  " + s + " " }),
		"a BOM, a #":  "\ufeff#komentar\n" + talentaHeaderLine(func(s string) string { return s }),
	} {
		file := csvOf(header, line)
		table, err := readTestTable(file, 500)
		if err != nil || !slices.Equal(table.Headers, employee.TalentaHeaders()) {
			t.Fatalf("%s: headers = %v, %v; want the canonical Talenta headers", name, table, err)
		}

		rows, err := parseImportFile(file, 500)

		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %d rows, %v; want 1", name, len(rows), err)
		}
		r := rows[0]
		for column, want := range map[contract.EmployeeImportColumn]string{
			contract.EmployeeImportColumnEmployeeNumber: "2021000123", contract.EmployeeImportColumnFullName: "BUDI SANTOSO",
			contract.EmployeeImportColumnDivision: "Operasional", contract.EmployeeImportColumnPosition: "Staf",
			contract.EmployeeImportColumnJobLevel: "Staff", contract.EmployeeImportColumnJoinDate: "2021-01-04",
			contract.EmployeeImportColumnEmployeeType: "Tetap", contract.EmployeeImportColumnEmail: "budi@contoh.co.id",
			contract.EmployeeImportColumnBirthDate: "1990-05-01", contract.EmployeeImportColumnBirthPlace: "jakarta",
			contract.EmployeeImportColumnAddressIdCard: "Jalan KTP 1", contract.EmployeeImportColumnAddressResidential: "Jalan Rumah 2",
			contract.EmployeeImportColumnNik: "3201010101010001", contract.EmployeeImportColumnPhone: "081234567890",
			contract.EmployeeImportColumnLocationCode: "Jakarta Pusat", contract.EmployeeImportColumnReligion: "Muslim",
			contract.EmployeeImportColumnGender: "Pria", contract.EmployeeImportColumnMaritalStatus: "Single",
			contract.EmployeeImportColumnBloodType: "A+", contract.EmployeeImportColumnManagerNumber: "MDL202001010001",
			contract.EmployeeImportColumnGrade: "G3", contract.EmployeeImportColumnEmployeeClass: "A",
			// The company and the work arrangement are batch parameters: the file has no cell for them.
			contract.EmployeeImportColumnCompanyCode: "", contract.EmployeeImportColumnWorkArrangement: "",
		} {
			if got := r.Value(column); got != want {
				t.Fatalf("%s: %s = %q, want %q", name, column, got, want)
			}
		}
		// The financial columns, the age, the second phone, the nationality, and the length of service are thrown away.
		for _, cell := range r.Cells {
			for _, secret := range []string{"RAHASIA", "99.999.999", "0211234567", "IDN", "K/1"} {
				if strings.Contains(cell, secret) {
					t.Fatalf("%s: a discarded value %q reached the row: %v", name, secret, r.Cells)
				}
			}
		}
	}
}

func TestAC93_AFileThatIsNeitherFormatAnswers400AndNamesTheFirstUnknownHeader(t *testing.T) {
	// 34 of the 35 Talenta headers: not Talenta, and "Employee ID" is not a column of the HRIS template.
	header := strings.Join(employee.TalentaHeaders()[:34], ",")

	_, err := parseImportFile(csvOf(header, strings.Repeat("x,", 33)+"x"), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if detail, line := detailOf(t, app); !strings.HasPrefix(detail, "Employee ID") || line != 1 {
		t.Fatalf("details = %+v, want the first unknown header Employee ID at line 1", app.Details)
	}
}

func TestAC93_TheHRISTemplateIsDetectedByItsOwnHeader(t *testing.T) {
	table, err := readTestTable(csvOf(headerLine(), dataLine(1)), 500)
	if err != nil || !slices.Equal(table.Headers, employee.ImportHeader()) {
		t.Fatalf("headers = %v, %v; want the HRIS list", table, err)
	}
}

// AC138, AB38: a Talenta file whose NPWP cell holds 4,097 bytes answers 413 IMPORT_FILE_TOO_LARGE. The platform checks
// the cell before the trim and before any discard of the column, so no discarded column escapes the limit (BR60).
func TestAC138_ATalentaFileWithAHugeDiscardedCellAnswers413(t *testing.T) {
	line := talentaLine(map[string]string{"Employee ID": "1", "Full Name": "BUDI", "NPWP": strings.Repeat("9", 4097)})

	_, err := parseImportFile(csvOf(talentaHeaderLine(func(s string) string { return s }), line), 500)

	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
}
