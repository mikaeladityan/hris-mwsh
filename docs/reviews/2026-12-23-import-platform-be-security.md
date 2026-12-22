# Security review: import-platform (be)

Branch: `feature/csv-import-platform-be`. Plan: `docs/plans/2026-12-23-csv-import-platform.md` (T8 to T11). Reviewed range: `e8a31d0..HEAD` (commits `1077f87`, `d8dc548`, `ffce861`, `745e000`, and this review).
Reviewer: claude:sonnet (the worker that built the track; self-review). The CODE gate is a separate review by another model family (orchestrator O7).

Scope: apps/api/internal/platform/csvimport, apps/api/internal/platform/importrun, apps/api/internal/platform/jobs, apps/api/cmd/worker, apps/api (sqlc.yaml and the regenerated `store/models.go` files)
Skill: backend-security-review

The track adds two platform packages and one periodic job. It has no route, no handler, and no permission key (README, Actors). A module adds its own routes later and calls these packages. This review covers what the platform enforces for every adopting module.

Routes reviewed: 0 (none exist). Workers reviewed: 1 (`import_run_cleanup`).

## Findings

Two should-fix findings. Both are fixed in the commit of this review, with a test each. No must-fix finding.

1. **should-fix, `csvimport/read.go` `matchHeader` (S22, S26)**: the error detail of `IMPORT_HEADER_INVALID` named every bad header in full. A header cell can be 4,096 bytes and a file can hold 100 columns, so one request could return a detail of about 400 KB, with control characters from the file. Disposition: accepted and fixed. `shortName` cuts a name to 64 runes and drops control characters, and `joinNames` lists at most 10 names, then "and N more". Test: `TestReadHeaderDetailIsBounded`.
2. **should-fix, `importrun/store.go` `Store.Fail` (E04)**: `Fail` stored any string as `failed_code`, and `ToStatus` returns it to the client. A module that passed an error text would leak it. The table CHECK only requires a non-null code. Disposition: accepted and fixed. `Fail` stores `INVALID_PAYLOAD` or `INTERNAL` only; any other value becomes `INTERNAL`. Test: `TestFailStoresOnlyAFixedCode`.

Nits (accepted, no change):

3. **nit, `importrun/store.go` (S05)**: `Start`, `AdvanceTx`, `Complete`, and `Fail` take the run id without the owner scope. They are worker-side calls. The documented worker pattern calls `Get` with the actor account id from the job args first, and the args come from `Enqueue`, which is scoped. The two methods that serve a user (`Get`, `GetStatus`) and `Enqueue` require the scope. Disposition: accepted. Each adopting module plan must keep the `Get` call before `Start`.
4. **nit, `csvimport/upload.go` (S06, S19)**: `ReadUpload` does not set its own body limit. It reads the body as a stream and stops at `MaxBytes+1` for the file, `MaxFieldBytes+1` for a field, and it refuses an undeclared or repeated part. The route chain adds `middleware.BodyLimit` (api.md §3). Disposition: accepted. Each module plan checks that its route has `BodyLimit` and a path in `uploadPaths`.

## Business rules without a test (L007)

None. Every BR of the be track maps to a test: BR2 to BR9 (`csvimport` tests), BR10 to BR16, BR21, BR24 (`importrun` tests). BR17 to BR20, BR22, and BR23 are module or web rules, not part of this track.

## Checklist coverage

### 1. Authorization (S01, S05)
- No route, middleware, or permission key changed. The scope `{module, import type, owner account id}` is part of every user-facing query (`GetImportRun`, `GetImportRunStatus`, `EnqueueImportRun`). Tests: other owner, other module, other type, unknown id, and a malformed id all give `ErrNotFound`. The owner is the account id, never the email (`TestOwnerIsTheAccountIDNotTheEmail`). Finding 3 notes the worker-side calls.

### 2. SQL (D04, D05, D09)
- All SQL is in `importrun/queries.sql` (sqlc). No string-built SQL. `sqlc diff` is clean. No query runs in a loop.
- The cleanup deletes are batched (`LIMIT` 500 in a subquery with a fixed `ORDER BY`), and read by the `(state, updated_at)` index.
- State moves are conditional `UPDATE`s with a row-count check (D03). `AdvanceImportRun` matches only the next chunk, so a second worker or a replay writes nothing and its chunk transaction rolls back.

### 3. Input (H02, H03, S06)
- `Read` limits: file size (`io.LimitReader` of `MaxBytes+1`), 100 columns, 4,096 bytes per cell, rows against `MaxRows`. `Limits.Check` refuses values above the platform ceilings (AB6). A NUL byte or invalid UTF-8 gives 400 before parsing. An endless source stops at the limit (`TestReadStopsEndlessSource`).
- `ReadUpload` refuses an undeclared field, a repeated field, a field over 2,048 bytes, a second file, and a file part with no filename. It never creates a temporary file.
- Finding 1 bounds the header detail.

### 4. Data exposure (H04, E04, S03)
- `FileError.AppError` uses fixed English messages. `details` holds the header name (bounded) and the line number, never cell text (`TestFileErrorMessageNeverHoldsCellText`).
- The status body holds a fixed `failed_code` (finding 2) and a typed result (`ToStatus` decodes into the generated struct, so unknown fields drop out). `HandleWorkError` never stores the raw error (`TestHandleWorkErrorLastAttemptFailsWithInternal` checks the table).
- The payload is set to null at `completed` and `failed`, and a table CHECK enforces it (BR15). No log call writes cell text. The cleanup worker logs only a debug message with the error text of `RecordOutput`.

### 5. Configuration (S04, S07, S08)
- No new variable, no secret, no new Go dependency (`github.com/google/uuid` was already in `go.mod`). `vulncheck` and `check:audit` do not apply.

### 6. Jobs and integrations (J04, J06, C04)
- The only worker is the cleanup job. Its args are empty (`CleanupArgs{}`), it is unique by state, `MaxAttempts` is 3, and it checks the context before each batch. A rerun finds nothing to delete. It runs at 03:30 WIB, 30 minutes after the activity log run (`TestDailyAt0330WIB`).
- The module worker pattern is documented, not implemented here. `HandleWorkError` cancels a job with `INVALID_PAYLOAD` at once, retries other errors, and fails the run with `INTERNAL` on the last attempt. It writes the failure with a context that outlives a cancelled job. A stopped worker leaves the run active (`TestHandleWorkErrorShutdownKeepsTheRunActive`).
- No outbound call.

### 7. Organization scope (S09)
- No tenant or organization boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- No balance, money, or document path. The idempotency of execute is the conditional `Enqueue` plus the unique River job: 8 parallel `Enqueue` calls give one winner (`TestEnqueueParallelHasOneWinner`, AC11, AB3).
- Table CHECKs hold the invariants: state set, progress 0 to 100, chunk counts, no payload after a final state, a failed code only in the failed state (`TestTableChecks`).
- S18 (CSV injection): `CheckFormula` and `CheckRow` refuse a cell that starts with `=`, `@`, `+`, `-`, a tab, or a carriage return, after a Unicode trim; a number or phone column may start with a sign only for a number or phone value (AC7, AC8, AC21, AC24, AB1). The template writer is for static header and note rows only; a note row must start with `#`.
- S19 (uploads): size, text type, and field checks run before the parse. The platform stores no file.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No credential group and no served route. No outbound request. The package adds no debug route.
- S22 (resource use): the reader memory is bounded by `MaxBytes` (10 MiB ceiling). Rows are bounded by `MaxRows` (5,000 ceiling). The status poll uses `GetImportRunStatus`, which never loads the payload or the preview.

## Coverage (owasp.md)

- Idempotency: found and covered: execute is one conditional `UPDATE` (previewed to queued) plus a unique job; a second call gives `ErrNotPreviewed` (the module maps it to 409). `RunChunks` writes each span once (AC12, AC25, `TestRunChunksTwoWorkersWriteEachSpanOnce`).
- Race conditions: found and covered: parallel `Enqueue` (one winner), two workers on one run (the chunk guard), cleanup against a running job (cleanup deletes only `previewed` past expiry and finished runs).
- N+1: not found. Checked every query: one statement per call, batched deletes, no loop over rows with a query.
- A01 Access control / API1 / API5 / API7: the owner, module, and type scope in the query (finding 3 for the worker-side calls). No function-level route here.
- A02 Misconfiguration / API8: not found. No config, header, or CORS change. `ServeTemplate` sets `Cache-Control: no-store`, `Content-Type`, and a quoted `Content-Disposition`, and refuses a filename with CR, LF, or NUL.
- A03 Supply chain: not found. No new dependency.
- A04 Cryptography: n/a, except `sha256` of the payload for `payload_hash` (an integrity tag, not a secret).
- A05 Injection: not found. sqlc only; CSV formula guard; header detail without control characters (finding 1).
- A06 Insecure design / API6: found and covered: review before execute is enforced by `Enqueue` (0 valid rows refused, expired preview refused, one execute).
- A07 Authentication / API2: n/a, no credential path.
- A08 Data integrity: not found. State moves are conditional; the CHECK constraints back the service rules; `AdvanceTx` keeps a chunk and its progress in one transaction.
- A09 Logging and alerting: not found. No cell text in any log or error. The run keeps `failed_code` for the user and River keeps the error for the operator.
- A10 Exceptional conditions: found and covered: retry resumes at `chunks_done`; the last attempt fails the run; a cancelled context never fails a run early.
- API3 Object properties: not found. `ToStatus` maps typed fields only.
- API4 Resource consumption: found and covered by the limits above (finding 1 closed the last amplification).
- API9 Inventory: n/a, no route.
- API10 Third-party APIs: n/a, no outbound call.

## Abuse-case walk

No mutating endpoint exists. The platform abuse cases of the README have tests: AB1 (formula), AB2 (foreign run, `TestGetScope`), AB3 (double execute, parallel `Enqueue` and two workers), AB4 (large input), AB5 (binary file), AB6 (ceiling bypass).

## Checked, no issue
- Authorization: no route; scope in every user-facing query.
- SQL and N+1: sqlc only, no loop queries, batched cleanup.
- Fraud and integrity: conditional moves, CHECK constraints, formula guard.
- Jobs: unique cleanup job, bounded batches, fixed failure codes.

## Verification run in this session
All commands from `apps/api`, output in `/tmp/next/imppf-be/t12-*.txt`, exit 0 each:
- `go test -race -count=1 ./internal/platform/csvimport/...`
- `go test -race -count=1 ./internal/platform/importrun/...`
- `go test -race -count=1 ./internal/platform/jobs/...`
- `go test -race -count=1 ./cmd/worker/...`
- `go test -count=1 ./internal/archtest/...`
- `go vet ./...`, `gofmt -l .` (empty), `go tool golangci-lint run ./...` (0 issues), `go tool sqlc diff`

Not run here: `bun run check:security`, `bun run --cwd apps/api vulncheck`, `bun run check:audit` (the orchestrator O7 and CI run them; no dependency changed).

Findings: 2 should-fix (fixed with tests), 2 nits accepted. No must-fix.

Remediation: finding 1 fixed in `csvimport/read.go` (`shortName`, `joinNames`); finding 2 fixed in `importrun/store.go` (`Fail`). Nits 3 and 4 need a check in each adopting module plan.

Re-review: pending CI. `bun run check:security` is the scan; the orchestrator runs it at O7 and records its output here if it differs.

Status: PASS
