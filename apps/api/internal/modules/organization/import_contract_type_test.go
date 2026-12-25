package organization_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// importFixture is one import test: the service with a job client, the uploader, and the row cap.
type importFixture struct {
	*env
	svc *organization.Service
	ctx context.Context
	d   deps.Deps
}

func newImportFixture(t *testing.T) importFixture {
	t.Helper()
	e := newEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = 'organization_contract_type_import'`)
	mustExec(t, e.pool, `TRUNCATE logging_activities`)
	mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('master_data.import.max_rows', 'settings', 'Row cap', 'integer', '{"type":"integer","minimum":1,"maximum":5000}'::jsonb,
		        ARRAY['global']::settings_scope_level[], now()) ON CONFLICT (key) DO NOTHING`)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'master_data.import.max_rows'`)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('master_data.import.max_rows', 'global', '1000'::jsonb, '2026-01-01', now())`)
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return date("2026-12-22").Add(12 * time.Hour) }
	svc := organization.NewService(e.pool, logger, defaultPolicy(), now, "UTC").WithJobs(client)
	return importFixture{
		env: e, svc: svc, ctx: manageCtx("hr"),
		d: deps.Deps{Pool: e.pool, Logger: logger, Now: now},
	}
}

func manageCtx(account string) context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: account, Email: account + "@example.test", Perms: []string{"master-data:manage"}})
}

func uploadRequest(t *testing.T, csv string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "import.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

// preview does what the handler of T12 does: ask the service for the rules, read the upload, map a file error, then
// give the table to the service.
func (f importFixture) preview(csv string) (contract.ResponseOrganizationImportPreview, error) {
	f.t.Helper()
	spec, limits, err := f.svc.ContractTypeImportRules(f.ctx)
	if err != nil {
		return contract.ResponseOrganizationImportPreview{}, err
	}
	table, _, err := csvimport.ReadUpload(uploadRequest(f.t, csv), spec, limits, csvimport.UploadOptions{})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return contract.ResponseOrganizationImportPreview{}, fe.AppError()
		}
		return contract.ResponseOrganizationImportPreview{}, err
	}
	return f.svc.PreviewContractTypeImport(f.ctx, table)
}

func (f importFixture) mustPreview(csv string) contract.ResponseOrganizationImportPreview {
	f.t.Helper()
	got, err := f.preview(csv)
	if err != nil {
		f.t.Fatalf("preview: %v", err)
	}
	return got
}

func (f importFixture) runJob(importID string, attempt, max int) error {
	f.t.Helper()
	args := organization.ContractTypeImportArgs{ImportID: importID, ActorID: "hr", ActorEmail: "hr@example.test"}
	job := &river.Job[organization.ContractTypeImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: max}, Args: args}
	return organization.NewContractTypeImportWorker(f.d).Work(context.Background(), job)
}

// finish previews, executes, and runs the job once, then returns the status that the uploader reads.
func (f importFixture) finish(mode, csv string) (contract.ResponseOrganizationImportPreview, contract.ResponseOrganizationImportStatus) {
	f.t.Helper()
	pv := f.mustPreview(csv)
	if _, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, mode); err != nil {
		f.t.Fatalf("execute: %v", err)
	}
	if err := f.runJob(pv.ImportId, 1, 3); err != nil {
		f.t.Fatalf("job: %v", err)
	}
	st, err := f.svc.ContractTypeImportStatus(f.ctx, pv.ImportId)
	if err != nil {
		f.t.Fatalf("status: %v", err)
	}
	return pv, st
}

func wantCounts(t *testing.T, st contract.ResponseOrganizationImportStatus, created, updated, skipped, failed, rejected int) {
	t.Helper()
	if st.State != "completed" || st.Result == nil {
		t.Fatalf("status = %+v, want completed with a result", st)
	}
	r := st.Result
	if r.Created != created || r.Updated != updated || r.Skipped != skipped || r.Failed != failed || r.Rejected != rejected {
		t.Fatalf("result = created %d updated %d skipped %d failed %d rejected %d; want %d %d %d %d %d",
			r.Created, r.Updated, r.Skipped, r.Failed, r.Rejected, created, updated, skipped, failed, rejected)
	}
}

func issueOf(p contract.ResponseOrganizationImportPreview, row int, column string) *contract.ImportRowIssue {
	for i := range p.Issues {
		it := p.Issues[i]
		if it.RowNumber == row && it.Column != nil && *it.Column == column {
			return &p.Issues[i]
		}
	}
	return nil
}

func (f importFixture) usedType(name, category string) string {
	f.t.Helper()
	id := queryString(f.t, f.pool, `INSERT INTO contract_types (name, category, default_months, updated_at)
		VALUES ($1, $2, 12, now()) RETURNING id`, name, category)
	f.useType(id, category)
	return id
}

func (f importFixture) useType(typeID, category string) {
	f.t.Helper()
	emp := f.employee(f.companyA, "ACTIVE")
	mustExec(f.t, f.pool, `INSERT INTO employee_contracts (employee_id, contract_type_id, category, contract_number, period, updated_at)
		VALUES ($1, $2, $3, 'C-001', daterange('2026-01-01', '2026-12-31', '[]'), now())`, emp, typeID, category)
}

const header = "name,category,default_months\r\n"

// AC48 (BR44): the template has the header, a #CONTOH row, the BOM, and CRLF.
func TestContractTypeImportTemplate(t *testing.T) { // AC48
	f := newImportFixture(t)

	tpl, err := f.svc.ContractTypeImportTemplate(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := csvimport.ServeTemplate(rec, tpl.Filename, tpl.Headers, tpl.Notes); err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(rec.Body.String(), "\uFEFFname,category,default_months\r\n#CONTOH") {
		t.Fatalf("template = %q", rec.Body.String())
	}
}

// AC45 (BR27): the key is the name without regard to case. Mode skip creates "Magang" and skips "kontrak".
func TestContractTypeImportMatchesTheNameWithoutCaseInSkipMode(t *testing.T) { // AC45
	f := newImportFixture(t)
	mustExec(t, f.pool, `INSERT INTO contract_types (name, category, updated_at) VALUES ('Kontrak', 'FIXED_TERM', now())`)

	pv, st := f.finish("skip", header+"kontrak,Tetap,\r\nMagang,Lainnya,6\r\n")

	if it := issueOf(pv, 2, "name"); it == nil || it.Code != "KEY_EXISTS" || it.Severity != "WARNING" {
		t.Fatalf("row 2 issue = %+v, want a KEY_EXISTS warning", it)
	}
	wantCounts(t, st, 1, 0, 1, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM contract_types WHERE lower(name) = 'kontrak'`); n != 1 {
		t.Fatalf("Kontrak rows = %d, want 1", n)
	}
	if got := queryString(t, f.pool, `SELECT category FROM contract_types WHERE name = 'Kontrak'`); got != "FIXED_TERM" {
		t.Fatalf("Kontrak category = %q, want it unchanged in mode skip", got)
	}
}

// Settings BR51 (review findings s1-F1, s3-F1): a type that another writer made after the preview counts as `skipped`,
// also in mode update. The job does not overwrite its category or its months.
func TestContractTypeImportSkipsANameMadeAfterThePreviewInModeUpdate(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview(header + "Magang,Lainnya,6\r\n")
	mustExec(t, f.pool, `INSERT INTO contract_types (name, category, default_months, updated_at) VALUES ('Magang', 'PERMANENT', 12, now())`)
	if _, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "update"); err != nil {
		t.Fatal(err)
	}

	if err := f.runJob(pv.ImportId, 1, 3); err != nil {
		t.Fatal(err)
	}

	st, err := f.svc.ContractTypeImportStatus(f.ctx, pv.ImportId)
	if err != nil {
		t.Fatal(err)
	}
	wantCounts(t, st, 0, 0, 1, 0, 0)
	if got := queryString(t, f.pool, `SELECT category || '/' || default_months::text FROM contract_types WHERE name = 'Magang'`); got != "PERMANENT/12" {
		t.Fatalf("Magang = %q, want the values of the other writer", got)
	}
}

// AC46 (BR28): the category aliases map to the stored codes; an unknown text, 0 months, and 1201 months are row errors.
func TestContractTypeImportMapsCategoriesAndChecksMonths(t *testing.T) { // AC46
	f := newImportFixture(t)

	pv := f.mustPreview(header + "A,Berbatas waktu,12\r\nB,TETAP,\r\nC,other,1200\r\nD,Honorer,\r\nE,Tetap,0\r\nF,Tetap,1201\r\nG,Tetap,abc\r\n")

	if pv.ValidRows != 3 || pv.ErrorRows != 4 {
		t.Fatalf("valid %d error %d, want 3 and 4: %+v", pv.ValidRows, pv.ErrorRows, pv.Issues)
	}
	if it := issueOf(pv, 5, "category"); it == nil || it.Code != "INVALID_CATEGORY" {
		t.Fatalf("Honorer issue = %+v", it)
	}
	for _, row := range []int{6, 7, 8} {
		if it := issueOf(pv, row, "default_months"); it == nil || it.Code != "INVALID_MONTHS" {
			t.Errorf("row %d: issue = %+v, want INVALID_MONTHS", row, it)
		}
	}

	_, st := f.finish("skip", header+"A,Berbatas waktu,12\r\nB,TETAP,\r\nC,other,1200\r\n")
	wantCounts(t, st, 3, 0, 0, 0, 0)
	for name, want := range map[string]string{"A": "FIXED_TERM/12", "B": "PERMANENT/", "C": "OTHER/1200"} {
		got := queryString(t, f.pool, `SELECT category || '/' || COALESCE(default_months::text, '') FROM contract_types WHERE name = $1`, name)
		if got != want {
			t.Errorf("type %s = %q, want %q", name, got, want)
		}
	}
}

// The service answers 401 when the context holds no user; the success paths run through the fixture of every test here.
func TestContractTypeImportServiceRefusesACallWithoutAUser(t *testing.T) {
	f := newImportFixture(t)
	var ae *httpx.AppError

	if _, _, err := f.svc.ContractTypeImportRules(context.Background()); !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized {
		t.Fatalf("rules: err = %v, want 401", err)
	}
	if _, err := f.svc.PreviewContractTypeImport(context.Background(), &csvimport.Table{}); !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized {
		t.Fatalf("preview: err = %v, want 401", err)
	}
}

// S02, S10: an import that an act-as session starts logs its end for the real actor, with the act-as prefix.
func TestContractTypeImportLogsTheEndOfAnActAsRunWithTheTargetPrefix(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview(header + "Kontrak,Tetap,12\r\n")
	actAs := auth.WithUser(context.Background(), auth.User{
		ID: "hr", Email: "hr@example.test", Act: &auth.Actor{ID: "real-actor", Email: "boss@example.test"},
	})
	if _, err := f.svc.ExecuteContractTypeImport(actAs, pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	var args organization.ContractTypeImportArgs
	if err := json.Unmarshal([]byte(queryString(t, f.pool, `SELECT args::text FROM river_job WHERE kind = $1`, jobs.KindOrganizationContractTypeImport)), &args); err != nil {
		t.Fatal(err)
	}
	job := &river.Job[organization.ContractTypeImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args}

	if err := organization.NewContractTypeImportWorker(f.d).Work(context.Background(), job); err != nil {
		t.Fatal(err)
	}

	got := queryString(t, f.pool, `SELECT email || '|' || description FROM logging_activities WHERE description LIKE '%selesai%'`)
	if want := "boss@example.test|[act-as hr@example.test] Impor jenis kontrak selesai: dibuat 1, diperbarui 0, dilewati 0, gagal 0, ditolak 0"; got != want {
		t.Fatalf("end line = %q, want %q", got, want)
	}
}

// A signed number in default_months is a number, not a formula (BR7): +12 is valid, -5 fails on the range.
func TestContractTypeImportReadsASignedMonthsCellAsANumber(t *testing.T) { // AC46
	f := newImportFixture(t)

	pv := f.mustPreview(header + "A,Tetap,+12\r\nB,Tetap,-5\r\n")

	if pv.ValidRows != 1 || pv.ErrorRows != 1 {
		t.Fatalf("valid %d error %d, want 1 and 1: %+v", pv.ValidRows, pv.ErrorRows, pv.Issues)
	}
	if it := issueOf(pv, 3, "default_months"); it == nil || it.Code != "INVALID_MONTHS" {
		t.Fatalf("-5 issue = %+v, want INVALID_MONTHS", it)
	}
}

// AC47 (BR29): the preview rejects a category change of a used type and leaves its default_months as it was; an unused
// type changes. An empty default_months keeps the stored value.
func TestContractTypeImportRefusesACategoryChangeOfAUsedType(t *testing.T) { // AC47
	f := newImportFixture(t)
	f.usedType("Kontrak", "FIXED_TERM")
	mustExec(t, f.pool, `INSERT INTO contract_types (name, category, default_months, updated_at) VALUES ('Magang', 'OTHER', 3, now())`)

	pv, st := f.finish("update", header+"Kontrak,Tetap,99\r\nMagang,Tetap,\r\n")

	if it := issueOf(pv, 2, "category"); it == nil || it.Code != "CONTRACT_TYPE_IN_USE" || it.Severity != "ERROR" {
		t.Fatalf("row 2 issue = %+v, want CONTRACT_TYPE_IN_USE", it)
	}
	wantCounts(t, st, 0, 1, 0, 0, 1)
	if got := queryString(t, f.pool, `SELECT category || '/' || default_months FROM contract_types WHERE name = 'Kontrak'`); got != "FIXED_TERM/12" {
		t.Fatalf("Kontrak = %q, want category and months unchanged", got)
	}
	if got := queryString(t, f.pool, `SELECT category || '/' || default_months FROM contract_types WHERE name = 'Magang'`); got != "PERMANENT/3" {
		t.Fatalf("Magang = %q, want the new category and the kept months", got)
	}
}

// AC47 (job time): a contract that appears after the preview makes the row `failed`, and the type does not change.
func TestContractTypeImportFailsARowWhoseTypeBecameUsedBeforeTheJob(t *testing.T) { // AC47
	f := newImportFixture(t)
	id := queryString(t, f.pool, `INSERT INTO contract_types (name, category, default_months, updated_at) VALUES ('Kontrak', 'FIXED_TERM', 12, now()) RETURNING id`)
	pv := f.mustPreview(header + "Kontrak,Tetap,24\r\n")
	if pv.ValidRows != 1 {
		t.Fatalf("valid = %d, want 1 (the type is unused at the preview)", pv.ValidRows)
	}
	f.useType(id, "FIXED_TERM")

	if _, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "update"); err != nil {
		t.Fatal(err)
	}
	if err := f.runJob(pv.ImportId, 1, 3); err != nil {
		t.Fatal(err)
	}

	st, err := f.svc.ContractTypeImportStatus(f.ctx, pv.ImportId)
	if err != nil {
		t.Fatal(err)
	}
	wantCounts(t, st, 0, 0, 0, 1, 0)
	if len(st.Result.Issues) != 1 || st.Result.Issues[0].Code != "CONTRACT_TYPE_IN_USE" || st.Result.Issues[0].RowNumber != 2 {
		t.Fatalf("issues = %+v", st.Result.Issues)
	}
	if got := queryString(t, f.pool, `SELECT category || '/' || default_months FROM contract_types WHERE id = $1`, id); got != "FIXED_TERM/12" {
		t.Fatalf("type = %q, want it unchanged (no partial change)", got)
	}
}

// AC47 (job time, race): a contract insert that is not committed when the chunk reads the type holds a key-share lock.
// The chunk waits for the lock, then reads `used` with a fresh snapshot, so the row is `failed` and the type is kept.
func TestContractTypeImportSeesAContractThatCommitsWhileTheChunkWaits(t *testing.T) { // AC47
	f := newImportFixture(t)
	id := queryString(t, f.pool, `INSERT INTO contract_types (name, category, default_months, updated_at) VALUES ('Kontrak', 'FIXED_TERM', 12, now()) RETURNING id`)
	pv := f.mustPreview(header + "Kontrak,Tetap,24\r\n")
	if _, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "update"); err != nil {
		t.Fatal(err)
	}
	emp := f.employee(f.companyA, "ACTIVE")

	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO employee_contracts (employee_id, contract_type_id, category, contract_number, period, updated_at)
		VALUES ($1, $2, 'FIXED_TERM', 'C-002', daterange('2026-01-01', '2026-12-31', '[]'), now())`, emp, id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- f.runJob(pv.ImportId, 1, 3) }()
	// The chunk takes its snapshot and then waits on the key-share lock of the open insert.
	time.Sleep(500 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	st, err := f.svc.ContractTypeImportStatus(f.ctx, pv.ImportId)
	if err != nil {
		t.Fatal(err)
	}
	wantCounts(t, st, 0, 0, 0, 1, 0)
	if got := queryString(t, f.pool, `SELECT category || '/' || default_months FROM contract_types WHERE id = $1`, id); got != "FIXED_TERM/12" {
		t.Fatalf("type = %q, want it unchanged", got)
	}
}

// AB: a duplicate name in the file, in any letter case, is an error on the second row; a formula cell is an error.
func TestContractTypeImportRefusesADuplicateNameAndAFormulaCell(t *testing.T) {
	f := newImportFixture(t)

	pv := f.mustPreview(header + "Kontrak,Tetap,\r\n kontrak ,Lainnya,\r\n=cmd(),Tetap,\r\n-Minus,Tetap,\r\n")

	if it := issueOf(pv, 3, "name"); it == nil || it.Code != "DUPLICATE_KEY" || (*it.Params)["first_row"] != "2" {
		t.Fatalf("row 3 issue = %+v, want DUPLICATE_KEY naming row 2", it)
	}
	for _, row := range []int{4, 5} {
		if it := issueOf(pv, row, "name"); it == nil || it.Code != "FORMULA_CHARACTER" {
			t.Errorf("row %d: issue = %+v, want FORMULA_CHARACTER", row, it)
		}
	}
	if pv.ValidRows != 1 {
		t.Fatalf("valid = %d, want 1", pv.ValidRows)
	}
}

// Settings BR55: one activity line at enqueue and one at the end, and neither holds a cell value.
func TestContractTypeImportWritesTwoActivityLinesWithoutCellValues(t *testing.T) {
	f := newImportFixture(t)

	f.finish("skip", header+"SecretTypeName,Tetap,\r\nAnotherSecret,Lainnya,\r\n")

	rows, err := f.pool.Query(context.Background(), `SELECT description FROM logging_activities WHERE description LIKE 'Impor jenis kontrak%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	if len(lines) != 2 {
		t.Fatalf("activity lines = %v, want 2", lines)
	}
	for _, l := range lines {
		if strings.Contains(l, "Secret") {
			t.Fatalf("activity line holds a cell value: %q", l)
		}
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM employee_contracts`); n != 0 {
		t.Fatalf("employee_contracts = %d, want the import to touch none", n)
	}
}

// Settings BR52, BR54, BR59: execute of one id twice answers 409 with one job; another account sees no status; a bad
// mode is 422; a run that is gone cancels the job and writes nothing.
func TestContractTypeImportExecuteStatusAndGoneRun(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview(header + "Magang,Lainnya,\r\n")

	if _, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "merge"); err == nil {
		t.Fatal("a mode other than skip and update must be refused")
	}
	got, err := f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "")
	if err != nil || got.State != "queued" {
		t.Fatalf("execute = %+v, %v", got, err)
	}
	_, err = f.svc.ExecuteContractTypeImport(f.ctx, pv.ImportId, "skip")
	var ae *httpx.AppError
	if !errors.As(err, &ae) || ae.Status != http.StatusConflict {
		t.Fatalf("second execute = %v, want 409", err)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'organization_contract_type_import'`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
	_, err = f.svc.ContractTypeImportStatus(manageCtx("hr2"), pv.ImportId)
	if !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
		t.Fatalf("status of another account = %v, want 404", err)
	}

	err = f.runJob(missingRunID, 1, 3)
	var cancel *rivertype.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("job of a gone run = %v, want a cancel", err)
	}
}

const missingRunID = "11111111-1111-4111-8111-111111111111"

// Settings BR43: over the row cap answers 413 and no preview exists.
func TestContractTypeImportRefusesAFileOverTheRowCap(t *testing.T) {
	f := newImportFixture(t)
	mustExec(t, f.pool, `UPDATE settings_parameter_versions SET value = '2'::jsonb WHERE parameter_key = 'master_data.import.max_rows'`)

	_, err := f.preview(header + "A,Tetap,\r\nB,Tetap,\r\nC,Tetap,\r\n")

	var ae *httpx.AppError
	if !errors.As(err, &ae) || ae.Status != http.StatusRequestEntityTooLarge || ae.Code != "IMPORT_ROW_LIMIT" {
		t.Fatalf("err = %v, want 413 IMPORT_ROW_LIMIT", err)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0", n)
	}
}
