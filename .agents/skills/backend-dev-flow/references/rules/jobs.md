# Rules J — Background Jobs

Stack: River v0.51 on Postgres (`github.com/riverqueue/river`, ADR 0034). Job kinds in
`apps/api/internal/platform/jobs/jobs.go`; workers run in `apps/api/cmd/worker`.
How-to: `../../../backend-jobs/SKILL.md`. HRIS has no Redis queue.

## J01 — Jobs run in the worker process

`cmd/worker` runs the River client with the workers (`jobs.NewWorkerClient`). `cmd/api` builds the
insert-only client (`jobs.NewInsertOnlyClient`, handed to modules as `deps.Deps.Jobs`) and never runs a job.
A slow import or a crash in a worker then never affects request latency. Both binaries use the same module services and `platform` packages.

## J02 — Insert in the same transaction when the job must not be lost

River stores jobs in Postgres, so a job insert can commit with the data (ADR 0034 item 4). This closes
the old "no transactional outbox" decision.

| Case | Pattern |
|---|---|
| The job must exist if and only if the data commits | `client.InsertTx(ctx, tx, args, opts)` inside `db.InTx`, with the same `pgx.Tx` |
| The insert is the only business effect of the request | Insert from the service. An insert error fails the request, so the user can retry |
| Best-effort side effect with a recovery path | Insert after the commit with `client.Insert`; log the error; keep a recovery path |

Never insert a job inside a transaction and then commit later by another path. Never call outside I/O inside the transaction (D03).

## J03 — Idempotent workers, River unique jobs

River delivers at least once: a worker can crash after the work and before the completion. A worker must give the same result when it runs twice:
- upsert by a natural key (`INSERT … ON CONFLICT DO UPDATE`);
- check the state first (record already gone → return);
- a unique constraint decides, and the violation counts as success.

Use `UniqueOpts` in `InsertOpts()` to stop a duplicate. `activitylog.CleanArgs` skips an insert when another cleanup is
available, pending, running, retryable, or scheduled; a finished job does not block the next one. This replaces the Redis `SET NX` lock.

```go
func (CleanArgs) InsertOpts() river.InsertOpts {
    return river.InsertOpts{
        MaxAttempts: 3,
        UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
            rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
            rivertype.JobStateRetryable, rivertype.JobStateScheduled,
        }},
    }
}
```

## J04 — Small payloads

The `Args` struct holds ids, mode, and the actor email. The worker reloads the data.
Bulk rows stay in Postgres. Never put secrets, tokens, or file contents in `Args`.

```go
type ImportExecuteArgs struct {
    ImportID   string `json:"importId"`
    Mode       string `json:"mode"`
    ActorEmail string `json:"actorEmail"`
}
```

## J05 — River owns the retry

- Set `MaxAttempts` in `InsertOpts()` (3 for the cleanup jobs). River retries with its default backoff.
- An error that can never succeed on retry (payload invalid, record gone) returns `river.JobCancel(err)`.
- A worker stops on its context. A cancelled run returns an error, and River retries the job.
- A job that exhausts its attempts is `discarded` in `river_job`. A final failure that users must see goes to a domain table (J10).
- A worker takes `ctx` first and checks it between batches (`activitylog` cleanup does).

## J06 — Thin workers

```go
func (w *cleanupWorker) Work(ctx context.Context, job *river.Job[CleanArgs]) error {
    args := job.Args
    if args.Days < RetentionDays || args.Actor == "" {
        return river.JobCancel(fmt.Errorf("refused payload"))   // validate before any write
    }
    res, err := w.svc.prune(ctx, args.Days, stillRunning)
    // …
    return river.RecordOutput(ctx, map[string]int{"deleted": res.Deleted})
}
```

The logic lives in service functions, so it is tested like any service function (T01). Validate the
`Args` first. No machine check exists (BSEC005 is retired): review reads each worker.

## J07 — Kind names and registration

- Add a constant to `apps/api/internal/platform/jobs/jobs.go`: `snake_case` (`KindActivityLogCleanup = "activity_log_cleanup"`).
  A kind name is stored in the `river_job` table: never rename one.
- The `Args` type returns that constant from `Kind()`.
- The module owns the worker and the `RegisterJobs` function (`jobs.go` in the module). `apps/api/cmd/worker/jobs.go` (`buildJobs`)
  calls it. A worker that is not registered never runs.
- A module test mounts `RegisterJobs` on a worker client with the test pool.

## J08 — Redis is not a queue

River tables live in the main Postgres, so a database backup covers the jobs. Redis holds the rate-limit windows, the act-as
session keys, and the BFF session (ADR 0033). Never write a job to Redis. Tests use their own Redis index per package (`dbtest`).

## J09 — Schedules

Cron work is a `river.PeriodicJob` returned by `RegisterJobs` and passed to `jobs.NewWorkerClient`:

```go
river.NewPeriodicJob(
    dailyAt0300WIB{},   // a PeriodicSchedule with Next(time.Time) time.Time
    func() (river.JobArgs, *river.InsertOpts) { return retentionArgs(), nil },
    &river.PeriodicJobOpts{ID: "activity_log_retention"},
)
```

- Business times are `Asia/Jakarta`: UTC+7, no daylight saving, so `time.FixedZone("WIB", 7*60*60)` is exact.
- The `ID` keeps the periodic job one per client.
- Periodic jobs in free River are not durable: a tick missed during a restart runs at the next tick (ADR 0034). A scheduled worker is idempotent (J03).

## J10 — User-visible state

River job state and `river.RecordOutput` serve a status endpoint while River keeps the finished job. River removes finished
jobs after its retention period [Likely: 24 hours by default; check the River config before you rely on it]. State that users need after that
window, or that an audit needs, goes to Postgres domain tables: failure records, import results, payroll results. A status endpoint
returns 404 when the job is gone; the UI treats that as "expired".
