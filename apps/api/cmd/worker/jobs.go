package main

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

// buildJobs registers the worker of every job kind and returns the periodic jobs that insert them
// (ADR 0034). A new module with a job adds its RegisterJobs call here.
func buildJobs(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (*river.Workers, []*river.PeriodicJob, error) {
	workers := river.NewWorkers()

	authPeriodic, err := auth.RegisterJobs(workers, deps.Deps{Pool: pool, Config: cfg, Logger: logger, Now: time.Now})
	if err != nil {
		return nil, nil, err
	}
	periodic := append([]*river.PeriodicJob{}, authPeriodic...)
	periodic = append(periodic, activitylog.RegisterJobs(workers, pool, logger)...)
	return workers, periodic, nil
}
