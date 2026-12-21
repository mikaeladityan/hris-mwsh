# Import, Export, and Job Verification

Use this playbook only when the scope touches a River job, the worker, a file import or export,
or a progress or status endpoint.

HRIS has two River jobs today: `activity_log_cleanup` and `refresh_token_cleanup`
(`apps/api/internal/platform/jobs/jobs.go`). It has no file import and no file export yet. The
import and export sections below are a **Pattern (no HRIS implementation yet)**. Do not look for
a reference implementation.

## River jobs (implemented)

Test a job in the Go test of its module, with the real Postgres of `dbtest`
(`apps/api/internal/modules/auth/jobs_test.go` is the model). Check each item:

1. The schedule of a periodic job (next run time, with its time zone).
2. The retry limit and the backoff of the job kind.
3. The strict payload: a payload with unknown data is cancelled, not retried.
4. The worker result: rows past retention are deleted, rows inside retention stay.
5. The failure path: a delete error returns to River, so River retries.
6. A unique job: a second insert while the first job is waiting makes no second job, and a
   finished job does not block the next insert.
7. A job that must commit with its data: insert it with `InsertTx` in the same transaction.
   Test a rollback: no job row stays.
8. A new job kind has a name constant in `platform/jobs`. `TestKindNamesAreStableAndDistinct`
   covers it. Never rename a kind: the name is stored in the `river_job` table.

River keeps its queue in Postgres, so a job test needs no Redis queue and no queue-name prefix.
`cmd/migrate` creates the River tables after the goose files. Run `test:setup` before the tests.

Record the job kind, the job id, the attempt count, the result, and the cleanup. Do not store an
access token or a refresh token in the repository or in a log.

## Import lifecycle (Pattern)

Verify this order with one small fixture and one limit fixture:

1. `POST /import/preview`: parse the header, valid rows, invalid rows, and the cache metadata
   and TTL.
2. `GET /import/preview/{id}`: return the preview, or 404 when the cache is gone.
3. `POST /import/execute`: insert a River job in a unique form; a second execute for the same
   import returns 409; a missing or invalid cache returns 400; the status is 202.
4. `GET /import/status/{id}`: the state (queued, running, completed, failed) and the progress
   from 0 to 100; an unknown job returns 404.
5. Worker: chunked bulk upsert, retry with backoff, progress update, and a clean state after an
   error.

Test: preview happy path and invalid rows, execute without a cache, a duplicate execute, a
status that is not found, and an upload above the row limit (413 when the contract sets it).
The job runs in `cmd/worker`, never in the HTTP process. Redis may hold the preview cache; the
BFF uploads the file through a server route (ADR 0033 §10).

## Export CSV (Pattern)

- The default format is CSV, not XLSX.
- The export header equals the import schema keys exactly.
- Verify the UTF-8 BOM, CRLF, RFC 4180 escaping, enum tokens, and the row cap before rendering
  (`export-csv`).
- A scope with an import pair needs a round trip: export, parse the CSV, and check each row
  against the spec schema.
- A sync response is 200 with `text/csv; charset=utf-8`. An async export is 202 with a separate
  download endpoint.

## Dependency and recovery checks

Use the real Postgres and Redis of `dbtest`. Do not mock the database and do not replace
Redis. Use a fake only for one call that must fail (a clock, the object storage). Run two
execute requests in parallel and check that one job exists. Repeat a worker failure and check
that the retry runs. A test that checks a real dependency end to end is an integration test:
label it so, and do not use it in place of the unit coverage of the unique job.
