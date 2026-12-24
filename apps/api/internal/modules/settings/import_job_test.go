package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// finishedRun is what the status route reads from import_runs.
type finishedRun struct {
	State      string
	FailedCode *string
	ChunksDone int
	Result     *contract.ResponseSettingsImportRunResult
}

func (f importFixture) runOf(importID string) finishedRun {
	f.t.Helper()
	var out finishedRun
	var raw []byte
	err := f.pool.QueryRow(context.Background(),
		`SELECT state, failed_code, chunks_done, result FROM import_runs WHERE id = $1::uuid`, importID).
		Scan(&out.State, &out.FailedCode, &out.ChunksDone, &raw)
	if err != nil {
		f.t.Fatalf("run %s: %v", importID, err)
	}
	if len(raw) > 0 {
		out.Result = new(contract.ResponseSettingsImportRunResult)
		if err := json.Unmarshal(raw, out.Result); err != nil {
			f.t.Fatal(err)
		}
	}
	return out
}

// runJob runs the worker as River would, on attempt of max.
func (f importFixture) runJob(importID, list string, attempt, max int) error {
	f.t.Helper()
	// The fixture actor is on a system Position, so the database gives it `company:access:all` when the job reads it.
	args := settings.ImportArgs{ImportID: importID, List: list, ActorID: f.actor.ID, ActorEmail: f.actor.Email}
	job := &river.Job[settings.ImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: max}, Args: args}
	return settings.NewImportWorker(f.deps).Work(context.Background(), job)
}

// runQueuedJob runs the newest stored job with the args that the real execute wrote, as River reads them.
func (f importFixture) runQueuedJob() {
	f.t.Helper()
	var raw []byte
	if err := f.pool.QueryRow(context.Background(), `SELECT args FROM river_job WHERE kind = 'settings_master_data_import' ORDER BY id DESC LIMIT 1`).Scan(&raw); err != nil {
		f.t.Fatal(err)
	}
	var args settings.ImportArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		f.t.Fatal(err)
	}
	job := &river.Job[settings.ImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args}
	if err := settings.NewImportWorker(f.deps).Work(context.Background(), job); err != nil {
		f.t.Fatal(err)
	}
}

// BR51 (review findings s13-F1, s15-F1): a key that another writer made after the preview counts as `skipped`, also in
// mode update. The job does not overwrite what the other writer saved.
func TestImportKeyMadeAfterThePreviewIsSkippedInModeUpdate(t *testing.T) {
	f := newImportFixture(t)
	pvCompany := f.mustPreview("companies", "code,legal_name\r\nFLB,Flower Co\r\n")
	pvItem := f.mustPreview("location-types", "code,name\r\nHQ,Head Office\r\n")
	f.company("FLB", "Made by hand", true)
	f.item("location_type", "HQ", "Made by hand", true)

	for list, pv := range map[string]contract.ResponseSettingsImportPreview{"companies": pvCompany, "location-types": pvItem} {
		if _, err := f.svc.ExecuteImport(f.ctx, list, pv.ImportId, "update"); err != nil {
			t.Fatal(err)
		}
		if err := f.runJob(pv.ImportId, list, 1, 3); err != nil {
			t.Fatal(err)
		}
		wantCounts(t, f.runOf(pv.ImportId), 0, 0, 1, 0, 0)
	}
	if got := queryString(t, f.pool, `SELECT legal_name FROM companies WHERE code = 'FLB'`); got != "Made by hand" {
		t.Fatalf("company name = %q, want the name of the other writer", got)
	}
	if got := queryString(t, f.pool, `SELECT name FROM reference_list_items WHERE kind = 'location_type' AND code = 'HQ'`); got != "Made by hand" {
		t.Fatalf("item name = %q, want the name of the other writer", got)
	}
}

// BR46, BR51 (review finding s15-F2): an existing location may have empty cells in the preview. If it is deleted before
// the job, the row is a new record and fails with REQUIRED, and the other rows of the chunk are still written.
func TestImportInsertRechecksRequiredCells(t *testing.T) {
	f := newImportFixture(t)
	x := f.company("TX", "Company X", true)
	hq := f.item("location_type", "HQ", "Head office", true)
	f.location(x, hq, "JKT", "Old Jakarta", true)
	pv := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TX,JKT,,,\r\nTX,B1,Two,HQ,Asia/Jakarta\r\n")
	if pv.ValidRows != 2 {
		t.Fatalf("valid = %d, want 2", pv.ValidRows)
	}
	mustExec(t, f.pool, `DELETE FROM locations WHERE code = 'JKT'`)
	if _, err := f.svc.ExecuteImport(f.ctx, "locations", pv.ImportId, "update"); err != nil {
		t.Fatal(err)
	}

	if err := f.runJob(pv.ImportId, "locations", 1, 3); err != nil {
		t.Fatal(err)
	}

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, 1, 0, 0, 1, 0)
	if len(run.Result.Issues) != 1 || run.Result.Issues[0].Code != "REQUIRED" || run.Result.Issues[0].RowNumber != 2 {
		t.Fatalf("issues = %+v, want row 2 REQUIRED", run.Result.Issues)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM locations WHERE code = 'B1'`); n != 1 {
		t.Fatalf("locations B1 = %d, want 1: the failed row must not stop the chunk", n)
	}
}

// BR53, S05, L142 (review finding s10-F1): an actor whose `company:access:all` key is revoked after the execute writes no
// company. The job reads the key from the database in each chunk, not from its args.
func TestImportJobReadsScopeFresh(t *testing.T) {
	f := newImportFixture(t)
	scoped := f.roleStaff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	ctx := f.asActor(scoped, rbac.MasterDataManage, rbac.CompanyAccessAll)
	pv, err := f.previewAs(ctx, "companies", "code,legal_name\r\nFLB,Flower Co\r\n")
	if err != nil || pv.ValidRows != 1 {
		t.Fatalf("preview = %+v, %v; want 1 valid row", pv, err)
	}
	if _, err := f.svc.ExecuteImport(ctx, "companies", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, f.pool, `UPDATE roles SET permissions = ARRAY['master-data:manage']::text[] WHERE id = (SELECT role_id FROM accounts WHERE id = $1)`, scoped.ID)

	f.runQueuedJob()

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, 0, 0, 0, 1, 0)
	if len(run.Result.Issues) != 1 || run.Result.Issues[0].Code != "NOT_PERMITTED" || run.Result.Issues[0].RowNumber != 2 {
		t.Fatalf("issues = %+v, want row 2 NOT_PERMITTED", run.Result.Issues)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM companies WHERE code = 'FLB'`); n != 0 {
		t.Fatalf("a company was written after the key was revoked")
	}
}

// finish previews a file, executes it, and runs the job once: the whole path of one import.
func (f importFixture) finish(list, mode, csv string) (contract.ResponseSettingsImportPreview, finishedRun) {
	f.t.Helper()
	pv := f.mustPreview(list, csv)
	if _, err := f.svc.ExecuteImport(f.ctx, list, pv.ImportId, mode); err != nil {
		f.t.Fatalf("execute: %v", err)
	}
	if err := f.runJob(pv.ImportId, list, 1, 3); err != nil {
		f.t.Fatalf("job: %v", err)
	}
	return pv, f.runOf(pv.ImportId)
}

func wantCounts(t *testing.T, r finishedRun, created, updated, skipped, failed, rejected int) {
	t.Helper()
	if r.State != "completed" || r.Result == nil {
		t.Fatalf("run = %+v, want completed with a result", r)
	}
	got := r.Result
	if got.Created != created || got.Updated != updated || got.Skipped != skipped || got.Failed != failed || got.Rejected != rejected {
		t.Fatalf("result = created %d updated %d skipped %d failed %d rejected %d; want %d %d %d %d %d",
			got.Created, got.Updated, got.Skipped, got.Failed, got.Rejected, created, updated, skipped, failed, rejected)
	}
	if got.IssuesTotal < len(got.Issues) {
		t.Fatalf("issues_total %d < %d issues sent", got.IssuesTotal, len(got.Issues))
	}
}

// AC65 (BR45): mode skip creates the new code and leaves the existing one as it is.
func TestImportSkipCreatesNewCompaniesAndKeepsExistingOnes(t *testing.T) { // AC65
	f := newImportFixture(t)
	f.company("MDL", "Old Name", true)

	_, run := f.finish("companies", "skip", "code,legal_name\r\nMDL,New Name\r\nFLB,Flower Co\r\n")

	wantCounts(t, run, 1, 0, 1, 0, 0)
	if got := queryString(t, f.pool, `SELECT legal_name FROM companies WHERE code = 'MDL'`); got != "Old Name" {
		t.Fatalf("MDL legal name = %q, want it unchanged", got)
	}
	if got := queryString(t, f.pool, `SELECT legal_name FROM companies WHERE code = 'FLB'`); got != "Flower Co" {
		t.Fatalf("FLB legal name = %q", got)
	}
}

// S02, S10: an import that an act-as session starts logs its end for the real actor, with the act-as prefix.
func TestImportLogsTheEndOfAnActAsRunWithTheTargetPrefix(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("companies", "code,legal_name\r\nFLB,Flower Co\r\n")
	actAs := auth.WithUser(context.Background(), auth.User{
		ID: f.actor.ID, Email: f.actor.Email, Perms: []string{rbac.MasterDataManage, rbac.CompanyAccessAll},
		Act: &auth.Actor{ID: "real-actor", Email: "boss@example.test"},
	})
	if _, err := f.svc.ExecuteImport(actAs, "companies", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	var args settings.ImportArgs
	if err := json.Unmarshal([]byte(queryString(t, f.pool, `SELECT args::text FROM river_job WHERE kind = 'settings_master_data_import'`)), &args); err != nil {
		t.Fatal(err)
	}
	job := &river.Job[settings.ImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args}

	if err := settings.NewImportWorker(f.deps).Work(context.Background(), job); err != nil {
		t.Fatal(err)
	}

	got := queryString(t, f.pool, `SELECT email || '|' || description FROM logging_activities WHERE description LIKE '%selesai%'`)
	want := "boss@example.test|[act-as " + f.actor.Email + "] Impor companies selesai: dibuat 1, diperbarui 0, dilewati 0, gagal 0, ditolak 0"
	if got != want {
		t.Fatalf("end line = %q, want %q", got, want)
	}
}

// AC66 (BR45, BR47): mode update changes the legal name and never changes `active`.
func TestImportUpdateChangesTheNameAndKeepsTheCompanyInactive(t *testing.T) { // AC66
	f := newImportFixture(t)
	f.company("MDL", "Old Name", false)

	_, run := f.finish("companies", "update", "code,legal_name\r\nMDL,New Name\r\n")

	wantCounts(t, run, 0, 1, 0, 0, 0)
	if got := queryString(t, f.pool, `SELECT legal_name || '/' || active::text FROM companies WHERE code = 'MDL'`); got != "New Name/false" {
		t.Fatalf("company = %q, want New Name/false", got)
	}
}

// AC67 (BR46): an empty cell of mode update keeps the stored value; a new code with an empty name is a row error.
func TestImportUpdateKeepsAValueForAnEmptyCell(t *testing.T) { // AC67
	f := newImportFixture(t)
	x := f.company("TX", "Company X", true)
	hq := f.item("location_type", "HQ", "Head office", true)
	f.location(x, hq, "JKT", "Old Jakarta", true)
	mustExec(t, f.pool, `UPDATE locations SET time_zone = 'Asia/Makassar' WHERE code = 'JKT'`)
	header := "company_code,code,name,location_type_code,time_zone\r\n"

	pv, run := f.finish("locations", "update", header+"TX,JKT,New Jakarta,,\r\nTX,NEW,,HQ,Asia/Jakarta\r\n")

	// Row 2 only has the KEY_EXISTS warning: an update with empty cells is valid.
	if it := issueOf(pv, 2, ""); it == nil || it.Code != "KEY_EXISTS" || pv.ValidRows != 1 {
		t.Fatalf("row 2 issue = %+v, valid rows %d; want only the KEY_EXISTS warning and 1 valid row", it, pv.ValidRows)
	}
	if it := issueOf(pv, 3, "name"); it == nil || it.Code != "REQUIRED" {
		t.Fatalf("a new code with an empty name: issue = %+v, want REQUIRED", it)
	}
	wantCounts(t, run, 0, 1, 0, 0, 1)
	if got := queryString(t, f.pool, `SELECT name || '/' || time_zone FROM locations WHERE code = 'JKT'`); got != "New Jakarta/Asia/Makassar" {
		t.Fatalf("location = %q, want the new name and the kept zone", got)
	}
}

// AC72 (BR51): a company deleted between the review and the job makes its rows `failed`; the other row is created.
func TestImportFailsTheRowsOfACompanyThatVanishedBeforeTheJob(t *testing.T) { // AC72
	f := newImportFixture(t)
	f.company("TX", "Company X", true)
	f.company("TY", "Company Y", true)
	f.item("location_type", "HQ", "Head office", true)
	pv := f.mustPreview("locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TX,A1,One,HQ,Asia/Jakarta\r\nTY,B1,Two,HQ,Asia/Jakarta\r\nTY,B2,Three,HQ,Asia/Jakarta\r\n")
	if pv.ValidRows != 3 {
		t.Fatalf("valid = %d, want 3", pv.ValidRows)
	}
	mustExec(t, f.pool, `DELETE FROM companies WHERE code = 'TY'`)

	if _, err := f.svc.ExecuteImport(f.ctx, "locations", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	if err := f.runJob(pv.ImportId, "locations", 1, 3); err != nil {
		t.Fatal(err)
	}

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, 1, 0, 0, 2, 0)
	if len(run.Result.Issues) != 2 || run.Result.Issues[0].RowNumber != 3 || run.Result.Issues[0].Code != "REFERENCE_NOT_FOUND" {
		t.Fatalf("failed issues = %+v, want rows 3 and 4 with REFERENCE_NOT_FOUND", run.Result.Issues)
	}
}

// BR48, S05, AB14 (security review finding 1): an actor whose access to a company is revoked after the review gets no
// location of that company: the job reads the access list again, so the row is `failed`, with the same code as an
// unknown company. The job args come from the real execute, as River reads them.
func TestImportJobHonoursACompanyAccessRevokedAfterTheReview(t *testing.T) {
	f := newImportFixture(t)
	x := f.company("TX", "Company X", true)
	y := f.company("TY", "Company Y", true)
	f.item("location_type", "HQ", "Head office", true)
	scoped := f.env.roleStaff(rbac.MasterDataManage)
	f.grantCompanies(scoped.ID, x, y)
	ctx := f.asActor(scoped, rbac.MasterDataManage)
	pv, err := f.previewAs(ctx, "locations", "company_code,code,name,location_type_code,time_zone\r\n"+
		"TX,A1,One,HQ,Asia/Jakarta\r\nTY,B1,Two,HQ,Asia/Jakarta\r\n")
	if err != nil || pv.ValidRows != 2 {
		t.Fatalf("preview = %+v, %v; want 2 valid rows", pv, err)
	}
	if _, err := f.svc.ExecuteImport(ctx, "locations", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, f.pool, `DELETE FROM account_companies WHERE account_id = $1 AND company_id = $2`, scoped.ID, y)

	f.runQueuedJob()

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, 1, 0, 0, 1, 0)
	if len(run.Result.Issues) != 1 || run.Result.Issues[0].Code != "REFERENCE_NOT_FOUND" || run.Result.Issues[0].RowNumber != 3 {
		t.Fatalf("issues = %+v, want row 3 REFERENCE_NOT_FOUND", run.Result.Issues)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM locations WHERE code = 'B1'`); n != 0 {
		t.Fatalf("a location of the revoked company was written")
	}
}

// S05, BR53 (finding mdi-r1-r1-s2-F1): a list that needs no company access still stops when the account is inactive
// at the chunk. An active account with an empty company list writes the same list (BR53); only the inactive one fails.
func TestImportJobWritesNothingWhenTheActorIsInactiveAtTheChunk(t *testing.T) {
	f := newImportFixture(t)
	scoped := f.env.roleStaff(rbac.MasterDataManage) // no company access at all
	ctx := f.asActor(scoped, rbac.MasterDataManage)
	pv, err := f.previewAs(ctx, "location-types", "code,name\r\nHQ,Head Office\r\n")
	if err != nil || pv.ValidRows != 1 {
		t.Fatalf("preview = %+v, %v; want 1 valid row", pv, err)
	}
	if _, err := f.svc.ExecuteImport(ctx, "location-types", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, f.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, scoped.ID)

	f.runQueuedJob()

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, 0, 0, 0, 1, 0)
	if len(run.Result.Issues) != 1 || run.Result.Issues[0].Code != "NOT_PERMITTED" || run.Result.Issues[0].RowNumber != 2 {
		t.Fatalf("issues = %+v, want row 2 NOT_PERMITTED", run.Result.Issues)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'location_type' AND code = 'HQ'`); n != 0 {
		t.Fatalf("a location type of an inactive account was written")
	}
}

// BR53: the same list from an active account with an empty company list is written.
func TestImportJobWritesAListWithoutCompanyAccessForAnActiveActorWithNoCompany(t *testing.T) {
	f := newImportFixture(t)
	scoped := f.env.roleStaff(rbac.MasterDataManage)
	ctx := f.asActor(scoped, rbac.MasterDataManage)
	pv, err := f.previewAs(ctx, "location-types", "code,name\r\nHQ,Head Office\r\n")
	if err != nil || pv.ValidRows != 1 {
		t.Fatalf("preview = %+v, %v; want 1 valid row", pv, err)
	}
	if _, err := f.svc.ExecuteImport(ctx, "location-types", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}

	f.runQueuedJob()

	wantCounts(t, f.runOf(pv.ImportId), 1, 0, 0, 0, 0)
}

// AC73 (BR50, BR51): 2 valid rows and 1 row error: 2 records exist, rejected is 1, and the bad row is never written.
func TestImportWritesOnlyTheValidRows(t *testing.T) { // AC73
	f := newImportFixture(t)

	_, run := f.finish("companies", "skip", "code,legal_name\r\nT01,First Co\r\nT02,Second Co\r\nbad code,Third Co\r\n")

	wantCounts(t, run, 2, 0, 0, 0, 1)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM companies`); n != 2 {
		t.Fatalf("companies = %d, want 2", n)
	}
	var payload *string
	if err := f.pool.QueryRow(context.Background(), `SELECT payload::text FROM import_runs WHERE state = 'completed'`).Scan(&payload); err != nil || payload != nil {
		t.Fatalf("payload = %v (%v), want it cleared after completion", payload, err)
	}
}

// AC81 (BR45): the same file twice in mode skip: the second run creates nothing and skips every row.
func TestImportTwiceInSkipModeCreatesNoDuplicate(t *testing.T) { // AC81
	f := newImportFixture(t)
	csv := "code,name,sort_order\r\nWFO,Office,1\r\nWFH,Home,2\r\nWFA,Anywhere,3\r\n"

	_, first := f.finish("work-arrangements", "skip", csv)
	_, second := f.finish("work-arrangements", "skip", csv)

	wantCounts(t, first, 3, 0, 0, 0, 0)
	wantCounts(t, second, 0, 0, 3, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'work_arrangement'`); n != 3 {
		t.Fatalf("items = %d, want 3", n)
	}
}

// A key that another writer made after the review counts as skipped (BR51).
func TestImportCountsAKeyOfAnotherWriterAsSkipped(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("companies", "code,legal_name\r\nT01,First Co\r\nT02,Second Co\r\n")
	f.company("T02", "Made by hand", true)

	if _, err := f.svc.ExecuteImport(f.ctx, "companies", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}
	if err := f.runJob(pv.ImportId, "companies", 1, 3); err != nil {
		t.Fatal(err)
	}

	wantCounts(t, f.runOf(pv.ImportId), 1, 0, 1, 0, 0)
	if got := queryString(t, f.pool, `SELECT legal_name FROM companies WHERE code = 'T02'`); got != "Made by hand" {
		t.Fatalf("T02 = %q, want the manual row", got)
	}
}

// AC80 (BR55): one activity line at enqueue and one at the end, and neither holds a cell value.
func TestImportWritesTwoActivityLinesWithoutCellValues(t *testing.T) { // AC80
	f := newImportFixture(t)

	f.finish("companies", "skip", "code,legal_name\r\nSECRETCODE1,Confidential Legal Name\r\nSECRETCODE2,Another Name\r\nSECRETCODE3,Third Name\r\n")

	var lines []string
	for _, l := range f.activityLog() {
		if strings.Contains(l, "Impor") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("import activity lines = %v, want 2", lines)
	}
	for _, l := range lines {
		if strings.Contains(l, "SECRETCODE") || strings.Contains(l, "Confidential") {
			t.Fatalf("activity line holds a cell value: %q", l)
		}
	}
	if !strings.Contains(lines[1], "dibuat 3") {
		t.Fatalf("finish line = %q, want the created count", lines[1])
	}
}

// failingTrigger makes an insert of a reference item with the code ZZZ_FAIL fail, so one chunk can fail after an
// earlier chunk committed. It is dropped at the end of the test.
func (f importFixture) failingTrigger() (remove func()) {
	f.t.Helper()
	mustExec(f.t, f.pool, `CREATE OR REPLACE FUNCTION import_test_fail() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF NEW.code = 'ZZZ_FAIL' THEN RAISE EXCEPTION 'forced failure'; END IF; RETURN NEW; END $$`)
	mustExec(f.t, f.pool, `CREATE TRIGGER import_test_fail BEFORE INSERT ON reference_list_items FOR EACH ROW EXECUTE FUNCTION import_test_fail()`)
	remove = func() {
		mustExec(f.t, f.pool, `DROP TRIGGER IF EXISTS import_test_fail ON reference_list_items`)
		mustExec(f.t, f.pool, `DROP FUNCTION IF EXISTS import_test_fail()`)
	}
	f.t.Cleanup(remove)
	return remove
}

// twoChunkFile has 500 rows for chunk 1 and one row, ZZZ_FAIL, for chunk 2.
func twoChunkFile() string {
	var b strings.Builder
	b.WriteString("code,name,sort_order\r\n")
	for i := 1; i <= 500; i++ {
		fmt.Fprintf(&b, "R%03d,Reason %d,%d\r\n", i, i, i)
	}
	b.WriteString("ZZZ_FAIL,Forced,1\r\n")
	return b.String()
}

// A retry resumes at the next chunk: chunk 1 is not written twice, and the counters of chunk 1 carry over.
func TestImportRetryResumesAtTheNextChunk(t *testing.T) {
	f := newImportFixture(t)
	remove := f.failingTrigger()
	pv := f.mustPreview("status-change-reasons", twoChunkFile())
	if _, err := f.svc.ExecuteImport(f.ctx, "status-change-reasons", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}

	if err := f.runJob(pv.ImportId, "status-change-reasons", 1, 3); err == nil {
		t.Fatal("attempt 1 must fail in chunk 2")
	}
	mid := f.runOf(pv.ImportId)
	if mid.State != "active" || mid.ChunksDone != 1 {
		t.Fatalf("after attempt 1: state %s, chunks done %d; want active and 1", mid.State, mid.ChunksDone)
	}
	remove()
	if err := f.runJob(pv.ImportId, "status-change-reasons", 2, 3); err != nil {
		t.Fatalf("attempt 2: %v", err)
	}

	wantCounts(t, f.runOf(pv.ImportId), 501, 0, 0, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'status_change_reason'`); n != 501 {
		t.Fatalf("items = %d, want 501", n)
	}
}

// AC87 (BR51, BR52): the last attempt fails after chunk 1: the run is `failed` with INTERNAL and an empty result,
// chunk 1 stays, execute again answers 409, and a new upload in mode skip finishes the load with no duplicate.
func TestImportLastAttemptFailsAfterChunkOneAndANewUploadFinishesTheLoad(t *testing.T) { // AC87
	f := newImportFixture(t)
	remove := f.failingTrigger()
	pv := f.mustPreview("status-change-reasons", twoChunkFile())
	if _, err := f.svc.ExecuteImport(f.ctx, "status-change-reasons", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt <= 3; attempt++ {
		if err := f.runJob(pv.ImportId, "status-change-reasons", attempt, 3); err == nil {
			t.Fatalf("attempt %d must fail", attempt)
		}
	}

	run := f.runOf(pv.ImportId)
	if run.State != "failed" || run.FailedCode == nil || *run.FailedCode != "INTERNAL" || run.Result != nil {
		t.Fatalf("run = %+v, want failed, INTERNAL, empty result", run)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'status_change_reason'`); n != 500 {
		t.Fatalf("items = %d, want the 500 rows of chunk 1", n)
	}
	_, err := f.svc.ExecuteImport(f.ctx, "status-change-reasons", pv.ImportId, "skip")
	_ = appErr(t, err, http.StatusConflict, "")

	remove()
	_, again := f.finish("status-change-reasons", "skip", twoChunkFile())
	wantCounts(t, again, 1, 0, 500, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'status_change_reason'`); n != 501 {
		t.Fatalf("items = %d, want 501 with no duplicate", n)
	}
}

// BR51: a run that is gone cancels the job and writes nothing.
func TestImportJobOfAGoneRunCancelsAndWritesNothing(t *testing.T) {
	f := newImportFixture(t)

	err := f.runJob(missingID, "companies", 1, 3)

	var cancel *rivertype.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("err = %v, want a job cancel", err)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM companies`); n != 0 {
		t.Fatalf("companies = %d, want 0", n)
	}
}

// BR52: Enqueue, the job, and the activity line commit together; a second execute of the run answers 409.
func TestImportExecuteInsertsOneJobAndASecondExecuteAnswers409(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("companies", "code,legal_name\r\nT01,First Co\r\n")

	got, err := f.svc.ExecuteImport(f.ctx, "companies", pv.ImportId, "skip")

	if err != nil || got.ImportId != pv.ImportId || got.State != "queued" {
		t.Fatalf("execute = %+v, %v; want queued", got, err)
	}
	_, err = f.svc.ExecuteImport(f.ctx, "companies", pv.ImportId, "skip")
	_ = appErr(t, err, http.StatusConflict, "")
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'settings_master_data_import'`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}
