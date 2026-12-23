package employee_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Tests of the decision service (plan T14): submit, approve, reject, and cancel as conditional moves under the batch row
// lock (BR29 to BR31, BR35, BR36, BR41). The service is called directly; the routes come in T15 and T16. A batch comes
// from the real upload service, so the content hash and the counts are the ones that the screen reads.

const (
	codeConflict       = "CONFLICT"
	codeContentChanged = "IMPORT_CONTENT_CHANGED"
	codeNotSubmittable = "IMPORT_NOT_SUBMITTABLE"
	codeWarningsNotAck = "IMPORT_WARNINGS_NOT_ACKNOWLEDGED"
)

// useJobs gives the service the insert-only River client of the API and empties the publish jobs of the test.
func (e *env) useJobs() {
	e.t.Helper()
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		e.t.Fatal(err)
	}
	e.svc.SetImportJobs(client)
	mustExec(e.t, e.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish)
	e.t.Cleanup(func() { mustExec(e.t, e.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish) })
}

// approver is an account that holds only the approve key and the access list of companies.
func (e *env) approver(id string, companies ...string) context.Context {
	e.t.Helper()
	return e.reader(id, []string{rbac.EmployeeImportApprove}, companies...)
}

func (e *env) batchStatus(batchID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT status::text FROM employee_import_batches WHERE id = $1`, batchID)
}

func (e *env) rowCount(batchID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, batchID)
}

func (e *env) jobCount(batchID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = $1 AND args->>'batch_id' = $2`, jobs.KindEmployeeImportPublish, batchID)
}

func (e *env) activityCount() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities`)
}

// wantOneLine checks AC82: exactly one new activity line since before, with the batch id and no email.
func (e *env) wantOneLine(before int, batchID string) string {
	e.t.Helper()
	if after := e.activityCount(); after != before+1 {
		e.t.Fatalf("%d activity rows, want %d (one line)", after, before+1)
	}
	line := queryString(e.t, e.pool, `SELECT description FROM logging_activities ORDER BY created_at DESC, id DESC LIMIT 1`)
	if !strings.Contains(line, batchID) || strings.Contains(line, "@") {
		e.t.Fatalf("activity line %q must hold the batch id and no email", line)
	}
	return line
}

func submitBody(batch contract.ResponseEmployeeImportBatch, ack bool) contract.RequestEmployeeImportSubmit {
	return contract.RequestEmployeeImportSubmit{ContentHash: batch.ContentHash, WarningsAcknowledged: ack}
}

// submitted stages two good rows as the uploader and submits them. It returns the batch.
func (e *env) submitted(ctx context.Context) contract.ResponseEmployeeImportBatch {
	e.t.Helper()
	batch := e.mustStage(ctx, e.goodRow(nil), e.goodRow(nil))
	out, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false))
	if err != nil {
		e.t.Fatalf("submit: %v", err)
	}
	return out
}

// AC62, AC59, AC74 (job part), AC82: submit, then approve by an uploader that also holds the approve key. The reply is
// the batch in APPROVED, no employee exists before the job, one unique job exists, and each step writes one line.
func TestImportDecideSubmitAndApprove(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := e.mustStage(ctx, e.goodRow(nil), e.goodRow(nil))

	before := e.activityCount()
	submitted, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if submitted.Status != contract.EmployeeImportStatusSUBMITTED || submitted.SubmittedAt == nil || submitted.WarningsAcknowledgedAt != nil {
		t.Fatalf("submitted = %+v, want SUBMITTED with a time and no acknowledgement", submitted)
	}
	e.wantOneLine(before, batch.Id)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 0 {
		t.Fatalf("%d employees after submit, want 0 (AC59)", n)
	}

	before = e.activityCount()
	approved, err := e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != contract.EmployeeImportStatusAPPROVED || approved.DecidedAt == nil || approved.DecidedByName == nil || *approved.DecidedByName != uploaderID+"@example.test" {
		t.Fatalf("approved = %+v, want APPROVED, decided by the uploader", approved)
	}
	if got := queryString(t, e.pool, `SELECT approved_content_hash FROM employee_import_batches WHERE id = $1`, batch.Id); got != batch.ContentHash {
		t.Fatalf("approved hash = %q, want %q", got, batch.ContentHash)
	}
	e.wantOneLine(before, batch.Id)
	if n := e.jobCount(batch.Id); n != 1 {
		t.Fatalf("%d publish jobs, want 1", n)
	}
	if n := e.rowCount(batch.Id); n != 2 {
		t.Fatalf("%d rows after approve, want 2 (the job deletes them)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 0 {
		t.Fatalf("%d employees after approve, want 0 until the job runs", n)
	}

	// AC74 worker part: the job runs twice and one employee per row exists.
	for attempt := 1; attempt <= 2; attempt++ {
		if err := e.runPublish(e.publishWorker(), batch.Id, attempt); err != nil {
			t.Fatalf("publish attempt %d: %v", attempt, err)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 2 || e.batchStatus(batch.Id) != "PUBLISHED" {
		t.Fatalf("%d employees and state %s, want 2 and PUBLISHED", n, e.batchStatus(batch.Id))
	}
}

// AC62: an approver without the key gets 403 and the batch stays SUBMITTED; AC60 (approve part): a holder of the upload key
// only cannot approve or reject, and a holder of the approve key only cannot submit or cancel.
func TestImportDecideNeedsTheKeyOfTheAction(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport)
	batch := e.submitted(ctx)
	before := e.activityCount()

	_, err := e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
	wantCode(t, err, 403, "FORBIDDEN")
	_, err = e.svc.RejectImportBatch(ctx, batch.Id, contract.RequestEmployeeImportReject{Reason: "tidak sesuai"})
	wantCode(t, err, 403, "FORBIDDEN")

	approver := e.approver("m", e.companyMDL, e.companyFLB)
	_, err = e.svc.SubmitImportBatch(approver, batch.Id, submitBody(batch, false))
	wantCode(t, err, 403, "FORBIDDEN")
	_, err = e.svc.CancelImportBatch(approver, batch.Id)
	wantCode(t, err, 403, "FORBIDDEN")

	if got := e.batchStatus(batch.Id); got != "SUBMITTED" || e.jobCount(batch.Id) != 0 || e.activityCount() != before {
		t.Fatalf("state %s, %d jobs, %d lines; want SUBMITTED, 0 jobs, no new line", got, e.jobCount(batch.Id), e.activityCount()-before)
	}
}

// AC58: a decision on a batch in a state that does not allow it answers 409 and changes nothing.
func TestImportDecideStateGuards(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := e.mustStage(ctx, e.goodRow(nil))
	hash := batch.ContentHash
	approve := contract.RequestEmployeeImportApprove{ContentHash: hash}

	// STAGED: approve and reject answer 409.
	_, err := e.svc.ApproveImportBatch(ctx, batch.Id, approve)
	wantCode(t, err, 409, codeConflict)
	_, err = e.svc.RejectImportBatch(ctx, batch.Id, contract.RequestEmployeeImportReject{Reason: "x"})
	wantCode(t, err, 409, codeConflict)

	// SUBMITTED: a second submit answers 409.
	if _, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false)); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false))
	wantCode(t, err, 409, codeConflict)

	// A final state: nothing moves any more.
	for _, state := range []string{"PUBLISHED", "REJECTED", "CANCELLED", "FAILED", "EXPIRED"} {
		extra := ""
		switch state {
		case "REJECTED":
			extra = `, decision_reason = 'x'`
		case "FAILED":
			extra = `, failed_code = 'INTERNAL'`
		}
		mustExec(t, e.pool, `UPDATE employee_import_batches SET status = $2::employee_import_status`+extra+` WHERE id = $1`, batch.Id, state)
		_, err = e.svc.CancelImportBatch(ctx, batch.Id)
		wantCode(t, err, 409, codeConflict)
		_, err = e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false))
		wantCode(t, err, 409, codeConflict)
		_, err = e.svc.ApproveImportBatch(ctx, batch.Id, approve)
		wantCode(t, err, 409, codeConflict)
		if got := e.batchStatus(batch.Id); got != state {
			t.Fatalf("state = %s, want %s unchanged", got, state)
		}
	}
	if e.jobCount(batch.Id) != 0 {
		t.Fatal("a refused approve inserted a job")
	}
}

// AC83 (write part): another account of the company scope answers 403 on submit and cancel, also for a PUBLISHED batch
// (the check order puts "not the uploader" before the state check); an account outside the scope answers 404.
func TestImportDecideCheckOrder(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(rbac.EmployeeImport)
	batch := e.mustStage(ctx, e.goodRow(nil))

	inScope := e.reader("v", []string{rbac.EmployeeImport, rbac.EmployeeImportApprove}, e.companyMDL)
	outside := e.reader("z", []string{rbac.EmployeeImport}, e.companyFLB)

	_, err := e.svc.SubmitImportBatch(inScope, batch.Id, submitBody(batch, false))
	wantCode(t, err, 403, "FORBIDDEN")
	_, err = e.svc.CancelImportBatch(inScope, batch.Id)
	wantCode(t, err, 403, "FORBIDDEN")
	_, err = e.svc.SubmitImportBatch(outside, batch.Id, submitBody(batch, false))
	wantCode(t, err, 404, "NOT_FOUND")
	_, err = e.svc.CancelImportBatch(outside, batch.Id)
	wantCode(t, err, 404, "NOT_FOUND")
	_, err = e.svc.CancelImportBatch(inScope, "00000000-0000-0000-0000-000000000000")
	wantCode(t, err, 404, "NOT_FOUND")
	if got := e.batchStatus(batch.Id); got != "STAGED" {
		t.Fatalf("state = %s, want STAGED", got)
	}

	mustExec(t, e.pool, `UPDATE employee_import_batches SET status = 'PUBLISHED' WHERE id = $1`, batch.Id)
	_, err = e.svc.CancelImportBatch(inScope, batch.Id)
	wantCode(t, err, 403, "FORBIDDEN") // not 409
	_, err = e.svc.CancelImportBatch(outside, batch.Id)
	wantCode(t, err, 404, "NOT_FOUND")
}

// AC63: an approver with access to one of the two companies of the batch answers 404 for approve and reject; the batch
// stays SUBMITTED and no job exists.
func TestImportDecideApproverNeedsEveryCompany(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport)
	batch := e.mustStage(ctx, e.goodRow(nil), e.goodRow(csvRow{"company_code": "FLB", "location_code": "LFLB"}))
	if _, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false)); err != nil {
		t.Fatal(err)
	}

	partial := e.approver("m", e.companyMDL)
	_, err := e.svc.ApproveImportBatch(partial, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
	wantCode(t, err, 404, "NOT_FOUND")
	_, err = e.svc.RejectImportBatch(partial, batch.Id, contract.RequestEmployeeImportReject{Reason: "x"})
	wantCode(t, err, 404, "NOT_FOUND")
	if got := e.batchStatus(batch.Id); got != "SUBMITTED" || e.jobCount(batch.Id) != 0 {
		t.Fatalf("state %s and %d jobs, want SUBMITTED and 0", got, e.jobCount(batch.Id))
	}

	full := e.approver("n", e.companyMDL, e.companyFLB)
	if _, err := e.svc.ApproveImportBatch(full, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash}); err != nil {
		t.Fatalf("approve with both companies: %v", err)
	}
}

// AC64, AC73 (submit part): a batch with an error row, or with no creatable row, answers 422 on submit and stays
// STAGED; a reject without a reason answers 422.
func TestImportDecideSubmitGuards(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)

	withError := e.mustStage(ctx, e.goodRow(nil), e.goodRow(csvRow{"email": "bad-email"}))
	_, err := e.svc.SubmitImportBatch(ctx, withError.Id, submitBody(withError, true))
	wantCode(t, err, 422, codeNotSubmittable)
	if got := e.batchStatus(withError.Id); got != "STAGED" {
		t.Fatalf("state = %s, want STAGED", got)
	}

	// AC73: the same file after its publish is all DUPLICATE: nothing to create.
	file := []csvRow{
		e.goodRow(csvRow{"employee_number": "SAME-1", "full_name": "Ani Satu", "birth_date": "1991-01-01"}),
		e.goodRow(csvRow{"employee_number": "SAME-2", "full_name": "Ani Dua", "birth_date": "1991-01-02"}),
		e.goodRow(csvRow{"employee_number": "SAME-3", "full_name": "Ani Tiga", "birth_date": "1991-01-03"}),
	}
	e.publishStaged(e.mustStage(ctx, file...))
	employees := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`)
	for i := range file {
		file[i]["email"] = "again" + string(rune('a'+i)) + "@test.local"
	}
	again := e.mustStage(ctx, file...)
	if again.DuplicateRows != 3 || again.ReadyRows != 0 {
		t.Fatalf("again = %+v, want 3 duplicate rows and 0 ready", again)
	}
	_, err = e.svc.SubmitImportBatch(ctx, again.Id, submitBody(again, true))
	wantCode(t, err, 422, codeNotSubmittable)
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); got != employees {
		t.Fatalf("%d employees, want %d unchanged", got, employees)
	}

	// A reject without a reason, with only blanks, or over 500 characters.
	good := e.submitted(ctx)
	for _, reason := range []string{"", "   ", strings.Repeat("x", 501)} {
		_, err = e.svc.RejectImportBatch(ctx, good.Id, contract.RequestEmployeeImportReject{Reason: reason})
		wantCode(t, err, 422, "VALIDATION_ERROR")
	}
	if got := e.batchStatus(good.Id); got != "SUBMITTED" || e.rowCount(good.Id) != 2 {
		t.Fatalf("state %s with %d rows, want SUBMITTED with 2", got, e.rowCount(good.Id))
	}
}

// AC72 (submit part), BR34: a warning row (a possible duplicate person, a new Jabatan) needs the acknowledgement; the
// acknowledgement is stored with the actor.
func TestImportDecideSubmitNeedsTheWarningsAcknowledged(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-bare", nil, false)
	keys := []string{rbac.EmployeeImport, rbac.SystemPositionManage, rbac.SystemRoleManage}
	ctx := e.stager(keys...)
	mustExec(t, e.pool, `UPDATE roles SET permissions = $1::text[] WHERE id = 'role-upl'`, keys)
	e.created(e.body()) // Budi Santoso, born 1990-05-01, company MDL

	person := e.mustStage(ctx, e.goodRow(csvRow{"full_name": "Budi Santoso", "birth_date": "1990-05-01"}))
	jabatan := e.mustStage(ctx, e.goodRow(csvRow{"position": "pos-bare"}))
	for _, batch := range []contract.ResponseEmployeeImportBatch{person, jabatan} {
		if batch.WarningRows != 1 {
			t.Fatalf("batch %s has %d warning rows, want 1", batch.Id, batch.WarningRows)
		}
		_, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false))
		wantCode(t, err, 422, codeWarningsNotAck)
		if got := e.batchStatus(batch.Id); got != "STAGED" {
			t.Fatalf("state = %s, want STAGED", got)
		}
		out, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, true))
		if err != nil {
			t.Fatalf("submit with the acknowledgement: %v", err)
		}
		if out.Status != contract.EmployeeImportStatusSUBMITTED || out.WarningsAcknowledgedAt == nil {
			t.Fatalf("out = %+v, want SUBMITTED with the acknowledgement time", out)
		}
		if by := queryString(t, e.pool, `SELECT warnings_ack_by FROM employee_import_batches WHERE id = $1`, batch.Id); by != uploaderID {
			t.Fatalf("warnings_ack_by = %q, want the uploader", by)
		}
	}
}

// AC65, AB15: rows that change after the reader saw them make submit and approve answer 409, and a body hash that is
// not the stored hash does the same. Nothing is published or queued.
func TestImportDecideContentChanged(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)

	staged := e.mustStage(ctx, e.goodRow(nil), e.goodRow(nil))
	_, err := e.svc.SubmitImportBatch(ctx, staged.Id, contract.RequestEmployeeImportSubmit{ContentHash: strings.Repeat("0", 64)})
	wantCode(t, err, 409, codeContentChanged)
	// BR68 (row changed): the first data row is source line 2.
	mustExec(t, e.pool, `UPDATE employee_import_rows SET full_name = 'Diubah' WHERE batch_id = $1 AND row_number = 2`, staged.Id)
	_, err = e.svc.SubmitImportBatch(ctx, staged.Id, submitBody(staged, false))
	wantCode(t, err, 409, codeContentChanged)
	if got := e.batchStatus(staged.Id); got != "STAGED" {
		t.Fatalf("state = %s, want STAGED", got)
	}

	batch := e.submitted(ctx)
	_, err = e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: strings.Repeat("0", 64)})
	wantCode(t, err, 409, codeContentChanged)
	mustExec(t, e.pool, `UPDATE employee_import_rows SET full_name = 'Diubah' WHERE batch_id = $1 AND row_number = 2`, batch.Id)
	_, err = e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
	wantCode(t, err, 409, codeContentChanged)
	if got := e.batchStatus(batch.Id); got != "SUBMITTED" || e.jobCount(batch.Id) != 0 {
		t.Fatalf("state %s and %d jobs, want SUBMITTED and 0", got, e.jobCount(batch.Id))
	}
}

// AC74 (request part), AB21: two approves at the same time give one success, one 409, and one job.
func TestImportDecideParallelApproves(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := e.submitted(ctx)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantCode(t, err, 409, codeConflict)
		conflict++
	}
	if ok != 1 || conflict != 1 || e.jobCount(batch.Id) != 1 || e.batchStatus(batch.Id) != "APPROVED" {
		t.Fatalf("%d ok, %d conflict, %d jobs, state %s; want 1, 1, 1, APPROVED", ok, conflict, e.jobCount(batch.Id), e.batchStatus(batch.Id))
	}
}

// AC74, L381, L475: a held batch row makes the approve wait; when the holder moves the batch, the approve answers 409
// and inserts no job.
func TestImportDecideHeldBatchRowMakesApproveWait(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := e.submitted(ctx)

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := holder.Exec(context.Background(), `SELECT id FROM employee_import_batches WHERE id = $1 FOR UPDATE`, batch.Id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("approve returned while the batch row was held: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	if _, err := holder.Exec(context.Background(), `UPDATE employee_import_batches SET status = 'CANCELLED', rows_purged_at = now() WHERE id = $1`, batch.Id); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantCode(t, err, 409, codeConflict)
	case <-time.After(10 * time.Second):
		t.Fatal("approve did not return after the holder committed")
	}
	if e.jobCount(batch.Id) != 0 {
		t.Fatal("the approve inserted a job for a cancelled batch")
	}
}

// AC75 (reject and cancel part), AC104 (reject and cancel part), AC82: the rows go in the transaction of the move, the
// header stays with its counts, the purge time, and the actor, and the batch stays readable by its company reader.
func TestImportDecideRejectAndCancelDeleteTheRows(t *testing.T) {
	e := newEnv(t)
	e.useJobs()
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	approver := e.approver("m", e.companyMDL, e.companyFLB)

	rejected := e.submitted(ctx)
	before := e.activityCount()
	out, err := e.svc.RejectImportBatch(approver, rejected.Id, contract.RequestEmployeeImportReject{Reason: "  Data belum lengkap  "})
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	line := e.wantOneLine(before, rejected.Id)
	if strings.Contains(line, "Data belum lengkap") {
		t.Fatalf("activity line %q holds the reason text", line)
	}
	if out.Status != contract.EmployeeImportStatusREJECTED || out.DecisionReason == nil || *out.DecisionReason != "Data belum lengkap" ||
		out.DecidedAt == nil || out.RowsPurgedAt == nil || out.TotalRows != 2 || out.ReadyRows != 2 {
		t.Fatalf("rejected = %+v, want REJECTED with the trimmed reason, a purge time, and the counts kept", out)
	}
	if n := e.rowCount(rejected.Id); n != 0 {
		t.Fatalf("%d rows after reject, want 0", n)
	}

	for _, from := range []string{"STAGED", "SUBMITTED"} {
		batch := e.mustStage(ctx, e.goodRow(nil))
		if from == "SUBMITTED" {
			if _, err := e.svc.SubmitImportBatch(ctx, batch.Id, submitBody(batch, false)); err != nil {
				t.Fatal(err)
			}
		}
		before = e.activityCount()
		out, err := e.svc.CancelImportBatch(ctx, batch.Id)
		if err != nil {
			t.Fatalf("cancel from %s: %v", from, err)
		}
		e.wantOneLine(before, batch.Id)
		if out.Status != contract.EmployeeImportStatusCANCELLED || out.RowsPurgedAt == nil || out.TotalRows != 1 || e.rowCount(batch.Id) != 0 {
			t.Fatalf("cancelled from %s = %+v with %d rows, want CANCELLED, purged, counts kept, 0 rows", from, out, e.rowCount(batch.Id))
		}
		// The rows list is empty and the detail still answers for a reader of the company set (AC104).
		list, err := e.svc.ListImportRows(approver, batch.Id, employee.ImportRowQuery{Page: 1, Take: 25, Tab: "all", SortOrder: "asc"})
		if err != nil || list.Total != 0 {
			t.Fatalf("rows after cancel = %+v, %v; want none", list, err)
		}
		if _, err := e.svc.ImportBatch(approver, batch.Id); err != nil {
			t.Fatalf("detail after cancel: %v", err)
		}
	}
	if e.jobCount(rejected.Id) != 0 {
		t.Fatal("a reject inserted a job")
	}
}

// BR31: an act-as or any request without a user answers 401 before any read.
func TestImportDecideNeedsAUser(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.CancelImportBatch(context.Background(), "x")
	wantCode(t, err, 401, "UNAUTHORIZED")
}

// The jobs client is required for approve: without it the service refuses and the batch stays SUBMITTED, so no approved
// batch exists without its job (J02).
func TestImportDecideApproveNeedsAJobClient(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	batch := e.submitted(ctx)
	if _, err := e.svc.ApproveImportBatch(ctx, batch.Id, contract.RequestEmployeeImportApprove{ContentHash: batch.ContentHash}); err == nil {
		t.Fatal("approve without a job client succeeded")
	}
	if got := e.batchStatus(batch.Id); got != "SUBMITTED" {
		t.Fatalf("state = %s, want SUBMITTED", got)
	}
}
