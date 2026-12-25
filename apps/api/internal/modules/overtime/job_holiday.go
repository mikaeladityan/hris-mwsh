package overtime

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// The holiday work propose job (plan T59, flow.md sections 6 and 8, BR11, BR12). Every day at 03:00 in the business zone it
// proposes the records of the day before from the roster, and the records of every realization that no record counts yet.
// The service is service_holiday_propose.go.

const (
	// holidayProposeJobID is the fixed id of the periodic job, so a restart keeps one schedule (J09).
	holidayProposeJobID = "overtime-holiday-propose"
	// holidayProposeHour is the local hour of the daily run (flow.md section 8: daily 03:00). The first value is the
	// timetable of the design, not a business rule: it moves the job, it changes no result.
	holidayProposeHour = 3
	// targetDateLayout is the layout of ProposeHolidayArgs.TargetDate.
	targetDateLayout = time.DateOnly
)

// ProposeHolidayArgs is the payload of the job. TargetDate is a local date "2027-03-13": the roster day to propose. An empty
// value (an older schedule) means the local date before the creation of the job. The order source never uses it (AC25).
type ProposeHolidayArgs struct {
	TargetDate string `json:"target_date,omitempty"`
}

// Kind is the job kind name (platform/jobs).
func (ProposeHolidayArgs) Kind() string { return jobs.KindOvertimeHolidayPropose }

// InsertOpts: three attempts. One run for each target date at a time; a finished run does not block the next (J03, J05).
func (ProposeHolidayArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: activeJobStates()},
	}
}

// ProposeHolidayWorker runs the holiday work propose job.
type ProposeHolidayWorker struct {
	river.WorkerDefaults[ProposeHolidayArgs]
	svc *jobService
}

// holidayScheduledArgs are the args that the schedule inserts: the roster day is the local date before the run, written into
// the job now, so a retry after midnight proposes the same day (J03). The date also keeps one unique run for each day.
func holidayScheduledArgs(now time.Time, zone *time.Location) ProposeHolidayArgs {
	return ProposeHolidayArgs{TargetDate: localDate(now, zone).AddDate(0, 0, -1).Format(targetDateLayout)}
}

// holidayTargetDate is the roster day of a run. An explicit date wins. An empty date (a job that an older schedule
// inserted) is the local date before the creation of the job, not before the run: a retry never moves to another day.
func holidayTargetDate(arg string, createdAt time.Time, zone *time.Location) (time.Time, error) {
	if arg == "" {
		return localDate(createdAt, zone).AddDate(0, 0, -1), nil
	}
	return time.Parse(targetDateLayout, arg)
}

// Work validates the args, then proposes. A bad date can never succeed on a retry, so it cancels the job (J06).
func (w *ProposeHolidayWorker) Work(ctx context.Context, job *river.Job[ProposeHolidayArgs]) error {
	target, err := holidayTargetDate(job.Args.TargetDate, job.CreatedAt, w.svc.zone)
	if err != nil {
		return river.JobCancel(fmt.Errorf("overtime: holiday propose target date %q: %w", job.Args.TargetDate, err))
	}
	res, err := w.svc.proposeHoliday(ctx, target)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "overtime holiday propose job: record output", "error", recErr.Error())
	}
	return nil
}

// holidayProposeSchedule runs every day at holidayProposeHour in the business zone.
type holidayProposeSchedule struct{ zone *time.Location }

// Next returns the first run time after current.
func (s holidayProposeSchedule) Next(current time.Time) time.Time {
	local := current.In(s.zone)
	next := time.Date(local.Year(), local.Month(), local.Day(), holidayProposeHour, 0, 0, 0, s.zone)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}
