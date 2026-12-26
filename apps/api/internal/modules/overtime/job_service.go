package overtime

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The shared base of the overtime jobs (plan T57, flow.md section 8). The workers of one module share one service value.

const (
	// jobBatchSize is the batch of every due query: small batches with FOR UPDATE SKIP LOCKED (J01 to J03).
	jobBatchSize = 200
	// jobMaxAttempts is the River retry count of the jobs of this module (flow.md section 8).
	jobMaxAttempts = 3
	// jobEvery is the run interval of the expiry and the realization job.
	jobEvery = 15 * time.Minute
)

// Periodic job ids are fixed, so a restart keeps one schedule (J09).
const (
	expireJobID      = "overtime-order-expire"
	escalateJobID    = "overtime-order-escalate"
	realizationJobID = "overtime-realization"
)

// permissionVerify is the key of the HR holders that the realization notice goes to (BR17).
const permissionVerify = "overtime:verify"

// activeJobStates are the states of a job that has not finished. A unique job over these states leaves out completed, so
// the next tick can insert (J03).
func activeJobStates() []rivertype.JobState {
	return []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateRetryable, rivertype.JobStateScheduled,
	}
}

// JobConfig is what newJobService needs.
type JobConfig struct {
	Pool     *pgxpool.Pool
	Now      func() time.Time
	Settings *settings.Reader
	// Punches is the attendance reader (platform port). The default of platform/attendanceports answers no punch.
	Punches attendanceports.EffectivePunchReader
	// Roster lists the roster work days on calendar OFF dates (holiday work, plan T59). A nil Roster skips the roster source.
	Roster HolidayRoster
	Logger *slog.Logger
	// Zone is the business time zone. It dates the Settings read of a run. A nil Zone takes UTC.
	Zone *time.Location
}

// jobService holds the use cases of the jobs. It reuses the order service for the clock, the placement, and the zone.
type jobService struct {
	*Service
	punches attendanceports.EffectivePunchReader
	roster  HolidayRoster
	log     *slog.Logger
	zone    *time.Location
	// orderPage is the page size of the order source scan. Zero takes jobBatchSize. A test sets it to 1 to walk the pages.
	orderPage int
}

func (j *jobService) orderPageSize() int {
	if j.orderPage > 0 {
		return j.orderPage
	}
	return jobBatchSize
}

func newJobService(c JobConfig) *jobService {
	log := c.Logger
	if log == nil {
		log = slog.Default()
	}
	zone := c.Zone
	if zone == nil {
		zone = time.UTC
	}
	return &jobService{
		Service: NewService(ServiceConfig{Pool: c.Pool, Now: c.Now, Settings: c.Settings}),
		punches: c.Punches, roster: c.Roster, log: log, zone: zone,
	}
}
