package main

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// buildJobs registers the worker of every job kind and returns the periodic jobs that insert them
// (ADR 0034). A new module with a job adds its RegisterJobs call here.
//
// sender is the one Web Push sender of the process; nil means push is off and each send job cancels.
func buildJobs(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, sender push.Sender) (*river.Workers, []*river.PeriodicJob, error) {
	workers := river.NewWorkers()

	d := deps.Deps{Pool: pool, Config: cfg, Logger: logger, Now: time.Now}
	authPeriodic, err := auth.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	settingsPeriodic, err := settings.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	if err := me.RegisterJobs(workers, d, sender); err != nil {
		return nil, nil, err
	}
	employeePeriodic, err := employee.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	organizationPeriodic, err := organization.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	announcementPeriodic, err := announcement.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	// A source run creates SYNC requests, and each request schedules an escalation job in the same transaction (J02).
	// The worker has no client of its own at this point, so the calendar gets an insert-only client on the same pool.
	insertClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		return nil, nil, err
	}
	calendarDeps := d
	calendarDeps.Jobs = insertClient
	calendarPeriodic, err := calendar.RegisterJobs(workers, calendarDeps)
	if err != nil {
		return nil, nil, err
	}
	// Division and position import (master-data-import T13): one worker, no periodic job.
	if err := rbac.RegisterJobs(workers, d); err != nil {
		return nil, nil, err
	}
	// privacy-notice track (T28): two workers, no periodic job.
	privacyNoticePeriodic, err := privacynotice.RegisterJobs(workers, d)
	if err != nil {
		return nil, nil, err
	}
	// schedule: the assignment CSV import worker (BR43), no periodic job.
	if err := schedule.RegisterJobs(workers, d); err != nil {
		return nil, nil, err
	}
	periodic := append([]*river.PeriodicJob{}, authPeriodic...)
	periodic = append(periodic, announcementPeriodic...)
	periodic = append(periodic, settingsPeriodic...)
	periodic = append(periodic, employeePeriodic...)
	periodic = append(periodic, organizationPeriodic...)
	periodic = append(periodic, calendarPeriodic...)
	periodic = append(periodic, activitylog.RegisterJobs(workers, pool, logger)...)
	periodic = append(periodic, importrun.RegisterCleanup(workers, pool, logger)...)
	periodic = append(periodic, privacyNoticePeriodic...)
	return workers, periodic, nil
}
