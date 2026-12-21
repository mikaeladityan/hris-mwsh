# Schedules — Periodic Jobs in the Worker (J09)

All timetable work runs as River periodic jobs. `RegisterJobs` of a module returns them, and
`apps/api/cmd/worker/jobs.go` passes them to `jobs.NewWorkerClient`. River inserts one job per tick.

| Periodic job `ID` | Kind | Schedule, time zone | Work |
|---|---|---|---|
| `activity_log_retention` | `jobs.KindActivityLogCleanup` | 03:00 every day, `Asia/Jakarta` | Delete activity-log rows older than the retention days |
| `refresh-token-cleanup-cron` | `jobs.KindRefreshTokenCleanup` | `CRON_TZ=Asia/Jakarta 0 4 * * *` | Delete expired refresh tokens |

## Pattern

```go
// apps/api/internal/modules/auth/jobs.go
const cleanupCron = "CRON_TZ=Asia/Jakarta 0 4 * * *"   // 04:00 WIB every day

func CleanupSchedule() river.PeriodicSchedule {
    schedule, err := cron.ParseStandard(cleanupCron)
    if err != nil { panic(...) }   // a constant: a failure is a bug
    return schedule
}

river.NewPeriodicJob(
    CleanupSchedule(),
    func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
    &river.PeriodicJobOpts{ID: "refresh-token-cleanup-cron"},
)
```

Jakarta has no daylight saving time, so a fixed-offset schedule is also valid
(`dailyAt0300WIB` in `apps/api/internal/modules/activitylog/jobs.go`).

Rules for scheduled work:
- A fixed `PeriodicJobOpts.ID` names the schedule once. A change of the schedule keeps the same `ID`.
- Always write the time zone. Business times are `Asia/Jakarta`; write the local time in a comment.
- A periodic job missed while the worker was down runs at its next tick (ADR 0034). Write work that does not need the missed tick.
- Idempotent (J03): a restart near a tick can repeat it.
- Batched: each run processes bounded batches, so one run never overlaps the next for long. `UniqueOpts` stops an overlap.
- One summary log line per run: counts and duration.
- Add `ByArgs: true` to `UniqueOpts` only when the args decide what makes two jobs the same.

## Retention job (soft-delete tables, D11)

Rule, limits, and backlog tables: D11 (`backend-dev-flow/references/rules/data.md`). The service
functions are `archiveTrashed<X>(now)` and `purge<X>Archive(now)`.

The SQL lives in the owning feature (`../../backend-database/references/soft-delete.md` §6). The worker only loops
over batches and logs. A retention job belongs to one feature, so its args, worker, and schedule live in that
module's `jobs.go`. Register it in `apps/api/cmd/worker/jobs.go`.

Pattern for the target `employees` table (not existing code):

```go
func (w *employeeRetentionWorker) Work(ctx context.Context, job *river.Job[EmployeeRetentionArgs]) error {
    now := w.now()
    var archived, purged int64
    for i := 0; i < maxBatchesPerRun; i++ {           // bounded run; batches, not rows (D09)
        moved, err := w.svc.ArchiveTrashedEmployees(ctx, now)
        if err != nil { return err }
        archived += moved
        if moved < retentionBatch { break }
    }
    // same loop for PurgeEmployeeArchive
    w.log.InfoContext(ctx, "employee retention run", "archived", archived, "purged", purged)
    if archived+purged > 0 { /* write the activity log as system@system.local, action CLEAN */ }
    return nil
}
```

Rules:
- One job kind per module retention (`jobs.Kind<Module>Retention`, J07). Register its worker and periodic job in `RegisterJobs`.
- Run at night, outside working hours. Each batch is its own transaction, so a run never holds a long lock.
- Idempotent: a repeated tick finds no old rows and moves nothing (J03).
- A batch that fails on a `RESTRICT` FK rolls back alone. Return the error; River retries it.
- Write the activity log entry as `system@system.local` with action `CLEAN` (`apps/api/internal/modules/activitylog/jobs.go`).
- Test the service functions against the test database (`../../backend-database/references/soft-delete.md` §5).
  The worker test passes a fake job.

## Manual triggers

A user-triggered variant of a scheduled job (the activity-log clean with a filter) is the same job kind with
different args. One kind serves both when both delete the same rows and may never run together. `UniqueOpts` replaces
the Redis lock. See `module-jobs.md` §5.

## Tests

- The worker function gets a test with a fake job against the test database
  (`apps/api/internal/modules/activitylog/jobs_test.go`).
- Test the schedule with `Next(time)`; do not start River in a unit test.
