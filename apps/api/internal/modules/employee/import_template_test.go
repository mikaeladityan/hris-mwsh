package employee_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// readTemplate returns the three rows of the template: the header, the mark row, and the example row.
func readTemplate(t *testing.T, fields []string) [][]string {
	t.Helper()
	headers, notes := employee.BuildImportTemplate(fields)
	return append([][]string{headers}, notes...)
}

// templateBytes is the file that the download sends: the platform writer adds the BOM and the CRLF line ends (BR62).
func templateBytes(t testing.TB, fields []string) []byte {
	t.Helper()
	headers, notes := employee.BuildImportTemplate(fields)
	var buf bytes.Buffer
	if err := csvimport.WriteTemplate(&buf, headers, notes); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// AC142, BR62: the file starts with the bytes EF BB BF, then the header of BR26 on line 1, then the mark row and the
// example row, every line ended by CRLF. The template that is uploaded unchanged has no data row (see AC51).
func TestAC142_TheTemplateFileHasABOMCRLFAndTheThreeRows(t *testing.T) {
	raw := templateBytes(t, []string{"birth_date"})

	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("template starts with % x, want EF BB BF", raw[:3])
	}
	lines := strings.Split(strings.TrimSuffix(string(raw[3:]), "\r\n"), "\r\n")
	if len(lines) != 3 || bytes.Count(raw, []byte("\r\n")) != 3 || strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n") {
		t.Fatalf("template %q: want exactly three lines, each ended by CRLF", raw)
	}
	if lines[0] != strings.Join(employee.ImportHeader(), ",") {
		t.Fatalf("line 1 = %q, want the header of BR26 right after the BOM", lines[0])
	}
	if !strings.HasPrefix(lines[1], "#WAJIB,") || !strings.HasPrefix(lines[2], "#MDL,") {
		t.Fatalf("lines 2 and 3 start with %.12q and %.12q, want the #WAJIB mark row and the #MDL example row", lines[1], lines[2])
	}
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

	rows, err := parseImportFile(csvOf(header, strings.Join(example, ",")), 500)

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

// BR27, BR62 (row changed: the bytes come from the platform writer, with a BOM).
func TestBR27_TheTemplateEndsLinesWithCRLFAndHoldsNoValueOfAnEmployee(t *testing.T) {
	raw := string(templateBytes(t, nil))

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
