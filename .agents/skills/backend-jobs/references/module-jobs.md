# A Job Inside a Feature — `jobs.go` of the module

Example: the manual clean of the activity log (`apps/api/internal/modules/activitylog/jobs.go`
and `controller.go`) and the refresh token cleanup (`apps/api/internal/modules/auth/jobs.go`).
The same shape serves any feature job. An employee import in the target `employee` module is a pattern, not existing code.

```
internal/modules/<module>/
├─ jobs.go          # Args, InsertOpts, worker, RegisterJobs
├─ jobs_test.go     # Work() with a fake job, the schedule, the uniqueness
├─ service.go       # the idempotent work, in chunks
└─ handler.go       # inserts the job and answers 202; the status handler
```

## 1. Args

```go
// CleanArgs is the payload. Ids, mode, and the actor email only (J04).
type CleanArgs struct {
    Days       int    `json:"days"`
    ActorEmail string `json:"actorEmail,omitempty"`
}

func (CleanArgs) Kind() string { return jobs.KindActivityLogCleanup }
```

## 2. Insert options (J03, J05)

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

River skips an insert when a unique job exists in one of the listed states. This replaces a Redis lock.
Leave `completed` out of the list, or the next run is skipped as a duplicate (S1-F2).

## 3. Worker (J06)

```go
type cleanupWorker struct {
    river.WorkerDefaults[CleanArgs]
    svc *service
}

func (w *cleanupWorker) Work(ctx context.Context, job *river.Job[CleanArgs]) error {
    if job.Args.Days < RetentionDays {
        return river.JobCancel(fmt.Errorf("refused payload"))  // a retry cannot fix it
    }
    res, err := w.svc.prune(ctx, job.Args.Days)   // chunks; asks ctx before each batch
    if err != nil { return err }
    return river.RecordOutput(ctx, map[string]int{"deleted": res.Deleted})
}
```

- Validate the args before the first write. A bad payload returns `river.JobCancel`.
- Check `ctx` between batches. A stopped worker leaves the rest, and River retries the job.
- Return an error for an infrastructure failure. Row-level problems are data: put them in the output (capped).
- A failed output record or audit write is logged and never fails a finished job.

## 4. Register

```go
func RegisterJobs(workers *river.Workers, pool *pgxpool.Pool, log *slog.Logger) []*river.PeriodicJob {
    river.AddWorker(workers, newCleanupWorker(newService(pool, time.Now), log))
    return []*river.PeriodicJob{ /* periodic jobs: schedules.md */ }
}
```

Call it from `apps/api/cmd/worker/jobs.go`.

## 5. Insert and status

Insert with the same transaction as the data change (J02, D03). The audit row commits with the job:

```go
err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
    res, err := d.Jobs.InsertTx(ctx, tx, args, nil)
    if err != nil { return err }
    if res.UniqueSkippedAsDuplicate { return httpx.Conflict("Pembersihan log sedang berjalan", "", nil) }
    jobID = res.Job.ID
    return audit.LogTx(ctx, tx, activity.Clean, "Memulai pembersihan log")
})
// then: httpx.WriteSuccess(w, http.StatusAccepted, map[string]any{"jobId": ...})
```

The status handler reads `Jobs.JobGet(ctx, id)`. A missing job or a job of another kind → 404. Map the River state to
the contract word (`statusName` in `apps/api/internal/modules/activitylog/controller.go`). Read results from
`row.Output()`. Check the owner when the job belongs to a user (S05).

## 6. Tests

- `Work` with a fake job: `&river.Job[CleanArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: args}`
  against the test database.
- A bad payload → `*river.JobCancelError`, and no row deleted.
- A cancelled context stops the run between batches.
- A second insert while one waits → `UniqueSkippedAsDuplicate` → 409.
- `Next(time)` of a schedule at fixed instants.
