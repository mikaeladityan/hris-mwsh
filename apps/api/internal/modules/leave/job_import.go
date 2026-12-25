package leave

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The execute of the adjustment upload (BR16, BR18). Execute queues the run in one transaction. The job writes one
// ADJUST per valid row in chunks, each row through Ledger.Adjust. The pure parts are in job_import_plan.go.

// KindAdjustImport is the job kind of the adjustment upload (J07: the name is stored, never rename it). T65 binds it.
const KindAdjustImport = jobs.KindLeaveAdjustmentImport

const adjustImportMaxAttempts = 3

// adjustImportLiveStates are the states in which a unique job blocks a second insert (J03).
var adjustImportLiveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// AdjustImportArgs is the payload of the job. Ids only (J04); the rows and the reason are in the run record.
type AdjustImportArgs struct {
	ImportID       string `json:"import_id"`
	OwnerAccountID string `json:"owner_account_id"`
}

// Kind is the job kind name.
func (AdjustImportArgs) Kind() string { return KindAdjustImport }

// InsertOpts makes one job for each import id (J03). The run record refuses a second execute too, so the unique options
// are the second guard.
func (AdjustImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: adjustImportMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: adjustImportLiveStates},
	}
}

// AdjustImportWorker runs the upload job in cmd/worker.
type AdjustImportWorker struct {
	river.WorkerDefaults[AdjustImportArgs]
	runner *AdjustImportRunner
}

// NewAdjustImportWorker returns the worker. T65 registers it with river.AddWorkerSafely.
func NewAdjustImportWorker(runner *AdjustImportRunner) *AdjustImportWorker {
	return &AdjustImportWorker{runner: runner}
}

// Work validates the args before the first write (J06). Any other error goes through the platform handler: a payload
// that no retry can fix fails the run, and the last failed attempt fails it with a fixed code (BR14). The summary row
// follows the run record.
func (w *AdjustImportWorker) Work(ctx context.Context, job *river.Job[AdjustImportArgs]) error {
	args := job.Args
	if args.ImportID == "" || args.OwnerAccountID == "" {
		return river.JobCancel(fmt.Errorf("leave: adjustment import payload is not valid: %+v", args))
	}
	err := w.runner.Run(ctx, args.ImportID, args.OwnerAccountID)
	handled := importrun.HandleWorkError(ctx, w.runner.runs(), args.ImportID, job.Attempt, job.MaxAttempts, err)
	if handled != nil {
		if syncErr := w.runner.syncFailure(ctx, args.ImportID, args.OwnerAccountID); syncErr != nil {
			if job.Attempt < job.MaxAttempts {
				// A plain error keeps the job alive: the next attempt copies the failure in Run (BR18, AC23).
				return fmt.Errorf("leave: sync the failed adjustment run: %w", syncErr)
			}
			// The last attempt: no retry is left, so the history can keep the old state. Make the loss visible.
			slog.ErrorContext(ctx, "leave adjustment import: the failure was not copied to the history", "import_id", args.ImportID, "error", syncErr.Error())
			return errors.Join(handled, syncErr)
		}
	}
	return handled
}

// AdjustImportRunner queues and runs the adjustment uploads. jobs is the insert-only client of the API process; the
// worker process needs none.
type AdjustImportRunner struct {
	pool     *pgxpool.Pool
	ledger   *Ledger
	jobs     *river.Client[pgx.Tx]
	activity *activity.Writer
	now      func() time.Time
}

// NewAdjustImportRunner returns the runner. A nil clock reads the system time.
func NewAdjustImportRunner(pool *pgxpool.Pool, ledger *Ledger, jobsClient *river.Client[pgx.Tx], log *slog.Logger, now func() time.Time) *AdjustImportRunner {
	if now == nil {
		now = time.Now
	}
	return &AdjustImportRunner{pool: pool, ledger: ledger, jobs: jobsClient, activity: activity.New(pool, log), now: now}
}

func (r *AdjustImportRunner) runs() *importrun.Store {
	return importrun.NewStore(r.pool).WithClock(r.now)
}

func adjustRunScope(ownerAccountID string) importrun.Scope {
	return importrun.Scope{Module: importModule, ImportType: adjustImportType, OwnerAccountID: ownerAccountID}
}

// Execute queues a previewed run of the caller (BR16). One transaction holds the move to `queued`, the job (unique by
// import id), the summary row, and the activity line (J02, BR11). A run of another account, an unknown run, a second
// execute, an expired preview, and a preview with no valid row end with the platform reply (404, 409, 400).
func (r *AdjustImportRunner) Execute(ctx context.Context, importID string) (contract.ImportEnqueued, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return contract.ImportEnqueued{}, errors.New("leave: no request user in the context of an adjustment execute")
	}
	if r.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("leave: the adjustment import has no job client")
	}
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		total, reason, err := r.enqueue(ctx, tx, user.ID, importID)
		if err != nil {
			return err
		}
		if _, err := r.jobs.InsertTx(ctx, tx, AdjustImportArgs{ImportID: importID, OwnerAccountID: user.ID}, nil); err != nil {
			return fmt.Errorf("leave: insert the adjustment import job: %w", err)
		}
		return r.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Mulai penyesuaian saldo cuti dari berkas %s: %d baris valid, alasan: %s", importID, total, reason))
	})
	if err != nil {
		return contract.ImportEnqueued{}, importrun.EnqueueError(err)
	}
	return contract.ImportEnqueued{ImportId: importID, State: contract.ImportRunState(importrun.StateQueued)}, nil
}

// enqueue moves the run to `queued` and inserts its summary row. It answers the count of valid rows and the reason.
func (r *AdjustImportRunner) enqueue(ctx context.Context, tx pgx.Tx, ownerID, importID string) (int, string, error) {
	scope := adjustRunScope(ownerID)
	run, err := r.runs().Get(ctx, tx, scope, importID)
	if err != nil {
		return 0, "", err
	}
	var preview struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(run.Preview, &preview); err != nil {
		return 0, "", fmt.Errorf("leave: read the preview of %s: %w", importID, err)
	}
	if _, err := r.runs().Enqueue(ctx, tx, scope, importID, ""); err != nil {
		return 0, "", err
	}
	_, err = store.New(tx).InsertAdjustmentRun(ctx, store.InsertAdjustmentRunParams{
		ImportID: importID, ActorAccountID: ownerID, Reason: preview.Reason, Now: pgtype.Timestamptz{Time: r.now(), Valid: true},
	})
	if isUniqueViolation(err) {
		return 0, "", importrun.ErrNotPreviewed // a second execute (AB8)
	}
	if err != nil {
		return 0, "", fmt.Errorf("leave: insert the adjustment run summary: %w", err)
	}
	return run.TotalRows, preview.Reason, nil
}

// Run writes the rows of the run, chunk by chunk (BR16, BR18). Each chunk is one transaction that locks its employees in
// id order, writes its rows, and saves the progress and the partial result, so a retry resumes at the first chunk that
// is not committed. A run that an earlier attempt finished stays as it is.
func (r *AdjustImportRunner) Run(ctx context.Context, importID, ownerID string) error {
	runs := r.runs()
	scope := adjustRunScope(ownerID)
	run, err := runs.Get(ctx, r.pool, scope, importID)
	if errors.Is(err, importrun.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("leave: import run %s does not exist", importID))
	}
	if err != nil {
		return err
	}
	if run.State == importrun.StateCompleted {
		return nil
	}
	if run.State == importrun.StateFailed {
		// A later attempt copies a failure that an earlier attempt could not write to the summary row (BR18, AC23).
		return r.syncFailure(ctx, importID, ownerID)
	}
	if err := r.startRun(ctx, importID); err != nil {
		return err
	}

	var payload adjustImportPayload
	if err := json.Unmarshal(run.Payload, &payload); err != nil || len(payload.Items) == 0 || payload.ChunkRows <= 0 {
		return fmt.Errorf("%w: the payload of %s cannot be read", importrun.ErrInvalidPayload, importID)
	}
	q := store.New(r.pool)
	email, err := q.ImportActorEmail(ctx, ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: the account of %s does not exist", importrun.ErrInvalidPayload, importID)
	}
	if err != nil {
		return fmt.Errorf("leave: read the email of the uploader: %w", err)
	}
	summaryID, err := q.GetAdjustmentRunID(ctx, store.GetAdjustmentRunIDParams{ImportID: importID, ActorAccountID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: the summary row of %s does not exist", importrun.ErrInvalidPayload, importID)
	}
	if err != nil {
		return fmt.Errorf("leave: read the summary row: %w", err)
	}
	refused, err := importrun.PreviewErrorRows(run)
	if err != nil {
		return err
	}
	tally, err := resumeAdjustImportTally(run.Result, refused)
	if err != nil {
		return fmt.Errorf("%w: %w", importrun.ErrInvalidPayload, err)
	}

	spans := importrun.FixedSpans(len(payload.Items), payload.ChunkRows)
	job := adjustChunkJob{importID: importID, ownerID: ownerID, email: email, summaryID: summaryID, reason: payload.Reason}
	err = importrun.RunChunks(ctx, r.pool, runs, run, spans, func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		next := *tally
		next.res.Issues = append([]contract.ImportRowIssue(nil), tally.res.Issues...)
		if err := r.writeChunk(ctx, tx, job, payload.Items[span.From:span.To], &next); err != nil {
			return err
		}
		partial, err := next.marshal()
		if err != nil {
			return err
		}
		if err := runs.SavePartialTx(ctx, tx, importID, partial); err != nil {
			return err
		}
		*tally = next
		return nil
	})
	if err != nil {
		return err
	}
	return r.finish(ctx, run.ID, job, tally)
}

// startRun moves the run record and the summary row to active in one transaction, so a stop between the two writes never
// leaves them apart (D03). Only a state that no retry can change cancels the job. Any other error, such as a lost database
// connection, returns as it is, so River uses the attempts that are left (J05).
func (r *AdjustImportRunner) startRun(ctx context.Context, importID string) error {
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := r.runs().StartTx(ctx, tx, importID); err != nil {
			return err
		}
		if _, err := store.New(tx).StartAdjustmentRun(ctx, store.StartAdjustmentRunParams{ImportID: importID, Now: r.nowValue()}); err != nil {
			return fmt.Errorf("leave: start the summary row: %w", err)
		}
		return nil
	})
	if errors.Is(err, importrun.ErrNotQueued) || errors.Is(err, importrun.ErrNotFound) {
		return river.JobCancel(err)
	}
	return err
}

// finish completes the run record, the summary row, and the activity summary in one transaction (BR18). A run that
// another attempt completed already is not an error.
func (r *AdjustImportRunner) finish(ctx context.Context, runID string, job adjustChunkJob, tally *adjustImportTally) error {
	body, err := tally.marshal()
	if err != nil {
		return err
	}
	applied, skipped := tally.counts()
	err = db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := r.runs().CompleteTx(ctx, tx, runID, body); err != nil {
			return err
		}
		n, err := store.New(tx).CompleteAdjustmentRun(ctx, store.CompleteAdjustmentRunParams{
			ImportID: job.importID, AppliedRows: int32(applied), SkippedRows: int32(skipped), Now: r.nowValue(), //nolint:gosec // bounded by the row cap
		})
		if err != nil {
			return fmt.Errorf("leave: complete the summary row: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("leave: the summary row of %s is not queued or active", job.importID)
		}
		return r.activity.LogAsTx(ctx, tx, job.email, "", activity.Update,
			fmt.Sprintf("Penyesuaian saldo cuti dari berkas %s selesai: %d diterapkan, %d dilewati, alasan: %s", job.importID, applied, skipped, job.reason))
	})
	if errors.Is(err, importrun.ErrNotActive) {
		return nil
	}
	return err
}

// syncFailure copies the final failure of the run record to the summary row, so the history keeps `FAILED` and its
// fixed code after the run record is cleaned (BR18, AC23). It uses a context that outlives a cancelled job. It returns the
// error of a failed write: Work then returns a plain error while attempts are left, and the next attempt finds the run
// record final in Run and writes it again. A run that is gone, or not failed, needs no copy.
func (r *AdjustImportRunner) syncFailure(ctx context.Context, importID, ownerID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	run, err := r.runs().GetStatus(ctx, r.pool, adjustRunScope(ownerID), importID)
	if errors.Is(err, importrun.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("leave: read the failed run %s: %w", importID, err)
	}
	if run.State != importrun.StateFailed || run.FailedCode == "" {
		return nil
	}
	if _, err := store.New(r.pool).FailAdjustmentRun(ctx, store.FailAdjustmentRunParams{
		ImportID: importID, ErrorCode: pgtype.Text{String: run.FailedCode, Valid: true}, Now: r.nowValue(),
	}); err != nil {
		return fmt.Errorf("leave: copy the failure of run %s to the summary row: %w", importID, err)
	}
	return nil
}

func (r *AdjustImportRunner) nowValue() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: r.now(), Valid: true}
}

// adjustChunkJob is what a chunk needs of its run.
type adjustChunkJob struct {
	importID, ownerID, email, summaryID, reason string
}

// writeChunk writes the rows of one chunk in the chunk transaction (BR16, BR18). It locks the employees of the chunk in
// id order in one statement (D14), reads the company access list of the uploader again (S05), and runs each row through
// Ledger.Adjust in a savepoint, with the operation reference `<import_id>:<row>`. A row that the state refuses now is
// skipped with the issue of the preview. The counter is bumped by Adjust, once for each row that it writes, and a replayed
// row does not bump it.
func (r *AdjustImportRunner) writeChunk(ctx context.Context, tx pgx.Tx, job adjustChunkJob, items []adjustImportItem, tally *adjustImportTally) error {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.EmployeeID)
	}
	if err := lockEmployeesLedger(ctx, tx, ids); err != nil {
		return err
	}
	scope, err := r.ownerScope(ctx, tx, job.ownerID)
	if err != nil {
		return err
	}
	companies, err := store.New(tx).ImportAdjustCompanies(ctx, orderedEmployeeIDs(ids))
	if err != nil {
		return fmt.Errorf("leave: read the companies of the chunk: %w", err)
	}
	companyOf := make(map[string]string, len(companies))
	for _, c := range companies {
		companyOf[c.ID] = c.CompanyID
	}

	for _, it := range items {
		company, found := companyOf[it.EmployeeID]
		if !found || !scope.Allows(company) {
			tally.skipped(it.Row, issueEmployeeNotFound)
			continue
		}
		res, code, err := r.adjustRow(ctx, tx, job, it)
		if err != nil {
			return err
		}
		if code != "" {
			tally.skipped(it.Row, code)
			continue
		}
		tally.applied(it.Row)
		if res.AlertRaised {
			if err := r.activity.LogAsTx(ctx, tx, job.email, "", activity.Update,
				fmt.Sprintf("Peringatan: lebih dari %d penyesuaian saldo cuti dalam satu hari oleh pengunggah berkas %s", adjustAlertPerActorPerDay, job.importID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// adjustRow runs one row in a savepoint. It answers the issue code when the state refuses the row, and the error when
// the failure is not a row outcome.
func (r *AdjustImportRunner) adjustRow(ctx context.Context, tx pgx.Tx, job adjustChunkJob, it adjustImportItem) (AdjustResult, string, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return AdjustResult{}, "", fmt.Errorf("leave: begin the savepoint of row %d: %w", it.Row, err)
	}
	res, err := r.ledger.Adjust(ctx, sp, AdjustInput{
		EmployeeID: it.EmployeeID, ActorAccountID: job.ownerID, Bucket: bucketAnnual, Units: it.Units, Reason: job.reason,
		Key: adjustImportOperationKey(job.importID, it.Row), RunID: job.summaryID,
	})
	if err == nil {
		if err := sp.Commit(ctx); err != nil {
			return AdjustResult{}, "", fmt.Errorf("leave: release the savepoint of row %d: %w", it.Row, err)
		}
		return res, "", nil
	}
	_ = sp.Rollback(ctx)
	if code, ok := adjustSkipCode(err); ok {
		return AdjustResult{}, code, nil
	}
	return AdjustResult{}, "", fmt.Errorf("leave: adjust row %d of %s: %w", it.Row, job.importID, err)
}

// ownerScope is the company access list of the uploader now. An uploader who is gone or inactive reaches no company.
func (r *AdjustImportRunner) ownerScope(ctx context.Context, tx pgx.Tx, ownerID string) (rbac.Scope, error) {
	owner, err := rbac.ReadActAsActor(ctx, platformstore.New(tx), ownerID)
	if err != nil {
		return rbac.Scope{}, err
	}
	if owner == nil {
		return rbac.Scope{}, nil
	}
	return rbac.Scope{All: owner.ScopeAll, IDs: owner.CompanyIDs}, nil
}
