package employee

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// startJobID is the fixed ID of the periodic job (J09). A change of the schedule keeps it.
const startJobID = "employee-start"

// StartArgs is the payload of the daily start job. It holds nothing: the worker reads the due rows itself (J04).
type StartArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (StartArgs) Kind() string { return jobs.KindEmployeeStart }

// InsertOpts: three attempts, and one job at a time. A finished job does not block the next tick (J03, J05).
func (StartArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// StartWorker runs the start job.
type StartWorker struct {
	river.WorkerDefaults[StartArgs]
	svc *Service
}

// NewStartWorker returns the worker of the start job.
func NewStartWorker(svc *Service) *StartWorker { return &StartWorker{svc: svc} }

// Work starts the due employees. A stopped context or a row error returns an error, so River retries the job;
// the run is idempotent, so a retry only does the rest.
func (w *StartWorker) Work(ctx context.Context, _ *river.Job[StartArgs]) error {
	started := time.Now()
	res, err := w.svc.StartDue(ctx)
	// One summary line per run (schedules.md).
	w.svc.log.InfoContext(ctx, "employee start run", "started", res.Started, "skipped", res.Skipped, "failed", res.Failed,
		"duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		return err
	}
	// A failed output record only hides the counts from the job row; the work is done.
	if recErr := river.RecordOutput(ctx, map[string]int{"started": res.Started, "skipped": res.Skipped}); recErr != nil {
		w.svc.log.DebugContext(ctx, "employee start: record output", "error", recErr.Error())
	}
	return nil
}

// businessWIB is Asia/Jakarta: UTC+7 all year, no daylight saving time (J09).
var businessWIB = time.FixedZone("WIB", 7*60*60)

// startSchedule runs every day at 00:05 WIB, just after the join dates of the new day begin.
type startSchedule struct{}

// Next returns the first 00:05 WIB after current.
func (startSchedule) Next(current time.Time) time.Time {
	local := current.In(businessWIB)
	next := time.Date(local.Year(), local.Month(), local.Day(), 0, 5, 0, 0, businessWIB)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// StartSchedule is the schedule of the start job.
func StartSchedule() river.PeriodicSchedule { return startSchedule{} }

// RegisterJobs adds the start worker and the import publish worker to workers and returns the periodic jobs. The
// publish job has no periodic entry: the approve call inserts it. cmd/worker passes the result to
// jobs.NewWorkerClient (J01, J07).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, d.Config.NewAccountDefaultPassword,
		hrsettings.NewPolicy(settings.NewReader()))
	if err := river.AddWorkerSafely(workers, NewStartWorker(svc)); err != nil {
		return nil, fmt.Errorf("employee: register start worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewImportPublishWorker(svc)); err != nil {
		return nil, fmt.Errorf("employee: register import publish worker: %w", err)
	}
	job := river.NewPeriodicJob(
		StartSchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return StartArgs{}, nil },
		&river.PeriodicJobOpts{ID: startJobID},
	)
	return []*river.PeriodicJob{job}, nil
}
