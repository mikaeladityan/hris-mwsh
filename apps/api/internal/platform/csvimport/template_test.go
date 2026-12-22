package csvimport

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

var templateHeaders = []string{"CODE", "NAME", "NOTE"}
var templateNotes = [][]string{
	{"# Fill one row per line. Delete the example rows."},
	{"# A1", "Alpha, with a comma", "a \"quoted\" note"},
}

// AC9
func TestWriteTemplateBytes(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTemplate(&buf, templateHeaders, templateNotes); err != nil {
		t.Fatalf("WriteTemplate: %v", err)
	}
	b := buf.Bytes()
	if !bytes.HasPrefix(b, []byte("\xEF\xBB\xBF")) {
		t.Fatal("template must start with a UTF-8 BOM")
	}
	body := string(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF")))
	if !strings.HasSuffix(body, "\r\n") {
		t.Fatal("template must end with CRLF")
	}
	if strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatal("a bare LF exists: every line end must be CRLF")
	}
	lines := strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n")
	if len(lines) != 3 || lines[0] != "CODE,NAME,NOTE" {
		t.Fatalf("lines = %q", lines)
	}
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "#") {
			t.Fatalf("every extra row must start with #: %q", l)
		}
	}
}

// BR9: an unedited template never imports its example.
func TestTemplateReadsBackWithNoDataRow(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTemplate(&buf, templateHeaders, templateNotes); err != nil {
		t.Fatalf("WriteTemplate: %v", err)
	}
	spec := Spec{Required: []string{"CODE", "NAME"}, Optional: []string{"NOTE"}}
	_, err := Read(bytes.NewReader(buf.Bytes()), spec, testLimits)
	fe := mustFileError(t, err, 400, CodeFileInvalid)
	if fe.Detail != "no data row" {
		t.Fatalf("detail = %q", fe.Detail)
	}

	// With one real row added, the file reads and the header is recognised through the BOM.
	buf.WriteString("X1,Real,\r\n")
	tbl, err := Read(bytes.NewReader(buf.Bytes()), spec, testLimits)
	if err != nil {
		t.Fatalf("Read after a real row: %v", err)
	}
	if len(tbl.Rows) != 1 || tbl.Rows[0].Cells[0] != "X1" || tbl.Rows[0].Number != 4 {
		t.Fatalf("rows = %+v", tbl.Rows)
	}
}

func TestWriteTemplateRefusesNoteWithoutHash(t *testing.T) {
	var buf bytes.Buffer
	err := WriteTemplate(&buf, templateHeaders, [][]string{{"A1", "Alpha"}})
	if err == nil {
		t.Fatal("a note row without # must fail")
	}
	if buf.Len() != 0 {
		t.Fatal("nothing may be written when the input is wrong")
	}
	if err := WriteTemplate(&buf, nil, nil); err == nil {
		t.Fatal("no headers must fail")
	}
	if err := WriteTemplate(&buf, templateHeaders, [][]string{{}}); err == nil {
		t.Fatal("an empty note row must fail")
	}
}

func TestServeTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := ServeTemplate(rec, "calendar-entries-template.csv", templateHeaders, templateNotes); err != nil {
		t.Fatalf("ServeTemplate: %v", err)
	}
	res := rec.Result()
	if res.StatusCode != 200 {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") || !strings.Contains(cd, "calendar-entries-template.csv") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("\xEF\xBB\xBF")) {
		t.Fatal("body must start with the BOM")
	}
}

func TestServeTemplateBadInputWritesNothing(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := ServeTemplate(rec, "t.csv", templateHeaders, [][]string{{"bad"}}); err == nil {
		t.Fatal("want error")
	}
	if rec.Body.Len() != 0 || rec.Header().Get("Content-Disposition") != "" {
		t.Fatal("nothing may be written on error")
	}
	if err := ServeTemplate(httptest.NewRecorder(), "", templateHeaders, nil); err == nil {
		t.Fatal("an empty filename must fail")
	}
}

func TestServeTemplateFilenameCannotInjectHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := ServeTemplate(rec, "a\"\r\nX-Evil: 1.csv", templateHeaders, nil); err == nil {
		// A sanitised name is acceptable, an injected header is not.
		if rec.Header().Get("X-Evil") != "" {
			t.Fatal("header injection through the filename")
		}
	}
}
