package csvimport

import (
	"errors"
	"io"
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
	if src.n > lim.MaxBytes+64<<10 {
		t.Fatalf("read %d bytes from the source", src.n)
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
