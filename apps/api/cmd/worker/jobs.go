package main

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformprivacynotice "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// buildJobs registers the worker of every job kind and returns the periodic jobs that insert them
// (ADR 0034). A new module with a job adds its RegisterJobs call here.
//
// sender is the one Web Push sender of the process; nil means push is off and each send job cancels.
//
// objects is the object storage: the attendance retention job deletes the selfie objects through it.
func buildJobs(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, sender push.Sender, objects deps.Storage) (*river.Workers, []*river.PeriodicJob, error) {
	workers := river.NewWorkers()

	d := deps.Deps{Pool: pool, Config: cfg, Logger: logger, Now: time.Now, Storage: objects}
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
	// attendance (T17): the status rebuild, the evidence retention, and the cleanup of attempts. The readers and the ports are
	// the ones that cmd/api wires; the ports of Permohonan and overtime are the defaults until those modules ship.
	businessZone, err := time.LoadLocation(cfg.BusinessTimeZone)
	if err != nil {
		businessZone = time.UTC
	}
	settingsReader := platformsettings.NewReader()
	// permohonan (T66): the retention job skips punches with an open request, and the daily judgment reads the time off.
	permohonanPorts, permohonanJobPorts := app.WorkerPermohonanPorts(pool, d, settingsReader, businessZone)
	attendancePeriodic, err := attendance.RegisterJobs(workers, d, attendance.Services{
		Settings:  settingsReader,
		Planned:   plannedwork.NewReader(plannedwork.WithSettings(settingsReader)),
		Privacy:   platformprivacynotice.New(settingsReader, businessZone),
		Placement: placement.Source{},
		Ports: attendance.Ports{
			Overtime: attendanceports.NoOvertimeOrders{}, OpenRequests: permohonanPorts.OpenRequests, Opener: permohonanPorts.Opener,
			// T67: the reader of overtime. T93 removes the old Overtime field.
			OvertimeWindows: overtime.NewWindowReader(),
		},
		TimeOff: permohonanPorts.TimeOff,
	})
	if err != nil {
		return nil, nil, err
	}
	// schedule: the assignment CSV import worker (BR43), no periodic job.
	if err := schedule.RegisterJobs(workers, d); err != nil {
		return nil, nil, err
	}
	// leave (T65): the annual grant, the lot expiry, and the adjustment upload worker.
	leavePeriodic, err := app.RegisterLeaveJobs(workers, pool, logger, settingsReader, businessZone)
	if err != nil {
		return nil, nil, err
	}
	// permohonan (T66): the daily expiry and the escalation every 15 minutes.
	permohonanPeriodic, err := permohonan.RegisterJobs(workers, d, permohonanJobPorts)
	if err != nil {
		return nil, nil, err
	}
	// overtime (T67): order expiry, escalation, realization proposal, and holiday work proposal. The roster source reads
	// the planned work; the punches come from attendance.
	overtimePeriodic, err := overtime.RegisterJobs(workers, d, overtime.JobServices{
		Settings: settingsReader,
		Punches:  attendance.NewEffectivePunchReader(),
		Roster:   overtime.NewHolidayRoster(plannedwork.NewReader(plannedwork.WithSettings(settingsReader))),
	})
	if err != nil {
		return nil, nil, err
	}
	periodic := append([]*river.PeriodicJob{}, authPeriodic...)
	periodic = append(periodic, leavePeriodic...)
	periodic = append(periodic, permohonanPeriodic...)
	periodic = append(periodic, overtimePeriodic...)
	periodic = append(periodic, attendancePeriodic...)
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
