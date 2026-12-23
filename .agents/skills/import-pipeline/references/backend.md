# Import Pipeline — Backend (Go)

**Pattern (no HRIS implementation yet).** Rules: J01–J07, J10, S01, S02, S05, S06, S19, D03, D09,
H01, H05, E01, E04, C01, C05. Playbook: `docs/testing/import-export-queue.md`.

The real primitives to copy are in `reference-implementations.md`. The job shape comes from
`apps/api/internal/modules/activitylog/` (`jobs.go`, `controller.go`).

## Folder structure

```
apps/api/internal/modules/<module>/
├─ routes.go           # the four import routes, with the permission and the body limit
├─ import_preview.go   # upload, parse, validate, cache: preview, getPreview
├─ import_execute.go   # execute (InsertTx, unique job), getStatus
├─ import_job.go       # ImportArgs, InsertOpts, worker, RegisterJobs
├─ queries.sql         # bulk upsert statements; sqlc writes store/
└─ import_test.go
```

An import with its own job and cache may become the sub-package `modules/<module>/importer/` (rule A01,
ADR 0038). It imports only the module `core/` and `store/`, never the module root, and the module
`routes.go` mounts its routes. The archtest rules `subpackage-imports-core-and-store-only` and
`subpackage-is-private-to-module` check this. Give its DB tests their own `dbtest` slot.

A module never imports another module. Shared parse helpers live in `apps/api/internal/platform/`
(A08, `AGENTS.md` → Coding guidelines 3): the planned `csvimport` and `importrun` packages
(`docs/modules/import-platform/api.md`). Use them in place of the steps "Preview" 1 to 5 and the
cache and status parts below. Keep the module row rules, the bulk upsert, and the worker.

Global wiring (single-writer files, flow §6.3; the `be` task owns them):
- Job kind constant in `apps/api/internal/platform/jobs/jobs.go`, for example `KindEmployeeImport`.
  Never rename a kind: River stores it in `river_job`.
- `RegisterJobs` call in `apps/api/cmd/worker/jobs.go` (`buildJobs`).
- The upload path in `uploadPaths` in `apps/api/internal/app/app.go`, when the file is over 1 MiB.
- The module `Register` call in `apps/api/internal/app/app.go`.

## Endpoints

| Endpoint | Permission | Action | Status |
|---|---|---|---|
| `POST /import/preview` | import key (or module write) | Upload → parse → validate → cache → `import_id` | 201 / 400 / 413 |
| `GET /import/preview/{import_id}` | same key | Cached preview, owner only | 200 / 404 |
| `POST /import/execute` | same key | Check cache → insert job | 202 / 400 / 404 / 409 |
| `GET /import/status/{import_id}` | same key | Job state, progress, result, owner only | 200 / 404 |

Use one permission key on all four routes. A user who can execute must also read the status.
Chain per route: `Authenticate` → `RequireActive` → `RequirePerm` → `Validate` (S01). The preview
route adds `middleware.BodyLimit` before the handler. Permission keys come from the generated
`apps/api/internal/platform/rbac/permissions_gen.go`.

## Preview (API process)

1. Check the body limit and the multipart form. Read one `file` field. Check the declared type
   against a CSV allowlist and the size (10 MiB) before you parse (S06, S19). Pattern: `file-upload` → `references/backend.md`.
2. Strip a UTF-8 BOM. Read with `encoding/csv`. Map a parser error to `httpx.BadRequest("Format CSV tidak valid", "")`.
3. Check headers: a duplicate header → 400; a missing required header → 400 with its name.
4. Check the row cap before row validation → 413 (`httpx.PayloadTooLarge`).
5. Per row: validate each cell. Put issue messages into `row.errors` (or `row.warnings`).
   Never fail the whole request for a bad row. Take `row_number` from the parser position
   (`csv.Reader.FieldPos`), never from the index of filtered records. The header is row 1 (L405).
6. In-file duplicates: one `map` pass. DB checks: one query per key type with `= ANY($1)`
   (D09). Never a query per row.
7. `import_id := uuid.NewString()`. Save the snapshot in the cache with the owner key and a TTL of 300 s.
   `get` returns not found for another owner (S05).
8. Return the preview. The handler returns `httpx.WriteSuccess(w, http.StatusCreated, preview)`.

**Cache store (open decision, not in ADR 0031–0034).** Redis stays in the stack for the rate limit,
the act-as keys, and the BFF session (ADR 0034 item 5). A preview snapshot with a short TTL fits
Redis. A snapshot that must survive a restart or that is large fits a Postgres staging table.
Record the choice in the plan (`plan-rows.md` N2). Key shape for Redis: `hris:import:<module>:<import_id>`
with the owner email inside the value. Compress a large snapshot before you store it. A `payload_hash`
(sha256 of the rows) lets execute and the worker detect a changed snapshot.

## Execute (unique job)

River replaces the Redis `SET NX` lock (ADR 0034 item 5). Insert the job and the audit row in one
transaction, as `activitylog` does for its manual clean:

```go
type ImportArgs struct {
    ImportID    string `json:"importId" river:"unique"` // one job per import
    Mode        string `json:"mode"`
    ActorEmail  string `json:"actorEmail"`
    PayloadHash string `json:"payloadHash"`
}

func (ImportArgs) Kind() string { return jobs.KindEmployeeImport }

func (ImportArgs) InsertOpts() river.InsertOpts {
    return river.InsertOpts{
        MaxAttempts: 3,
        UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
            rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
            rivertype.JobStateRetryable, rivertype.JobStateScheduled, rivertype.JobStateCompleted,
        }},
    }
}

err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
    res, err := deps.Jobs.InsertTx(ctx, tx, args, nil)
    if err != nil { return err }
    if res.UniqueSkippedAsDuplicate { /* same mode: return the retained job; other mode: 409 */ }
    return audit.LogTx(ctx, tx, activity.Create, "Enqueued employee import "+args.ImportID)
})
```

- `ByArgs` with the `river:"unique"` tag on `ImportID` makes a double click insert one job (J03).
  Another mode on the same `import_id` is a duplicate too. Compare the mode of the existing job
  (`res.Job.EncodedArgs`) and return 409 when it differs.
- Check the cache first: no snapshot → 404; `valid == 0` → 400 "Tidak ada baris valid untuk diimpor".
- `deps.Jobs` is the insert-only client (`apps/api/internal/platform/jobs/jobs.go`). The API never runs a job (J01).
- Return 202 with `{ import_id, state: "queued" }`.
- Never insert a job before the data it needs is committed (J02). `InsertTx` commits the job with its audit row.

## Job and worker

```go
type importWorker struct {
    river.WorkerDefaults[ImportArgs]
    svc *service
}

func (w *importWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
    args := job.Args
    if args.ImportID == "" || args.ActorEmail == "" { return river.JobCancel(errors.New("refused import payload")) }
    // read the snapshot with the owner → chunk → write → record progress → return
}
```

- A payload that can never succeed returns `river.JobCancel(err)`. River retries any other error with its backoff (J05).
- Args hold `import_id`, mode, actor email, and `payload_hash` (J04). No rows, no file content, no secrets.
- The worker reads the snapshot with the actor email. A missing snapshot is a cancel, not a retry.
- Register the worker with `river.AddWorker(workers, w)` in `RegisterJobs`. `cmd/worker` runs it (J01).
- The default queue runs 10 jobs at once (`platform/jobs`). Bound any parallel work inside a job (C05).
- Resume: write the partial result per chunk. A retry skips the finished chunks.
- Cleanup: remove the preview snapshot after `completed` and after the final failure.
- After the import, insert one sheet resync-all job when the module mirrors to Google Sheets
  (`sheet-sync`). Never one job per row.

## Bulk upsert

- One `INSERT … ON CONFLICT (<unique>) DO UPDATE` per chunk of 500. Pass each column as an array
  and read it with `unnest` in `queries.sql`. sqlc writes the typed call. Never a loop of single upserts (D09).
- One `db.InTx` per chunk (D03).
- Generate missing codes per prefix group: one query per prefix, not per row.
- `mode = "skip"` keeps existing rows. `mode = "update"` updates them and restores soft-deleted rows.

## Status

- Read the job with `deps.Jobs.JobGet(ctx, id)`. `river.ErrNotFound`, a kind that differs, or an
  actor that differs from the requester → `httpx.NotFound` (S05).
- River gives the job ID, not your `import_id`. Keep the mapping: store the job ID next to the
  snapshot, or in a result table row keyed by `import_id`.
- Map River states to the four contract values:

| River state | Contract state |
|---|---|
| `available`, `pending`, `scheduled`, `retryable` | `queued` |
| `running` | `active` |
| `completed` | `completed` |
| `cancelled`, `discarded` | `failed` |

- `completed` → read `row.Output()` into the result struct; progress 100.
- `failed` → a fixed Indonesian `failed_reason` (E04), never the raw River error.
- River stores no percent for you. Record progress and the result where the status route can read
  them (J10): a Redis key with a TTL, or a Postgres result table. See "Known gap" below.

## Handler and activity log

`executeHandler` decodes the body, calls the service, writes the activity log (S02), and returns
`httpx.WriteSuccess(w, http.StatusAccepted, data)`. `previewHandler` writes only the cache, so no
log is required. A preview log is also accepted. The log line holds metadata only: module, mode, `import_id`.

## Known gap (J10)

River keeps a finished job for a short retention window. When users need the result later, add a
result table in the `contract` task and say so in the plan. Until then, status returns 404 after the retention window.
