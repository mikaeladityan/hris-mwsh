package permohonan

// The River jobs of the module (plan T49; flow.md → Jobs; README BR18, BR21): the daily expiry and the escalation
// every 15 minutes. The services that the workers call are in job_expire.go and job_escalate.go. Both jobs run only in
// cmd/worker. Plan task T66 calls RegisterJobs there with the real ports.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	jobMaxAttempts = 3

	// expireJobID and escalateJobID name the periodic jobs, so a worker restart keeps one schedule (J09).
	expireJobID   = "permohonan-expire-cron"
	escalateJobID = "permohonan-escalate-cron"

	// expireCron runs at 00:30 business time. The time zone comes from the configuration, never from code.
	expireCron = "CRON_TZ=%s 30 0 * * *"
	// escalateCron runs every 15 minutes, in any time zone.
	escalateCron = "*/15 * * * *"

	// expirePeriod and escalatePeriod are the unique periods: one run for each period, so a second insert in the same
	// period (a restart, a second worker) adds no job (flow.md → Jobs).
	expirePeriod   = 24 * time.Hour
	escalatePeriod = 15 * time.Minute

	// systemActorEmail names the job in the activity log, as the other jobs do.
	systemActorEmail = "system@system.local"
)

// ExpireArgs is the payload of the expiry job. It carries no data (J04).
type ExpireArgs struct{}

// Kind is the job kind name (platform/jobs).
func (ExpireArgs) Kind() string { return jobs.KindPermohonanExpire }

// InsertOpts allows one expiry run for each day.
func (ExpireArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: jobMaxAttempts, UniqueOpts: river.UniqueOpts{ByPeriod: expirePeriod}}
}

// EscalateArgs is the payload of the escalation job. It carries no data (J04).
type EscalateArgs struct{}

// Kind is the job kind name (platform/jobs).
func (EscalateArgs) Kind() string { return jobs.KindPermohonanEscalate }

// InsertOpts allows one escalation run for each 15 minutes.
func (EscalateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: jobMaxAttempts, UniqueOpts: river.UniqueOpts{ByPeriod: escalatePeriod}}
}

// ExpireSchedule is the schedule of the expiry job: every day at 00:30 in the business time zone. An unknown zone is an
// error, so the job never runs at a wrong hour.
func ExpireSchedule(zone string) (river.PeriodicSchedule, error) {
	schedule, err := cron.ParseStandard(fmt.Sprintf(expireCron, zone))
	if err != nil {
		return nil, fmt.Errorf("permohonan: expire schedule for zone %q: %w", zone, err)
	}
	return schedule, nil
}

// EscalateSchedule is the schedule of the escalation job: every 15 minutes.
func EscalateSchedule() river.PeriodicSchedule {
	schedule, err := cron.ParseStandard(escalateCron)
	if err != nil {
		panic(fmt.Sprintf("permohonan: escalate schedule %q: %v", escalateCron, err)) // a constant: a failure is a bug
	}
	return schedule
}

// JobPorts are the ports that the jobs need. cmd/worker binds the real ones (plan T66).
type JobPorts struct {
	// Ledger releases the hold of an expired request.
	Ledger timeoffports.Ledger
	// Placement gives the work location of an employee, so each request expires by the local date of its own zone.
	Placement settings.PlacementSource
	// Settings reads the review window of a back-dated request.
	Settings *settings.Reader
}

// newJobService builds the service of the workers from the process dependencies and the ports.
func newJobService(d deps.Deps, p JobPorts) *service {
	return &service{
		Pool: d.Pool, Now: d.Now, Ledger: p.Ledger, Placement: p.Placement, Settings: p.Settings,
		Activity: activity.New(d.Pool, d.Logger),
	}
}

// ExpireWorker runs the expiry job in cmd/worker.
type ExpireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	svc *service
	log *slog.Logger
}

// Work expires every request whose expire moment came (BR18). An item that failed makes the run fail, so River retries
// it. The retry is safe: an expired request is no longer PENDING (J03).
func (w *ExpireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	res, err := w.svc.expireRun(ctx)
	if w.log != nil {
		w.log.InfoContext(ctx, "permohonan requests expired", "expired", res.Done, "skipped", res.Skipped, "failed", res.Failed)
	}
	return err
}

// EscalateWorker runs the escalation job in cmd/worker.
type EscalateWorker struct {
	river.WorkerDefaults[EscalateArgs]
	svc *service
	log *slog.Logger
}

// Work notifies the escalation key holders of every current step past its time limit, once for each step (BR21).
func (w *EscalateWorker) Work(ctx context.Context, _ *river.Job[EscalateArgs]) error {
	res, err := w.svc.escalateRun(ctx)
	if w.log != nil {
		w.log.InfoContext(ctx, "permohonan steps escalated", "escalated", res.Done, "skipped", res.Skipped, "failed", res.Failed)
	}
	return err
}

// RegisterJobs adds the two workers to workers and returns the periodic jobs that insert them (J01, J09).
func RegisterJobs(workers *river.Workers, d deps.Deps, p JobPorts) ([]*river.PeriodicJob, error) {
	if p.Ledger == nil || p.Placement == nil {
		return nil, errors.New("permohonan: the jobs need a ledger and a placement source")
	}
	if p.Settings == nil {
		// The expiry job reads permohonan.expire_after_days from Settings (BR18); a nil reader would fail at run time.
		return nil, errors.New("permohonan: the jobs need the settings reader")
	}
	expireSchedule, err := ExpireSchedule(d.Config.BusinessTimeZone)
	if err != nil {
		return nil, err
	}
	svc := newJobService(d, p)
	if err := river.AddWorkerSafely(workers, &ExpireWorker{svc: svc, log: d.Logger}); err != nil {
		return nil, fmt.Errorf("permohonan: register expire worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &EscalateWorker{svc: svc, log: d.Logger}); err != nil {
		return nil, fmt.Errorf("permohonan: register escalate worker: %w", err)
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(expireSchedule,
			func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil },
			&river.PeriodicJobOpts{ID: expireJobID}),
		river.NewPeriodicJob(EscalateSchedule(),
			func() (river.JobArgs, *river.InsertOpts) { return EscalateArgs{}, nil },
			&river.PeriodicJobOpts{ID: escalateJobID}),
	}, nil
}
