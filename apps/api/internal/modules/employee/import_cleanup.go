package employee

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// The cleanup job of the import (plan T17; BR36, BR55; flow.md rule 13): it expires the STAGED and SUBMITTED batches
// that nobody touched for expiry_days and deletes their rows in the same transaction, and it deletes the credential
// files that nobody downloaded within credential_ttl_hours. It never purges a final batch (BR36): those rows went
// with their own transaction.

// importCleanupJobID is the fixed ID of the periodic job (J09).
const importCleanupJobID = "employee-import-cleanup"

// importCleanupPage caps the batches of one page; the run loops until a page is not full.
const importCleanupPage = 100

// ImportCleanupArgs is the payload of the cleanup job. It holds nothing: the worker reads the due rows (J04).
type ImportCleanupArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (ImportCleanupArgs) Kind() string { return jobs.KindEmployeeImportCleanup }

// InsertOpts: three attempts, one job at a time (J03, J05).
func (ImportCleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// ImportCleanupWorker runs the cleanup job.
type ImportCleanupWorker struct {
	river.WorkerDefaults[ImportCleanupArgs]
	svc *Service
}

// NewImportCleanupWorker returns the worker of the cleanup job.
func NewImportCleanupWorker(svc *Service) *ImportCleanupWorker { return &ImportCleanupWorker{svc: svc} }

// Work runs the cleanup. An error makes River retry; the run is idempotent, so a retry only does the rest.
func (w *ImportCleanupWorker) Work(ctx context.Context, _ *river.Job[ImportCleanupArgs]) error {
	started := time.Now()
	res, err := w.svc.CleanupImports(ctx)
	// One summary line per run (schedules.md): counts only.
	w.svc.log.InfoContext(ctx, "employee import cleanup run", "expired", res.Expired, "credentials_deleted", res.CredentialsDeleted,
		"duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, map[string]int{"expired": res.Expired, "credentials_deleted": res.CredentialsDeleted}); recErr != nil {
		w.svc.log.DebugContext(ctx, "employee import cleanup: record output", "error", recErr.Error())
	}
	return nil
}

// ImportCleanupSchedule is the schedule of the cleanup job: every day at 00:20 WIB.
func ImportCleanupSchedule() river.PeriodicSchedule { return dailySchedule{hour: 0, minute: 20} }

// ImportCleanupResult counts what one run did.
type ImportCleanupResult struct {
	Expired, CredentialsDeleted int
}

// CleanupImports expires the idle batches and deletes the stale credential files. The clock of the run is the
// service clock, so a test fixes it. Each batch has its own transaction under its row lock (D14 step 0).
func (s *Service) CleanupImports(ctx context.Context) (ImportCleanupResult, error) {
	var res ImportCleanupResult
	now := s.now()
	var expiryDays, ttlHours int
	err := s.inTx(ctx, func(tx pgx.Tx, _ *store.Queries) error {
		var err error
		if expiryDays, err = s.hr.ImportExpiryDays(ctx, tx, dateOf(now.In(s.zone))); err != nil {
			return fmt.Errorf("employee import cleanup: read the expiry days: %w", err)
		}
		if ttlHours, err = s.hr.ImportCredentialTTLHours(ctx, tx, dateOf(now.In(s.zone))); err != nil {
			return fmt.Errorf("employee import cleanup: read the credential TTL: %w", err)
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	// A batch expires when its last update is expiry_days (24 hours each) or more before the run (AC75).
	expiryCutoff := pgtype.Timestamptz{Time: now.Add(-time.Duration(expiryDays) * 24 * time.Hour), Valid: true}

	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		ids, err := store.New(s.pool).ListBatchesToExpire(ctx, store.ListBatchesToExpireParams{Cutoff: expiryCutoff, RowLimit: importCleanupPage})
		if err != nil {
			return res, fmt.Errorf("employee import cleanup: list the batches to expire: %w", err)
		}
		moved := 0
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			ok, err := s.expireBatch(ctx, id, expiryCutoff)
			if err != nil {
				return res, err
			}
			if ok {
				moved++
			}
		}
		res.Expired += moved
		// A page that moved nothing ends the loop even when it is full: the rest would repeat it.
		if len(ids) < importCleanupPage || moved == 0 {
			break
		}
	}

	credentialCutoff := pgtype.Timestamptz{Time: now.Add(-time.Duration(ttlHours) * time.Hour), Valid: true}
	deleted, err := store.New(s.pool).DeleteStaleImportCredentials(ctx, credentialCutoff)
	if err != nil {
		return res, fmt.Errorf("employee import cleanup: delete the stale credential files: %w", err)
	}
	res.CredentialsDeleted = int(deleted)
	return res, nil
}

// expireBatch moves one batch to EXPIRED, deletes its rows, and writes the activity line, in one transaction. It
// answers false when a decision won the row lock first (the batch is no longer idle).
func (s *Service) expireBatch(ctx context.Context, id string, cutoff pgtype.Timestamptz) (bool, error) {
	moved := false
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.LockImportBatch(ctx, id); err != nil { // step 0
			return fmt.Errorf("employee import cleanup: lock batch: %w", err)
		}
		n, err := q.ExpireImportBatch(ctx, store.ExpireImportBatchParams{ID: id, Cutoff: cutoff})
		if err != nil {
			return fmt.Errorf("employee import cleanup: expire batch: %w", err)
		}
		if n == 0 {
			return nil
		}
		rows, err := q.DeleteImportRowsOfBatch(ctx, id)
		if err != nil {
			return fmt.Errorf("employee import cleanup: delete the staged rows: %w", err)
		}
		moved = true
		// BR41: the batch id and the count; no cell value.
		return s.activity.LogAsTx(ctx, tx, systemActorEmail, "", activity.Update,
			fmt.Sprintf("Impor karyawan batch %s kedaluwarsa: %d baris dihapus", id, rows))
	})
	return moved, err
}
