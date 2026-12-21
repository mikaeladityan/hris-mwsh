# Long-Running Jobs — Runs, Large Exports, Progress

A request that would run longer than a few seconds, or that the user may start twice, becomes a
job with a status endpoint. The import pipeline has its own skill (`import-pipeline`).

## Flow

```
POST /api/app/<module>/run            (<module>:run or a dedicated key)
  → validate input; take a Redis lock when only one run may exist (SET key token EX ttl NX)
  → existing singleton job waiting/active/delayed → 409; finished → remove(), then add
  → queue.add(name, { request, actorEmail, lockToken }, { jobId, attempts, backoff, removeOnComplete: { age: 3600 } })
  → 202 { jobId, state: "queued" }
worker
  → Schema.parse(job.data); job.updateProgress(n) after each step
  → result written to Postgres in transactions per chunk (J10)
  → release the lock with compare-and-delete (only the owner token deletes it)
GET /api/app/<module>/run/:jobId
  → job missing or another user's job → 404
  → { jobId, state: queued|active|completed|failed, progress, result? , error? }
```

HRIS source: the manual activity-log clean. Files: `POST /clean` and `GET /clean/:jobId` in
`src/modules/application/activity-log/activity-log.route.ts`, and the queue and lock in
`src/queues/activity-log.queue.ts`. A payroll run in the target `payroll` module follows the same flow.

## Redis locks

```ts
const lockToken = randomUUID();
const locked = await redisClient.set(PAYROLL_RUN_LOCK_KEY, lockToken, "EX", 3600, "NX");   // pattern: target payroll run
if (!locked) throw new ConflictError("Proses payroll sedang berjalan");
try {
    /* enqueue */
} catch (error) {
    await releaseGlobalLock(lockToken);          // release on every error path
    throw error;
}
```

- Store a random token, not `"1"`, when several actors can contend, and release with a Lua
  compare-and-delete (`if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) end`).
  A plain `DEL` can delete another run's lock after a TTL expiry. HRIS example:
  `releaseCleanLock` in `src/queues/activity-log.queue.ts`.
- Release in the worker on completion and in its `failed` handler. The TTL is the last safety net.
- Keys come from validated ids or constants, never raw input.

## Processor rules

- Re-validate the payload (J06). Read current data from Postgres; never trust a snapshot.
- Write results in chunks (500 rows, one transaction each, explicit `timeout`).
- Report progress as a number (0–100) or an object (`{ synced, total, percent }`); the status DTO
  declares which.
- Set `lockDuration` above the longest step (a named constant per job), or BullMQ marks the
  job stalled and runs it again.
- Row-level problems are data, not job failures: collect them in the result (`warnings`, capped).
  Only infrastructure errors fail the job.
- `worker.close()` on shutdown waits for the active job; keep steps short so a deploy does not wait long.

## Large exports

A synchronous CSV with the 50,000-row cap covers most exports (the `export-csv`
skill). An export above the cap or too slow for a request becomes a job:
write the file to S3 (`putObject(generateKey(...))`), keep the job result `{ key }`, and return a
presigned download URL (`presignUrl`) from the status endpoint when `completed`. HRIS has no such
export yet; design it with the user first.

## Tests

- Enqueue: a second run while one is active → 409; the lock is released when the enqueue fails.
- Status: completed job → result parsed with the result schema; failed job → generic error text,
  not the stack.
- The processor function with a fake job: progress calls, chunked writes, lock release.
