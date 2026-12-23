package employee_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The parser tests use no database. They read the AC rows of docs/modules/employee/README.md → Import and, for the
// platform adoption, BR60 to BR69 (AC137 to AC149). The file is read by `csvimport.Read` with `employee.ImportSpec`,
// as the upload handler does (AC148: each test that changed names its row in its comment).

// readTestTable reads the bytes with the employee spec, the file limit, and maxRows. A refused file comes back as its
// `AppError`, as in the route.
func readTestTable(data []byte, maxRows int) (*csvimport.Table, error) {
	table, err := csvimport.Read(bytes.NewReader(data), employee.ImportSpec(), csvimport.Limits{MaxBytes: employee.ImportMaxFileBytes, MaxRows: maxRows})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return nil, fe.AppError()
		}
		return nil, err
	}
	return table, nil
}

// parseImportFile reads the bytes and maps the table to the 27 cells of the column list.
func parseImportFile(data []byte, maxRows int) ([]employee.ImportRow, error) {
	table, err := readTestTable(data, maxRows)
	if err != nil {
		return nil, err
	}
	return employee.ImportRowsFromTable(table), nil
}

// detailOf reads the `details` of a refused file: the platform body holds `detail` and `line` (BR60).
func detailOf(t *testing.T, app *httpx.AppError) (detail string, line int) {
	t.Helper()
	details, ok := app.Details.(map[string]any)
	if !ok {
		t.Fatalf("details = %#v, want the platform map with detail and line", app.Details)
	}
	detail, _ = details["detail"].(string)
	line, _ = details["line"].(int)
	if _, old := details["header"]; old {
		t.Fatalf("details = %#v still holds `header`, which goes away (BR60)", details)
	}
	return detail, line
}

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

// AC46, BR68 (row changed): the row number is the source line, so the 3 comment rows count. The limit message is the
// fixed platform text; the limit is the parameter.
func TestAC46_AFileOfAThousandRowsAndThreeCommentRowsIsAcceptedAndAThousandAndOneIsRefused(t *testing.T) {
	const limit = 1000 // the seed of employee.import.max_rows; T10 passed at this size (window 1.82 s, 35.69 statements per row)
	lines := dataLines(limit)
	withComments := append([]string{headerLine(), "#WAJIB,WAJIB", "#komentar kedua"}, lines[:500]...)
	withComments = append(withComments, "#komentar ketiga,x,y")
	withComments = append(withComments, lines[500:]...)

	rows, err := parseImportFile(csvOf(withComments...), limit)

	if err != nil {
		t.Fatalf("500 rows and 3 comment rows: %v", err)
	}
	// Line 1 is the header, lines 2 and 3 are comments, the first row is line 4, a comment follows row 500 (line 503),
	// so the last row is line 1004.
	if len(rows) != limit || rows[0].Number != 4 || rows[500].Number != 505 || rows[limit-1].Number != 1004 {
		t.Fatalf("%d rows (first %d, row 501 %d, last %d), want 1000 rows numbered by source line: 4, 505, 1004",
			len(rows), rows[0].Number, rows[500].Number, rows[len(rows)-1].Number)
	}

	_, err = parseImportFile(csvOf(append([]string{headerLine()}, dataLines(limit+1)...)...), limit)

	app := wantAppError(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if _, line := detailOf(t, app); line != limit+2 {
		t.Fatalf("details.line = %d, want %d: the first row over the limit", line, limit+2)
	}
}

// AB22, BR60 (row changed): the cap is read from the parameter, and the read stops at the first row over it. The
// platform checks the cell count of a row before the row limit, so the row over the cap has a correct cell count.
func TestAB22_TheRowCapComesFromTheParameterAndIsCheckedBeforeTheRowRules(t *testing.T) {
	file := csvOf(headerLine(), dataLine(1), dataLine(2), dataLine(3), "only,two")

	_, err := parseImportFile(file, 2)

	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if rows, err := parseImportFile(csvOf(headerLine(), dataLine(1), dataLine(2)), 2); err != nil || len(rows) != 2 {
		t.Fatalf("a file at the cap: %d rows, %v; want 2 rows", len(rows), err)
	}
}

func TestAC47_AFileOverFiveMebibytesAnswers413AndAFileOfExactlyFiveMebibytesIsRead(t *testing.T) {
	base := csvOf(headerLine(), dataLine(1))
	// The bound is local on purpose: a test that reads the production constant cannot catch a wrong constant.
	const fiveMebibytes = 5 * 1024 * 1024
	pad := fiveMebibytes - len(base) - 2
	exact := append(append([]byte{}, base...), []byte("#"+strings.Repeat("x", pad)+"\n")...)
	if len(exact) != fiveMebibytes {
		t.Fatalf("test file = %d bytes, want exactly %d", len(exact), fiveMebibytes)
	}

	if rows, err := parseImportFile(exact, 500); err != nil || len(rows) != 1 {
		t.Fatalf("a file of exactly 5 MiB: %d rows, %v; want 1 row", len(rows), err)
	}
	_, err := parseImportFile(append(exact, '\n'), 500)

	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
}

// AC47, AC140 (row changed): a real XLSX file holds NUL bytes in its container header, so it is not text. A header that
// is only `PK\x03\x04` has no NUL: it is valid text, and the platform refuses its header (BR60).
func TestAC47_AnXlsxFileOrABinaryFileAnswers400(t *testing.T) {
	for name, file := range map[string][]byte{
		"xlsx zip container": []byte("PK\x03\x04\x14\x00\x06\x00[Content_Types].xml"),
		"NUL byte":           append(csvOf(headerLine(), dataLine(1)), 0),
		"not UTF-8":          append([]byte(headerLine()+"\n"), 0xff, 0xfe, '\n'),
	} {
		_, err := parseImportFile(file, 500)
		if app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid); strings.Contains(app.Message, "PK") {
			t.Fatalf("%s: message %q echoes the file", name, app.Message)
		}
	}
	_, err := parseImportFile([]byte("PK\x03\x04"), 500)
	wantCode(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
}

// AC49 (row changed), AC137: the missing header is named in `details.detail` and its line is 1. `details.header` is gone.
func TestAC49_AMissingRequiredHeaderAnswers400AndNamesIt(t *testing.T) {
	_, err := parseImportFile(fileWithout(contract.EmployeeImportColumnFullName), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if detail, line := detailOf(t, app); !strings.Contains(detail, "full_name") || line != 1 {
		t.Fatalf("details = %+v, want the header full_name at line 1", app.Details)
	}
}

// AC49 (r2): the email and the employee number are optional columns.
func TestAC49_AFileWithoutTheEmailAndEmployeeNumberHeadersIsAccepted(t *testing.T) {
	for _, skip := range []contract.EmployeeImportColumn{contract.EmployeeImportColumnEmail, contract.EmployeeImportColumnEmployeeNumber} {
		rows, err := parseImportFile(fileWithout(skip), 500)
		if err != nil || len(rows) != 1 {
			t.Fatalf("without %s: %d rows, %v; want 1 row", skip, len(rows), err)
		}
	}
}

// AC49 (row changed): the header name is in `details.detail`.
func TestAC49_AHeaderThatIsNotInTheListAnswers400AndNamesIt(t *testing.T) {
	for _, extra := range []string{"password", "id", "account_id", "state", "gaji", "npwp"} {
		file := csvOf(headerLine()+","+extra, dataLine(1)+",x")

		_, err := parseImportFile(file, 500)

		app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
		if detail, line := detailOf(t, app); detail != extra || line != 1 {
			t.Fatalf("%s: details = %+v, want the header name at line 1", extra, app.Details)
		}
	}
}

// AC49 (row changed): the duplicate header is named in `details.detail`.
func TestAC49_ADuplicateHeaderAnswers400AndNamesIt(t *testing.T) {
	file := csvOf(headerLine()+",full_name", dataLine(1)+",x")

	_, err := parseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if detail, _ := detailOf(t, app); detail != "duplicate full_name" {
		t.Fatalf("details = %+v, want \"duplicate full_name\"", app.Details)
	}
}

// AC49, AB40 (row changed): the header name comes from the file, so the platform cuts it to 64 runes and strips its
// control characters before it goes into the details.
func TestAC49_AHeaderNameInTheErrorIsCutAndHasNoControlCharacter(t *testing.T) {
	// 70 multibyte runes, each followed by a control character: 140 runes before the clean-up, 70 after it. A cut at 64
	// runes after the clean-up gives 64 "é"; a cut before the clean-up would keep 32; no cut keeps 70.
	long := strings.Repeat("é\x1b", 70)
	file := csvOf(headerLine()+","+long, dataLine(1)+",x")

	_, err := parseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	detail, _ := detailOf(t, app)
	if want := strings.Repeat("é", 64) + "..."; detail != want {
		t.Fatalf("header name %q in the error, want exactly 64 runes without control characters then the cut mark", detail)
	}
	if strings.ContainsRune(app.Message, 0x1b) {
		t.Fatalf("message %q holds a control character", app.Message)
	}
}

// AC137, BR60 (row changed from "the header names are exact", BR26): a header matches without case and edge spaces.
// The table holds the canonical name of the HRIS list.
func TestAC137_TheHeaderNamesMatchWithoutCaseAndEdgeSpaces(t *testing.T) {
	header := strings.Replace(headerLine(), "email", " Email ", 1)
	header = strings.Replace(header, "company_code", "Company_Code", 1)
	header = strings.Replace(header, "full_name", "FULL_NAME", 1)

	table, err := readTestTable(csvOf(header, dataLine(1)), 500)

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(table.Headers, employee.ImportHeader()) {
		t.Fatalf("headers = %v, want the canonical list of BR26", table.Headers)
	}
	rows := employee.ImportRowsFromTable(table)
	if rows[0].Value(contract.EmployeeImportColumnFullName) != "Karyawan 1" || rows[0].Value(contract.EmployeeImportColumnEmail) != "karyawan1@contoh.co.id" {
		t.Fatalf("cells %v are not mapped to the column list", rows[0].Cells)
	}
}

// AC137, AB40: a header-only file with the header `password` answers 400 IMPORT_HEADER_INVALID with line 1.
func TestAC137_AHeaderOnlyFileWithTheHeaderPasswordAnswersItsLine(t *testing.T) {
	_, err := parseImportFile(csvOf("password"), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if detail, line := detailOf(t, app); detail != "password" || line != 1 {
		t.Fatalf("details = %+v, want password at line 1", app.Details)
	}
}

// AC138, AB38, BR60: 101 columns or one cell of 4,097 bytes answers 413 IMPORT_FILE_TOO_LARGE. The limits are 100
// columns and 4,096 bytes per cell, checked before the trim.
func TestAC138_TooManyColumnsOrAHugeCellAnswer413(t *testing.T) {
	manyColumns := csvOf(strings.Repeat("a,", 100)+"a", strings.Repeat("x,", 100)+"x")
	_, err := parseImportFile(manyColumns, 500)
	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)

	hugeCell := func(n int) []byte {
		cells := strings.Split(dataLine(1), ",")
		cells[slices.Index(employee.ImportHeader(), "address_id_card")] = strings.Repeat("a", n)
		return csvOf(headerLine(), strings.Join(cells, ","))
	}
	if _, err := parseImportFile(hugeCell(4096), 500); err != nil {
		t.Fatalf("a cell of 4,096 bytes: %v", err)
	}
	_, err = parseImportFile(hugeCell(4097), 500)
	app := wantAppError(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
	if detail, line := detailOf(t, app); detail == "" || line != 2 {
		t.Fatalf("details = %+v, want a detail and the line of the cell", app.Details)
	}
}

// AC138, AB38, BR60: the cell limit counts bytes, not runes, and counts them before the trim at the end of the cell.
// A cell of 4,097 bytes that holds fewer runes, and a cell over 4,096 bytes only because of trailing spaces, answer 413.
// A leading space is not a case: the platform trims leading spaces before the size check by design.
func TestAC138_TheCellLimitCountsBytesAndTrailingSpaces(t *testing.T) {
	file := func(cell string) []byte {
		cells := strings.Split(dataLine(1), ",")
		cells[slices.Index(employee.ImportHeader(), "address_id_card")] = cell
		return csvOf(headerLine(), strings.Join(cells, ","))
	}
	for name, cell := range map[string]string{
		// 2,047 two-byte runes and one ASCII byte = 4,095 bytes is accepted below; 2,048 two-byte runes + 1 = 4,097.
		"multibyte runes over 4,096 bytes": strings.Repeat("é", 2048) + "a",
		"trailing spaces over 4,096 bytes": strings.Repeat("a", 4090) + strings.Repeat(" ", 7),
	} {
		_, err := parseImportFile(file(cell), 500)
		app := wantAppError(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
		if _, line := detailOf(t, app); line != 2 {
			t.Fatalf("%s: details = %+v, want the line of the cell", name, app.Details)
		}
	}
	// The same shapes at the limit are read: 4,095 bytes of runes, and 4,096 bytes with trailing spaces.
	for name, cell := range map[string]string{
		"multibyte runes at 4,095 bytes": strings.Repeat("é", 2047) + "a",
		"trailing spaces at 4,096 bytes": strings.Repeat("a", 4090) + strings.Repeat(" ", 6),
	} {
		if _, err := parseImportFile(file(cell), 500); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// AC51 (row changed): the unchanged template has no data row. The platform answers 400 IMPORT_FILE_INVALID with the
// detail "no data row".
func TestAC51_TheUnchangedTemplateHasNoDataRowAndIsRefused(t *testing.T) {
	_, err := parseImportFile(templateBytes(t, []string{"birth_date", "phone"}), 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
	if detail, _ := detailOf(t, app); detail != "no data row" {
		t.Fatalf("details = %+v, want \"no data row\"", app.Details)
	}
}

// BR24 (row changed): a file with only a header, only blank rows, nothing, or only comment rows has no data row.
func TestBR24_AFileWithOnlyAHeaderOrOnlyBlankRowsIsEmpty(t *testing.T) {
	for name, file := range map[string][]byte{
		"header only":       csvOf(headerLine()),
		"blank rows":        csvOf(headerLine(), "", ",,,,,,,,,,,,,,", "   ,,,"),
		"nothing":           {},
		"comment rows only": csvOf("#a", "#b"),
	} {
		_, err := parseImportFile(file, 500)
		app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
		if detail, _ := detailOf(t, app); detail != "no data row" {
			t.Fatalf("%s: details = %+v, want \"no data row\"", name, app.Details)
		}
	}
}

// BR24 (row changed), BR68: a BOM, a comment row before the header, and CRLF are accepted; the row numbers are source
// lines, so the header is line 2 here.
func TestBR24_AByteOrderMarkCommentRowsBeforeTheHeaderAndCRLFAreAccepted(t *testing.T) {
	file := "\xef\xbb\xbf#komentar sebelum header\r\n" + headerLine() + "\r\n" + dataLine(1) + "\r\n" + dataLine(2) + "\r\n"

	rows, err := parseImportFile([]byte(file), 500)

	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v; want 2 rows", len(rows), err)
	}
	if got := rows[1].Value(contract.EmployeeImportColumnFullName); got != "Karyawan 2" {
		t.Fatalf("full_name of row 2 = %q", got)
	}
	if rows[0].Number != 3 || rows[1].Number != 4 {
		t.Fatalf("row numbers = %d and %d, want the source lines 3 and 4", rows[0].Number, rows[1].Number)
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

	rows, err := parseImportFile(csvOf(strings.Join(header, ","), strings.Join(cells, ",")), 500)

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

	rows, err := parseImportFile(csvOf("#komentar", header, line), 500)

	if err != nil || len(rows) != 1 || rows[0].Value(contract.EmployeeImportColumnFullName) != "Karyawan 3" {
		t.Fatalf("%v rows, %v; want the one row of the semicolon file", rows, err)
	}
	if rows[0].Value(contract.EmployeeImportColumnEmail) != "karyawan3@contoh.co.id" {
		t.Fatalf("email = %q", rows[0].Value(contract.EmployeeImportColumnEmail))
	}
}

// BR24, BR60 (row changed from "a cell keeps its raw text"): a quoted comma stays in the cell, and the platform trims
// the edge spaces, so the staged value is the trimmed cell (AB39).
func TestBR24_AQuotedCommaStaysInTheCellAndTheEdgeSpacesAreTrimmed(t *testing.T) {
	cells := strings.Split(dataLine(1), ",")
	nameAt := slices.Index(employee.ImportHeader(), "full_name")
	preferredAt := slices.Index(employee.ImportHeader(), "preferred_name")
	cells[nameAt] = `"Santoso, Budi"`
	cells[preferredAt] = "  Bud  "

	rows, err := parseImportFile(csvOf(headerLine(), strings.Join(cells, ",")), 500)

	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Value(contract.EmployeeImportColumnFullName) != "Santoso, Budi" || rows[0].Value(contract.EmployeeImportColumnPreferredName) != "Bud" {
		t.Fatalf("cells = %q and %q, want \"Santoso, Budi\" and the trimmed \"Bud\"",
			rows[0].Value(contract.EmployeeImportColumnFullName), rows[0].Value(contract.EmployeeImportColumnPreferredName))
	}
}

// BR24 (row changed): a row with another number of cells answers 400 with its source line and no cell value.
func TestBR24_ALineWithAnotherNumberOfCellsAnswers400AndNamesTheLineButNotTheValue(t *testing.T) {
	file := csvOf(headerLine(), dataLine(1), "SECRETVALUE,Budi,extra")

	_, err := parseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
	detail, line := detailOf(t, app)
	if line != 3 || strings.Contains(app.Message, "SECRETVALUE") || strings.Contains(detail, "SECRETVALUE") {
		t.Fatalf("error %+v must name line 3 and hold no cell value", app)
	}
}

func TestBR24_ABrokenQuoteAnswers400WithoutTheContent(t *testing.T) {
	file := csvOf(headerLine(), `MDL,"SECRETVALUE,x`)

	_, err := parseImportFile(file, 500)

	app := wantAppError(t, err, http.StatusBadRequest, employee.CodeImportFileInvalid)
	if detail, _ := detailOf(t, app); strings.Contains(app.Message, "SECRETVALUE") || strings.Contains(detail, "SECRETVALUE") {
		t.Fatalf("error %+v holds a cell value", app)
	}
}

// AC149, BR68: a header, a comment line, a blank line, then two data rows: the data rows have the numbers 4 and 5.
func TestAC149_TheRowNumberIsTheSourceLine(t *testing.T) {
	file := csvOf(headerLine(), "#komentar", "", dataLine(1), dataLine(2))

	rows, err := parseImportFile(file, 500)

	if err != nil || len(rows) != 2 || rows[0].Number != 4 || rows[1].Number != 5 {
		t.Fatalf("rows = %+v, err %v; want the numbers 4 and 5", rows, err)
	}
}
