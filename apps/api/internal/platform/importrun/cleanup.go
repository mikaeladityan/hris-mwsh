package importrun

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// cleanupBatch is the number of rows one delete removes (BR16).
const cleanupBatch = 500

// CleanupArgs is the payload of the daily cleanup job. It holds nothing: the job reads the
// clock and deletes by age (J04).
type CleanupArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (CleanupArgs) Kind() string { return jobs.KindImportRunCleanup }

// InsertOpts: three attempts, and one cleanup at a time. A finished job does not block the
// next one (J03, J05).
func (CleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// Cleanup deletes the previews that passed their expiry and the finished runs older than
// FinishedRetention, in batches (BR16). A rerun finds nothing to delete. It asks the context
// before each batch, so a stopped worker leaves the rest for the retry.
func (s *Store) Cleanup(ctx context.Context, batch int) (previews, finished int64, err error) {
	if batch <= 0 {
		batch = cleanupBatch
	}
	for {
		if err = ctx.Err(); err != nil {
			return previews, finished, err
		}
		n, derr := s.DeleteExpiredPreviews(ctx, batch)
		previews += n
		if derr != nil {
			return previews, finished, derr
		}
		if n < int64(batch) {
			break
		}
	}
	for {
		if err = ctx.Err(); err != nil {
			return previews, finished, err
		}
		n, derr := s.DeleteFinishedRuns(ctx, batch)
		finished += n
		if derr != nil {
			return previews, finished, derr
		}
		if n < int64(batch) {
			break
		}
	}
	return previews, finished, nil
}

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	store *Store
	log   *slog.Logger
}

// Work runs Cleanup. The job writes no activity line: a run is a transient record, not a
// business record (flow §4).
func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	previews, finished, err := w.store.Cleanup(ctx, cleanupBatch)
	if err != nil {
		return fmt.Errorf("importrun: cleanup after %d previews and %d finished runs: %w", previews, finished, err)
	}
	if recErr := river.RecordOutput(ctx, map[string]int64{"previews": previews, "finished": finished}); recErr != nil {
		w.log.DebugContext(ctx, "importrun: record output", "error", recErr.Error())
	}
	return nil
}

// wib is Asia/Jakarta: UTC+7 all year, no daylight saving time.
var wib = time.FixedZone("WIB", 7*60*60)

// dailyAt0330WIB runs every day at 03:30 WIB. The activity log run is at 03:00, so the two
// do not overlap (plan N4).
type dailyAt0330WIB struct{}

// Next returns the first 03:30 WIB after current.
func (dailyAt0330WIB) Next(current time.Time) time.Time {
	local := current.In(wib)
	next := time.Date(local.Year(), local.Month(), local.Day(), 3, 30, 0, 0, wib)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// RegisterCleanup adds the cleanup worker to workers and returns its daily periodic job.
// cmd/worker passes the result to jobs.NewWorkerClient.
func RegisterCleanup(workers *river.Workers, pool *pgxpool.Pool, log *slog.Logger) []*river.PeriodicJob {
	river.AddWorker(workers, &cleanupWorker{store: NewStore(pool), log: log})
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			dailyAt0330WIB{},
			func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
			&river.PeriodicJobOpts{ID: "import_run_cleanup"},
		),
	}
}
