# CSV Import Platform — Flow

Status: planned ([plan](../../plans/2026-12-23-csv-import-platform.md)). Rules: [README](README.md). Endpoints of a module: [api.md](api.md) §3.

## 1. Preview, execute, status (one module import)

```mermaid
sequenceDiagram
    participant B as Browser
    participant F as BFF (file route, server functions)
    participant A as Go API (module handler)
    participant R as csvimport + importrun
    participant DB as Postgres
    participant W as River worker (cmd/worker)

    B->>F: GET template route
    F->>A: GET .../template (raw)
    A-->>B: CSV with BOM and CRLF (ServeTemplate)
    B->>F: POST /api/files/<module>-import (file)
    F->>A: POST .../preview (file only)
    A->>R: ReadUpload (limits, BOM, separator, header, rows)
    R-->>A: Table and the allowed text fields, or a FileError (400 / 413)
    A->>A: per row: CheckRow, then the module rules; batched DB checks (= ANY)
    A->>R: Store.Create (previewed, payload, preview)
    R->>DB: INSERT import_runs
    A-->>B: 201 ImportPreview
    B->>F: execute (server function, POST)
    F->>A: POST .../execute {import_id, mode}
    A->>DB: BEGIN
    A->>R: Store.Enqueue (previewed to queued)
    A->>DB: Jobs.InsertTx (unique by import_id), audit.LogTx
    A->>DB: COMMIT
    A-->>B: 202 ImportEnqueued (queued)
    loop every 1000 ms until completed or failed
        B->>F: status (server function, GET)
        F->>A: GET .../status/{import_id}
        A->>R: Store.Get (owner scope), ToStatus
        A-->>B: ImportRunStatus (state, progress)
    end
    W->>R: Store.Get, Start (queued to active)
    loop each chunk
        W->>DB: BEGIN, module writes rows [from, to), AdvanceTx, COMMIT
    end
    W->>R: Complete (result, payload null)
```

Steps and rules:

1. The preview parses the whole file in the API request. It is bounded by `MaxBytes` and `MaxRows`, so the work is short (BR2). The heavy work, the write, runs in the job (BR11).
2. The preview stores the valid rows in `import_runs.payload`. Rows with an `ERROR` issue are not stored. Execute is refused when `valid_rows` is 0 (400).
3. Execute is one transaction. The conditional update, the job insert, and the activity line commit together or not at all (J02, S02). A second execute of the same `import_id`: the state is already `queued`, so `Enqueue` returns `ErrNotPreviewed`, the module returns 409. The unique job is the second guard (J03, BR11).
4. The worker reads the run with the actor account id of the job args and decodes the payload. A refusal is a `JobCancel` (BR14).
5. `RunChunks` writes span by span (a fixed-size span, or one span per group that the module builds from the payload). A crash or a retry restarts at `chunks_done` (BR13).
6. After `completed`, the web invalidates the module list keys once per `import_id`. It does the same after `failed`, because earlier chunks are written.

## 2. State machine of a run

```mermaid
stateDiagram-v2
    [*] --> previewed: Create
    previewed --> queued: Enqueue (execute)
    previewed --> [*]: cleanup (30 min)
    queued --> active: Start (worker)
    active --> active: AdvanceTx (one chunk)
    active --> completed: Complete
    queued --> failed: Fail
    active --> failed: Fail (cancel, or last attempt)
    completed --> [*]: cleanup (7 days)
    failed --> [*]: cleanup (7 days)
```

The contract shows `queued`, `active`, `completed`, `failed`. `previewed` is internal: status gives 404 (BR12).

## 3. Failure handling

| Case | Result | Rule |
|---|---|---|
| Payload cannot decode, or args empty | `JobCancel`; run `failed`, `INVALID_PAYLOAD` | BR14 |
| Database error on a chunk | Chunk transaction rolls back; River retries (3 attempts); `chunks_done` is the resume point | BR13 |
| Last attempt fails | Run `failed`, `INTERNAL`; chunks already committed stay; the result is null | BR14 |
| Worker stops mid-run | The job stays `running` for River; River retries it after its rescue time | BR13 |
| Preview expired before execute | `Enqueue` returns `ErrExpired`; 400 `IMPORT_PREVIEW_EXPIRED`; the user uploads again | BR16 |

A module that needs all-or-nothing (the employee import) does not use `RunChunks`. It writes in one transaction by its own design.

## 4. Cleanup job

Kind `import_run_cleanup`, periodic daily at 03:30 `Asia/Jakarta` (a fixed periodic ID, like `activity_log_retention`). One run does two deletes in batches of 500: `previewed` rows past `expires_at`, and `completed` or `failed` rows with `updated_at` older than 7 days. A rerun finds nothing to delete (idempotent). The job writes no activity line: it holds no business record. The time is a proposal; it must not overlap the 03:00 activity log run [Guessing].

## 5. Cross-module calls

None. A module calls `platform/csvimport` and `platform/importrun` (A02, A08). The module never imports another module. Employee adoption: see the PRD follow-up row.

## 6. Adoption notes for a module plan

| Step | Where |
|---|---|
| Read the limits from Settings parameters, call `Limits.Check()` | module service |
| Define `Spec` and the template rows from one header list (the export uses the same list, L515) | module |
| Preview handler: `ReadUpload`, `CheckRow`, module rules, `Store.Create` | module |
| Execute handler: one transaction with `Enqueue`, `InsertTx`, `LogTx` | module |
| Worker: pattern of [api.md](api.md) §2 | module |
| Web: parts of [ui.md](ui.md), one file route, one download route, three server functions | module |
