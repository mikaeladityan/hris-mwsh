package leave

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const (
	// grantPeriodicJobID is the fixed id of the schedule, so a restart keeps one schedule (J09).
	grantPeriodicJobID = "leave-annual-grant"

	grantJobMaxAttempts = 3

	// grantCron is 01:00 every day. The time zone is added by GrantSchedule.
	grantCron = "0 1 * * *"
)

// GrantArgs is the payload of the daily grant job. RunDate makes the run unique for each business day (J03, J04).
type GrantArgs struct {
	RunDate string `json:"run_date"`
}

// Kind is the job kind name (platform/jobs).
func (GrantArgs) Kind() string { return jobs.KindLeaveAnnualGrant }

// InsertOpts: three attempts. River refuses a second job with the same RunDate only while the first job is in a listed
// state (available, pending, running, retryable, scheduled). A completed run is not in the list, so a late insert of the
// same date can run again. That is safe: the grant itself is idempotent by the marks and the unique keys (J03, AB9).
func (GrantArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: grantJobMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// GrantWorker runs the grant job in cmd/worker.
type GrantWorker struct {
	river.WorkerDefaults[GrantArgs]
	job *GrantJob
}

// NewGrantWorker returns the worker of the grant job.
func NewGrantWorker(job *GrantJob) *GrantWorker { return &GrantWorker{job: job} }

// Work validates the payload before the first write (J06). The run itself does not read RunDate: the business date of
// the clock decides, so a retry after midnight settles the new day too, and the marks keep each period once.
func (w *GrantWorker) Work(ctx context.Context, job *river.Job[GrantArgs]) error {
	if _, err := time.Parse(time.DateOnly, job.Args.RunDate); err != nil {
		return river.JobCancel(fmt.Errorf("leave: grant job run date %q is not a date", job.Args.RunDate))
	}
	res, err := w.job.Run(ctx)
	if err == nil {
		// J06: the worker records the result with the job id. Run logs its own summary without it.
		w.job.log.InfoContext(ctx, "leave grant worker done", "job_id", job.ID, "run_date", job.Args.RunDate,
			"employees", res.Employees, "granted", res.Granted, "marked", res.Marked, "raced", res.Raced)
	}
	return err
}

// GrantSchedule is 01:00 every day in the business time zone (J09).
func GrantSchedule(loc *time.Location) (river.PeriodicSchedule, error) {
	schedule, err := cron.ParseStandard("CRON_TZ=" + loc.String() + " " + grantCron)
	if err != nil {
		return nil, fmt.Errorf("leave: parse the grant schedule: %w", err)
	}
	return schedule, nil
}

// NewGrantPeriodicJob returns the periodic job that inserts the grant job every day at 01:00. cmd/worker passes it to
// the worker client (plan T65 does the wiring).
func NewGrantPeriodicJob(job *GrantJob) (*river.PeriodicJob, error) {
	schedule, err := GrantSchedule(job.loc)
	if err != nil {
		return nil, err
	}
	return river.NewPeriodicJob(schedule, func() (river.JobArgs, *river.InsertOpts) {
		return GrantArgs{RunDate: job.businessDate().Format(time.DateOnly)}, nil
	}, &river.PeriodicJobOpts{ID: grantPeriodicJobID}), nil
}
