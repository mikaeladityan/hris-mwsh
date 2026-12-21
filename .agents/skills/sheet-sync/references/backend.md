# Google Sheets Mirror — Backend (Go)

**Pattern (no HRIS implementation yet).** HRIS has no mirror and no Google client. The first mirror
becomes the canonical example (`implementations.md`). Files go in
`apps/api/internal/modules/<module>/` (service, jobs, row mapping, handler, routes, `queries.sql`).
The Google client goes in a new `apps/api/internal/platform/<sheets>/` package, because a module never
imports another module and a second mirror will reuse it.

Client: a small interface with `ReadRange`, `WriteRange`, `AppendRange`, `ClearRange`, and
`DeleteRow`, and one implementation on a Google service account. The interface lets a test pass a
fake, as `deps.Storage` does for storage. The library choice is open (`implementations.md`). Writes use
`USER_ENTERED` value input. The client escapes formula-like text before it writes.

## Architecture

```
CRUD service ── InsertTx(SheetSyncArgs{action, id}) in the write transaction ──► River queue "sheet_sync" (one worker)
Import job done ──── Insert(ResyncAllArgs{}) ─────────────────────────────────►        │
                                                                                       ▼
                                          worker: handle(args) | processResyncAll(job)
                                          final failure → <x>_sheet_sync_failures row
POST /sheet/resync/{slug}   POST /sheet/resync-failed   POST /sheet/resync-all   GET /sheet/resync-all/status
```

## Iron rules

1. **Column A = the business slug.** Write-once, set at create. Never the internal id, never an
   editable code. It matches the identity column of the CSV export and import.
2. **Header contract, fail fast.** The expected headers come from the import header list.
   `handle` reads the header range before every action, also before a delete (a drifted sheet can
   delete the wrong row). A mismatch returns an error with expected versus actual and the API maps it
   to 503. The job fails and the final attempt writes a failure row.
3. **Rate limit: 60 requests per minute per user.** The number comes from the Google documentation;
   no test in this repo checks it. A bulk resync is ONE job that writes chunks of 5,000 rows per
   `WriteRange` call. Never loop a per-record insert or a per-row write.
4. **Kill switch** `<X>_SHEET_SYNC_ENABLED`: the insert functions return early when off; the
   endpoints answer 503 "Sheet sync nonaktif". Tests run with it off.
5. **Insert with the write.** Insert the job with `InsertTx` in the transaction of the CRUD write
   (ADR 0034 item 4). River commits the job with the data, so no job is lost and no job exists
   for a rolled-back write (J02). The sheet itself stays best effort: a Google failure fails only the job.
6. **Formula safety:** `USER_ENTERED` turns a cell that starts with `=`, `+`, `-`, or `@` into a
   formula. The client prefixes `'` only to formula-like text; `-5` stays a number (S18).
   Do not add your own `'` prefix in `toDataRow`. Write every cell through the client.
7. **Timeouts:** every Google call runs under `context.WithTimeout` (C04).

## Job args and options

```go
type SheetSyncArgs struct {
    Action   string `json:"action" river:"unique"`   // "upsert" | "delete"
    RecordID string `json:"recordId" river:"unique"`
}

func (SheetSyncArgs) Kind() string { return jobs.KindEmployeeSheetSync }

func (SheetSyncArgs) InsertOpts() river.InsertOpts {
    return river.InsertOpts{
        Queue:       "sheet_sync",
        MaxAttempts: 3,
        UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
            rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
            rivertype.JobStateRetryable, rivertype.JobStateScheduled,
        }},
    }
}
```

- Args hold the action and the record id only (J04). Add the slug only when the record id is not unique in the sheet.
- `ResyncAllArgs` has no fields. Its unique options allow one queued or running job at a time. A
  second insert returns `UniqueSkippedAsDuplicate`, and the endpoint answers 409 `already_running`.
- The queue `sheet_sync` with `MaxWorkers: 1` serializes all sheet writes. `NewWorkerClient` in
  `apps/api/internal/platform/jobs/jobs.go` configures only the default queue today. Adding the
  queue is a `platform/jobs` change that the first mirror owns (open item).
- River retries with its own backoff. A payload that can never succeed returns `river.JobCancel`.

## Per-record `handle`

- Upsert: header check → load the record and its relations → gone → return (an obsolete job is
  not an error) → `ReadRange("A2:A")` → row with the slug found → `WriteRange("B{n}:…{n}", [dataRow])`;
  not found → `AppendRange("A:…", [[slug, ...dataRow]])`.
- Delete: header check → load the record by id **without** the soft-delete filter (a trashed row
  still has its slug) → hard-gone → return (the next resync-all cleans the sheet) → found in the
  sheet → `DeleteRow(n)`.
- After success: resolve open failure rows for that id.
- `toDataRow(record) []string` lives in `sheet_row.go`: pure, tested, one comment per column letter.

## `processResyncAll`

1. One query for all active records, ordered by code (D09). Never one query per record.
2. `WriteRange("A1:…1", [HEADERS])`: the header heals itself.
3. Build `[[slug, ...dataRow]]`, cut into chunks of 5,000, one `WriteRange` per chunk (C05).
4. After each chunk: record `synced`, `total`, and `percent`. River stores no progress for you.
   Keep it where the status route reads it (a Redis key with a TTL, or a row). The UI polls it (J10).
5. `ClearRange("A{total+2}:…")`: wipe stale rows below the data.
6. Resolve every open failure row. Return `{ synced, total, percent: 100 }` as the job output.

## Failure recovery

- A dedicated table `<x>_sheet_sync_failures` holds final failures (J10). Not a flag on the
  business row, and not the River job list (River cleans finished jobs).
- Record a failure only after the final attempt (`job.Attempt >= job.MaxAttempts`). Skip resync-all
  jobs (no record id). The write lives in a service function, so the worker stays thin (A04).
  Catch and log errors in that path.
- A successful `handle` resolves open failures for that id.
- `resyncFailed`: read open failures (limit 1000), resolve orphans (record hard-gone), insert a job
  for the rest.

## Status

Read the resync-all job with `JobGet`. Map River states to the contract enum:

| River state | Contract state |
|---|---|
| `available`, `pending`, `scheduled`, `retryable` | `queued` |
| `running` | `active` |
| `completed` | `completed` |
| `cancelled`, `discarded` | `failed` |

History: the old API used BullMQ words (`delayed`, `waiting-children`, `prioritized`, `unknown`) in this
state. They have no River meaning. Do not carry them into the contract. The shape of the status route follows
`cleanStatus` in `apps/api/internal/modules/activitylog/controller.go`.

## Endpoints

| Endpoint | Permission | Status | Notes |
|---|---|---|---|
| `POST /sheet/resync/{slug}` | write key | 202 / 404 / 503 | One record; action follows `deleted_at`; activity log |
| `POST /sheet/resync-failed` | write key | 202 / 503 | `{ enqueued, total }`; activity log |
| `POST /sheet/resync-all` | write key | 202 / 409 running / 503 off | `{ job_id, state: "queued" }`; activity log |
| `GET /sheet/resync-all/status` | read key | 200 / 404 | `{ job_id, state, synced, total, percent }` |

Register the sheet routes in the module `Register` function before any `{slug}` route. Every route has
its own `RequirePerm` (S01). Key constants come from package `rbac`
(`apps/api/internal/platform/rbac/permissions_gen.go`). Each POST writes the activity log (S02).

## Tests

Use a fake sheet client. Never call the real API (T04).

| Test | Covers |
|---|---|
| Row mapping | Column order and empty values of `toDataRow` |
| `handle` | Append vs update in place, delete of a trashed record, header mismatch fails, obsolete upsert returns |
| Resync-all | Chunk ranges, progress values, the `ClearRange` argument, failure resolve, `resyncFailed` orphans |
| Worker | Failure row only on the final attempt; resync-all skipped; success resolves |
| Routes | 202, 404, 409, 503, 401, 403 |
| CRUD hook | A CRUD write inserts the right job in its transaction; a rollback inserts none |

Run: `bun run --cwd apps/api test`.
