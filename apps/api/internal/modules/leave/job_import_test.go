package leave

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// These tests need the real test Postgres (CI probe C4). They run the job body directly: Run is what the worker calls.

type runnerEnv struct {
	*importEnv
	runner *AdjustImportRunner
	kept   map[string]adjustImportPayload // payloads copied before the run, because a completed run clears its payload
}

func (e *runnerEnv) keep(importID string, p adjustImportPayload) { e.kept[importID] = p }

func newRunnerEnv(t *testing.T) *runnerEnv {
	t.Helper()
	e := &runnerEnv{importEnv: newImportEnv(t), kept: map[string]adjustImportPayload{}}
	// The job reads the company access list of the uploader from the database, not from the token.
	e.mustExec(`UPDATE roles SET permissions = ARRAY['company:access:all']::text[] WHERE id = 'role'`)
	e.runner = NewAdjustImportRunner(e.pool, e.ledger, nil, slog.Default(), func() time.Time { return e.now })
	return e
}

// queue moves a stored run to `queued` and inserts its summary row, as Execute does without the job insert.
func (e *runnerEnv) queue(importID, owner string) error {
	return db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		_, _, err := e.runner.enqueue(context.Background(), tx, owner, importID)
		return err
	})
}

func (e *runnerEnv) operationsOf(importID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM leave_operations WHERE operation_kind = 'ADJUST' AND reference_type = 'ADJUST_KEY' AND reference_id LIKE $1`,
		importID+":%").Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *runnerEnv) summary(importID string) (state string, applied, skipped int, code *string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(),
		`SELECT state, applied_rows, skipped_rows, error_code FROM leave_adjustment_runs WHERE import_id = $1`, importID).
		Scan(&state, &applied, &skipped, &code); err != nil {
		e.t.Fatal(err)
	}
	return state, applied, skipped, code
}

// balancesByEmployee is the balance of the heads of every employee, by employee id.
func (e *runnerEnv) balancesByEmployee() map[string]int {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT employee_id, SUM(balance_units)::int FROM leave_balance_heads GROUP BY employee_id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var units int
		if err := rows.Scan(&id, &units); err != nil {
			e.t.Fatal(err)
		}
		out[id] = units
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *runnerEnv) alertLines() int {
	return e.countAll(`SELECT count(*) FROM logging_activities WHERE description LIKE 'Peringatan:%'`)
}

// replayChunk writes every item of a stored run again in one committed transaction, as a retry of a chunk does after
// a crash between the commit and the progress write.
func (e *runnerEnv) replayChunk(importID, owner string) {
	e.t.Helper()
	_, payload := e.storedPayloadOrEmpty(importID, owner)
	job := adjustChunkJob{importID: importID, ownerID: owner, email: owner + "@example.test", reason: payload.Reason}
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM leave_adjustment_runs WHERE import_id = $1`, importID).Scan(&job.summaryID); err != nil {
		e.t.Fatal(err)
	}
	tally := newAdjustImportTally(0)
	err := db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		return e.runner.writeChunk(context.Background(), tx, job, payload.Items, tally)
	})
	if err != nil {
		e.t.Fatalf("replay: %v", err)
	}
}

// storedPayloadOrEmpty reads the payload before the run completes (a completed run clears it): the tests that replay a
// chunk keep a copy through the items they pass in.
func (e *runnerEnv) storedPayloadOrEmpty(importID, owner string) (importrun.Run, adjustImportPayload) {
	e.t.Helper()
	if p, ok := e.kept[importID]; ok {
		return importrun.Run{}, p
	}
	return e.storedPayload(importID, owner)
}

// refuseSummaryWrites makes every update of the summary table fail until the returned function runs. The cleanup removes
// the trigger when a test ends first, because the cloned database is shared by the tests of the package.
func (e *runnerEnv) refuseSummaryWrites() (restore func()) {
	e.t.Helper()
	e.mustExec(`CREATE FUNCTION refuse_summary_write() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'the summary write is refused by the test'; END $$`)
	e.mustExec(`CREATE TRIGGER refuse_summary_write BEFORE UPDATE ON leave_adjustment_runs FOR EACH ROW EXECUTE FUNCTION refuse_summary_write()`)
	removed := false
	restore = func() {
		if removed {
			return
		}
		removed = true
		e.mustExec(`DROP TRIGGER refuse_summary_write ON leave_adjustment_runs`)
		e.mustExec(`DROP FUNCTION refuse_summary_write()`)
	}
	e.t.Cleanup(restore)
	return restore
}

// s4-F2 (D03): the summary write fails after the run record write succeeded. startRun returns the error, and both records
// stay queued. Two separate transactions would leave the run record active.
func TestAdjustImportStartRunRollsBackBothRecords(t *testing.T) {
	e := newRunnerEnv(t)
	id := e.preview(e.numberOf(e.employee()) + ",1").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	e.refuseSummaryWrites()

	var cancelErr *rivertype.JobCancelError
	err := e.runner.startRun(context.Background(), id)
	if err == nil || errors.As(err, &cancelErr) {
		t.Fatalf("startRun = %v, want a plain error so that River retries", err)
	}
	if state, _, _, _ := e.summary(id); state != "QUEUED" {
		t.Fatalf("summary state = %s, want QUEUED", state)
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs WHERE id = '` + id + `' AND state = '` + importrun.StateQueued + `'`); n != 1 {
		t.Fatalf("the run record is not queued after the failed start")
	}
}

// s14-F3 (D03): the run record and the summary row become active in one transaction.
func TestAdjustImportStartRunMovesBothRecords(t *testing.T) {
	e := newRunnerEnv(t)
	id := e.preview(e.numberOf(e.employee()) + ",1").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.startRun(context.Background(), id); err != nil {
		t.Fatalf("startRun: %v", err)
	}
	if state, _, _, _ := e.summary(id); state != "ACTIVE" {
		t.Fatalf("summary state = %s, want ACTIVE", state)
	}
	if n := e.countAll(`SELECT count(*) FROM import_runs WHERE id = '` + id + `' AND state = '` + importrun.StateActive + `'`); n != 1 {
		t.Fatalf("the run record is not active")
	}
}

// s14-F2 (J05): a run that cannot start for good cancels the job. A database error that may pass keeps the retries.
func TestAdjustImportStartRunErrors(t *testing.T) {
	e := newRunnerEnv(t)
	var cancelErr *rivertype.JobCancelError
	// A preview that nobody queued is not startable: terminal.
	id := e.preview(e.numberOf(e.employee()) + ",1").ImportId
	if err := e.runner.startRun(context.Background(), id); !errors.As(err, &cancelErr) {
		t.Fatalf("startRun of a run that is not queued = %v, want a job cancel", err)
	}
	// A cancelled context stands for a lost connection: the job must retry.
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := e.runner.startRun(ctx, id); err == nil || errors.As(err, &cancelErr) {
		t.Fatalf("startRun with a database error = %v, want a plain error so that River retries", err)
	}
}

// s14-F1 (BR18, AC23): the run record failed for good but the summary row still says ACTIVE, as after a lost write on the
// last attempt. A later attempt finds the run record final and copies the failure to the summary row.
func TestAdjustImportRetrySyncsAFailedRun(t *testing.T) {
	e := newRunnerEnv(t)
	id := e.preview(e.numberOf(e.employee()) + ",1").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.startRun(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if err := importrun.NewStore(e.pool).Fail(context.Background(), id, importrun.FailedInternal); err != nil {
		t.Fatal(err)
	}
	if state, _, _, _ := e.summary(id); state != "ACTIVE" {
		t.Fatalf("setup: summary state = %s, want ACTIVE", state)
	}
	if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
		t.Fatalf("run of a failed run record: %v", err)
	}
	state, _, _, code := e.summary(id)
	if state != "FAILED" || code == nil || *code != importrun.FailedInternal {
		t.Fatalf("summary = %s %v, want FAILED and %s", state, code, importrun.FailedInternal)
	}
}

// s4-F1 (J05, AC23): the copy of the failure to the summary row fails while attempts are left. Work returns a plain
// error, not a cancel, so River tries again. After the write works again, the next attempt copies the failure and the
// summary row reads FAILED with its code.
func TestAdjustImportWorkRetriesTheCopyOfAFailedRun(t *testing.T) {
	e := newRunnerEnv(t)
	id := e.preview(e.numberOf(e.employee()) + ",1").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.startRun(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if err := importrun.NewStore(e.pool).Fail(context.Background(), id, importrun.FailedInternal); err != nil {
		t.Fatal(err)
	}
	restore := e.refuseSummaryWrites()
	worker := NewAdjustImportWorker(e.runner)
	job := func(attempt int) *river.Job[AdjustImportArgs] {
		return &river.Job[AdjustImportArgs]{
			JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 3},
			Args:   AdjustImportArgs{ImportID: id, OwnerAccountID: e.actor},
		}
	}

	var cancelErr *rivertype.JobCancelError
	err := worker.Work(context.Background(), job(1))
	if err == nil || errors.As(err, &cancelErr) {
		t.Fatalf("Work with a failed copy and attempts left = %v, want a plain error so that River retries", err)
	}
	if state, _, _, _ := e.summary(id); state != "ACTIVE" {
		t.Fatalf("setup: summary state = %s, want ACTIVE while the copy fails", state)
	}

	restore()
	if err := worker.Work(context.Background(), job(2)); err != nil {
		t.Fatalf("Work of the next attempt: %v", err)
	}
	state, _, _, code := e.summary(id)
	if state != "FAILED" || code == nil || *code != importrun.FailedInternal {
		t.Fatalf("summary = %s %v, want FAILED and %s", state, code, importrun.FailedInternal)
	}
}

// AC27: 21 valid rows give 21 operations, all linked to the run, 21 entries, one alert line, and the counter 21. A
// chunk that runs a second time replays by `<import_id>:<row>`: no second operation, the same counter, one alert.
func TestAdjustImportChunkRetry_AC27(t *testing.T) {
	e := newRunnerEnv(t)
	lines := make([]string, 0, 21)
	for i := 0; i < 21; i++ {
		lines = append(lines, e.numberOf(e.employee())+",1")
	}
	id := e.preview(lines...).ImportId
	_, payload := e.storedPayload(id, e.actor)
	e.keep(id, payload)
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
		t.Fatalf("run: %v", err)
	}

	if n := e.operationsOf(id); n != 21 {
		t.Fatalf("%d operations, want 21", n)
	}
	if n := e.countAll(`SELECT count(*) FROM leave_operations o JOIN leave_adjustment_runs r ON r.id = o.adjustment_run_id WHERE r.import_id = '` + id + `'`); n != 21 {
		t.Fatalf("%d operations linked to the run, want 21", n)
	}
	if n := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`); n != 21 {
		t.Fatalf("%d ADJUST entries, want 21", n)
	}
	if count, alerted := e.counter(e.actor, "2026-06-01"); count != 21 || !alerted {
		t.Fatalf("counter = %d, alerted %v; want 21, true", count, alerted)
	}
	if n := e.alertLines(); n != 1 {
		t.Fatalf("%d alert lines, want 1", n)
	}

	// s16-F1: keep every balance and the count of ADJUST entries before the replay, and compare after it.
	balances := e.balancesByEmployee()
	adjustEntries := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`)

	e.replayChunk(id, e.actor)
	if n := e.operationsOf(id); n != 21 {
		t.Fatalf("%d operations after the replay, want 21", n)
	}
	if got := e.balancesByEmployee(); !maps.Equal(got, balances) {
		t.Fatalf("balances changed by the replay: before %v, after %v", balances, got)
	}
	if n := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST'`); n != adjustEntries {
		t.Fatalf("%d ADJUST entries after the replay, want %d", n, adjustEntries)
	}
	if count, _ := e.counter(e.actor, "2026-06-01"); count != 21 {
		t.Fatalf("counter after the replay = %d, want 21", count)
	}
	if n := e.alertLines(); n != 1 {
		t.Fatalf("%d alert lines after the replay, want 1", n)
	}
}

// top1-s0-F6: a retried chunk does not bump the counter twice.
func TestAdjustImportCounterRetry(t *testing.T) {
	e := newRunnerEnv(t)
	a, b := e.employee(), e.employee()
	id := e.preview(e.numberOf(a)+",2", e.numberOf(b)+",1.5").ImportId
	_, payload := e.storedPayload(id, e.actor)
	e.keep(id, payload)
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
		t.Fatal(err)
	}
	e.replayChunk(id, e.actor)
	e.replayChunk(id, e.actor)
	if count, _ := e.counter(e.actor, "2026-06-01"); count != 2 {
		t.Fatalf("counter = %d, want 2", count)
	}
}

// AB8: a second execute of the same run has one effect. The second queue is refused with the platform reply, and a
// second run of the job body finds the run final and writes nothing.
func TestAdjustImportExecuteTwice_AB8(t *testing.T) {
	e := newRunnerEnv(t)
	a, b := e.employee(), e.employee()
	id := e.preview(e.numberOf(a)+",2", e.numberOf(b)+",-0").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	err := e.queue(id, e.actor)
	if !errors.Is(err, importrun.ErrNotPreviewed) {
		t.Fatalf("second queue = %v, want ErrNotPreviewed", err)
	}
	var app *httpx.AppError
	if !errors.As(importrun.EnqueueError(err), &app) || app.Status != 409 {
		t.Fatalf("reply = %v, want 409", importrun.EnqueueError(err))
	}
	if n := e.countAll(`SELECT count(*) FROM leave_adjustment_runs`); n != 1 {
		t.Fatalf("%d summary rows, want 1", n)
	}

	for i := 0; i < 2; i++ {
		if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if n := e.operationsOf(id); n != 1 {
		t.Fatalf("%d operations, want 1", n)
	}
	if state, applied, _, _ := e.summary(id); state != "COMPLETED" || applied != 1 {
		t.Fatalf("summary = %s, %d applied", state, applied)
	}
}

// BR18: the final status equals the written entries. Row 3 is valid at preview time and the balance falls before the
// job writes: the job skips it with WOULD_GO_NEGATIVE. The summary row, the run result, and the status body agree
// with the ADJUST entries.
func TestAdjustImportStatusFinal(t *testing.T) {
	e := newRunnerEnv(t)
	a, b, c := e.employee(), e.employee(), e.employee()
	e.grant(b, 4, "2026-12-31")
	e.grant(c, 4, "2026-12-31")
	id := e.preview(e.numberOf(a)+",2", e.numberOf(b)+",-1", e.numberOf(c)+",-1", "NOPE000000001,1").ImportId
	if _, err := e.adjust(c, "ANNUAL", -4, goodReason, "drain"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
		t.Fatal(err)
	}

	entries := e.countAll(`SELECT count(*) FROM leave_ledger_entries WHERE kind = 'ADJUST' AND reference_id LIKE '` + id + `:%'`)
	if entries != 2 {
		t.Fatalf("%d ADJUST entries of the run, want 2", entries)
	}
	state, applied, skipped, code := e.summary(id)
	if state != "COMPLETED" || applied != 2 || skipped != 2 || code != nil {
		t.Fatalf("summary = %s, applied %d, skipped %d, code %v; want COMPLETED, 2, 2, nil", state, applied, skipped, code)
	}
	run, err := importrun.NewStore(e.pool).GetStatus(context.Background(), e.pool, adjustRunScope(e.actor), id)
	if err != nil {
		t.Fatal(err)
	}
	status, err := importrun.ToStatus(run)
	if err != nil {
		t.Fatal(err)
	}
	if string(status.State) != importrun.StateCompleted || status.Progress != 100 || status.Result == nil {
		t.Fatalf("status = %+v", status)
	}
	if r := status.Result; r.Created != entries || r.Skipped != 2 || r.IssuesTotal != 1 || len(r.Issues) != 1 ||
		r.Issues[0].Code != "WOULD_GO_NEGATIVE" || r.Issues[0].RowNumber != 4 {
		t.Fatalf("result = %+v", r)
	}
	if e.operationsOf(id) != entries {
		t.Fatalf("%d operations, want %d", e.operationsOf(id), entries)
	}
}

// AC22, AB5, top2-s1-F2: a stored run that holds the own employee of the uploader and one other valid employee. The job
// writes one operation, one entry, and one counter bump for the other employee, and skips the uploader's row with
// SELF_ADJUST and no entry.
func TestAdjustImportExecuteSkipsUploader_AC22(t *testing.T) {
	e := newRunnerEnv(t)
	own, other := e.employee(), e.employee()
	owner := e.accountOf(own)
	payload := adjustImportPayload{ChunkRows: 50, Reason: goodReason, Items: []adjustImportItem{
		{Row: 2, EmployeeID: own, Units: 2},
		{Row: 3, EmployeeID: other, Units: 2},
	}}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	id := importrun.NewID()
	if _, err := importrun.NewStore(e.pool).Create(context.Background(), e.pool, importrun.CreateParams{
		ID: id, Scope: adjustRunScope(owner), TotalRows: 2, ChunkTotal: 1,
		Preview: json.RawMessage(`{"reason":"` + goodReason + `","error_rows":0}`), Payload: body,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.queue(id, owner); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(context.Background(), id, owner); err != nil {
		t.Fatal(err)
	}

	if n := e.operationsOf(id); n != 1 {
		t.Fatalf("%d operations, want 1", n)
	}
	if n := e.countEntries(own, "ADJUST"); n != 0 {
		t.Fatalf("%d entries for the uploader, want 0", n)
	}
	if n := e.countEntries(other, "ADJUST"); n != 1 {
		t.Fatalf("%d entries for the other employee, want 1", n)
	}
	if count, _ := e.counter(owner, "2026-06-01"); count != 1 {
		t.Fatalf("counter = %d, want 1", count)
	}
	run, err := importrun.NewStore(e.pool).GetStatus(context.Background(), e.pool, adjustRunScope(owner), id)
	if err != nil {
		t.Fatal(err)
	}
	status, err := importrun.ToStatus(run)
	if err != nil || status.Result == nil {
		t.Fatalf("status = %+v, %v", status, err)
	}
	if r := status.Result; r.Created != 1 || r.Skipped != 1 || len(r.Issues) != 1 || r.Issues[0].Code != "SELF_ADJUST" || r.Issues[0].RowNumber != 2 {
		t.Fatalf("result = %+v", r)
	}
	if state, applied, skipped, _ := e.summary(id); state != "COMPLETED" || applied != 1 || skipped != 1 {
		t.Fatalf("summary = %s, %d, %d", state, applied, skipped)
	}
}

// S05: the company access list of the uploader is read again when the job writes. A row of a company that left the
// list is skipped with the issue of an unknown number.
func TestAdjustImportScopeReadAtWrite(t *testing.T) {
	e := newRunnerEnv(t)
	a, b := e.employee(), e.employee()
	id := e.preview(e.numberOf(a)+",2", e.numberOf(b)+",2").ImportId
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	e.mustExec(`UPDATE roles SET permissions = ARRAY[]::text[] WHERE id = 'role'`) // the actor lost the all-company key
	if err := e.runner.Run(context.Background(), id, e.actor); err != nil {
		t.Fatal(err)
	}
	if n := e.operationsOf(id); n != 0 {
		t.Fatalf("%d operations, want 0", n)
	}
	if state, applied, skipped, _ := e.summary(id); state != "COMPLETED" || applied != 0 || skipped != 2 {
		t.Fatalf("summary = %s, %d, %d; want COMPLETED, 0, 2", state, applied, skipped)
	}

	// s16-F2 (BR17, S05): the uploader reads the same code, column, severity, and params for a row out of scope as for a
	// number that does not exist. Nothing tells the two apart.
	unknown := e.preview("EMP202601019999,2")
	if len(unknown.Issues) != 1 || unknown.Issues[0].Code != issueEmployeeNotFound {
		t.Fatalf("preview of an unknown number = %+v, want one EMPLOYEE_NOT_FOUND issue", unknown.Issues)
	}
	run, err := importrun.NewStore(e.pool).GetStatus(context.Background(), e.pool, adjustRunScope(e.actor), id)
	if err != nil {
		t.Fatal(err)
	}
	status, err := importrun.ToStatus(run)
	if err != nil || status.Result == nil || len(status.Result.Issues) != 2 {
		t.Fatalf("status = %+v, %v; want a result with two issues", status, err)
	}
	for _, got := range status.Result.Issues {
		want := unknown.Issues[0]
		if got.Code != want.Code || got.Severity != want.Severity || !reflect.DeepEqual(got.Column, want.Column) || !reflect.DeepEqual(got.Params, want.Params) {
			t.Fatalf("an out-of-scope row gives %+v, an unknown number gives %+v; they must match except the row number", got, want)
		}
	}
}

// BR14, BR18: a payload that no retry can fix fails the run, and the summary row keeps FAILED with the fixed code.
func TestAdjustImportFailureKeepsSummary(t *testing.T) {
	e := newRunnerEnv(t)
	id := importrun.NewID()
	if _, err := importrun.NewStore(e.pool).Create(context.Background(), e.pool, importrun.CreateParams{
		ID: id, Scope: adjustRunScope(e.actor), TotalRows: 1, ChunkTotal: 1,
		Preview: json.RawMessage(`{"reason":"` + goodReason + `","error_rows":0}`), Payload: json.RawMessage(`{"chunk_rows":0,"reason":"x","items":[{"row":2}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.queue(id, e.actor); err != nil {
		t.Fatal(err)
	}
	worker := NewAdjustImportWorker(e.runner)
	err := worker.Work(context.Background(), &river.Job[AdjustImportArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: adjustImportMaxAttempts}, Args: AdjustImportArgs{ImportID: id, OwnerAccountID: e.actor},
	})
	if err == nil {
		t.Fatal("an invalid payload must return an error")
	}
	state, applied, _, code := e.summary(id)
	if state != "FAILED" || applied != 0 || code == nil || *code != importrun.FailedInvalidPayload {
		t.Fatalf("summary = %s, %d, %v; want FAILED, 0, INVALID_PAYLOAD", state, applied, code)
	}
}

// J06: empty args are cancelled before any read.
func TestAdjustImportWorkerRejectsEmptyArgs(t *testing.T) {
	worker := NewAdjustImportWorker(nil)
	err := worker.Work(context.Background(), &river.Job[AdjustImportArgs]{JobRow: &rivertype.JobRow{}, Args: AdjustImportArgs{}})
	var cancel *rivertype.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("err = %v, want a job cancel", err)
	}
}
