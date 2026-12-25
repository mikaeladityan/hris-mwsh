package rbac_test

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
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// importFixture is one import test: the service with a job client and the uploader.
type importFixture struct {
	*env
	svc *rbac.Service
	ctx context.Context
	d   deps.Deps
}

func newImportFixture(t *testing.T) importFixture {
	t.Helper()
	e := newEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = 'rbac_structure_import'`)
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
	return importFixture{
		env: e, svc: rbac.NewService(e.pool, logger, hrsettings.NewPolicy(settings.NewReader()), time.Now, time.UTC).WithJobs(client),
		ctx: auth.WithUser(context.Background(), auth.User{ID: e.superID, Email: "superadmin@test.local"}),
		d:   deps.Deps{Pool: e.pool, Logger: logger, Now: time.Now},
	}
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

// preview does what the handler of T14 does: ask the service for the rules, read the upload, map a file error, then
// give the table to the service.
func (f importFixture) preview(list, csv string) (contract.ResponseRbacImportPreview, error) {
	f.t.Helper()
	spec, limits, err := f.svc.ImportUploadRules(f.ctx, list)
	if err != nil {
		return contract.ResponseRbacImportPreview{}, err
	}
	table, _, err := csvimport.ReadUpload(uploadRequest(f.t, csv), spec, limits, csvimport.UploadOptions{})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return contract.ResponseRbacImportPreview{}, fe.AppError()
		}
		return contract.ResponseRbacImportPreview{}, err
	}
	return f.svc.PreviewImport(f.ctx, list, table)
}

func (f importFixture) mustPreview(list, csv string) contract.ResponseRbacImportPreview {
	f.t.Helper()
	got, err := f.preview(list, csv)
	if err != nil {
		f.t.Fatalf("preview %s: %v", list, err)
	}
	return got
}

func (f importFixture) runJob(importID, list string, attempt, max int) error {
	f.t.Helper()
	args := rbac.ImportArgs{ImportID: importID, List: list, ActorID: f.superID, ActorEmail: "superadmin@test.local"}
	job := &river.Job[rbac.ImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: max}, Args: args}
	return rbac.NewImportWorker(f.d).Work(context.Background(), job)
}

// finish previews, executes, runs the job once, and returns the status that the uploader reads.
func (f importFixture) finish(list, csv string) (contract.ResponseRbacImportPreview, contract.ResponseRbacImportStatus) {
	f.t.Helper()
	pv := f.mustPreview(list, csv)
	if _, err := f.svc.ExecuteImport(f.ctx, list, pv.ImportId); err != nil {
		f.t.Fatalf("execute: %v", err)
	}
	if err := f.runJob(pv.ImportId, list, 1, 3); err != nil {
		f.t.Fatalf("job: %v", err)
	}
	st, err := f.svc.ImportStatus(f.ctx, list, pv.ImportId)
	if err != nil {
		f.t.Fatalf("status: %v", err)
	}
	return pv, st
}

func wantCounts(t *testing.T, st contract.ResponseRbacImportStatus, created, skipped, failed, rejected int) {
	t.Helper()
	if st.State != "completed" || st.Result == nil {
		t.Fatalf("status = %+v, want completed with a result", st)
	}
	r := st.Result
	if r.Created != created || r.Skipped != skipped || r.Failed != failed || r.Rejected != rejected || r.Updated != 0 {
		t.Fatalf("result = created %d skipped %d failed %d rejected %d updated %d; want %d %d %d %d 0",
			r.Created, r.Skipped, r.Failed, r.Rejected, r.Updated, created, skipped, failed, rejected)
	}
}

func issueOf(p contract.ResponseRbacImportPreview, row int, column string) *contract.ImportRowIssue {
	for i := range p.Issues {
		it := p.Issues[i]
		if it.RowNumber == row && it.Column != nil && *it.Column == column {
			return &p.Issues[i]
		}
	}
	return nil
}

const divHeader = "name,parent_path\r\n"

// S02, S10: an import that an act-as session starts logs its end for the real actor, with the act-as prefix of the
// account that was acted as, as the line of the start does.
func TestDivisionImportLogsTheEndOfAnActAsRunWithTheTargetPrefix(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("divisions", divHeader+"Operasi,\r\n")
	actAs := auth.WithUser(context.Background(), auth.User{
		ID: f.superID, Email: "superadmin@test.local", Act: &auth.Actor{ID: "real-actor", Email: "boss@test.local"},
	})
	if _, err := f.svc.ExecuteImport(actAs, "divisions", pv.ImportId); err != nil {
		t.Fatal(err)
	}
	var args rbac.ImportArgs
	if err := json.Unmarshal([]byte(queryString(t, f.pool, `SELECT args::text FROM river_job WHERE kind = 'rbac_structure_import'`)), &args); err != nil {
		t.Fatal(err)
	}
	job := &river.Job[rbac.ImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args}

	if err := rbac.NewImportWorker(f.d).Work(context.Background(), job); err != nil {
		t.Fatal(err)
	}

	got := queryString(t, f.pool, `SELECT email || '|' || description FROM logging_activities WHERE description LIKE '%selesai%'`)
	if want := "boss@test.local|[act-as superadmin@test.local] Impor divisions selesai: dibuat 1, diperbarui 0, dilewati 0, gagal 0, ditolak 0"; got != want {
		t.Fatalf("end line = %q, want %q", got, want)
	}
}

// AC12 (BR9, BR12): a child row before its parent row in the file still works: the parent is written first.
func TestDivisionImportCreatesTheParentBeforeTheChildWhateverTheFileOrder(t *testing.T) { // AC12
	f := newImportFixture(t)
	roles := queryInt(t, f.pool, `SELECT count(*)::int FROM roles`)

	pv, st := f.finish("divisions", divHeader+"Gudang,Operasi\r\nOperasi,\r\n")

	if pv.ValidRows != 2 || pv.ErrorRows != 0 || pv.Actions.Create != 2 {
		t.Fatalf("preview = %+v", pv)
	}
	wantCounts(t, st, 2, 0, 0, 0)
	got := queryString(t, f.pool, `SELECT c.name || '<' || p.name || '/' || (p.parent_id IS NULL)::text
		FROM divisions c JOIN divisions p ON p.id = c.parent_id WHERE c.name = 'Gudang'`)
	if got != "Gudang<Operasi/true" {
		t.Fatalf("Gudang = %q, want a child of the root Operasi", got)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM roles`); n != roles {
		t.Fatalf("roles = %d, want %d: the import never touches roles (BR12)", n, roles)
	}
}

// AC13 (BR9): a path that does not resolve, or that names a hidden division, is a row error. A path can go through a
// division that an earlier row of the file creates.
func TestDivisionImportRefusesAnUnknownOrHiddenParent(t *testing.T) { // AC13
	f := newImportFixture(t)
	ops := f.division("Operasi", "operasi", "", false)
	f.division("Lama", "lama", "", true)
	_ = ops

	pv := f.mustPreview("divisions", divHeader+
		"Satu,Operasi > Tidak Ada\r\n"+
		"Dua,Lama\r\n"+
		"Tiga,Operasi >\r\n"+
		"Empat,Operasi\r\n"+
		"Lima,Operasi > Empat\r\n")

	for _, row := range []int{2, 3, 4} {
		if it := issueOf(pv, row, "parent_path"); it == nil || it.Severity != "ERROR" {
			t.Errorf("row %d: no error on parent_path in %+v", row, pv.Issues)
		}
	}
	if it := issueOf(pv, 4, "parent_path"); it == nil || it.Code != "INVALID_PARENT_PATH" {
		t.Errorf("an empty segment = %+v, want INVALID_PARENT_PATH", it)
	}
	if pv.ValidRows != 2 || pv.ErrorRows != 3 {
		t.Fatalf("valid %d error %d, want 2 and 3 (rows 5 and 6 are good): %+v", pv.ValidRows, pv.ErrorRows, pv.Issues)
	}
}

// AC14 (BR10): the same parent group makes a row `skipped`, also for a hidden sibling, which stays hidden. The same
// name under another parent is created.
func TestDivisionImportSkipsASiblingNameAndKeepsAHiddenOneHidden(t *testing.T) { // AC14
	f := newImportFixture(t)
	f.division("Keuangan", "keuangan", "", true)
	f.division("Operasi", "operasi", "", false)

	pv, st := f.finish("divisions", divHeader+"keuangan,\r\nKeuangan,Operasi\r\n")

	if it := issueOf(pv, 2, "name"); it == nil || it.Code != "KEY_EXISTS" || it.Severity != "WARNING" {
		t.Fatalf("row 2 issue = %+v, want a KEY_EXISTS warning", it)
	}
	wantCounts(t, st, 1, 1, 0, 0)
	if got := queryInt(t, f.pool, `SELECT count(*)::int FROM divisions WHERE lower(name) = 'keuangan' AND parent_id IS NULL AND deleted_at IS NOT NULL`); got != 1 {
		t.Fatalf("the hidden root Keuangan changed: %d", got)
	}
	if got := queryInt(t, f.pool, `SELECT count(*)::int FROM divisions c JOIN divisions p ON p.id = c.parent_id WHERE c.name = 'Keuangan' AND p.name = 'Operasi'`); got != 1 {
		t.Fatalf("Keuangan under Operasi = %d, want 1", got)
	}
}

// AC16 (BR12): A under B and B under A, both new: both rows are errors and nothing is written.
func TestDivisionImportRefusesACycleInsideTheFile(t *testing.T) { // AC16
	f := newImportFixture(t)
	before := queryInt(t, f.pool, `SELECT count(*)::int FROM divisions`)

	pv := f.mustPreview("divisions", divHeader+"A,B\r\nB,A\r\nSelf,Self\r\nC,\r\n")

	for _, row := range []int{2, 3, 4} {
		if it := issueOf(pv, row, "parent_path"); it == nil || it.Code != "PARENT_CYCLE" {
			t.Errorf("row %d: issue = %+v, want PARENT_CYCLE", row, it)
		}
	}
	if pv.ValidRows != 1 || pv.ErrorRows != 3 {
		t.Fatalf("valid %d error %d, want 1 and 3", pv.ValidRows, pv.ErrorRows)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM divisions`); n != before {
		t.Fatalf("divisions = %d, want %d: the preview writes nothing", n, before)
	}
}

// BR10: a name twice under one parent: the later row is the error and names the first; a formula cell is an error.
func TestDivisionImportRefusesADuplicateAndAFormulaCell(t *testing.T) {
	f := newImportFixture(t)

	pv := f.mustPreview("divisions", divHeader+"Alfa,\r\n alfa ,\r\n=cmd(),\r\n---,\r\n")

	if it := issueOf(pv, 3, "name"); it == nil || it.Code != "DUPLICATE_KEY" || it.Params == nil || (*it.Params)["first_row"] != "2" {
		t.Fatalf("row 3 issue = %+v, want DUPLICATE_KEY naming row 2", it)
	}
	if it := issueOf(pv, 4, "name"); it == nil || it.Code != "FORMULA_CHARACTER" {
		t.Fatalf("row 4 issue = %+v, want FORMULA_CHARACTER", it)
	}
	if it := issueOf(pv, 5, "name"); it == nil {
		t.Fatalf("row 5 (a name without a letter or digit) has no issue: %+v", pv.Issues)
	}
	if pv.ValidRows != 1 {
		t.Fatalf("valid = %d, want 1", pv.ValidRows)
	}
}

// BR12 (flow rule 5): a chunk takes the tree lock of the manual create, so the job waits while a writer holds it and
// goes on when it commits. An import chunk and a manual create share lockDivisionTree.
func TestDivisionImportChunkWaitsForTheDivisionTreeLock(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("divisions", divHeader+"Operasi,\r\n")
	if _, err := f.svc.ExecuteImport(f.ctx, "divisions", pv.ImportId); err != nil {
		t.Fatal(err)
	}
	release := f.holdLock(7_301_001)
	done := make(chan error, 1)

	go func() { done <- f.runJob(pv.ImportId, "divisions", 1, 3) }()

	select {
	case err := <-done:
		t.Fatalf("the job finished while the tree lock was held: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the job did not finish after the lock was released")
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM divisions WHERE name = 'Operasi'`); n != 1 {
		t.Fatalf("Operasi rows = %d, want 1", n)
	}
}

// Settings BR52, BR54: a second execute is 409, another account sees no status, an unknown list is 404, and a run
// that is gone cancels the job.
func TestDivisionImportExecuteTwiceAnswers409AndAGoneRunCancels(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("divisions", divHeader+"Operasi,\r\n")
	other := auth.WithUser(context.Background(), auth.User{ID: f.staff("system:division:manage"), Email: "other@test.local"})

	if _, err := f.svc.ExecuteImport(f.ctx, "divisions", pv.ImportId); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.ExecuteImport(f.ctx, "divisions", pv.ImportId)
	var ae *httpx.AppError
	if !errors.As(err, &ae) || ae.Status != http.StatusConflict {
		t.Fatalf("second execute = %v, want 409", err)
	}
	if _, err := f.svc.ImportStatus(other, "divisions", pv.ImportId); !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
		t.Fatalf("status of another account = %v, want 404", err)
	}
	if _, err := f.svc.ImportStatus(f.ctx, "roles", pv.ImportId); !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
		t.Fatalf("unknown list = %v, want 404", err)
	}
	var cancel *rivertype.JobCancelError
	if err := f.runJob(missingID, "divisions", 1, 3); !errors.As(err, &cancel) {
		t.Fatalf("job of a gone run = %v, want a cancel", err)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'rbac_structure_import'`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}
