# Long-Running Jobs — Runs, Large Exports, Progress

A request that would run longer than a few seconds, or that the user may start twice, becomes a
job with a status endpoint. The import pipeline has its own skill (`import-pipeline`).

## Flow

```
POST /api/app/<module>/run            (<module>:run or a dedicated key)
  → validate input
  → in db.InTx: Jobs.InsertTx(args with UniqueOpts) + the audit row
  → UniqueSkippedAsDuplicate → 409
  → 202 { jobId }
worker (River)
  → validate args; Work(ctx, job) runs chunks; check ctx between chunks
  → result written to Postgres in a transaction per chunk (J10); river.RecordOutput for the count
GET /api/app/<module>/run/{jobId}
  → job missing, wrong kind, or another user's job → 404
  → { jobId, status: waiting|active|delayed|completed|failed, result? }
```

HRIS source: the manual activity-log clean. Files: `clean` and `cleanStatus` in
`apps/api/internal/modules/activitylog/controller.go`, and the args and worker in
`apps/api/internal/modules/activitylog/jobs.go`. A payroll run in the target `payroll` module follows the same flow.

## Uniqueness replaces the Redis lock

```go
func (RunArgs) InsertOpts() river.InsertOpts {
    return river.InsertOpts{
        MaxAttempts: 3,
        UniqueOpts:  river.UniqueOpts{ByState: []rivertype.JobState{ /* every state except completed */ }},
    }
}
```

- A second insert while one is available, pending, running, retryable, or scheduled is skipped. The handler returns 409
  with a message such as "Proses payroll sedang berjalan".
- Leave `completed` out, so the next run can start after the first ends.
- Use `ByArgs: true` when two runs with different args may run together.
- There is no lock to release. A crash leaves the job to River, which retries it.
- A lock outside the database (an external system) still needs its own token and a compare-and-delete release.

## Worker rules

- Validate the args first (J06). Read current data from Postgres; never trust a snapshot.
- Write results in chunks (500 rows, one transaction each).
- Report the result with `river.RecordOutput(ctx, value)`. The status DTO declares its shape.
- Row-level problems are data, not job failures: collect them in the output (`warnings`, capped).
  Only infrastructure errors fail the job. A payload that no retry can fix returns `river.JobCancel`.
- Check `ctx.Err()` between chunks. On shutdown River cancels the context; keep steps short so a deploy does not wait long.
- Use `context.WithoutCancel` for the final audit write, so a cancelled run still records what it did.

## Large exports

A synchronous CSV with the 50,000-row cap covers most exports (the `export-csv` skill). An export above the cap or too
slow for a request becomes a job: write the file to object storage
(`apps/api/internal/platform/storage/`), keep the job output `{ key }`, and return a presigned download URL from the
status endpoint when `completed`. HRIS has no such export yet; design it with the user first.

## Tests

- Insert: a second run while one waits → 409.
- Status: a completed job → the output parsed; a failed job → a generic error text, not the error chain.
- The worker with a fake job: chunked writes, a bad payload cancelled, a cancelled context stops between chunks.
