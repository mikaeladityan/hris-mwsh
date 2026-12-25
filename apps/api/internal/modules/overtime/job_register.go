package overtime

import (
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// JobServices are the ports of the overtime workers. cmd/worker passes the real ones (plan T67).
type JobServices struct {
	Settings *settings.Reader
	// Punches is the attendance reader. A nil value is refused: a worker that reads no punch would write a proposal of 0
	// for every order.
	Punches attendanceports.EffectivePunchReader
}

// RegisterJobs adds the workers of the overtime jobs and returns their periodic jobs (J01, J09). cmd/worker calls it.
func RegisterJobs(workers *river.Workers, d deps.Deps, services JobServices) ([]*river.PeriodicJob, error) {
	if d.Pool == nil {
		return nil, errors.New("overtime: the pool is missing for the jobs")
	}
	if services.Settings == nil || services.Punches == nil {
		return nil, errors.New("overtime: the settings reader and the punch reader are required for the jobs")
	}
	zone, err := time.LoadLocation(d.Config.BusinessTimeZone)
	if err != nil {
		zone = time.UTC
	}
	svc := newJobService(JobConfig{Pool: d.Pool, Now: d.Now, Settings: services.Settings, Punches: services.Punches, Logger: d.Logger, Zone: zone})
	if err := river.AddWorkerSafely(workers, &ExpireWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("overtime: register the expire worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &RealizationWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("overtime: register the realization worker: %w", err)
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(jobEvery),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil }, &river.PeriodicJobOpts{ID: expireJobID}),
		river.NewPeriodicJob(river.PeriodicInterval(jobEvery),
			func() (river.JobArgs, *river.InsertOpts) { return RealizationArgs{}, nil }, &river.PeriodicJobOpts{ID: realizationJobID}),
	}, nil
}
