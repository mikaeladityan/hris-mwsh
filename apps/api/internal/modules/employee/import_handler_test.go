package employee_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// HTTP tests of the import routes (plan T15): the config, the template, the upload, and the three readers. They run the
// chain of cmd/api (authenticate, requireActive, the permission, the body limit, the request validator) and validate
// each response against the spec (dbtest.ValidateResponses).

const importBase = "/api/app/employee/import"

// tokenOf is an access token of the account with the given permissions (the account must exist and be ACTIVE).
func (h *httpEnv) tokenOf(account string, perms ...string) string {
	h.t.Helper()
	h.seq++
	dbtest.SeedRefreshToken(h.t, h.pool, fmt.Sprintf("rt-imp-%d-%s", h.seq, account), account, account+"-family", time.Hour, false)
	tok, err := h.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: "role", Perms: perms, IsSystem: false, Email: account + "@example.test", Fid: account + "-family"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

// importRow is a goodRow that names the division and the Jabatan of the HTTP env (the env uses GUID ids).
func (h *httpEnv) importRow(over csvRow) csvRow {
	merged := csvRow{"division": "Http Division", "position": "Http Position"}
	for k, v := range over {
		merged[k] = v
	}
	return h.goodRow(merged)
}

// multipartBody builds a multipart form with the file in the field "file" and the extra text fields.
func multipartBody(t testing.TB, file []byte, fields map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if file != nil {
		part, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="file"; filename="karyawan.csv"`},
			"Content-Type":        {"text/csv"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(file)
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

func (h *httpEnv) upload(token string, file []byte, fields map[string]string) *httptest.ResponseRecorder {
	h.t.Helper()
	body, contentType := multipartBody(h.t, file, fields)
	req := httptest.NewRequest(http.MethodPost, importBase+"/batches", body)
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

func (h *httpEnv) get(path, token string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodGet, path, token, nil)
}

// importUploader seeds the uploader account (the keys of perms) and returns its token.
func (h *httpEnv) importUploader(perms ...string) string {
	h.t.Helper()
	h.seedUploader(perms...)
	return h.tokenOf(uploaderID, perms...)
}

// AC52, S01: every import route answers 401 without a token, and 403 for an account without a key of the route.
func TestImportRoutesAnswer401And403(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)
	batch := h.mustStage(h.stager2(), h.importRow(nil))
	h.reader("plain", []string{rbac.EmployeeRead}, h.companyMDL)
	plain := h.tokenOf("plain", rbac.EmployeeRead)
	h.reader("m", []string{rbac.EmployeeImportApprove}, h.companyMDL)
	approve := h.tokenOf("m", rbac.EmployeeImportApprove)

	type route struct {
		name, method, path string
		approverAllowed    bool // the route accepts either key
	}
	routes := []route{
		{"config", http.MethodGet, importBase + "/config", false},
		{"template", http.MethodGet, importBase + "/template", false},
		{"upload", http.MethodPost, importBase + "/batches", false},
		{"list", http.MethodGet, importBase + "/batches", true},
		{"detail", http.MethodGet, importBase + "/batches/" + batch.Id, true},
		{"rows", http.MethodGet, importBase + "/batches/" + batch.Id + "/rows", true},
	}
	call := func(r route, tok string) *httptest.ResponseRecorder {
		if r.method == http.MethodPost {
			return h.upload(tok, h.fileOfRows(), nil)
		}
		return h.get(r.path, tok)
	}
	for _, r := range routes {
		wantError(t, call(r, ""), http.StatusUnauthorized, "UNAUTHORIZED")
		wantError(t, call(r, plain), http.StatusForbidden, "FORBIDDEN")
		if rec := call(r, approve); r.approverAllowed {
			wantStatus(t, rec, http.StatusOK)
		} else {
			wantError(t, rec, http.StatusForbidden, "FORBIDDEN") // AC60: the approve key alone does not upload
		}
		if rec := call(r, token); rec.Code >= 400 {
			t.Fatalf("%s with the upload key = %d, want success; body %s", r.name, rec.Code, rec.Body.String())
		}
	}
}

// fileOfRows is a one-row file of the HTTP env.
func (h *httpEnv) fileOfRows() []byte { return fileOf(h.importRow(nil)) }

// AC112: an account with the flag "must change password" gets 403 PASSWORD_CHANGE_REQUIRED on every import route.
func TestImportRoutesRefuseAFlaggedAccount(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := h.mustStage(h.stager2(), h.importRow(nil))
	mustExec(t, h.pool, `UPDATE accounts SET must_change_password = true WHERE id = $1`, uploaderID)

	for _, path := range []string{"/config", "/template", "/batches", "/batches/" + batch.Id, "/batches/" + batch.Id + "/rows"} {
		wantError(t, h.get(importBase+path, token), http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED")
	}
	wantError(t, h.upload(token, h.fileOfRows(), nil), http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED")
}

// AC109, AC53: the config answers the 27 columns of the list in order; the required marks follow BR26 and Settings.
func TestImportConfigHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)
	rec := h.get(importBase+"/config", token)
	wantStatus(t, rec, http.StatusOK)
	var cfg contract.ResponseEmployeeImportConfig
	strictData(t, rec, &cfg)

	header := employee.ImportHeader()
	if len(cfg.Columns) != len(header) {
		t.Fatalf("%d columns, want %d", len(cfg.Columns), len(header))
	}
	required := map[string]bool{}
	for i, c := range cfg.Columns {
		if string(c.Key) != header[i] {
			t.Fatalf("column %d = %s, want %s", i, c.Key, header[i])
		}
		required[string(c.Key)] = c.Required
	}
	for _, key := range []string{"full_name", "join_date", "division", "position", "location_code", "employee_type", "work_arrangement", "company_code"} {
		if !required[key] {
			t.Errorf("column %s is not required, want required", key)
		}
	}
	if required["email"] || required["employee_number"] {
		t.Errorf("email required %v and employee_number required %v, want both optional", required["email"], required["employee_number"])
	}
	if cfg.MaxFileBytes != employee.ImportMaxFileBytes || cfg.MaxRows != queryInt(t, h.pool, `SELECT (value #>> '{}')::int FROM settings_parameter_versions
		WHERE parameter_key = 'employee.import.max_rows' AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL`) {
		t.Fatalf("config limits = %d bytes and %d rows, want the file limit and the Settings row limit", cfg.MaxFileBytes, cfg.MaxRows)
	}
}

// AC51, AC142 HTTP (row changed, BR62): the template is text/csv with a UTF-8 BOM, the header row on line 1, the mark
// row, and the example row, with CRLF line ends and no-store. The unchanged template uploads as 400
// IMPORT_FILE_INVALID (no data row) and no batch exists.
func TestImportTemplateHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)
	rec := h.get(importBase+"/template", token)
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content type = %q, want text/csv; charset=utf-8", ct)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("Content-Disposition"), "template-impor-karyawan.csv") {
		t.Fatalf("headers = %v, want no-store and the file name template-impor-karyawan.csv", rec.Header())
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) || !bytes.HasPrefix(body[3:], []byte(strings.Join(employee.ImportHeader(), ",")+"\r\n")) {
		t.Fatalf("body starts with %.40q, want the BOM then the header of BR26 and CRLF", body)
	}
	records, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF}))).ReadAll()
	if err != nil || len(records) != 3 {
		t.Fatalf("template records = %d, err %v; want 3 rows", len(records), err)
	}
	if strings.Join(records[0], ",") != strings.Join(employee.ImportHeader(), ",") {
		t.Fatalf("header row = %v, want the column list", records[0])
	}
	if !strings.HasPrefix(records[1][0], "#WAJIB") && !strings.HasPrefix(records[1][0], "#OPSIONAL") {
		t.Fatalf("mark row starts with %q, want #WAJIB or #OPSIONAL", records[1][0])
	}
	if !strings.HasPrefix(records[2][0], "#") {
		t.Fatalf("example row starts with %q, want #", records[2][0])
	}

	empty := h.upload(token, rec.Body.Bytes(), nil)
	wantError(t, empty, http.StatusBadRequest, employee.CodeImportFileInvalid)
	if n := h.batchCount(); n != 0 {
		t.Fatalf("%d batches after the unchanged template, want 0", n)
	}
}

// AC46, AC47, AC49, AC93 HTTP: the upload answers 413 for the row limit and for a file over 5 MiB, 400 for an XLSX, a
// header that is not allowed, and a Talenta file without its parameters. No batch exists after any refusal.
func TestImportUploadRefusalsHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)

	limit := queryInt(t, h.pool, `SELECT (value #>> '{}')::int FROM settings_parameter_versions
		WHERE parameter_key = 'employee.import.max_rows' AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL`)
	over := make([]csvRow, 0, limit+1)
	for i := 0; i <= limit; i++ {
		over = append(over, h.importRow(nil))
	}
	wantError(t, h.upload(token, fileOf(over...), nil), http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)

	big := append([]byte("company_code,full_name\n"), bytes.Repeat([]byte("a"), employee.ImportMaxFileBytes)...)
	wantError(t, h.upload(token, big, nil), http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)
	// A body over the envelope is refused by the body limit before any parsing.
	huge := bytes.Repeat([]byte("a"), employee.ImportMaxFileBytes+2<<20)
	wantStatus(t, h.upload(token, huge, nil), http.StatusRequestEntityTooLarge)

	xlsx := append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0}, 64)...)
	wantError(t, h.upload(token, xlsx, nil), http.StatusBadRequest, employee.CodeImportFileInvalid)

	header := append(employee.ImportHeader(), "password")
	var withPassword bytes.Buffer
	w := csv.NewWriter(&withPassword)
	_ = w.Write(header)
	_ = w.Write(make([]string, len(header)))
	w.Flush()
	rec := h.upload(token, withPassword.Bytes(), nil)
	wantError(t, rec, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	// AC137 (row changed): the header name is in `details.detail` and the line in `details.line`, not in `details.header`.
	var refused struct {
		Details map[string]any `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refused); err != nil {
		t.Fatal(err)
	}
	if refused.Details["detail"] != "password" || refused.Details["line"] != float64(1) || refused.Details["header"] != nil {
		t.Fatalf("body %s, want details.detail password and details.line 1 with no details.header", rec.Body.String())
	}

	talenta := employee.TalentaHeaders()
	var talentaFile bytes.Buffer
	w = csv.NewWriter(&talentaFile)
	_ = w.Write(talenta)
	talentaRow := make([]string, len(talenta))
	talentaRow[0] = "TAL-1" // a blank row is skipped by the platform, so the row needs one cell (BR60)
	_ = w.Write(talentaRow)
	w.Flush()
	wantError(t, h.upload(token, talentaFile.Bytes(), nil), http.StatusBadRequest, employee.CodeImportParametersRequired)

	if n := h.batchCount(); n != 0 {
		t.Fatalf("%d batches after the refusals, want 0", n)
	}
}

// rawUpload sends a multipart body built from parts: a part with a filename is a file, the others are text fields.
func (h *httpEnv) rawUpload(token string, parts []rawPart) *httptest.ResponseRecorder {
	h.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, p := range parts {
		header := textproto.MIMEHeader{}
		disposition := fmt.Sprintf(`form-data; name=%q`, p.name)
		if p.file {
			disposition += `; filename="karyawan.csv"`
			header.Set("Content-Type", "text/csv")
		}
		header.Set("Content-Disposition", disposition)
		part, err := w.CreatePart(header)
		if err != nil {
			h.t.Fatal(err)
		}
		_, _ = part.Write(p.data)
	}
	if err := w.Close(); err != nil {
		h.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, importBase+"/batches", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

type rawPart struct {
	name string
	data []byte
	file bool
}

// AC138, AB41, BR60: a repeated declared field, a second file, and a declared field that holds a file answer 400
// IMPORT_FILE_INVALID from the platform upload reader. No batch exists. The spec bounds `company_code` to 20 and
// `work_arrangement` to 100 characters, so the validator refuses a long value first (422); the 2,048-byte field limit of
// the platform is tested in `csvimport` upload_test.go.
//
// A third field `role` is not in the spec schema `RequestEmployeeImportUpload`, so the request validator of the chain
// (kin-openapi multipart decoder) refuses it first with 422 VALIDATION_ERROR ("part role: undefined"), before the
// handler runs. The request is still refused and no batch exists. The 400 IMPORT_FILE_INVALID of the platform for an
// undeclared field (`csvimport` upload_test.go) is the second line of defense. See the T9 report: README AC138 and AB41
// say 400 for the route; the contract lock (T4) is closed, so the decision belongs to ARC.
func TestImportUploadRefusesUndeclaredAndRepeatedFieldsHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)
	file := rawPart{name: "file", data: h.fileOfRows(), file: true}

	rec := h.rawUpload(token, []rawPart{file, {name: "role", data: []byte("admin")}})
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// The same validator refuses a request without the file part: `file` is required in the schema.
	rec = h.rawUpload(token, []rawPart{{name: "company_code", data: []byte("MDL")}})
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	for name, parts := range map[string][]rawPart{
		"a repeated company_code":   {file, {name: "company_code", data: []byte("MDL")}, {name: "company_code", data: []byte("MDL")}},
		"a second file":             {file, file},
		"a field that holds a file": {file, {name: "company_code", data: []byte("MDL"), file: true}},
		"the file field not a file": {{name: "file", data: h.fileOfRows()}},
	} {
		rec := h.rawUpload(token, parts)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), employee.CodeImportFileInvalid) {
			t.Fatalf("%s: status %d body %s, want 400 %s", name, rec.Code, rec.Body.String(), employee.CodeImportFileInvalid)
		}
	}
	if n := h.batchCount(); n != 0 {
		t.Fatalf("%d batches after the refusals, want 0", n)
	}

	// A declared field over its spec bound (`company_code` 20) is refused by the same validator: 21 characters, 422.
	rec = h.rawUpload(token, []rawPart{file, {name: "company_code", data: []byte(strings.Repeat("M", 21))}})
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := h.batchCount(); n != 0 {
		t.Fatalf("%d batches after the 21-character company_code, want 0", n)
	}
	// The bound itself is accepted: 20 characters pass the validator (the HRIS file ignores the field).
	rec = h.rawUpload(token, []rawPart{file, {name: "company_code", data: []byte(strings.Repeat("M", 20))}})
	wantStatus(t, rec, http.StatusCreated)
}

// AC138, BR45: the fields `company_code` and `work_arrangement` belong to a Talenta file. An HRIS file that carries
// them with values that differ from its cells is accepted, and the staged row holds the values of its cells.
func TestImportUploadOfAnHrisFileIgnoresTheFieldsHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)

	rec := h.upload(token, fileOf(h.importRow(nil)), map[string]string{"company_code": "ZZZ", "work_arrangement": "OTHER_WA"})
	wantStatus(t, rec, http.StatusCreated)
	var batch contract.ResponseEmployeeImportBatch
	strictData(t, rec, &batch)

	rec = h.get(importBase+"/batches/"+batch.Id+"/rows", token)
	wantStatus(t, rec, http.StatusOK)
	var rows contract.ResponseEmployeeImportRowList
	strictData(t, rec, &rows)
	if len(rows.Items) != 1 {
		t.Fatalf("%d rows, want 1", len(rows.Items))
	}
	row := rows.Items[0]
	v := row.Values
	if v.CompanyCode == nil || *v.CompanyCode != "MDL" || v.WorkArrangement == nil || *v.WorkArrangement != "FULL_WFO" ||
		row.State != contract.EmployeeImportRowStateREADY || len(row.Issues) != 0 {
		t.Fatalf("row = %+v, want the cell values MDL and FULL_WFO, state ready, no issue", row)
	}
}

// AC140, AC138, BR61, BR60: the four file codes keep their status codes through the route, with the platform body
// (a fixed English message, `details.detail`, `details.line`), and no batch exists. The columns and cell limits answer 413.
func TestImportUploadFileCodesHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)

	manyColumns := csvOf(strings.Repeat("a,", 100)+"a", strings.Repeat("x,", 100)+"x")
	wantError(t, h.upload(token, manyColumns, nil), http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)

	cells := strings.Split(dataLine(1), ",")
	cells[slices.Index(employee.ImportHeader(), "address_id_card")] = strings.Repeat("a", 4097)
	wantError(t, h.upload(token, csvOf(headerLine(), strings.Join(cells, ",")), nil), http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)

	talenta := employee.TalentaHeaders()
	talentaRow := make([]string, len(talenta))
	talentaRow[slices.Index(talenta, "NPWP")] = strings.Repeat("9", 4097)
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(talenta)
	_ = w.Write(talentaRow)
	w.Flush()
	wantError(t, h.upload(token, buf.Bytes(), map[string]string{"company_code": "MDL", "work_arrangement": "FULL_WFO"}),
		http.StatusRequestEntityTooLarge, employee.CodeImportFileTooLarge)

	rec := h.upload(token, csvOf("password", "x"), nil)
	wantError(t, rec, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
	if strings.Contains(rec.Body.String(), "Header tidak valid") {
		t.Fatalf("body %s still holds the old Indonesian server message", rec.Body.String())
	}
	if n := h.batchCount(); n != 0 {
		t.Fatalf("%d batches after the refusals, want 0", n)
	}
}

// The upload answers 201 with the batch; the list, the detail, and the rows read it back (AC81 read over HTTP).
func TestImportUploadAndReadHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.importUploader(rbac.EmployeeImport)

	rec := h.upload(token, fileOf(h.importRow(nil), h.importRow(csvRow{"email": "bad-email"})), nil)
	wantStatus(t, rec, http.StatusCreated)
	var batch contract.ResponseEmployeeImportBatch
	strictData(t, rec, &batch)
	if batch.Status != contract.EmployeeImportStatusSTAGED || batch.TotalRows != 2 || batch.ReadyRows != 1 || batch.ErrorRows != 1 || !batch.UploadedByMe {
		t.Fatalf("batch = %+v, want STAGED, 2 rows, 1 ready, 1 error, uploaded by me", batch)
	}

	rec = h.get(importBase+"/batches/"+batch.Id, token)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseEmployeeImportBatch
	strictData(t, rec, &detail)
	if detail.Id != batch.Id || detail.ContentHash != batch.ContentHash {
		t.Fatalf("detail = %+v, want the uploaded batch", detail)
	}

	rec = h.get(importBase+"/batches?uploader=me&status=STAGED&sortBy=total_rows&sortOrder=asc", token)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseEmployeeImportBatchList
	strictData(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != batch.Id || list.Query["uploader"] != "me" || list.Query["status"] != "STAGED" {
		t.Fatalf("list = %+v, want the one batch with the echoed query", list)
	}

	rec = h.get(importBase+"/batches/"+batch.Id+"/rows?state=error", token)
	wantStatus(t, rec, http.StatusOK)
	var rows contract.ResponseEmployeeImportRowList
	strictData(t, rec, &rows)
	// BR68 (row changed): the second data row is source line 3, and its issue item carries the same number (AC145).
	if rows.Total != 1 || len(rows.Items) != 1 || rows.Items[0].RowNumber != 3 || rows.Query["state"] != "error" ||
		len(rows.Items[0].Issues) == 0 || rows.Items[0].Issues[0].RowNumber != 3 {
		t.Fatalf("rows = %+v, want line 3 only", rows)
	}
	wantError(t, h.get(importBase+"/batches/"+batch.Id+"/rows?state=nope", token), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, h.get(importBase+"/batches?take=0", token), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, h.get(importBase+"/batches?page=101&take=100", token), http.StatusUnprocessableEntity, "")
}

// AC61, AC83 (read part): the scope answers 200 for another reader of the company and 404 outside it, for the detail and
// the rows, with either key.
func TestImportReadScopeHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	h.importUploader(rbac.EmployeeImport)
	batch := h.mustStage(h.stager2(), h.importRow(nil))

	h.reader("v", []string{rbac.EmployeeImport}, h.companyMDL)
	h.reader("m", []string{rbac.EmployeeImportApprove}, h.companyMDL)
	h.reader("z", []string{rbac.EmployeeImport}, h.companyFLB)
	h.reader("y", []string{rbac.EmployeeImportApprove}, h.companyFLB)

	for _, account := range []struct {
		id   string
		perm string
		ok   bool
	}{{"v", rbac.EmployeeImport, true}, {"m", rbac.EmployeeImportApprove, true}, {"z", rbac.EmployeeImport, false}, {"y", rbac.EmployeeImportApprove, false}} {
		token := h.tokenOf(account.id, account.perm)
		want := http.StatusOK
		if !account.ok {
			want = http.StatusNotFound
		}
		for _, path := range []string{"/batches/" + batch.Id, "/batches/" + batch.Id + "/rows"} {
			rec := h.get(importBase+path, token)
			if rec.Code != want {
				t.Fatalf("%s reads %s = %d, want %d; body %s", account.id, path, rec.Code, want, rec.Body.String())
			}
		}
	}
	// A reader of the company sees the batch as read-only: it is not the uploader.
	rec := h.get(importBase+"/batches/"+batch.Id, h.tokenOf("v", rbac.EmployeeImport))
	var detail contract.ResponseEmployeeImportBatch
	strictData(t, rec, &detail)
	if detail.UploadedByMe {
		t.Fatal("uploaded_by_me = true for another reader, want false")
	}
	wantError(t, h.get(importBase+"/batches/00000000-0000-0000-0000-000000000000", h.tokenOf("v", rbac.EmployeeImport)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, h.get(importBase+"/batches/"+batch.Id+"/rows", h.tokenOf("z", rbac.EmployeeImport)), http.StatusNotFound, "NOT_FOUND")
}
