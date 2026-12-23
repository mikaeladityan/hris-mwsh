package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	_ "time/tzdata" // the schedule needs Asia/Jakarta on a host without a zone database

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const (
	// cleanupMaxAttempts and cleanupBackoff are the retry settings of the BullMQ job (attempts 3, 60 s exponential).
	cleanupMaxAttempts = 3
	cleanupBackoff     = 60 * time.Second
	// cleanupTimeout is the lock duration of the BullMQ job.
	cleanupTimeout = 15 * time.Minute
	// cleanupJobID names the one periodic job, so a worker restart keeps one schedule (J09).
	cleanupJobID = "refresh-token-cleanup-cron"
	// cleanupCron is daily at 04:00 WIB.
	cleanupCron = "CRON_TZ=Asia/Jakarta 0 4 * * *"
)

// CleanupArgs is the payload of the refresh token cleanup job. It carries no data.
type CleanupArgs struct{}

// Kind is the job kind name (platform/jobs).
func (CleanupArgs) Kind() string { return jobs.KindRefreshTokenCleanup }

// InsertOpts makes the job unique while one is waiting, running, retrying, or scheduled: River unique jobs
// replace the Redis SET NX lock of the BullMQ worker (ADR 0034 §5), so two runs never overlap. The state list
// leaves out `completed`: River keeps a finished job for a day, and the default list would skip the next
// daily insert as a duplicate (S1-F2).
func (CleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: cleanupMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// CleanupSchedule is the schedule of the job: every day at 04:00 in Asia/Jakarta.
func CleanupSchedule() river.PeriodicSchedule {
	schedule, err := cron.ParseStandard(cleanupCron)
	if err != nil {
		panic(fmt.Sprintf("auth: cleanup schedule %q: %v", cleanupCron, err)) // a constant: a failure is a bug
	}
	return schedule
}

// CleanupWorker runs the cleanup job in cmd/worker.
type CleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	pool          *pgxpool.Pool
	retentionDays int
	now           func() time.Time
	log           *slog.Logger
}

// NewCleanupWorker builds the worker from the process dependencies.
func NewCleanupWorker(d deps.Deps) *CleanupWorker {
	w := &CleanupWorker{pool: d.Pool, retentionDays: d.Config.RefreshTokenRetentionDays, now: d.Now, log: d.Logger}
	if w.now == nil {
		w.now = time.Now
	}
	if w.log == nil {
		w.log = slog.Default()
	}
	return w
}

// Work deletes the rows past retention. The job takes no data (J06): a payload with data is cancelled, not
// retried. BR7: the worker log is the record of a run; the activity log gets no entry.
func (w *CleanupWorker) Work(ctx context.Context, job *river.Job[CleanupArgs]) error {
	dec := json.NewDecoder(bytes.NewReader(job.EncodedArgs))
	dec.DisallowUnknownFields()
	var args CleanupArgs
	if err := dec.Decode(&args); err != nil {
		return river.JobCancel(fmt.Errorf("auth: refresh token cleanup takes no data: %w", err))
	}
	res, err := Cleanup(ctx, w.pool, w.now(), w.retentionDays)
	if err != nil {
		return err
	}
	w.log.InfoContext(ctx, "refresh token cleanup finished", "deleted", res.Deleted, "batches", res.Batches,
		"sessions_ended", res.SessionsEnded, "sessions_deleted", res.SessionsDeleted)
	return nil
}

// NextRetry doubles the wait after each failed attempt, from 60 s.
func (w *CleanupWorker) NextRetry(job *river.Job[CleanupArgs]) time.Time {
	return w.now().Add(cleanupBackoff << max(job.Attempt-1, 0))
}

// Timeout bounds one run, as the lock duration of the BullMQ worker did.
func (w *CleanupWorker) Timeout(*river.Job[CleanupArgs]) time.Duration { return cleanupTimeout }

// RegisterJobs adds the cleanup worker to workers and returns the periodic job that inserts it (BR14).
// cmd/worker passes both to jobs.NewWorkerClient (T14).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	if err := river.AddWorkerSafely(workers, NewCleanupWorker(d)); err != nil {
		return nil, fmt.Errorf("auth: register cleanup worker: %w", err)
	}
	job := river.NewPeriodicJob(
		CleanupSchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: cleanupJobID},
	)
	return []*river.PeriodicJob{job}, nil
}
