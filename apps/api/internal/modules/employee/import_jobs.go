package employee

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// importPublishTimeout is the River timeout of the publish job: the context of the whole transaction
// (flow.md rule 7, r2: 1,000 rows).
const importPublishTimeout = 300 * time.Second

// ImportPublishArgs is the payload of the publish job. It holds the batch id only: the rows, the hash, and the
// uploader are read from Postgres (J04, J06).
type ImportPublishArgs struct {
	BatchID string `json:"batch_id"`
}

// Kind is the name stored in river_job (platform/jobs).
func (ImportPublishArgs) Kind() string { return jobs.KindEmployeeImportPublish }

// InsertOpts: three attempts, and one job for each batch id for ever. The default unique states include
// completed, so a batch that was published never gets a second job (J03, BR35). The approve call inserts the job
// with InsertTx in its own transaction (J02).
func (ImportPublishArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ImportPublishWorker runs the publish job.
type ImportPublishWorker struct {
	river.WorkerDefaults[ImportPublishArgs]
	svc    *Service
	limits importLimits
}

// NewImportPublishWorker returns the worker of the publish job.
func NewImportPublishWorker(svc *Service) *ImportPublishWorker {
	return &ImportPublishWorker{svc: svc, limits: defaultImportLimits}
}

// Timeout is the River timeout of one attempt (flow.md rule 7).
func (*ImportPublishWorker) Timeout(*river.Job[ImportPublishArgs]) time.Duration {
	return importPublishTimeout
}

// Work publishes one batch. A repeated run changes nothing: the state check stops it (J03, AC74). The outcomes:
//
//   - a business failure (flow.md rule 11): the batch becomes FAILED and the job is cancelled, since a retry
//     cannot succeed;
//   - a statement or job timeout (rule 7): FAILED with TIMEOUT at once, no retry;
//   - a lock timeout or any other system error (rule 10): the error returns and River retries; on the last
//     attempt the batch becomes FAILED with LOCK_TIMEOUT or INTERNAL, so it never stays in PUBLISHING.
func (w *ImportPublishWorker) Work(ctx context.Context, job *river.Job[ImportPublishArgs]) error {
	batchID := job.Args.BatchID
	err := w.svc.publishImportBatch(ctx, batchID, w.limits)
	if err == nil {
		return nil
	}
	if errors.Is(err, errImportBatchGone) {
		return river.JobCancel(err)
	}

	last := job.Attempt >= job.MaxAttempts
	var failure *importFailure
	switch {
	case errors.As(err, &failure):
	case isTimeout(err):
		failure = &importFailure{code: contract.EmployeeImportFailureTIMEOUT, cause: err}
	case isLockTimeout(err) && last:
		failure = &importFailure{code: contract.EmployeeImportFailureLOCKTIMEOUT, cause: err}
	case last && ctx.Err() == nil:
		failure = &importFailure{code: contract.EmployeeImportFailureINTERNAL, cause: err}
	default:
		w.logSystemError(ctx, batchID, job.Attempt, err)
		return err
	}

	if markErr := w.svc.failImportBatch(ctx, batchID, failure); markErr != nil {
		return markErr // River retries; the state check keeps the retry safe
	}
	// BR41: the code and the row number only. A cause can hold a cell value, so it is not logged.
	w.svc.log.ErrorContext(ctx, "employee import publish failed", "batch_id", batchID, "failed_code", string(failure.code),
		"failed_row_number", failure.rowNumber, "attempt", job.Attempt)
	return river.JobCancel(failure)
}

// logSystemError logs a system error that River will retry. A Postgres error can carry a cell value in its detail,
// so only its SQLSTATE is logged for it (BR41).
func (w *ImportPublishWorker) logSystemError(ctx context.Context, batchID string, attempt int, err error) {
	if code := pgErrorCode(err); code != "" {
		w.svc.log.WarnContext(ctx, "employee import publish: database error, retry", "batch_id", batchID, "sqlstate", code, "attempt", attempt)
		return
	}
	w.svc.log.WarnContext(ctx, "employee import publish: error, retry", "batch_id", batchID, "error", err.Error(), "attempt", attempt)
}
