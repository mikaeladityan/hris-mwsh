package leave

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// These tests need the real test Postgres. QA r1 s1-F3 (L-AB6, BR17): the upload route refuses a file with a very large
// number and a real XLSX file that carries the name of a CSV, and writes no adjustment.

// xlsxBytes builds a minimal but real XLSX package: a zip with the parts of a workbook.
func xlsxBytes(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"[Content_Types].xml":  `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`,
		"xl/workbook.xml":      `<?xml version="1.0"?><workbook></workbook>`,
		"xl/worksheets/s1.xml": `<?xml version="1.0"?><worksheet><sheetData><row><c><v>EMPLOYEE_NUMBER</v></c></row></sheetData></worksheet>`,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func (e *routeEnv) adjustEntries() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// An XLSX file named .csv is refused as a whole with 400 IMPORT_FILE_INVALID. No run is stored and no entry is written.
func TestAdjustImportXLSXNamedCSV_AB6(t *testing.T) {
	e := newRouteEnv(t)
	token := e.importer(e.actor)
	runsBefore := e.history(token).Total
	entriesBefore := e.adjustEntries()
	linesBefore := e.activityLines()

	rec := e.upload(token, xlsxBytes(t), goodReason)

	wantStatus(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), "IMPORT_FILE_INVALID") {
		t.Fatalf("body = %s, want IMPORT_FILE_INVALID", rec.Body.String())
	}
	if got := e.history(token).Total; got != runsBefore {
		t.Fatalf("runs = %d, want the unchanged %d", got, runsBefore)
	}
	if got := e.adjustEntries(); got != entriesBefore {
		t.Fatalf("ADJUST entries = %d, want the unchanged %d", got, entriesBefore)
	}
	if got := e.activityLines(); got != linesBefore {
		t.Fatalf("activity lines = %d, want the unchanged %d", got, linesBefore)
	}
}

// A very large number is a row issue DAYS_INVALID. The row is not stored for execute, a valid row of the same file is,
// and the preview writes no adjustment.
func TestAdjustImportVeryLargeNumber_AB6(t *testing.T) {
	e := newRouteEnv(t)
	token := e.importer(e.actor)
	good, big := e.employee(), e.employee()
	entriesBefore := e.adjustEntries()

	rec := e.upload(token, "EMPLOYEE_NUMBER,DAYS\r\n"+e.numberOf(good)+",1\r\n"+e.numberOf(big)+",99999999999999999999999999\r\n", goodReason)

	wantStatus(t, rec, http.StatusCreated)
	var p contract.LeaveAdjustmentImportPreview
	strictData(t, rec, &p)
	if p.TotalRows != 2 || p.ValidRows != 1 || p.ErrorRows != 1 {
		t.Fatalf("preview counts = total %d, valid %d, invalid %d; want 2, 1, 1", p.TotalRows, p.ValidRows, p.ErrorRows)
	}
	if len(p.Issues) != 1 || p.Issues[0].RowNumber != 3 || p.Issues[0].Code != "DAYS_INVALID" {
		t.Fatalf("issues = %+v, want DAYS_INVALID on line 3", p.Issues)
	}
	if got := e.adjustEntries(); got != entriesBefore {
		t.Fatalf("ADJUST entries = %d, want the unchanged %d: a preview writes none", got, entriesBefore)
	}
}
