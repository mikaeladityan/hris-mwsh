package csvimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// File-level error codes. The whole request fails; there is no row list. The codes equal
// the codes of the employee import design (docs/modules/import-platform/api.md §1).
const (
	CodeFileInvalid   = "IMPORT_FILE_INVALID"
	CodeHeaderInvalid = "IMPORT_HEADER_INVALID"
	CodeFileTooLarge  = "IMPORT_FILE_TOO_LARGE"
	CodeRowLimit      = "IMPORT_ROW_LIMIT"
)

// FileError is a refused file. Status is 400 or 413. Detail names the header or the limit,
// and never holds cell text. Line is the source line, or 0.
type FileError struct {
	Status int
	Code   string
	Detail string
	Line   int
}

func (e *FileError) Error() string {
	msg := fmt.Sprintf("csvimport: %s", e.Code)
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	if e.Line > 0 {
		msg += fmt.Sprintf(" (line %d)", e.Line)
	}
	return msg
}

func fileInvalid(detail string, line int) *FileError {
	return &FileError{Status: 400, Code: CodeFileInvalid, Detail: detail, Line: line}
}

func tooLarge(detail string, line int) *FileError {
	return &FileError{Status: 413, Code: CodeFileTooLarge, Detail: detail, Line: line}
}

// Read parses a CSV source. The order of the checks is: size, text type, format, header,
// row count (BR2). It strips a UTF-8 BOM, reads the separator from the header line (BR3),
// matches the header to the Spec (BR4), skips blank rows and `#` comment rows, checks the
// cell count of every row (BR5), and trims every cell (BR7). Row.Number is the source line (BR6).
//
// Read wraps src in a limit reader of MaxBytes+1, so a huge body never loads (AB4). An
// invalid Limits is a programmer error and returns a plain error. A refused file returns *FileError.
func Read(src io.Reader, spec Spec, lim Limits) (*Table, error) {
	if err := lim.Check(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, errNilSource
	}

	data, err := io.ReadAll(io.LimitReader(src, lim.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("csvimport: read source: %w", err)
	}
	if int64(len(data)) > lim.MaxBytes {
		return nil, tooLarge("file over the size limit", 0)
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil, fileInvalid("not a text file", 0)
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))

	sep := detectSeparator(data)
	// The csv reader allocates one field per separator before it returns a record. Count the separators first, so a
	// line of separators stops here and not after the allocation (AB4).
	if line, over := exceedsColumns(data, byte(sep)); over { //nolint:gosec // sep is a comma or a semicolon
		return nil, tooLarge("too many columns", line)
	}
	rd := csv.NewReader(bytes.NewReader(data))
	rd.Comma = sep
	rd.Comment = '#'
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true

	tbl := &Table{Separator: sep, signed: signedSet(spec)}
	headerSeen := false
	// A header error waits for the end of the file: a format error later in the file comes first (BR2). The reader
	// goes on only to find that error and keeps no row, so the memory stays bounded.
	var headerErr *FileError
	headerWidth := 0

	for {
		rec, err := rd.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				line := pe.StartLine
				if line == 0 {
					line = pe.Line
				}
				return nil, fileInvalid("cannot parse the file", line)
			}
			return nil, fmt.Errorf("csvimport: parse: %w", err)
		}
		line, _ := rd.FieldPos(0)

		if len(rec) > MaxColumns {
			return nil, tooLarge("too many columns", line)
		}
		for i := range rec {
			if len(rec[i]) > MaxCellBytes {
				return nil, tooLarge("cell over the size limit", line)
			}
			rec[i] = strings.TrimSpace(rec[i])
		}
		if skippable(rec) {
			continue
		}
		if headerErr != nil {
			// The header is wrong, but a row of another width is a format error and comes first (BR2, BR5).
			if len(rec) != headerWidth {
				return nil, fileInvalid("wrong number of cells", line)
			}
			continue
		}

		if !headerSeen {
			if spec.Choose != nil {
				// A copy: a Choose that edits its argument must not change the header that matchHeader reads.
				if chosen, ok := spec.Choose(append([]string(nil), rec...)); ok {
					spec = chosen
					tbl.signed = signedSet(spec)
				}
			}
			headers, herr := matchHeader(rec, spec)
			if herr != nil {
				herr.Line = line
				headerErr, headerWidth = herr, len(rec)
				continue
			}
			tbl.Headers = headers
			headerSeen = true
			continue
		}

		if len(rec) != len(tbl.Headers) {
			return nil, fileInvalid("wrong number of cells", line)
		}
		if len(tbl.Rows) >= lim.MaxRows {
			return nil, &FileError{Status: 413, Code: CodeRowLimit, Detail: "too many rows", Line: line}
		}
		tbl.Rows = append(tbl.Rows, Row{Number: line, Cells: rec})
	}

	if headerErr != nil {
		return nil, headerErr
	}
	if !headerSeen || len(tbl.Rows) == 0 {
		return nil, fileInvalid("no data row", 0)
	}
	return tbl, nil
}

// skippable is true for a blank row and for a `#` comment row (BR5).
func skippable(rec []string) bool {
	if len(rec) == 0 {
		return true
	}
	if strings.HasPrefix(rec[0], "#") {
		return true
	}
	for _, c := range rec {
		if c != "" {
			return false
		}
	}
	return true
}

// detectSeparator reads the separator from the first line that is not blank and not a
// comment, outside quotes. A line with neither, or with the same count of both, uses a comma (BR3).
func detectSeparator(data []byte) rune {
	i := 0
	for i < len(data) {
		i = skipSpace(data, i, false)
		if i >= len(data) {
			break
		}
		if data[i] == '\n' {
			i++
			continue
		}
		if data[i] == '#' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			continue
		}
		commas, semis := 0, 0
		// A record whose first cell is quoted and starts with `#` is a comment row, like Read treats it (BR5).
		comment := quotedComment(data[i:])
		inQuote := false
		for ; i < len(data); i++ {
			c := data[i]
			if c == '"' {
				inQuote = !inQuote
				continue
			}
			if inQuote {
				continue
			}
			if c == '\n' {
				break
			}
			switch c {
			case ',':
				commas++
			case ';':
				semis++
			}
		}
		if comment {
			continue
		}
		if semis > commas {
			return ';'
		}
		return ','
	}
	return ','
}

// quotedComment is true when the record at the start of b opens with a quoted cell whose text, after white space,
// starts with `#`.
func quotedComment(b []byte) bool {
	if len(b) == 0 || b[0] != '"' {
		return false
	}
	// Read trims the stored value with strings.TrimSpace, so every Unicode space counts, a newline included.
	j := skipSpace(b, 1, true)
	return j < len(b) && b[j] == '#'
}

// skipSpace returns the index of the first byte at or after i that is not Unicode white space (unicode.IsSpace, the
// rule of encoding/csv for TrimLeadingSpace and of strings.TrimSpace). A newline stops the skip unless withNewline is
// true: a newline ends a record, but inside a quoted cell it is a part of the value. b must be valid UTF-8.
func skipSpace(b []byte, i int, withNewline bool) int {
	for i < len(b) {
		if b[i] == '\n' && !withNewline {
			return i
		}
		r, size := utf8.DecodeRune(b[i:])
		if !unicode.IsSpace(r) {
			return i
		}
		i += size
	}
	return i
}

// exceedsColumns reports the line of the first record with more than MaxColumns fields. It follows the field rules of
// encoding/csv with TrimLeadingSpace: a quote opens a quoted field only at the start of a field (after spaces), a
// doubled quote is a literal quote, and a line that starts with `#` at a record start is a comment. It allocates nothing.
func exceedsColumns(data []byte, sep byte) (line int, over bool) {
	i, ln := 0, 1
	for i < len(data) {
		if data[i] == '#' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				i++
				ln++
			}
			continue
		}
		startLine, cols := ln, 1
	record:
		for i < len(data) {
			i = skipSpace(data, i, false) // encoding/csv skips every Unicode space before a field (TrimLeadingSpace)
			if i < len(data) && data[i] == '"' {
				i++
				for i < len(data) {
					if data[i] == '"' {
						if i+1 < len(data) && data[i+1] == '"' {
							i += 2
							continue
						}
						i++
						break
					}
					if data[i] == '\n' {
						ln++
					}
					i++
				}
			}
			for i < len(data) && data[i] != sep && data[i] != '\n' {
				i++
			}
			switch {
			case i >= len(data):
				break record
			case data[i] == sep:
				cols++
				if cols > MaxColumns {
					return startLine, true
				}
				i++
			default: // a newline ends the record
				i++
				ln++
				break record
			}
		}
	}
	return 0, false
}

func signedSet(spec Spec) map[string]bool {
	set := make(map[string]bool, len(spec.SignedColumns))
	for _, c := range spec.SignedColumns {
		set[strings.ToUpper(strings.TrimSpace(c))] = true
	}
	return set
}

// matchHeader maps each header cell to its canonical name and checks BR4.
func matchHeader(cells []string, spec Spec) ([]string, *FileError) {
	canon := make(map[string]string, len(spec.Required)+len(spec.Optional))
	for _, n := range spec.Required {
		canon[strings.ToUpper(strings.TrimSpace(n))] = n
	}
	for _, n := range spec.Optional {
		canon[strings.ToUpper(strings.TrimSpace(n))] = n
	}

	headers := make([]string, len(cells))
	seen := make(map[string]bool, len(cells))
	var bad []string
	for i, cell := range cells {
		key := strings.ToUpper(cell)
		name, known := canon[key]
		switch {
		case cell == "":
			bad = append(bad, "(empty header)")
			continue
		case !known && !spec.AllowUnknown:
			bad = append(bad, shortName(cell))
			continue
		case !known:
			name = cell
		}
		if seen[key] {
			bad = append(bad, "duplicate "+shortName(name))
			continue
		}
		seen[key] = true
		headers[i] = name
	}
	if len(bad) > 0 {
		return nil, &FileError{Status: 400, Code: CodeHeaderInvalid, Detail: joinNames(bad)}
	}

	var missing []string
	for _, n := range spec.Required {
		if !seen[strings.ToUpper(strings.TrimSpace(n))] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, &FileError{Status: 400, Code: CodeHeaderInvalid, Detail: "missing " + joinNames(missing)}
	}
	return headers, nil
}

const (
	maxDetailNames     = 10
	maxDetailNameRunes = 64
)

// shortName makes a header name that is safe to put in an error detail. The name comes from
// the file: it is cut to maxDetailNameRunes and loses its control characters (S22, S26).
func shortName(name string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if r := []rune(clean); len(r) > maxDetailNameRunes {
		clean = string(r[:maxDetailNameRunes]) + "..."
	}
	return clean
}

// joinNames lists at most maxDetailNames names, so a file of 100 bad headers gives a short detail.
func joinNames(names []string) string {
	if len(names) <= maxDetailNames {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:maxDetailNames], ", ") + fmt.Sprintf(", and %d more", len(names)-maxDetailNames)
}
