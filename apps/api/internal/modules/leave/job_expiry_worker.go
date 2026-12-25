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
	// expiryPeriodicJobID is the fixed id of the schedule, so a restart keeps one schedule (J09).
	expiryPeriodicJobID = "leave-lot-expiry"

	expiryJobMaxAttempts = 3

	// expiryCron is 01:30 every day, after the grant job. The time zone is added by ExpirySchedule.
	expiryCron = "30 1 * * *"
)

// ExpiryArgs is the payload of the daily expiry job. RunDate makes the run unique for each business day (J03, J04).
type ExpiryArgs struct {
	RunDate string `json:"run_date"`
}

// Kind is the job kind name (platform/jobs).
func (ExpiryArgs) Kind() string { return jobs.KindLeaveLotExpiry }

// InsertOpts: three attempts. River refuses a second job with the same RunDate only while the first job is in a listed
// state. A completed run is not in the list, so a late insert of the same date can run again. That is safe: the expiry
// is idempotent per lot and run date by the operation keys (J03).
func (ExpiryArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: expiryJobMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// ExpiryWorker runs the expiry job in cmd/worker.
type ExpiryWorker struct {
	river.WorkerDefaults[ExpiryArgs]
	job *ExpiryJob
}

// NewExpiryWorker returns the worker of the expiry job.
func NewExpiryWorker(job *ExpiryJob) *ExpiryWorker { return &ExpiryWorker{job: job} }

// Work validates the payload before the first write (J06). The run itself does not read RunDate: the business date of
// the clock decides, so a retry after midnight settles the new day too, and the operation keys keep each lot once a day.
func (w *ExpiryWorker) Work(ctx context.Context, job *river.Job[ExpiryArgs]) error {
	if _, err := time.Parse(time.DateOnly, job.Args.RunDate); err != nil {
		return river.JobCancel(fmt.Errorf("leave: expiry job run date %q is not a date", job.Args.RunDate))
	}
	res, err := w.job.Run(ctx)
	if err == nil {
		w.job.log.InfoContext(ctx, "leave expiry worker done", "job_id", job.ID, "run_date", job.Args.RunDate,
			"lots", res.Lots, "expired", res.Expired, "carried", res.Carried, "held", res.Held, "raced", res.Raced)
	}
	return err
}

// ExpirySchedule is 01:30 every day in the business time zone (J09).
func ExpirySchedule(loc *time.Location) (river.PeriodicSchedule, error) {
	schedule, err := cron.ParseStandard("CRON_TZ=" + loc.String() + " " + expiryCron)
	if err != nil {
		return nil, fmt.Errorf("leave: parse the expiry schedule: %w", err)
	}
	return schedule, nil
}

// NewExpiryPeriodicJob returns the periodic job that inserts the expiry job every day at 01:30. cmd/worker passes it to
// the worker client (plan T65 does the wiring).
func NewExpiryPeriodicJob(job *ExpiryJob) (*river.PeriodicJob, error) {
	schedule, err := ExpirySchedule(job.loc)
	if err != nil {
		return nil, err
	}
	return river.NewPeriodicJob(schedule, func() (river.JobArgs, *river.InsertOpts) {
		return ExpiryArgs{RunDate: job.businessDate().Format(time.DateOnly)}, nil
	}, &river.PeriodicJobOpts{ID: expiryPeriodicJobID}), nil
}
