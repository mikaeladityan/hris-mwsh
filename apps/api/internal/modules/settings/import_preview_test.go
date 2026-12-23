package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// importFixture is one preview test: the service, the actor with its context, and the row cap.
type importFixture struct {
	*env
	svc   *settings.Service
	actor actor
	ctx   context.Context
}

// newImportFixture seeds the row cap (BR43) and gives an actor with the manage key and the all-companies key.
func newImportFixture(t *testing.T, perms ...string) importFixture {
	t.Helper()
	e := newEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = 'settings_master_data_import'`)
	mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('master_data.import.max_rows', 'settings', 'Row cap', 'integer', '{"type":"integer","minimum":1,"maximum":5000}'::jsonb,
		        ARRAY['global']::settings_scope_level[], now()) ON CONFLICT (key) DO NOTHING`)
	f := importFixture{env: e, svc: settings.NewService(e.pool, e.deps.Logger, time.Now, "", e.deps.Jobs)}
	f.setMaxRows(1000)
	if len(perms) == 0 {
		perms = []string{rbac.MasterDataManage, rbac.CompanyAccessAll}
	}
	f.actor = e.staff(perms...)
	f.ctx = auth.WithUser(context.Background(), auth.User{ID: f.actor.ID, Email: f.actor.Email, Perms: perms})
	return f
}

func (f importFixture) setMaxRows(n int) {
	f.t.Helper()
	mustExec(f.t, f.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'master_data.import.max_rows'`)
	mustExec(f.t, f.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('master_data.import.max_rows', 'global', $1::jsonb, '2026-01-01', now())`, fmt.Sprint(n))
}

// asActor is the context of another account with the given keys.
func (f importFixture) asActor(a actor, perms ...string) context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: a.ID, Email: a.Email, Perms: perms})
}

// uploadRequest is a multipart POST with one file field.
func uploadRequest(t *testing.T, name, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

// previewAs does what the handler of T10 does: ask the service for the rules, read the upload with the platform
// reader, map a file error to its AppError, then give the table to the service.
func (f importFixture) previewAs(ctx context.Context, list, csv string) (contract.ResponseSettingsImportPreview, error) {
	f.t.Helper()
	spec, limits, err := f.svc.ImportUploadRules(ctx, list)
	if err != nil {
		return contract.ResponseSettingsImportPreview{}, err
	}
	table, _, err := csvimport.ReadUpload(uploadRequest(f.t, "import.csv", csv), spec, limits, csvimport.UploadOptions{})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return contract.ResponseSettingsImportPreview{}, fe.AppError()
		}
		return contract.ResponseSettingsImportPreview{}, err
	}
	return f.svc.PreviewImport(ctx, list, table)
}

func (f importFixture) preview(list, csv string) (contract.ResponseSettingsImportPreview, error) {
	f.t.Helper()
	return f.previewAs(f.ctx, list, csv)
}

func (f importFixture) mustPreview(list, csv string) contract.ResponseSettingsImportPreview {
	f.t.Helper()
	got, err := f.preview(list, csv)
	if err != nil {
		f.t.Fatalf("preview %s: %v", list, err)
	}
	return got
}

func appErr(t *testing.T, err error, status int, code string) *httpx.AppError {
	t.Helper()
	var ae *httpx.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v, want an *httpx.AppError", err)
	}
	if ae.Status != status || (code != "" && ae.Code != code) {
		t.Fatalf("error = %d %q, want %d %q", ae.Status, ae.Code, status, code)
	}
	return ae
}

// issueOf returns the first issue of a row and a column ("" matches any column).
func issueOf(p contract.ResponseSettingsImportPreview, row int, column string) *contract.ImportRowIssue {
	for i := range p.Issues {
		it := p.Issues[i]
		if it.RowNumber == row && (column == "" || (it.Column != nil && *it.Column == column)) {
			return &p.Issues[i]
		}
	}
	return nil
}

func countRuns(t *testing.T, f importFixture) int {
	t.Helper()
	return queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`)
}

// AC63 (BR44): the template of each list has the header row in the documented order, a #CONTOH row, a byte-order
// mark, CRLF, and writes no activity line. One case per list for the column order (T8).
func TestImportTemplateHasTheDocumentedHeaderPerList(t *testing.T) { // AC63
	f := newImportFixture(t)
	headers := map[string]string{
		"companies":             "code,legal_name",
		"locations":             "company_code,code,name,location_type_code,time_zone",
		"location-types":        "code,name,sort_order",
		"employee-types":        "code,name,sort_order",
		"work-arrangements":     "code,name,sort_order",
		"assignment-types":      "code,name,sort_order",
		"status-change-reasons": "code,name,sort_order",
	}
	for list, want := range headers {
		rec := httptest.NewRecorder()

		tpl, err := f.svc.ImportTemplate(f.ctx, list)
		if err != nil {
			t.Fatalf("%s: %v", list, err)
		}
		if err := csvimport.ServeTemplate(rec, tpl.Filename, tpl.Headers, tpl.Notes); err != nil {
			t.Fatalf("%s: %v", list, err)
		}

		body := rec.Body.String()
		if !strings.HasPrefix(body, "\uFEFF"+want+"\r\n#CONTOH") {
			t.Errorf("%s: template = %q, want BOM, header %q, CRLF, then #CONTOH", list, body, want)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
			t.Errorf("%s: content type = %q", list, ct)
		}
	}
	if n := len(f.activityLog()); n != 0 {
		t.Fatalf("activity lines = %d, want 0 (BR44)", n)
	}
}

func TestImportTemplateOfAnUnknownListAnswers404AndCompaniesNeedTheAllKey(t *testing.T) {
	f := newImportFixture(t)
	_, err := f.svc.ImportTemplate(f.ctx, "divisions")
	_ = appErr(t, err, http.StatusNotFound, "")

	manager := f.staff(rbac.MasterDataManage)
	ctx := f.asActor(manager, rbac.MasterDataManage)
	_, err = f.svc.ImportTemplate(ctx, "companies")
	_ = appErr(t, err, http.StatusForbidden, "")
	if _, err := f.svc.ImportTemplate(ctx, "locations"); err != nil {
		t.Fatalf("locations template with the manage key: %v", err)
	}
}

// AC64 (BR43): over the row cap answers 413 and no preview exists; a file of exactly the cap is accepted.
func TestImportPreviewRefusesAFileOverTheRowCap(t *testing.T) { // AC64
	f := newImportFixture(t)
	f.setMaxRows(3)
	rows := func(n int) string {
		var b strings.Builder
		b.WriteString("code,name\r\n")
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "C%d,Name %d\r\n", i, i)
		}
		return b.String()
	}

	_, err := f.preview("employee-types", rows(4))

	_ = appErr(t, err, http.StatusRequestEntityTooLarge, "IMPORT_ROW_LIMIT")
	if n := countRuns(t, f); n != 0 {
		t.Fatalf("runs = %d, want 0 after a 413", n)
	}
	if got := f.mustPreview("employee-types", rows(3)); got.TotalRows != 3 || got.ValidRows != 3 {
		t.Fatalf("a file of exactly the cap: total %d valid %d, want 3 and 3", got.TotalRows, got.ValidRows)
	}
}

// AC76 (BR41, AB13): a header that the list does not know (active) or a missing required header answers 400.
func TestImportPreviewRefusesAnUnknownOrMissingHeader(t *testing.T) { // AC76
	f := newImportFixture(t)

	_, err := f.preview("companies", "code,legal_name,active\r\nT01,Test Co,true\r\n")
	ae := appErr(t, err, http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	if d, _ := ae.Details.(map[string]any); d == nil || !strings.Contains(fmt.Sprint(d["detail"]), "active") {
		t.Fatalf("details = %v, want the header name active", ae.Details)
	}

	_, err = f.preview("companies", "code\r\nT01\r\n")
	_ = appErr(t, err, http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	if n := countRuns(t, f); n != 0 {
		t.Fatalf("runs = %d, want 0", n)
	}
}

// AC73 (BR50, BR51): 2 valid rows and 1 row error. The preview writes no master data row, stores one previewed
// run, and its payload holds the valid rows only.
func TestImportPreviewCountsValidAndErrorRowsAndStoresOnlyTheValidOnes(t *testing.T) { // AC73
	f := newImportFixture(t)

	got := f.mustPreview("companies", "code,legal_name\r\nT01,First Co\r\nT02,Second Co\r\nbad code,Third Co\r\n")

	if got.TotalRows != 3 || got.ValidRows != 2 || got.ErrorRows != 1 || got.WarningRows != 0 {
		t.Fatalf("counts = total %d valid %d error %d warning %d, want 3, 2, 1, 0", got.TotalRows, got.ValidRows, got.ErrorRows, got.WarningRows)
	}
	if got.Actions.Create != 2 || got.Actions.Update != 0 || got.Actions.Skip != 0 {
		t.Fatalf("actions = %+v, want create 2", got.Actions)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM companies`); n != 0 {
		t.Fatalf("companies = %d, want 0: the preview writes no master data row (BR50)", n)
	}
	var state, owner, module, importType string
	var total int
	var payload []byte
	err := f.pool.QueryRow(context.Background(),
		`SELECT state, owner_account_id, module, import_type, total_rows, payload FROM import_runs WHERE id = $1::uuid`, got.ImportId).
		Scan(&state, &owner, &module, &importType, &total, &payload)
	if err != nil {
		t.Fatal(err)
	}
	if state != "previewed" || owner != f.actor.ID || module != "settings" || importType != "companies" || total != 2 {
		t.Fatalf("run = %s %s %s %s total %d", state, owner, module, importType, total)
	}
	var rows []map[string]any
	if err := json.Unmarshal(payload, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("payload = %s (%v), want 2 valid rows", payload, err)
	}
	if bytes.Contains(payload, []byte("bad code")) {
		t.Fatalf("payload holds the invalid row: %s", payload)
	}
}

// AC70 (BR50): a key twice in the file makes the second row an error that names the first.
func TestImportPreviewMakesTheSecondRowOfADuplicateKeyAnError(t *testing.T) { // AC70
	f := newImportFixture(t)
	x := f.company("TX", "Company X", true)
	f.item("location_type", "HQ", "Head office", true)
	_ = x

	got := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TX,JKT,Jakarta,HQ,Asia/Jakarta\r\n"+
		"TX,BDG,Bandung,HQ,Asia/Jakarta\r\n"+
		"TX,SBY,Surabaya,HQ,Asia/Jakarta\r\n"+
		"TX,MDN,Medan,HQ,Asia/Jakarta\r\n"+
		"TX,JKT,Jakarta again,HQ,Asia/Jakarta\r\n")

	if issueOf(got, 2, "") != nil {
		t.Fatalf("row 2 has an issue: %+v", got.Issues)
	}
	dup := issueOf(got, 6, "code")
	if dup == nil || dup.Code != "DUPLICATE_KEY" || dup.Severity != contract.ImportIssueSeverity("ERROR") || dup.Params == nil || (*dup.Params)["first_row"] != "2" {
		t.Fatalf("row 6 issue = %+v, want DUPLICATE_KEY naming row 2", dup)
	}
	if got.ValidRows != 4 || got.ErrorRows != 1 {
		t.Fatalf("valid %d error %d, want 4 and 1", got.ValidRows, got.ErrorRows)
	}
}

// AC68 (BR48, AB14): a company outside the scope gives the same row error as an unknown company code.
func TestImportPreviewGivesTheSameErrorForAForeignAndAnUnknownCompany(t *testing.T) { // AC68
	f := newImportFixture(t, rbac.MasterDataManage)
	x := f.company("TX", "Company X", true)
	f.company("TY", "Company Y", true)
	f.item("location_type", "HQ", "Head office", true)
	f.grantCompanies(f.actor.ID, x)

	got := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TY,JKT,Jakarta,HQ,Asia/Jakarta\r\n"+
		"TZ,JKT,Jakarta,HQ,Asia/Jakarta\r\n"+
		"TX,JKT,Jakarta,HQ,Asia/Jakarta\r\n")

	foreign, unknown := issueOf(got, 2, "company_code"), issueOf(got, 3, "company_code")
	if foreign == nil || unknown == nil || foreign.Code != unknown.Code || foreign.Code != "REFERENCE_NOT_FOUND" {
		t.Fatalf("issues = %+v and %+v, want the same REFERENCE_NOT_FOUND (S05)", foreign, unknown)
	}
	if got.ValidRows != 1 {
		t.Fatalf("valid = %d, want only the row of company X", got.ValidRows)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM locations`); n != 0 {
		t.Fatalf("locations = %d, want 0", n)
	}
}

// AC69 (BR48): an inactive or unknown location type is a row error.
func TestImportPreviewRefusesAnInactiveLocationType(t *testing.T) { // AC69
	f := newImportFixture(t)
	f.company("TX", "Company X", true)
	f.item("location_type", "HQ", "Head office", false)

	got := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\nTX,JKT,Jakarta,HQ,Asia/Jakarta\r\n")

	if it := issueOf(got, 2, "location_type_code"); it == nil || it.Code != "REFERENCE_NOT_FOUND" {
		t.Fatalf("issue = %+v, want REFERENCE_NOT_FOUND on location_type_code", it)
	}
	if got.ValidRows != 0 {
		t.Fatalf("valid = %d, want 0", got.ValidRows)
	}
}

// AC71 (BR49): the rules of the manual form: a zone that the IANA database does not know, a zone of a wrong shape,
// and a lower-case code are row errors. An empty required cell is a row error too.
func TestImportPreviewFollowsTheManualRulesOfALocation(t *testing.T) { // AC71
	f := newImportFixture(t)
	f.company("TX", "Company X", true)
	f.item("location_type", "HQ", "Head office", true)

	got := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TX,JK1,Jakarta,HQ,Mars/Base\r\n"+
		"TX,jk2,Jakarta,HQ,Asia/Jakarta\r\n"+
		"TX,JK3,Jakarta,HQ,Jakarta\r\n"+
		"TX,JK4,,HQ,Asia/Jakarta\r\n"+
		"TX,JK5,Jakarta,HQ,Asia/Jakarta\r\n")

	for row, column := range map[int]string{2: "time_zone", 3: "code", 4: "time_zone", 5: "name"} {
		if it := issueOf(got, row, column); it == nil || it.Severity != contract.ImportIssueSeverity("ERROR") {
			t.Errorf("row %d: no error on %s in %+v", row, column, got.Issues)
		}
	}
	if got.ValidRows != 1 || got.ErrorRows != 4 {
		t.Fatalf("valid %d error %d, want 1 and 4", got.ValidRows, got.ErrorRows)
	}
}

// AC82 (BR56): a cell that starts with = or + or - is a row error; a name that starts with - too.
func TestImportPreviewRefusesAFormulaCell(t *testing.T) { // AC82
	f := newImportFixture(t)

	got := f.mustPreview("employee-types", "code,name,sort_order\r\nA1,=cmd(),1\r\nA2,-Minus,2\r\nA3,+Plus,3\r\nA4,@x,4\r\nA5,Fine,5\r\n")

	for row := 2; row <= 5; row++ {
		if it := issueOf(got, row, "name"); it == nil || it.Code != "FORMULA_CHARACTER" {
			t.Errorf("row %d: issue = %+v, want FORMULA_CHARACTER", row, it)
		}
	}
	if got.ValidRows != 1 || got.ErrorRows != 4 {
		t.Fatalf("valid %d error %d, want 1 and 4", got.ValidRows, got.ErrorRows)
	}
}

// AC85 (BR50): a key that exists is a KEY_EXISTS warning that counts as valid. 45 issues are kept in full; 450 issues
// keep the first 200 and the exact total.
func TestImportPreviewCountsAWarningAsValidAndKeepsTheFirst200Issues(t *testing.T) { // AC85
	f := newImportFixture(t)
	f.item("work_arrangement", "WFO", "Work from office", true)

	warn := f.mustPreview("work-arrangements", "code,name,sort_order\r\nWFO,Office,1\r\nWFH,Home,2\r\n")

	it := issueOf(warn, 2, "code")
	if it == nil || it.Code != "KEY_EXISTS" || it.Severity != contract.ImportIssueSeverity("WARNING") {
		t.Fatalf("issue = %+v, want a KEY_EXISTS warning", it)
	}
	if warn.ValidRows != 2 || warn.WarningRows != 1 || warn.ErrorRows != 0 {
		t.Fatalf("valid %d warning %d error %d, want 2, 1, 0", warn.ValidRows, warn.WarningRows, warn.ErrorRows)
	}
	if warn.Actions.Create != 1 || warn.Actions.Update != 1 || warn.Actions.Skip != 1 {
		t.Fatalf("actions = %+v, want create 1, update 1 (mode update), skip 1 (mode skip)", warn.Actions)
	}

	bad := func(n int) string {
		var b strings.Builder
		b.WriteString("code,name,sort_order\r\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "lower%d,Name,1\r\n", i)
		}
		return b.String()
	}
	for _, c := range []struct{ rows, kept int }{{45, 45}, {450, 200}} {
		got := f.mustPreview("employee-types", bad(c.rows))

		if got.IssuesTotal != c.rows || len(got.Issues) != c.kept || got.ErrorRows != c.rows {
			t.Fatalf("%d issues: total %d kept %d error rows %d, want %d, %d, %d",
				c.rows, got.IssuesTotal, len(got.Issues), got.ErrorRows, c.rows, c.kept, c.rows)
		}
	}
}

// BR48, BR49: a reference list row checks the code, the name, and the order like CreateReferenceItem.
func TestImportPreviewChecksTheSortOrderOfAReferenceItem(t *testing.T) {
	f := newImportFixture(t)

	got := f.mustPreview("status-change-reasons", "code,name,sort_order\r\nR1,Resign,\r\nR2,Fired,10000\r\nR3,Moved,abc\r\nR4,Retired,0\r\n")

	if issueOf(got, 2, "") != nil || issueOf(got, 5, "") != nil {
		t.Fatalf("an empty order or 0 must be valid: %+v", got.Issues)
	}
	for _, row := range []int{3, 4} {
		if it := issueOf(got, row, "sort_order"); it == nil || it.Severity != contract.ImportIssueSeverity("ERROR") {
			t.Errorf("row %d: no sort_order error in %+v", row, got.Issues)
		}
	}
	if got.ValidRows != 2 {
		t.Fatalf("valid = %d, want 2", got.ValidRows)
	}
}

// BR53: a preview of the companies list needs the all-companies key; the run belongs to the uploader (BR54).
func TestImportPreviewOfCompaniesNeedsTheAllCompaniesKey(t *testing.T) {
	f := newImportFixture(t)
	manager := f.staff(rbac.MasterDataManage)

	_, err := f.previewAs(f.asActor(manager, rbac.MasterDataManage), "companies", "code,legal_name\r\nT01,Test\r\n")

	_ = appErr(t, err, http.StatusForbidden, "")
	if n := countRuns(t, f); n != 0 {
		t.Fatalf("runs = %d, want 0", n)
	}
	_, err = f.previewAs(f.ctx, "unknown-list", "code\r\nA\r\n")
	_ = appErr(t, err, http.StatusNotFound, "")
	// The service refuses a table for the same actor too, when the handler skipped the rules.
	_, err = f.svc.PreviewImport(f.asActor(manager, rbac.MasterDataManage), "companies", &csvimport.Table{})
	_ = appErr(t, err, http.StatusForbidden, "")
}
