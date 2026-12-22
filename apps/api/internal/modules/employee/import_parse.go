package employee

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of the import file (api.md → Error cases).
const (
	CodeImportHeaderInvalid = "IMPORT_HEADER_INVALID"
	CodeImportFileInvalid   = "IMPORT_FILE_INVALID"
	CodeImportFileTooLarge  = "IMPORT_FILE_TOO_LARGE"
	CodeImportRowLimit      = "IMPORT_ROW_LIMIT"
)

// ImportRow is one data row of the file. Number is the position among the data rows, from 1: the header row, the
// comment rows, and the blank rows are not counted. Cells hold the raw text of the cell in the order of the column
// list (a column that the file lacks holds ""). The cell is not trimmed: the formula check reads the first
// character as it is (BR28).
type ImportRow struct {
	Number int
	Cells  []string
}

// Cell returns the raw text of a column of the row.
func (r ImportRow) Cell(index int) string { return r.Cells[index] }

// Value returns the raw text of a column of the row by its key.
func (r ImportRow) Value(key contract.EmployeeImportColumn) string {
	return r.Cells[importColumnAt(key)]
}

// openedImport is a file that passed the size and type checks, with its reader at the first data record.
type openedImport struct {
	reader *csv.Reader
	header []string
}

// openImportFile runs the checks that come before any row: the size, the type, the separator, and the header
// record. The separator is a comma or a semicolon, read from the header line (BR24).
func openImportFile(data []byte) (*openedImport, error) {
	if len(data) > ImportMaxFileBytes {
		return nil, httpx.PayloadTooLarge("Ukuran berkas melebihi 5 MiB", CodeImportFileTooLarge)
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil, invalidFile("Berkas harus berupa CSV teks UTF-8")
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.Comment = '#'
	reader.Comma = importSeparator(data)

	header, err := readImportHeader(reader)
	if err != nil {
		return nil, err
	}
	return &openedImport{reader: reader, header: header}, nil
}

// importSeparator reads the separator from the first line that is not a comment row: a semicolon when it holds more
// semicolons than commas, else a comma.
func importSeparator(data []byte) rune {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Count(line, ";") > strings.Count(line, ",") {
			return ';'
		}
		return ','
	}
	return ','
}

// DetectImportFormat names the format of a file by its header row (BR45): TALENTA when the header equals the 35
// Talenta headers in order (any case, edge spaces trimmed), else HRIS_TEMPLATE. It runs the checks that come before
// the header, so a file of the wrong type or size answers the same error as the parser.
func DetectImportFormat(data []byte) (contract.EmployeeImportSource, error) {
	op, err := openImportFile(data)
	if err != nil {
		return "", err
	}
	if isTalentaHeader(op.header) {
		return contract.TALENTA, nil
	}
	return contract.HRISTEMPLATE, nil
}

// ParseImportFile reads the bytes of an uploaded CSV file (BR24, BR26, BR45). The order of the checks is the order
// of api.md: the size, the type, the header, then the row cap, all before any row rule:
//
//   - over ImportMaxFileBytes: 413 IMPORT_FILE_TOO_LARGE;
//   - not UTF-8 text, a NUL byte, or a ZIP container such as XLSX: 400 IMPORT_FILE_INVALID;
//   - a header that is unknown, duplicated, or missing while required: 400 IMPORT_HEADER_INVALID, with the header
//     name in the details;
//   - more than maxRows data rows: 413 IMPORT_ROW_LIMIT (the read stops at the first row over the cap);
//   - a data row with another number of cells than the header, or no data row at all ("file kosong"): 400
//     IMPORT_FILE_INVALID.
//
// A UTF-8 byte-order mark is allowed. The separator is a comma or a semicolon. A record whose first cell starts with
// "#" is a comment row and is skipped, as is a record whose cells are all blank. A Talenta export (35 headers) is
// read into the same 27 cells: the financial columns and the other discard columns are thrown away at this point,
// so no later step can stage, log, or return them. A message never holds a cell value; only a header name appears,
// cut to a safe length. The function reads no database and holds no Settings value: the caller passes maxRows.
func ParseImportFile(data []byte, maxRows int) ([]ImportRow, error) {
	op, err := openImportFile(data)
	if err != nil {
		return nil, err
	}
	reader, header := op.reader, op.header
	var positions []int
	if isTalentaHeader(header) {
		positions = talentaPositions()
	} else if positions, err = mapImportHeader(header); err != nil {
		return nil, err
	}

	var rows []ImportRow
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalidFile("Berkas CSV tidak dapat dibaca")
		}
		if isCommentOrBlank(record) {
			continue
		}
		if len(rows) >= maxRows {
			return nil, httpx.PayloadTooLarge(fmt.Sprintf("Jumlah baris data melebihi batas %d", maxRows), CodeImportRowLimit)
		}
		if len(record) != len(header) {
			return nil, invalidFile(fmt.Sprintf("Baris data %d memiliki jumlah kolom yang tidak sesuai dengan header", len(rows)+1))
		}
		cells := make([]string, len(importColumns))
		for i, raw := range record {
			if positions[i] >= 0 {
				cells[positions[i]] = raw
			}
		}
		rows = append(rows, ImportRow{Number: len(rows) + 1, Cells: cells})
	}
	if len(rows) == 0 {
		return nil, invalidFile("File kosong: tidak ada baris data")
	}
	return rows, nil
}

func invalidFile(message string) *httpx.AppError {
	return httpx.BadRequest(message, CodeImportFileInvalid)
}

// readImportHeader returns the first record that is not a comment row.
func readImportHeader(reader *csv.Reader) ([]string, error) {
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil, invalidFile("File kosong: tidak ada baris header")
		}
		if err != nil {
			return nil, invalidFile("Berkas CSV tidak dapat dibaca")
		}
		if !isCommentOrBlank(record) {
			return record, nil
		}
	}
}

// mapImportHeader checks the header against the column list and returns, for each file position, the index of
// its column in the list (BR26). An unknown or a duplicate header is named first, in file order, then the first
// missing required header in list order. A header that is a column of the list but spelled in another case is
// unknown: the names are exact.
func mapImportHeader(header []string) ([]int, error) {
	positions := make([]int, len(header))
	seen := make([]bool, len(importColumns))
	for i, raw := range header {
		name := strings.TrimSpace(raw)
		index := importColumnIndex(name)
		switch {
		case index < 0, seen[index]:
			return nil, headerInvalid(name)
		}
		seen[index] = true
		positions[i] = index
	}
	for i, c := range importColumns {
		if c.Required && !seen[i] {
			return nil, headerInvalid(string(c.Key))
		}
	}
	return positions, nil
}

// headerInvalid is 400 IMPORT_HEADER_INVALID. The header name goes in the message and the details. The name comes
// from the file, so it is cut and stripped of control characters first.
func headerInvalid(name string) *httpx.AppError {
	name = safeHeaderName(name)
	e := httpx.BadRequest(fmt.Sprintf("Header tidak valid: %q", name), CodeImportHeaderInvalid)
	e.Details = map[string]string{"header": name}
	return e
}

func safeHeaderName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60])
	}
	return name
}

// isCommentOrBlank reports a record that is not data: its first cell starts with "#" (BR24), or every cell is blank.
func isCommentOrBlank(record []string) bool {
	if len(record) > 0 && strings.HasPrefix(record[0], "#") {
		return true
	}
	return !slices.ContainsFunc(record, func(cell string) bool { return strings.TrimSpace(cell) != "" })
}
