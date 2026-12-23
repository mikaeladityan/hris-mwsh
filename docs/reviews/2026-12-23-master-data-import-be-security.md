# Security review: master-data-import (be)

Branch: `feature/master-data-import-be`. Plan: `docs/plans/2026-12-23-master-data-import.md` (tasks T7 to T15). Reviewed range: `b13fd01c..HEAD` (the fork SHA of the track to the last commit of T16).
Reviewer: claude:sonnet (the worker that built the change; self-review of the `be` track, position BE). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/settings, apps/api/internal/modules/organization, apps/api/internal/modules/rbac, apps/api/internal/platform/importrun, apps/api/internal/platform/hrsettings, apps/api/internal/platform/jobs, apps/api/internal/app, apps/api/cmd/worker
Skill: backend-security-review

The track adds 16 routes (settings 4, organization 4, rbac 8), three River job kinds, one Settings parameter (`master_data.import.max_rows`), and shared parts in `platform/importrun` (`RunJob`, `SavePartialTx`, `EnqueueError`, `IssuesOf`). It adds no migration and no permission key.

Routes reviewed: 16 of 16. Workers reviewed: 3 of 3 (`ImportWorker` in settings, `ContractTypeImportWorker`, rbac `ImportWorker`). Abuse-case walk: below.

## What the track exposes

1. `GET .../template`, `POST .../preview`, `POST .../execute`, `GET .../status/{import_id}` for the seven Data Master lists, the contract types, the divisions, and the positions.
2. Preview parses an upload in the request, bounded by the body limit (5 MiB plus framing) and the row cap. Execute only inserts a River job. All master data writes run in the worker.

## Findings

No must-fix finding. One should-fix finding, fixed with a test. Four nits, accepted.

1. **should-fix, fixed, `settings/import_write.go` (S05, AB14)**: the job resolved the company of a location row with the all-companies scope, because the job args carried no scope. An actor who lost access to a company between the review and the job (a window of minutes, the preview lives 30 minutes) could still get locations written for that company. Fix: `ExecuteImport` records only the all-companies flag in the args (`ImportArgs.ScopeAll`, a boolean, J04), and the job reads the access list again with `scopeOf` at its start; the location chunk passes that scope to `ImportCompaniesByCodes`. The row of a revoked company is `failed` with `REFERENCE_NOT_FOUND`, the same code as an unknown company. Test: `TestImportJobHonoursACompanyAccessRevokedAfterTheReview` (RED first: created 2, then GREEN).
2. **nit, `settings/import_job.go` (S05)**: the all-companies flag is taken at execute and not read again by the job. An actor who loses `company:access:all` between the execute and the job (seconds to minutes) still finishes that run. The run was authorised at execute, and the manual form has the same window between its checks and its commit. Disposition: accepted.
3. **nit, the preview routes (S07, A04)**: no per-account rate limit on the preview, and no cap on the number of `previewed` runs of one account. Each preview stores at most the row cap of valid rows (5,000 rows, one JSON payload) for 30 minutes, then the daily cleanup job deletes it. The routes need a manage key (and `company:access:all` for companies, divisions, positions). The other upload routes of the API have no limiter either. Disposition: accepted; a limiter is a platform task for all imports.
4. **nit, `rbac/import_division.go`, `import_position.go` (D09)**: one insert per row in the chunk transaction. It is bounded (500 rows per chunk, one tree read per chunk) and holds the manual-write lock for one transaction. The reason is in `docs/modules/rbac/data.md` → Import write. Disposition: accepted.
5. **nit, `platform/importrun` (S07)**: `Get` for the worker needs the owner account id, so the job args hold `actor_id`. It is an id, not a secret, and the run is read with the owner scope. Disposition: accepted.

## Checklist coverage

### 1. Authorization (S01, S05, S14)
- Every route chains Authenticate → RequireActive → RequirePerm → Validate. The settings routes use `master-data:manage`; the three companies routes of settings check `company:access:all` in the service (`requireImportAccess`); the rbac routes add `RequirePerm(company:access:all)` after the manage key of their list. Organization routes use `master-data:manage`.
- Tests: `TestImportRoutesAnswer401And403` (all four routes of all seven lists, and the companies routes with the manage key alone), `TestContractTypeImportRoutesAnswer401And403`, `TestStructureImportRoutesAnswer401And403` (a division key does not open the position routes and the reverse; each manage key without `company:access:all` gets 403 on all eight routes).
- Owner scope: a run is read by `module`, `import_type`, and the owner account id together (`importrun.Store.Get` and `GetStatus`). A foreign, unknown, or other-list `import_id` answers 404 on execute and status. A `previewed` run is 404 on status. Tests: AC75, AC84, `TestImportStatusIsVisibleOnlyToTheUploader`, the foreign-status cases of organization and rbac.
- Company scope of a location row: preview and job both resolve the company with the access list of the actor; a foreign company gives the same row error as an unknown code (AC68, finding 1).
- IDOR on a reference: the payload holds codes and names, never ids, and the worker resolves them again for each chunk.
- Mass assignment: the header is a fixed list per list (`csvimport.Spec` without `AllowUnknown`); a header such as `active`, `id`, or `company_id` answers 400 (AC76). No column holds `active`, a key change, `rank`, `slug`, or `is_system`.

### 2. SQL (D03, D04, D05, D09)
- Only sqlc queries (`queries.sql`); no string-built SQL. Arrays are bound parameters (`= ANY`, `unnest`).
- Reads are batched (one query for each kind of reference or key). Writes are one statement for each table and chunk, except divisions and positions (nit 4).
- A key race is safe: `ON CONFLICT DO NOTHING` (`DO UPDATE` is never used; updates are separate statements limited to the update columns). A key that another writer made counts as `skipped` (`TestImportCountsAKeyOfAnotherWriterAsSkipped`).
- The category freeze of a used contract type: the job locks the existing types with `FOR UPDATE` in the chunk transaction and checks the use before the update (`TestContractTypeImportFailsARowWhoseTypeBecameUsedBeforeTheJob`).
- The platform `Fail` clears `result` and `payload`; `SavePartialTx` matches an active run only.

### 3. Input (H02, H03, S06, S19)
- Upload: the body is capped by `BodyLimit` (file limit plus framing) on the preview route, and the path is an exact literal in `uploadPaths` (`TestUploadPathsHoldTheTenImportPreviewPaths`). `csvimport.ReadUpload` streams the file, refuses a second file, an unknown field, and a file over 5 MiB (413), and a file over the row cap (413 `IMPORT_ROW_LIMIT`, no run).
- CSV injection (BR56): `csvimport.CheckRow` runs on every row of every list; a cell that starts with `=`, `@`, `+`, `-`, a tab, or CR is a row error (AC82 and the organization and rbac cases).
- Names: length and character rules are the rules of the manual forms (code pattern, time zone shape and IANA check, name length, a letter or digit for divisions and positions).
- `mode` is `skip` or `update` (422 otherwise); the contract validator checks the `{list}` enum (422).

### 4. Data exposure (H04, E04, S03)
- A row issue holds the line, the column, a fixed code, and params with numbers only. It never holds a cell value (platform BR26). The failed-row issues of the result follow the same rule.
- The activity lines (two for each import) hold the list, the mode, and counts, never a cell value (AC80, `TestContractTypeImportWritesTwoActivityLinesWithoutCellValues`).
- The run fails with a fixed code (`INVALID_PAYLOAD` or `INTERNAL`); the raw error is logged and never returned. A status shows the result only for a `completed` run, never the partial counters.
- The log call of the 500 path of `ExecuteImport` writes the error text (`insert import job: ...`) to the server log, not to the response.

### 5. Integrity and concurrency (D03, D14, J03 to J06)
- `Enqueue`, `InsertTx`, and the activity line commit in one transaction. A forced job-insert error gives 500, leaves the run `previewed`, makes no job and no activity line, and the same id then executes with 202 (AC86). A second execute is 409 and one job exists (AC74); the job is unique by its args and the state check is the first guard.
- The job resumes at the next chunk and writes no chunk twice (`TestRunJobResumesWithThePartialResult`, `TestImportRetryResumesAtTheNextChunk`). A run that is gone or final cancels the job and writes nothing. The last failed attempt gives `failed` with `INTERNAL`, an empty result, and the chunks done stay (AC87).
- Locks: a chunk of divisions or positions takes `lockDivisionTree` or `lockPositionOrder` for one transaction, the lock of the manual write; the tests hold the lock and see the job wait (`TestDivisionImportChunkWaitsForTheDivisionTreeLock`, `TestPositionImportChunkWaitsForThePositionOrderLock`). Settings and organization writes rely on the unique indexes and row locks that the manual write relies on.
- Measurement (T15): 1,000 location rows, two chunks.

### 6. Configuration and secrets (S04, S07, S08)
- No new environment variable, no secret, no outbound call. `master_data.import.max_rows` is a Settings parameter (global, integer 1 to 5,000, seed 1,000, not sensitive); the code holds no default and a missing value is a 500 of the deployment, not a silent limit.

### 7. Jobs (J01 to J06)
- Three kinds in `platform/jobs`, three workers registered in `cmd/worker` (`TestWorker...` of `cmd/worker` stays green). Args hold ids, the actor, and one boolean (J04). `HandleWorkError` cancels an invalid payload at once and fails the run with a fixed code on the last attempt.

## Abuse-case walk

- AB13 (mass assignment): header `active` or an unknown header gives 400 (AC76, organization and rbac header cases).
- AB14 (cross-company import): the same row error as an unknown code at the preview and at the job; nothing is written (AC68, finding 1).
- AB15 (company admin imports companies): 403 on the four routes of the companies list (AC77, AC88).
- AB (category switch of a used type): a preview error, and a job-time `failed` row (AC47 both parts).
- AB (formula cell): row error on every list (AC82).
- AB (foreign run): 404 on execute and status (AC75, AC84).
- AB (double execute, parallel execute): 409; one job (AC74).
- AB (oversized file or too many rows): 413 before any row check, no run (AC64).

## Verification run in this session

All commands from `apps/api`, output in `/tmp/next/master-data-import-be/`, exit 0 each (each package run alone):
- `go test -race -count=1 ./internal/platform/importrun/`
- `go test -race -count=1 ./internal/modules/settings/` (full package, 299 s), and `-run ImportLoad` (T15)
- `go test -race -count=1 ./internal/modules/organization/` (full package)
- `go test -race -count=1 ./internal/modules/rbac/` (full package)
- `go test -race -count=1 ./internal/app/`, `go test -race -count=1 ./cmd/worker/`, `go test -race -count=1 ./internal/platform/hrsettings/`, `go test -race -count=1 ./internal/platform/jobs/`
- `go test -count=1 ./internal/archtest/`
- `go vet ./...`, `gofmt -l .` (empty)

T15, exact command: `go test -race -count=1 -v -run ImportLoad ./internal/modules/settings/` from `apps/api`. Numbers (race detector on, local Postgres): chunk 1 of 500 rows committed after 67 ms, chunk 2 after at most 14 ms more, the whole job of 1,000 rows took 81 ms in total. The limits of the plan are 10 s for the job and 2 s for a chunk; the seed of `master_data.import.max_rows` stays at 1,000.

Not run here (CI, plan N12): `bun run check:security`, `bun run --cwd apps/api gate` (golangci-lint, `sqlc diff`), `bun scripts/check-parity.ts --strict`, `bun run --cwd apps/api vulncheck`, `bun run check:audit`. No dependency changed.

Findings: 1 should-fix (fixed with a test), 4 nits accepted. No must-fix.

Remediation: finding 1 fixed in `settings/import_execute.go`, `settings/import_job.go`, `settings/import_write.go` (`ImportArgs.ScopeAll`, the job scope), with `TestImportJobHonoursACompanyAccessRevokedAfterTheReview`. Nits 2 to 5 need no code change; nit 3 is a candidate for a platform limiter task.

Re-review: pending CI. `bun run check:security` is the scan; the orchestrator runs it and records its output here if it differs.

Status: PASS
