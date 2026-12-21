package activitylog

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// CleanArgs is the payload of the cleanup job. One kind serves the manual clean and the daily
// retention run, because both delete the same rows and may never run at the same time (BR14).
type CleanArgs struct {
	// Days: every row older than this many days is deleted. A retention run ignores it and uses RetentionDays.
	Days            int    `json:"days"`
	ActorEmail      string `json:"actorEmail,omitempty"`
	ActAsActorEmail string `json:"actAsActorEmail,omitempty"`
	// Retention marks the daily run: the actor is the system, and it logs only when it deleted a row (BR3).
	Retention bool `json:"retention,omitempty"`
}

// Kind is the name stored in river_job (platform/jobs).
func (CleanArgs) Kind() string { return jobs.KindActivityLogCleanup }

// InsertOpts: three attempts like the BullMQ job, and one job at a time. River skips an insert when
// another cleanup is queued, running, or waiting for a retry; this replaces the Redis `SET NX` lock
// (ADR 0034 item 5). A finished job does not block the next one.
func (CleanArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

func retentionArgs() CleanArgs { return CleanArgs{Days: RetentionDays, Retention: true} }

type cleanupWorker struct {
	river.WorkerDefaults[CleanArgs]
	svc   *service
	log   *slog.Logger
	audit *activity.Writer
}

func newCleanupWorker(svc *service, log *slog.Logger) *cleanupWorker {
	return &cleanupWorker{svc: svc, log: log, audit: activity.New(svc.pool, log)}
}

// systemEmail names the retention run in the activity log: it has no user.
const systemEmail = "system@system.local"

// Work deletes the old rows in batches and writes the CLEAN entry (BR2, BR3, BR5). A payload that
// breaks the 365-day floor or the 36500-day ceiling is cancelled before any delete: a retry could
// never succeed. The run asks its context before each batch, so a stopped worker leaves the rest
// of the rows and River retries the job.
func (w *cleanupWorker) Work(ctx context.Context, job *river.Job[CleanArgs]) error {
	args := job.Args
	actor, actAsTarget := systemEmail, ""
	days := RetentionDays
	if !args.Retention {
		if args.Days < RetentionDays || args.Days > maxCleanDays || args.ActorEmail == "" {
			return river.JobCancel(fmt.Errorf("activitylog: refused clean payload (days %d, actor %q)", args.Days, args.ActorEmail))
		}
		days = args.Days
		actor = args.ActorEmail
		if args.ActAsActorEmail != "" {
			actor, actAsTarget = args.ActAsActorEmail, args.ActorEmail
		}
	}

	res, err := w.svc.prune(ctx, days, func(ctx context.Context) (bool, error) { return ctx.Err() == nil, nil })
	if res.Deleted > 0 || (!args.Retention && err == nil) {
		w.logEnd(ctx, actor, actAsTarget, args.Retention, res.Deleted, days)
	}
	if err != nil {
		return err
	}
	if res.Interrupted {
		return fmt.Errorf("activitylog: cleanup stopped after %d rows: %w", res.Deleted, context.Cause(ctx))
	}
	// A failed output record only hides the count from the status route; the delete is done.
	if recErr := river.RecordOutput(ctx, map[string]int{"deleted": res.Deleted}); recErr != nil {
		w.log.DebugContext(ctx, "activitylog: record output", "error", recErr.Error())
	}
	return nil
}

// logEnd is fail-safe: a failed audit write is logged and never fails the cleanup. It uses a context
// that outlives a cancelled run, so the rows deleted so far stay accounted for.
func (w *cleanupWorker) logEnd(ctx context.Context, actor, actAsTarget string, retention bool, deleted, days int) {
	description := fmt.Sprintf("Bersihkan %d log aktivitas (lebih tua dari %d hari)", deleted, days)
	if retention {
		description = fmt.Sprintf("Retensi log: %d log lebih tua dari %d hari dihapus", deleted, days)
	}
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := w.audit.LogAs(logCtx, actor, actAsTarget, activity.Clean, description); err != nil {
		w.log.ErrorContext(ctx, "activitylog: write cleanup log", "error", err.Error())
	}
}

// wib is Asia/Jakarta: UTC+7 all year, no daylight saving time.
var wib = time.FixedZone("WIB", 7*60*60)

// dailyAt0300WIB runs every day at 03:00 WIB, the cron `0 3 * * *` in Asia/Jakarta of the BullMQ job.
type dailyAt0300WIB struct{}

// Next returns the first 03:00 WIB after current.
func (dailyAt0300WIB) Next(current time.Time) time.Time {
	local := current.In(wib)
	next := time.Date(local.Year(), local.Month(), local.Day(), 3, 0, 0, 0, wib)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// RegisterJobs adds the cleanup worker to workers and returns the periodic job of the daily
// retention run. cmd/worker passes the result to jobs.NewWorkerClient (T14).
func RegisterJobs(workers *river.Workers, pool *pgxpool.Pool, log *slog.Logger) []*river.PeriodicJob {
	river.AddWorker(workers, newCleanupWorker(newService(pool, time.Now), log))
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			dailyAt0300WIB{},
			func() (river.JobArgs, *river.InsertOpts) { return retentionArgs(), nil },
			&river.PeriodicJobOpts{ID: "activity_log_retention"},
		),
	}
}
