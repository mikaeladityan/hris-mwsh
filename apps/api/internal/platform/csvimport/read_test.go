package csvimport

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
)

var testSpec = Spec{
	Required: []string{"CODE", "NAME"},
	Optional: []string{"NOTE"},
}

var testLimits = Limits{MaxBytes: 64 << 10, MaxRows: 100}

// mustFileError checks that err is a *FileError with the status and the code.
func mustFileError(t *testing.T, err error, status int, code string) {
	t.Helper()
	_ = fileErrorOf(t, err, status, code)
}

// fileErrorOf is mustFileError that also returns the error, for a test that reads Detail or Line.
func fileErrorOf(t *testing.T, err error, status int, code string) *FileError {
	t.Helper()
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("want *FileError, got %T: %v", err, err)
	}
	if fe.Status != status || fe.Code != code {
		t.Fatalf("want %d %s, got %d %s (detail %q)", status, code, fe.Status, fe.Code, fe.Detail)
	}
	return fe
}

// AC1
func TestReadSeparatorAndBOM(t *testing.T) {
	src := "\uFEFFcode;name;note\r\nA1;Alpha;x\r\nB2;Beta;y\r\n"
	tbl, err := Read(strings.NewReader(src), testSpec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tbl.Separator != ';' {
		t.Fatalf("separator = %q", tbl.Separator)
	}
	if got := strings.Join(tbl.Headers, "|"); got != "CODE|NAME|NOTE" {
		t.Fatalf("headers = %s", got)
	}
	if len(tbl.Rows) != 2 || tbl.Rows[0].Cells[1] != "Alpha" || tbl.Rows[1].Cells[0] != "B2" {
		t.Fatalf("rows = %+v", tbl.Rows)
	}
	if tbl.Col("name") != 1 || tbl.Col("nope") != -1 {
		t.Fatalf("Col mismatch")
	}
}

func TestReadSeparatorDefaultsToComma(t *testing.T) {
	// One header column with neither separator, and a tie of both.
	tbl, err := Read(strings.NewReader("CODE,NAME;NOTE\nA,B;C\n"), Spec{Required: []string{"CODE", "NAME;NOTE"}}, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tbl.Separator != ',' {
		t.Fatalf("tie must use a comma, got %q", tbl.Separator)
	}
}

func TestReadSeparatorIgnoresQuotedSeparators(t *testing.T) {
	src := "CODE,\"NAME;;;\"\nA,B\n"
	tbl, err := Read(strings.NewReader(src), Spec{Required: []string{"CODE", "NAME;;;"}}, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tbl.Separator != ',' {
		t.Fatalf("separator = %q", tbl.Separator)
	}
}

// AC2
func TestReadRowLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("CODE,NAME\n")
	for i := 0; i < 101; i++ {
		b.WriteString("A,B\n")
	}
	_, err := Read(strings.NewReader(b.String()), testSpec, Limits{MaxBytes: 64 << 10, MaxRows: 100})
	mustFileError(t, err, 413, CodeRowLimit)

	var ok strings.Builder
	ok.WriteString("CODE,NAME\n")
	for i := 0; i < 100; i++ {
		ok.WriteString("A,B\n")
	}
	tbl, err := Read(strings.NewReader(ok.String()), testSpec, Limits{MaxBytes: 64 << 10, MaxRows: 100})
	if err != nil || len(tbl.Rows) != 100 {
		t.Fatalf("100 rows must pass: %v", err)
	}
}

func TestReadByteLimit(t *testing.T) {
	src := "CODE,NAME\nA,B\n"
	_, err := Read(strings.NewReader(src), testSpec, Limits{MaxBytes: int64(len(src)) - 1, MaxRows: 10})
	mustFileError(t, err, 413, CodeFileTooLarge)
	if _, err := Read(strings.NewReader(src), testSpec, Limits{MaxBytes: int64(len(src)), MaxRows: 10}); err != nil {
		t.Fatalf("exact size must pass: %v", err)
	}
}

// AB4: the reader never pulls more than MaxBytes+1 bytes from an endless source.
type countingReader struct{ n int64 }

func (c *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	c.n += int64(len(p))
	return len(p), nil
}

func TestReadStopsEndlessSource(t *testing.T) {
	src := &countingReader{}
	lim := Limits{MaxBytes: 1024, MaxRows: 10}
	_, err := Read(src, testSpec, lim)
	mustFileError(t, err, 413, CodeFileTooLarge)
	if src.n > lim.MaxBytes+1 {
		t.Fatalf("read %d bytes from the source", src.n)
	}
}

// BR3, BR5 (s2-F3): a comment row with a quoted first cell is skipped in the search for the header line too.
func TestReadQuotedCommentBeforeHeader(t *testing.T) {
	for name, src := range map[string]string{
		"quoted":         "\"# note\"\ncode;name\nA;B\n",
		"quoted, spaces": "\" # note\"\r\ncode;name\r\nA;B\r\n",
		"multi line":     "\"# note\nsecond line\"\ncode;name\nA;B\n",
		"after a blank":  "\n\"# note, with comma\"\ncode;name\nA;B\n",
		// r1 s0-F2: Read trims every Unicode space, so a no-break space before `#` is a comment too.
		"no-break space":       "\" \u00a0# note, comma\"\ncode;name\nA;B\n",
		"no-break space first": "\u00a0\"# note, comma\"\ncode;name\nA;B\n",
		"newline before the #": "\"\n# note, comma\"\ncode;name\nA;B\n",
	} {
		t.Run(name, func(t *testing.T) {
			tbl, err := Read(strings.NewReader(src), testSpec, testLimits)
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if len(tbl.Headers) != 2 || tbl.Separator != ';' || len(tbl.Rows) != 1 || tbl.Rows[0].Cells[1] != "B" {
				t.Fatalf("table = %+v", tbl)
			}
		})
	}
}

// BR5 (s2-F5, decision Q4): a record of only separators is skipped whatever its cell count; a record with data and a
// wrong cell count is still a 400 with its source line.
func TestReadSkipsEmptyRecordWithAnyCellCount(t *testing.T) {
	tbl, err := Read(strings.NewReader("CODE,NAME\n,\n,,,\nA,B\n"), testSpec, testLimits)
	if err != nil || len(tbl.Rows) != 1 || tbl.Rows[0].Number != 4 {
		t.Fatalf("table = %+v, err = %v", tbl, err)
	}
	_, err = Read(strings.NewReader("CODE,NAME\n,\nA\n"), testSpec, testLimits)
	if fe := fileErrorOf(t, err, 400, CodeFileInvalid); fe.Line != 3 {
		t.Fatalf("line = %d, want 3", fe.Line)
	}
}

// BR2 (s2-F6): the order is size, text type, format, header. A broken quote later in the file wins over a bad header.
func TestReadFormatErrorBeforeHeaderError(t *testing.T) {
	_, err := Read(strings.NewReader("wrong\n\"open"), testSpec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)

	// A bad header alone stays a header error, with its line.
	_, err = Read(strings.NewReader("#c\nwrong\nx\n"), testSpec, testLimits)
	fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
	if fe.Line != 2 {
		t.Fatalf("line = %d, want 2", fe.Line)
	}

	// r1 s0-F3: a row of another width is a format error (BR5) and comes before the header error (BR2).
	_, err = Read(strings.NewReader("wrong,header\nA\n"), testSpec, testLimits)
	fe = fileErrorOf(t, err, 400, CodeFileInvalid)
	if fe.Line != 2 {
		t.Fatalf("line = %d, want 2", fe.Line)
	}
	// A comment, a blank line, and an empty record never count as a row of the wrong width.
	_, err = Read(strings.NewReader("wrong,header\n#c\n\n,,,\nA,B\n"), testSpec, testLimits)
	mustFileError(t, err, 400, CodeHeaderInvalid)

	// A limit that comes before the header check still wins: too many cells in a row after a bad header.
	_, err = Read(strings.NewReader("wrong\n"+strings.Repeat("a", MaxCellBytes+1)+"\n"), testSpec, testLimits)
	mustFileError(t, err, 413, CodeFileTooLarge)
}

// AB4 (s2-F1): a line of separators must stop before the csv reader allocates one field per separator.
func TestReadWideRecord(t *testing.T) {
	const seps = 2 << 20
	lim := Limits{MaxBytes: 4 << 20, MaxRows: 10}
	for name, src := range map[string]string{
		"header line":  "CODE" + strings.Repeat(",", seps) + "\n",
		"data line":    "CODE,NAME\nA" + strings.Repeat(",", seps) + "\n",
		"quoted cells": strings.Repeat(`"a",`, seps/4) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := Read(strings.NewReader(src), Spec{AllowUnknown: true}, lim)
			runtime.ReadMemStats(&after)
			fe := fileErrorOf(t, err, 413, CodeFileTooLarge)
			if fe.Detail != "too many columns" {
				t.Fatalf("detail = %q", fe.Detail)
			}
			// The data copy is about 2 MiB plus the growth of ReadAll. One field per separator needs over 100 MiB.
			if grown := after.TotalAlloc - before.TotalAlloc; grown > 24<<20 {
				t.Fatalf("allocated %d MiB for a %d MiB input", grown>>20, len(src)>>20)
			}
		})
	}
}

// r1 s0-F1: encoding/csv skips every Unicode space before a field, so the quote after a no-break space still opens a
// quoted cell. The 100 commas inside it are text, not columns.
func TestReadColumnCountSkipsUnicodeSpaceBeforeQuote(t *testing.T) {
	cell := strings.Repeat(",", MaxColumns)
	for name, lead := range map[string]string{"no-break space": "\u00a0", "ideographic space": "\u3000", "ascii": " "} {
		t.Run(name, func(t *testing.T) {
			src := "CODE,NAME\nA," + lead + "\"" + cell + "\"\n"
			tbl, err := Read(strings.NewReader(src), testSpec, testLimits)
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if len(tbl.Rows) != 1 || tbl.Rows[0].Cells[1] != cell {
				t.Fatalf("rows = %+v", tbl.Rows)
			}
		})
	}
}

// r1 s3-F1 (BR2, BR5): an empty record is skipped whatever its cell count, as long as it keeps the 100 column limit.
func TestReadEmptyRecordKeepsTheColumnLimit(t *testing.T) {
	ok := "CODE,NAME\n" + strings.Repeat(",", MaxColumns-1) + "\nA,B\n" // 100 empty cells
	if tbl, err := Read(strings.NewReader(ok), testSpec, testLimits); err != nil || len(tbl.Rows) != 1 {
		t.Fatalf("100 empty cells: rows = %v, err = %v", tbl, err)
	}
	over := "CODE,NAME\n" + strings.Repeat(",", MaxColumns) + "\nA,B\n" // 101 empty cells
	_, err := Read(strings.NewReader(over), testSpec, testLimits)
	if fe := fileErrorOf(t, err, 413, CodeFileTooLarge); fe.Detail != "too many columns" || fe.Line != 2 {
		t.Fatalf("detail = %q, line = %d", fe.Detail, fe.Line)
	}
}

// A comment line and a quoted separator never count as columns.
func TestReadColumnCountIgnoresCommentsAndQuotes(t *testing.T) {
	src := "CODE,NAME\n#" + strings.Repeat(",", MaxColumns*2) + "\n\"" + strings.Repeat(",", MaxColumns*2) + "\",B\n"
	tbl, err := Read(strings.NewReader(src), testSpec, Limits{MaxBytes: 64 << 10, MaxRows: 10})
	if err != nil || len(tbl.Rows) != 1 {
		t.Fatalf("rows = %v, err = %v", tbl, err)
	}
}

// AB4: columns and cell size.
func TestReadColumnAndCellCeilings(t *testing.T) {
	cols := make([]string, MaxColumns+1)
	for i := range cols {
		cols[i] = "C" + strings.Repeat("x", i%7) + string(rune('A'+i%26)) + strings.Repeat("0", i/26)
	}
	wide := strings.Join(cols, ",") + "\n"
	_, err := Read(strings.NewReader(wide), Spec{AllowUnknown: true}, testLimits)
	mustFileError(t, err, 413, CodeFileTooLarge)

	big := "CODE,NAME\nA," + strings.Repeat("z", MaxCellBytes+1) + "\n"
	_, err = Read(strings.NewReader(big), testSpec, Limits{MaxBytes: 64 << 10, MaxRows: 10})
	mustFileError(t, err, 413, CodeFileTooLarge)

	okCell := "CODE,NAME\nA," + strings.Repeat("z", MaxCellBytes) + "\n"
	if _, err := Read(strings.NewReader(okCell), testSpec, Limits{MaxBytes: 64 << 10, MaxRows: 10}); err != nil {
		t.Fatalf("a cell of MaxCellBytes must pass: %v", err)
	}
}

// AB4, BR2: a file of 100 columns is read, and one of 101 columns answers 413. The counts are literals on purpose:
// the test fails when the constant MaxColumns moves.
func TestReadColumnCeilingAtTheEdge(t *testing.T) {
	fileOf := func(columns int) string {
		headers := make([]string, columns)
		cells := make([]string, columns)
		for i := range headers {
			headers[i] = fmt.Sprintf("H%d", i)
			cells[i] = "v"
		}
		return strings.Join(headers, ",") + "\n" + strings.Join(cells, ",") + "\n"
	}

	tbl, err := Read(strings.NewReader(fileOf(100)), Spec{AllowUnknown: true}, testLimits)
	if err != nil {
		t.Fatalf("a file of 100 columns must pass: %v", err)
	}
	if len(tbl.Headers) != 100 || len(tbl.Rows) != 1 {
		t.Fatalf("headers = %d, rows = %d, want 100 headers and 1 row", len(tbl.Headers), len(tbl.Rows))
	}

	_, err = Read(strings.NewReader(fileOf(101)), Spec{AllowUnknown: true}, testLimits)
	mustFileError(t, err, 413, CodeFileTooLarge)
}

// S22, S26: a header name comes from the file. The detail cuts it, drops control characters, and lists few names.
func TestReadHeaderDetailIsBounded(t *testing.T) {
	long := strings.Repeat("x", 4000)
	_, err := Read(strings.NewReader("CODE,NAME,"+long+",bad\x1b[31mname\n1,2,3,4\n"), testSpec, testLimits)
	fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
	if len(fe.Detail) > 200 || strings.ContainsRune(fe.Detail, 0x1b) {
		t.Fatalf("detail = %q (len %d)", fe.Detail, len(fe.Detail))
	}

	cols := make([]string, 40)
	for i := range cols {
		cols[i] = "H" + strings.Repeat("a", i)
	}
	_, err = Read(strings.NewReader(strings.Join(cols, ",")+"\n"+strings.Repeat("v,", 39)+"v\n"), testSpec, testLimits)
	fe = fileErrorOf(t, err, 400, CodeHeaderInvalid)
	if !strings.Contains(fe.Detail, "and 30 more") {
		t.Fatalf("detail = %q", fe.Detail)
	}
}

// AC4
func TestReadHeaderInvalid(t *testing.T) {
	t.Run("missing required", func(t *testing.T) {
		_, err := Read(strings.NewReader("CODE,NOTE\nA,B\n"), testSpec, testLimits)
		fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
		if !strings.Contains(fe.Detail, "NAME") {
			t.Fatalf("detail must name the header: %q", fe.Detail)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		_, err := Read(strings.NewReader("CODE,NAME,code\nA,B,C\n"), testSpec, testLimits)
		fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
		if !strings.Contains(strings.ToUpper(fe.Detail), "CODE") {
			t.Fatalf("detail = %q", fe.Detail)
		}
	})
	t.Run("unknown", func(t *testing.T) {
		_, err := Read(strings.NewReader("CODE,NAME,EXTRA\nA,B,C\n"), testSpec, testLimits)
		fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
		if !strings.Contains(fe.Detail, "EXTRA") {
			t.Fatalf("detail = %q", fe.Detail)
		}
	})
	t.Run("unknown allowed", func(t *testing.T) {
		spec := testSpec
		spec.AllowUnknown = true
		tbl, err := Read(strings.NewReader("CODE,NAME,EXTRA\nA,B,C\n"), spec, testLimits)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if tbl.Headers[2] != "EXTRA" {
			t.Fatalf("headers = %v", tbl.Headers)
		}
	})
	t.Run("header trimmed and case folded", func(t *testing.T) {
		tbl, err := Read(strings.NewReader("  code , Name\nA,B\n"), testSpec, testLimits)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if tbl.Headers[0] != "CODE" || tbl.Headers[1] != "NAME" {
			t.Fatalf("headers = %v", tbl.Headers)
		}
	})
}

// AC5, BR6
func TestReadKeepsSourceLineNumbers(t *testing.T) {
	src := "CODE,NAME\r\n" + // 1
		"# the example row\r\n" + // 2
		"A,B\r\n" + // 3
		"\r\n" + // 4 blank
		"   \r\n" + // 5 blank
		"#another,comment\r\n" + // 6
		"C,D\r\n" // 7
	tbl, err := Read(strings.NewReader(src), testSpec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(tbl.Rows) != 2 || tbl.Rows[0].Number != 3 || tbl.Rows[1].Number != 7 {
		t.Fatalf("rows = %+v", tbl.Rows)
	}
}

func TestReadSkipsCommentRowAfterTrim(t *testing.T) {
	tbl, err := Read(strings.NewReader("CODE,NAME\n  # note,x\nA,B\n"), testSpec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(tbl.Rows) != 1 || tbl.Rows[0].Number != 3 {
		t.Fatalf("rows = %+v", tbl.Rows)
	}
}

// AC6
func TestReadWrongCellCount(t *testing.T) {
	_, err := Read(strings.NewReader("CODE,NAME\nA,B\nC\n"), testSpec, testLimits)
	fe := fileErrorOf(t, err, 400, CodeFileInvalid)
	if fe.Line != 3 {
		t.Fatalf("line = %d", fe.Line)
	}
	_, err = Read(strings.NewReader("CODE,NAME\nA,B,C\n"), testSpec, testLimits)
	fe = fileErrorOf(t, err, 400, CodeFileInvalid)
	if fe.Line != 2 {
		t.Fatalf("line = %d", fe.Line)
	}
}

func TestReadParseError(t *testing.T) {
	_, err := Read(strings.NewReader("CODE,NAME\nA,\"B\nC,D\n"), testSpec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)
	_, err = Read(strings.NewReader("CODE,NAME\nA,B\"x\n"), testSpec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)
}

func TestReadNoDataRow(t *testing.T) {
	for name, src := range map[string]string{
		"empty":        "",
		"header only":  "CODE,NAME\n",
		"only comment": "CODE,NAME\n# x,y\n",
		"only blanks":  "CODE,NAME\n\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Read(strings.NewReader(src), testSpec, testLimits)
			mustFileError(t, err, 400, CodeFileInvalid)
		})
	}
}

// AB5
func TestReadBinaryFile(t *testing.T) {
	zip := "PK\x03\x04\x00\x00CODE,NAME\nA,B\n"
	_, err := Read(strings.NewReader(zip), testSpec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)

	_, err = Read(strings.NewReader("CODE,NAME\nA,\xff\xfe\n"), testSpec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)
}

// AC24, first half: the reader stores trimmed cells.
func TestReadTrimsCells(t *testing.T) {
	src := "CODE,NAME\n  =1+1,\t=1+1\n\u00a0x\u00a0, y \r\n"
	tbl, err := Read(strings.NewReader(src), testSpec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tbl.Rows[0].Cells[0] != "=1+1" || tbl.Rows[0].Cells[1] != "=1+1" {
		t.Fatalf("cells = %q", tbl.Rows[0].Cells)
	}
	if tbl.Rows[1].Cells[0] != "x" || tbl.Rows[1].Cells[1] != "y" {
		t.Fatalf("cells = %q", tbl.Rows[1].Cells)
	}
}

func TestReadRejectsInvalidLimits(t *testing.T) {
	_, err := Read(strings.NewReader("CODE,NAME\nA,B\n"), testSpec, Limits{})
	if err == nil {
		t.Fatal("zero limits must fail")
	}
	var fe *FileError
	if errors.As(err, &fe) {
		t.Fatalf("a limit error is a programmer error, not a FileError: %v", err)
	}
}

func TestReadSourceError(t *testing.T) {
	boom := errors.New("boom")
	_, err := Read(io.MultiReader(strings.NewReader("CODE,NAME\n"), errReader{boom}), testSpec, testLimits)
	if err == nil {
		t.Fatal("want error")
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// chooseFirst has no signed column. chooseSecond has one: PHONE. Choose picks chooseSecond for the header `a,b`.
var (
	chooseFirst  = Spec{Required: []string{"CODE", "NAME"}}
	chooseSecond = Spec{Required: []string{"A", "B"}, SignedColumns: []string{"B"}}
)

// AC152 (BR69, import-platform AC32): Choose returns true, so Read matches the header and reads the rows with the
// second spec, and the SignedColumns of the second spec apply to its rows, not those of the first spec. Choose gets
// the trimmed header cells and runs once, however many data rows follow.
func TestReadChooseTrueUsesTheChosenSpec(t *testing.T) {
	calls := 0
	var got []string
	spec := chooseFirst
	spec.SignedColumns = []string{"NAME"} // the first spec signs NAME; the chosen spec signs B only
	spec.Choose = func(header []string) (Spec, bool) {
		calls++
		got = append([]string(nil), header...)
		if len(header) == 2 && header[0] == "a" && header[1] == "b" {
			return chooseSecond, true
		}
		return Spec{}, false
	}
	src := "\uFEFF  a , b  \r\n1,+62812\r\n2,-5\r\n3,=1+1\r\n"
	tbl, err := Read(strings.NewReader(src), spec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if calls != 1 || strings.Join(got, "|") != "a|b" {
		t.Fatalf("Choose ran %d times with %q, want once with the trimmed cells a|b", calls, got)
	}
	if strings.Join(tbl.Headers, "|") != "A|B" || len(tbl.Rows) != 3 {
		t.Fatalf("headers %v, %d rows, want A|B and 3 rows of the second spec", tbl.Headers, len(tbl.Rows))
	}
	issues := NewIssues(20)
	for _, row := range tbl.Rows {
		CheckRow(tbl, row, issues)
	}
	// Signed column B of the second spec: +62812 and -5 pass; =1+1 stays a formula. Column A is not signed.
	items := issues.Items()
	if len(items) != 1 || items[0].Row != 4 || items[0].Column != "B" {
		t.Fatalf("issues = %+v, want one FORMULA_CHARACTER on B at line 4", items)
	}
}

// AC152: the SignedColumns of the first spec do not carry over to the chosen spec.
func TestReadChooseTrueDropsTheSignedColumnsOfTheFirstSpec(t *testing.T) {
	first := Spec{Required: []string{"A", "B"}, SignedColumns: []string{"B"}}
	second := Spec{Required: []string{"A", "B"}} // no signed column
	first.Choose = func([]string) (Spec, bool) { return second, true }
	tbl, err := Read(strings.NewReader("a,b\n1,+62812\n"), first, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	issues := NewIssues(10)
	CheckRow(tbl, tbl.Rows[0], issues)
	items := issues.Items()
	if issues.Total() != 1 || len(items) != 1 || items[0].Code != CodeFormulaCharacter || items[0].Column != "B" || items[0].Row != 2 {
		t.Fatalf("issues = %+v, want one FORMULA_CHARACTER on B: the chosen spec has no signed column", items)
	}
}

// AC152: a value `+62812` in a column that the chosen spec does not sign is a formula; the same value in the signed
// column of the chosen spec passes.
func TestReadChooseTrueFlagsAPlusValueInAnUnsignedColumn(t *testing.T) {
	spec := chooseFirst
	spec.SignedColumns = []string{"NAME"} // would sign A if it carried over: it must not
	spec.Choose = func([]string) (Spec, bool) { return chooseSecond, true }
	tbl, err := Read(strings.NewReader("a,b\n+62812,+62812\n"), spec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	issues := NewIssues(10)
	CheckRow(tbl, tbl.Rows[0], issues)
	items := issues.Items()
	if len(items) != 1 || items[0].Code != CodeFormulaCharacter || items[0].Column != "A" || items[0].Row != 2 {
		t.Fatalf("issues = %+v, want one FORMULA_CHARACTER on column A (unsigned), none on B (signed)", items)
	}
}

// AC152: Choose returns false, so the first spec applies. A refused header names the first spec.
func TestReadChooseFalseKeepsTheFirstSpec(t *testing.T) {
	calls := 0
	spec := chooseFirst
	spec.Choose = func([]string) (Spec, bool) { calls++; return chooseSecond, false }
	tbl, err := Read(strings.NewReader("code,name\nA1,Alpha\nB2,Beta\n"), spec, testLimits)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if calls != 1 || strings.Join(tbl.Headers, "|") != "CODE|NAME" || len(tbl.Rows) != 2 {
		t.Fatalf("calls %d, headers %v, rows %d, want 1, CODE|NAME, 2", calls, tbl.Headers, len(tbl.Rows))
	}
	_, err = Read(strings.NewReader("a,b\n1,2\n"), spec, testLimits)
	fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
	if !strings.Contains(fe.Detail, "a") || fe.Line != 1 {
		t.Fatalf("detail %q line %d, want the first spec to refuse the header at line 1", fe.Detail, fe.Line)
	}
}

// AC152: a Spec without Choose reads as before.
func TestReadWithoutChooseReadsAsBefore(t *testing.T) {
	tbl, err := Read(strings.NewReader("code,name\nA1,Alpha\n"), chooseFirst, testLimits)
	if err != nil || strings.Join(tbl.Headers, "|") != "CODE|NAME" || len(tbl.Rows) != 1 {
		t.Fatalf("table %+v, err %v", tbl, err)
	}
}

// AC152, AB40: the header of the chosen spec is refused at its own line, with the name cut to 64 runes and without
// control characters. A comment line and a blank line before the header count in the line number.
func TestReadChooseRefusedHeaderNamesLineAndCutsName(t *testing.T) {
	spec := chooseFirst
	spec.Choose = func([]string) (Spec, bool) { return chooseSecond, true }
	// 100 multibyte runes (2 bytes each): a cut by bytes would give 32 runes, a missing cut would give 100.
	long := strings.Repeat("é", 100)
	src := "# note\r\n\r\na,\u0007" + long + "\r\n1,2\r\n"
	_, err := Read(strings.NewReader(src), spec, testLimits)
	fe := fileErrorOf(t, err, 400, CodeHeaderInvalid)
	if fe.Line != 3 {
		t.Fatalf("line = %d, want 3", fe.Line)
	}
	if want := strings.Repeat("é", 64) + "..."; fe.Detail != want {
		t.Fatalf("detail %q, want exactly 64 runes then the cut mark, without the control character", fe.Detail)
	}
}

// AC152: Choose is not called for a file that has no header line.
func TestReadChooseNotCalledWithoutHeader(t *testing.T) {
	calls := 0
	spec := chooseFirst
	spec.Choose = func([]string) (Spec, bool) { calls++; return chooseSecond, true }
	_, err := Read(strings.NewReader("# only a comment\r\n\r\n"), spec, testLimits)
	mustFileError(t, err, 400, CodeFileInvalid)
	if calls != 0 {
		t.Fatalf("Choose ran %d times, want 0", calls)
	}
}
