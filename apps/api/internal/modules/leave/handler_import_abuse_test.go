package leave

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// These tests need the real test Postgres. QA r1 s1-F3 (L-AB6, BR17): the upload route refuses a file with a very large
// number and a real XLSX file that carries the name of a CSV, and writes no adjustment.

// xlsxBytes builds a small but structurally valid XLSX package that a workbook reader opens (s1-F1): the content types
// with the workbook and worksheet overrides, the package relationship to the workbook, the workbook with one sheet, the
// workbook relationship to the sheet, and a sheet with the header row and one data row in inline strings.
func xlsxBytes(t *testing.T) string {
	t.Helper()
	const header = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	const relNS = `http://schemas.openxmlformats.org/package/2006/relationships`
	const docRel = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	cell := func(ref, text string) string {
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + text + `</t></is></c>`
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// A slice, not a map: the parts keep one order, so a failure repeats.
	for _, part := range []struct{ name, body string }{
		{"[Content_Types].xml", header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`</Types>`},
		{"_rels/.rels", header + `<Relationships xmlns="` + relNS + `">` +
			`<Relationship Id="rId1" Type="` + docRel + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", header + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + docRel + `">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", header + `<Relationships xmlns="` + relNS + `">` +
			`<Relationship Id="rId1" Type="` + docRel + `/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", header + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
			`<row r="1">` + cell("A1", "EMPLOYEE_NUMBER") + cell("B1", "DAYS") + `</row>` +
			`<row r="2">` + cell("A2", "E-1") + cell("B2", "1") + `</row>` +
			`</sheetData></worksheet>`},
	} {
		name, body := part.name, part.body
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

	// s1-F2: the rows stored for execute. Only the valid employee, with one day (2 half days), is there; the row with
	// the very large number is not.
	run, err := importrun.NewStore(e.pool).Get(context.Background(), e.pool,
		importrun.Scope{Module: importModule, ImportType: adjustImportType, OwnerAccountID: e.actor}, p.ImportId)
	if err != nil {
		t.Fatalf("stored run: %v", err)
	}
	var payload adjustImportPayload
	if err := json.Unmarshal(run.Payload, &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].EmployeeID != good || payload.Items[0].Units != 2 || payload.Items[0].Row != 2 {
		t.Fatalf("stored rows = %+v, want only employee %s with 2 half days on line 2", payload.Items, good)
	}
}
