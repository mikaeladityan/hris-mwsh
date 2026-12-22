package employee_test

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// readTemplate reads the template as CSV with the comment rows kept, so a test sees all three rows.
func readTemplate(t *testing.T, fields []string) [][]string {
	t.Helper()
	r := csv.NewReader(bytes.NewReader(employee.BuildImportTemplate(fields)))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// AC51: the first row is the column list in order, the second row marks each column, the third row is the example.
func TestAC51_TheTemplateHasTheHeaderTheMarkRowAndTheExampleRow(t *testing.T) {
	records := readTemplate(t, []string{"birth_date", "phone", "personal_email"})

	if len(records) != 3 {
		t.Fatalf("%d rows, want 3 (header, marks, example)", len(records))
	}
	if !slices.Equal(records[0], wantImportHeader) {
		t.Fatalf("row 1 = %v, want the column list of BR26 in order", records[0])
	}
	for i, row := range records {
		if len(row) != len(wantImportHeader) {
			t.Fatalf("row %d has %d cells, want %d", i+1, len(row), len(wantImportHeader))
		}
	}
	// D-E: the first cell of each comment row is "#" and the value for the first column.
	if records[1][0] != "#WAJIB" || records[2][0] != "#MDL" {
		t.Fatalf("first cells = %q and %q, want #WAJIB and #MDL", records[1][0], records[2][0])
	}
	for i, mark := range records[1] {
		if strings.TrimPrefix(mark, "#") != "WAJIB" && strings.TrimPrefix(mark, "#") != "OPSIONAL" {
			t.Fatalf("mark of column %s = %q, want WAJIB or OPSIONAL", wantImportHeader[i], mark)
		}
	}
}

// AC51: the required columns include the fields of employee.required_fields.
func TestAC51_TheMarkRowFollowsTheAlwaysRequiredColumnsAndTheSettingsList(t *testing.T) {
	marks := func(fields []string) map[string]string {
		out := map[string]string{}
		for i, m := range readTemplate(t, fields)[1] {
			out[wantImportHeader[i]] = strings.TrimPrefix(m, "#")
		}
		return out
	}

	none, some := marks(nil), marks([]string{"birth_date", "phone"})

	for _, key := range []string{"company_code", "full_name", "join_date", "division", "position", "location_code", "employee_type", "work_arrangement"} {
		if none[key] != "WAJIB" || some[key] != "WAJIB" {
			t.Fatalf("%s: marks %q and %q, want WAJIB in both", key, none[key], some[key])
		}
	}
	// AC109: the email and the employee number are optional.
	for _, key := range []string{"email", "employee_number"} {
		if none[key] != "OPSIONAL" || some[key] != "OPSIONAL" {
			t.Fatalf("%s: marks %q and %q, want OPSIONAL in both", key, none[key], some[key])
		}
	}
	for _, key := range []string{"birth_date", "phone"} {
		if none[key] != "OPSIONAL" || some[key] != "WAJIB" {
			t.Fatalf("%s: marks %q (no list) and %q (in list), want OPSIONAL then WAJIB", key, none[key], some[key])
		}
	}
	for _, key := range []string{"preferred_name", "gender", "personal_email", "manager_number"} {
		if some[key] != "OPSIONAL" {
			t.Fatalf("%s: mark %q, want OPSIONAL", key, some[key])
		}
	}
}

// The comment rows are not data (BR24), so the example row is not imported when HR keeps it. A copy of the example row
// without its "#" is a valid data row: the example holds no value that the validator refuses.
func TestAC51_TheExampleRowPassesTheValidatorWhenItIsCopiedAsData(t *testing.T) {
	example := readTemplate(t, nil)[2]
	example[0] = strings.TrimPrefix(example[0], "#")
	header := strings.Join(employee.ImportHeader(), ",")

	rows, err := employee.ParseImportFile(csvOf(header, strings.Join(example, ",")), 500)

	if err != nil || len(rows) != 1 {
		t.Fatalf("%d rows, %v; want 1 row", len(rows), err)
	}
	all := []string{"birth_date", "gender", "phone", "personal_email"} // every Settings field required: the example fills them
	if issues := validate(rows[0], all...); len(issues) != 0 {
		t.Fatalf("example row issues = %v, want none", issueKeys(issues))
	}
}

// BR27 (r2): the example row holds a made-up NIK and the words "Jalan Contoh 1": no example holds a real person.
func TestBR27_TheExampleRowHoldsTheMadeUpNIKAndAddress(t *testing.T) {
	example := readTemplate(t, nil)[2]
	for i, key := range employee.ImportHeader() {
		switch key {
		case "nik":
			if example[i] != "0000000000000000" {
				t.Fatalf("example nik = %q", example[i])
			}
		case "address_id_card", "address_residential":
			if example[i] != "Jalan Contoh 1" {
				t.Fatalf("example %s = %q", key, example[i])
			}
		}
	}
}

func TestBR27_TheTemplateEndsLinesWithCRLFAndHoldsNoValueOfAnEmployee(t *testing.T) {
	raw := string(employee.BuildImportTemplate(nil))

	if strings.Count(raw, "\r\n") != 3 || strings.Contains(strings.ReplaceAll(raw, "\r\n", ""), "\n") {
		t.Fatalf("template %q: want exactly three CRLF line ends", raw)
	}
	if strings.Contains(strings.ToLower(raw), "password") {
		t.Fatalf("template %q holds the word password", raw)
	}
}

// BR26, AC53: the template reads the one list. A copy of the template header equals the list, so a column that is
// added to the list is in the header with no other code change (the spec side is the archtest).
func TestAC53_TheTemplateHeaderIsTheColumnListInOrder(t *testing.T) {
	if got := readTemplate(t, nil)[0]; !slices.Equal(got, employee.ImportHeader()) {
		t.Fatalf("template header = %v, list = %v", got, employee.ImportHeader())
	}
	columns := employee.ImportColumns()
	if len(readTemplate(t, nil)[2]) != len(columns) {
		t.Fatal("the example row and the column list have a different length")
	}
}
