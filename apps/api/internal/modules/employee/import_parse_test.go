package employee_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// The parser tests use no database. They read the AC rows of docs/modules/employee/README.md → Import.

// dataCells are the cells of one valid data row, by column key. The optional columns are empty.
func dataCells(n int) map[contract.EmployeeImportColumn]string {
	return map[contract.EmployeeImportColumn]string{
		contract.EmployeeImportColumnCompanyCode:     "MDL",
		contract.EmployeeImportColumnFullName:        fmt.Sprintf("Karyawan %d", n),
		contract.EmployeeImportColumnEmail:           fmt.Sprintf("karyawan%d@contoh.co.id", n),
		contract.EmployeeImportColumnJoinDate:        "2027-01-04",
		contract.EmployeeImportColumnDivision:        "Operasional",
		contract.EmployeeImportColumnPosition:        "Staf",
		contract.EmployeeImportColumnLocationCode:    "JKT01",
		contract.EmployeeImportColumnEmployeeType:    "TETAP",
		contract.EmployeeImportColumnWorkArrangement: "WFO",
	}
}

// dataLine is one valid data row of the file, in the order of the column list.
func dataLine(n int) string {
	cells := dataCells(n)
	out := make([]string, 0, len(employee.ImportColumns()))
	for _, c := range employee.ImportColumns() {
		out = append(out, cells[c.Key])
	}
	return strings.Join(out, ",")
}

// fileWithout is a one-row file that lacks the header and the cell of one column.
func fileWithout(skip contract.EmployeeImportColumn) []byte {
	cells := dataCells(1)
	var header, row []string
	for _, c := range employee.ImportColumns() {
		if c.Key != skip {
			header, row = append(header, string(c.Key)), append(row, cells[c.Key])
		}
	}
	return csvOf(strings.Join(header, ","), strings.Join(row, ","))
}

func headerLine() string { return strings.Join(employee.ImportHeader(), ",") }

// csvOf joins lines with LF and ends with one.
func csvOf(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

func dataLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = dataLine(i + 1)
	}
	return lines
}

func TestAC46_AFileOfAThousandRowsAndThreeCommentRowsIsAcceptedAndAThousandAndOneIsRefused(t *testing.T) {
	const limit = 1000 // the seed of employee.import.max_rows; T10 passed at this size (window 1.82 s, 35.69 statements per row)
	lines := dataLines(limit)
	withComments := append([]string{headerLine(), "#WAJIB,WAJIB", "#komentar kedua"}, lines[:500]...)
	withComments = append(withComments, "#komentar ketiga,x,y")
	withComments = append(withComments, lines[500:]...)

	rows, err := employee.ParseImportFile(csvOf(withComments...), limit)

	if err != nil {
		t.Fatalf("500 rows and 3 comment rows: %v", err)
	}
	if len(rows) != limit || rows[0].Number != 1 || rows[limit-1].Number != limit {
		t.Fatalf("%d rows (first %d, last %d), want 1000 numbered 1 to 1000: comment rows do not count", len(rows), rows[0].Number, rows[len(rows)-1].Number)
	}

	_, err = employee.ParseImportFile(csvOf(append([]string{headerLine()}, dataLines(limit+1)...)...), limit)

	app := wantAppError(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if !strings.Contains(app.Message, "1000") {
		t.Fatalf("message %q does not name the limit", app.Message)
	}
}

// AB22: the cap is read from the parameter, and the read stops at the first row over it.
func TestAB22_TheRowCapComesFromTheParameterAndIsCheckedBeforeTheRowRules(t *testing.T) {
	// Row 3 has the wrong number of cells. The cap answers first, so the answer is 413, not 400.
	file := csvOf(headerLine(), dataLine(1), dataLine(2), "only,two")

	_, err := employee.ParseImportFile(file, 2)

	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if rows, err := employee.ParseImportFile(csvOf(headerLine(), dataLine(1), dataLine(2)), 2); err != nil || len(rows) != 2 {
		t.Fatalf("a file at the cap: %d rows, %v; want 2 rows", len(rows), err)
	}
}

func TestAC47_AFileOverFiveMebibytesAnswers413AndAFileOfExactlyFiveMebibytesIsRead(t *testing.T) {
	base := csvOf(headerLine(), dataLine(1))
	pad := employee.ImportMaxFileBytes - len(base) - 2
	exact := append(append([]byte{}, base...), []byte("#"+strings.Repeat("x", pad)+"\n")...)
	if len(exact) != employee.ImportMaxFileBytes {
		t.Fatalf("test file = %d bytes, want exactly %d", len(exact), employee.ImportMaxFileBytes)
	}

	if rows, err := employee.ParseImportFile(exact, 500); err != nil || len(rows) != 1 {
		t.Fatalf("a file of exactly 2 MiB: %d rows, %v; want 1 row", len(rows), err)
	}
	_, err := employee.ParseImportFile(append(exact, '\n'), 500)

	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
}

func TestAC47_AnXlsxFileOrABinaryFileAnswers400(t *testing.T) {
	for name, file := range map[string][]byte{
		"xlsx zip container": []byte("PK\x03\x04\x14\x00\x06\x00[Content_Types].xml"),
		"zip header only":    []byte("PK\x03\x04"),
		"NUL byte":           append(csvOf(headerLine(), dataLine(1)), 0),
		"not UTF-8":          append([]byte(headerLine()+"\n"), 0xff, 0xfe, '\n'),
	} {
		_, err := employee.ParseImportFile(file, 500)
		if app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid); strings.Contains(app.Message, "PK") {
			t.Fatalf("%s: message %q echoes the file", name, app.Message)
		}
	}
}

func TestAC49_AMissingRequiredHeaderAnswers400AndNamesIt(t *testing.T) {
	_, err := employee.ParseImportFile(fileWithout(contract.EmployeeImportColumnFullName), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if app.Details.(map[string]string)["header"] != "full_name" || !strings.Contains(app.Message, "full_name") {
		t.Fatalf("error %+v does not name the header full_name", app)
	}
}

// AC49 (r2): the email and the employee number are optional columns.
func TestAC49_AFileWithoutTheEmailAndEmployeeNumberHeadersIsAccepted(t *testing.T) {
	for _, skip := range []contract.EmployeeImportColumn{contract.EmployeeImportColumnEmail, contract.EmployeeImportColumnEmployeeNumber} {
		rows, err := employee.ParseImportFile(fileWithout(skip), 500)
		if err != nil || len(rows) != 1 {
			t.Fatalf("without %s: %d rows, %v; want 1 row", skip, len(rows), err)
		}
	}
}

func TestAC49_AHeaderThatIsNotInTheListAnswers400AndNamesIt(t *testing.T) {
	for _, extra := range []string{"password", "id", "account_id", "state", "gaji", "npwp"} {
		file := csvOf(headerLine()+","+extra, dataLine(1)+",x")

		_, err := employee.ParseImportFile(file, 500)

		app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
		if app.Details.(map[string]string)["header"] != extra {
			t.Fatalf("%s: details = %+v, want the header name", extra, app.Details)
		}
	}
}

func TestAC49_ADuplicateHeaderAnswers400AndNamesIt(t *testing.T) {
	file := csvOf(headerLine()+",full_name", dataLine(1)+",x")

	_, err := employee.ParseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if app.Details.(map[string]string)["header"] != "full_name" {
		t.Fatalf("details = %+v, want full_name", app.Details)
	}
}

// The header name comes from the file, so it is cut and stripped before it goes into a message.
func TestAC49_AHeaderNameInTheErrorIsCutAndHasNoControlCharacter(t *testing.T) {
	long := strings.Repeat("a", 200) + "\x1b[31m"
	file := csvOf(headerLine()+","+long, dataLine(1)+",x")

	_, err := employee.ParseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	name := app.Details.(map[string]string)["header"]
	if len(name) > 60 || strings.ContainsRune(name, 0x1b) || strings.ContainsRune(app.Message, 0x1b) {
		t.Fatalf("header name %q in the error is not cut or not clean", name)
	}
}

// A header with the case of a column but not its exact name is unknown: the names are exact (BR26).
func TestAC49_ATheHeaderNamesAreExact(t *testing.T) {
	file := csvOf(strings.Replace(headerLine(), "email", "Email", 1), dataLine(1))

	_, err := employee.ParseImportFile(file, 500)

	wantCode(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
}

func TestAC51_TheUnchangedTemplateHasNoDataRowAndAnswersFileKosong(t *testing.T) {
	_, err := employee.ParseImportFile(employee.BuildImportTemplate([]string{"birth_date", "phone"}), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
	if !strings.Contains(strings.ToLower(app.Message), "file kosong") {
		t.Fatalf("message %q, want \"file kosong\"", app.Message)
	}
}

func TestBR24_AFileWithOnlyAHeaderOrOnlyBlankRowsIsEmpty(t *testing.T) {
	for name, file := range map[string][]byte{
		"header only":       csvOf(headerLine()),
		"blank rows":        csvOf(headerLine(), "", ",,,,,,,,,,,,,,", "   ,,,"),
		"nothing":           {},
		"comment rows only": csvOf("#a", "#b"),
	} {
		_, err := employee.ParseImportFile(file, 500)
		if app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid); !strings.Contains(strings.ToLower(app.Message), "file kosong") {
			t.Fatalf("%s: message %q, want \"file kosong\"", name, app.Message)
		}
	}
}

func TestBR24_AByteOrderMarkCommentRowsBeforeTheHeaderAndCRLFAreAccepted(t *testing.T) {
	file := "\xef\xbb\xbf#komentar sebelum header\r\n" + headerLine() + "\r\n" + dataLine(1) + "\r\n" + dataLine(2) + "\r\n"

	rows, err := employee.ParseImportFile([]byte(file), 500)

	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v; want 2 rows", len(rows), err)
	}
	if got := rows[1].Value(contract.EmployeeImportColumnFullName); got != "Karyawan 2" {
		t.Fatalf("full_name of row 2 = %q", got)
	}
}

func TestBR26_ColumnsMayComeInAnyOrderAndOptionalHeadersMayBeMissing(t *testing.T) {
	// Only the always-required columns, in the reverse order of the list.
	var header, cells []string
	all := dataCells(7)
	for _, c := range employee.ImportColumns() {
		if c.Required {
			header = append([]string{string(c.Key)}, header...)
			cells = append([]string{all[c.Key]}, cells...)
		}
	}

	rows, err := employee.ParseImportFile(csvOf(strings.Join(header, ","), strings.Join(cells, ",")), 500)

	if err != nil || len(rows) != 1 {
		t.Fatalf("%d rows, %v; want 1 row", len(rows), err)
	}
	got := rows[0]
	if got.Value(contract.EmployeeImportColumnCompanyCode) != "MDL" || got.Value(contract.EmployeeImportColumnFullName) != "Karyawan 7" ||
		got.Value(contract.EmployeeImportColumnDivision) != "Operasional" {
		t.Fatalf("cells %v are not mapped to the column list", got.Cells)
	}
	if got.Value(contract.EmployeeImportColumnEmail) != "" || got.Value(contract.EmployeeImportColumnManagerNumber) != "" || len(got.Cells) != len(employee.ImportColumns()) {
		t.Fatalf("a missing optional header must give an empty cell, got %v", got.Cells)
	}
}

// BR24 (r2): the separator is read from the header line: a comma or a semicolon.
func TestBR24_ASemicolonSeparatedFileIsRead(t *testing.T) {
	header := strings.ReplaceAll(headerLine(), ",", ";")
	line := strings.ReplaceAll(dataLine(3), ",", ";")

	rows, err := employee.ParseImportFile(csvOf("#komentar", header, line), 500)

	if err != nil || len(rows) != 1 || rows[0].Value(contract.EmployeeImportColumnFullName) != "Karyawan 3" {
		t.Fatalf("%v rows, %v; want the one row of the semicolon file", rows, err)
	}
	if rows[0].Value(contract.EmployeeImportColumnEmail) != "karyawan3@contoh.co.id" {
		t.Fatalf("email = %q", rows[0].Value(contract.EmployeeImportColumnEmail))
	}
}

func TestBR24_ACellKeepsItsRawTextAndAQuotedCommaStaysInTheCell(t *testing.T) {
	cells := strings.Split(dataLine(1), ",")
	nameAt := slices.Index(employee.ImportHeader(), "full_name")
	preferredAt := slices.Index(employee.ImportHeader(), "preferred_name")
	cells[nameAt] = `"Santoso, Budi"`
	cells[preferredAt] = "  Bud  "

	rows, err := employee.ParseImportFile(csvOf(headerLine(), strings.Join(cells, ",")), 500)

	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Value(contract.EmployeeImportColumnFullName) != "Santoso, Budi" || rows[0].Value(contract.EmployeeImportColumnPreferredName) != "  Bud  " {
		t.Fatalf("cells = %q and %q, want the raw text (the formula rule reads the first character before any trim)",
			rows[0].Value(contract.EmployeeImportColumnFullName), rows[0].Value(contract.EmployeeImportColumnPreferredName))
	}
}

func TestBR24_ALineWithAnotherNumberOfCellsAnswers400AndNamesTheRowButNotTheValue(t *testing.T) {
	file := csvOf(headerLine(), dataLine(1), "SECRETVALUE,Budi,extra")

	_, err := employee.ParseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
	if !strings.Contains(app.Message, "2") || strings.Contains(app.Message, "SECRETVALUE") {
		t.Fatalf("message %q must name data row 2 and hold no cell value", app.Message)
	}
}

func TestBR24_ABrokenQuoteAnswers400WithoutTheContent(t *testing.T) {
	file := csvOf(headerLine(), `MDL,"SECRETVALUE,x`)

	_, err := employee.ParseImportFile(file, 500)

	if app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid); strings.Contains(app.Message, "SECRETVALUE") {
		t.Fatalf("message %q holds a cell value", app.Message)
	}
}
