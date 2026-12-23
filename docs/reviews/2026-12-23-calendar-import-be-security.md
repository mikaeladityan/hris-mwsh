# Security review: calendar import (be)

Branch: `feature/calendar-import-be`. Plan: `docs/plans/2026-12-22-calendar-privacy.md` (T51 to T55, T63, delta 2026-12-23). Reviewed commits: `fa6ddcb0` (T51), `d0d91aed` (T52), `886e7c80` (T53), `290df702` (T54), `86ce885f` (T55), `a5dc458e` (contract 422 response), `2826ef8f` (422 tests), `781c8674` (T63), and this review.
Reviewer: claude:sonnet (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/calendar, apps/api/internal/platform/hrsettings, apps/api/internal/platform/jobs, apps/api/internal/app, packages/contract (the 422 response of two operations)
Skill: backend-security-review

The track adds ten routes (endpoints 19 to 28 of `api.md`), two River workers (`calendar_entry_import`, `calendar_source_csv_import`), three Settings keys, and removes the route `POST /source/csv`. It adds no permission key.

Routes reviewed: 10. Workers reviewed: 2.

## Findings

No must-fix finding and no should-fix finding. Four nits, accepted.

1. **nit, preview routes (S02)**: the two preview routes store an import run but write no activity line. The spec of endpoints 22 and 26 asks for none, and the preview changes no domain data. The run is deleted by the platform cleanup job after 30 minutes. The execute routes write the line (BR52). Disposition: accepted.
2. **nit, `routes.go` `entryImportMaxBody` (S06)**: the body limit of the entry preview is fixed at the top of the Settings range (2,048 KiB) plus framing, because a route limit cannot read Settings. The reader applies the real cap (`calendar.import.max_file_kib`) and answers 413 before any row check. Disposition: accepted.
3. **nit, `import_group.go` `recoverGroup` (BR48)**: when a retry finds a request that an earlier attempt made, the skipped rows of that group are found again by a new check, so their codes can differ from the first attempt. This affects the text of a skipped row only. No request is made twice. Disposition: accepted.
4. **nit, payload retention (S03)**: the payload of a run holds the valid rows (names of days) until the run is completed or failed, or the preview expires (30 minutes). The platform deletes it at a final state and a table CHECK enforces it. Disposition: accepted.

## Business rules without a test (L007)

None for the be track: BR40 to BR54 map to tests in `import_preview_test.go`, `import_job_test.go`, `import_execute_test.go`, `handler_import_test.go`, `source_import_preview_test.go`, `source_import_job_test.go`, `handler_source_import_test.go`, and `hrsettings_test.go`.

## Checklist coverage

### 1. Authorization (S01, S05)
- Every route chains Authenticate, RequireActive, `RequirePerm(calendar:manage)`, and the request validator. `calendar:read` alone gets 403 on all ten routes (`TestTheEntryImportRoutesAnswer401And403`, `TestTheSourceImportRoutesAnswer401And403`, `TestTheSourceExecuteAndStatusAnswer401And403`).
- The run is read with the scope of the module, the import type, and the account id of the actor. Another account, another module, another type, an unknown id, and a malformed id give 404 with one body (`TestTheEntryExecuteAndStatusKeepTheRunPrivate`, `TestEntryExecuteRefusesAnEmptyAnExpiredAndAForeignRun`, `TestSourceExecuteKeepsTheRunPrivateAndRefusesASecondAndAnExpiredRun`). A previewed run has no status (404).
- The job reads the run with the owner id of its args. The args come from the execute, which is scoped (`Enqueue` after `Get`).

### 2. Company scope and the code oracle (S05, ADR 0035, AB14)
- A company code that is unknown and one that is outside the access list give the same row issue, compared by value (`TestEntryPreviewGivesOneErrorForAnUnknownAndAForeignCompany`). The calendar, location, assignment, and flow lookups run only for companies in the access list, so a code of another company is never confirmed by a later error (`loadImportLookups`).
- The job checks the calendar again under the calendar lock and writes the request for the calendar of its payload. The payload was built in the scope of the actor.

### 3. SQL (D04, D05, D09, D12, D13)
- All SQL is in `queries.sql` (sqlc, `sqlc diff` clean). No string-built SQL. The preview runs a fixed number of batched queries for any row count (`TestEntryPreviewRunsTheSameNumberOfQueriesFor5And500Rows`).
- Each group of the entry job is one transaction with the progress update. Locks follow the order of the manual submit: the account row, the idempotency lock, the calendar lock (`TestEntryJobWaitsForTheIdempotencyLock`, `TestEntryJobsWithOverlappingCalendarsDoNotDeadlock`).
- The request key is a UUID v5 of the import id and the calendar id, stored in `calendar_requests` (`TestEntryJobResumesAtTheChunkAfterAFailure`).
- The source job uses the active-run unique index; an active worker run makes the insert fail and River retries (`TestSourceJobRetriesWhileAWorkerRunIsActive`, `TestSourceJobWaitsForTheActiveRunIndex`).

### 4. Input (S06, S19, H02, AB11, AB16)
- The reader limits come from Settings for the entry import (rows, size) and are fixed for the source import (64 KiB). A file over a cap gives 413 before any row check. The preview routes have a body limit, a path in `uploadPaths`, a multipart check (415), and the request validator (422 for an undeclared part or a reason out of range) (`TestTheEntryPreviewRefusesABadFileTheCapsAndAWrongBody`, `TestTheEntryPreviewAnswers422ForAnUndeclaredPartAndAWrongReason`).
- A cell that starts with `=`, `@`, `+`, `-`, a tab, or a carriage return is `FORMULA_CHARACTER`; the row is not in the payload (AB13; `TestEntryPreviewChecksTheRequiredCellsTheCodesAndTheFormulaGuard`, `TestTheSourcePreviewRefusesAFormulaCell`).
- Settings values have a range in the schema, and a value out of range is refused (`TestTheCalendarImportCapsHaveTheirRange`).

### 5. Data exposure (S03, E04, H04)
- Issues carry a code, a column name, and fixed params (the limits), never cell text. The activity lines hold the import id, counts, and the calendar name, no cell (`TestEntryExecuteQueuesTheRunTheJobAndTheActivityLine`, `TestEntryJobMakesOneRequestForEachCalendarAndNoEntry`). The failure code of a run is one of two fixed codes. The sample rows go only to the owner.
- No log call writes a cell. The job logs no row.

### 6. Integrity (S11, S12, S17, D03, J03, AB15)
- A second execute gives 409, and parallel executes make one job (`TestEntryExecuteASecondTimeAnswers409AndParallelCallsMakeOneJob`). The job checks every row again (date begun, live entry, inactive day type or employee type, no workflow) and skips what fails, with its code (`TestEntryJobChecksEveryRowAgainAndSkipsTheOnesThatNoLongerPass`, `TestEntryJobSkipsACompanyThatLostItsWorkflowSteps`).
- A request of the import is a manual request: the uploader is the maker, status PENDING, and no entry exists before the approval. The import adds no approval path.
- The source execute refuses a preview with an error row (422) and a running worker run (409), so a partial snapshot cannot be stored (BR54). A failure inside the transaction stores no run, day, year, or request (`TestSourceJobFailureStoresNothingAndTheLastAttemptFailsTheRun`). A retry after the commit makes no second run (`TestSourceJobRetryAfterTheCommitMakesNoSecondRun`).

### 7. Jobs (J01 to J06)
- Args hold ids only. Empty args are cancelled (`TestEntryJobCancelsEmptyArgs`, `TestSourceJobCancelsEmptyArgs`). A payload that cannot decode fails the run with `INVALID_PAYLOAD` and cancels the job. The last failed attempt fails the run with `INTERNAL`, keeps the created requests, and deletes the payload (`TestEntryJobFailsAtTheLastAttemptAndKeepsTheCreatedRequests`). Both jobs are unique by args.
- The worker run and the CSV job use one promotion function (`TestTheWorkerRunAndTheCSVJobShareOneReconcile`).

### 8. Configuration and dependencies (S04, S07, S08)
- No environment variable, secret, or Go dependency was added. The three Settings keys have seeds and a range, and are global.
- No outbound call: the import routes and jobs read the database only.

### 9. Removed surface
- `POST /source/csv` and its parser are removed from the code (`TestTheOldUploadRouteIsGone`). The spec still lists it until T65.

## Verification run in this session

- `go test -race -count=1`, each alone: `./internal/platform/hrsettings/...`, `./internal/modules/settings/...`, `./internal/app/...`, `./internal/modules/calendar/...`, `./cmd/worker/...` (exit 0)
- `go vet`, `gofmt -l` (empty), `go tool sqlc diff`, `go test ./internal/archtest/...`, `bun run --cwd apps/api typecheck`, `bun run --cwd packages/contract gate` (exit 0)

Not run here: `bun run check:security`, `bun run --cwd apps/api vulncheck`, `bun run check:audit`, `bun scripts/check-parity.ts --strict` (CI runs them; no dependency changed; the parity check lists the route `POST /source/csv` until T65 removes it from the spec).

Findings: 4 nits accepted. No must-fix and no should-fix.

Remediation: none needed. Nits 1 to 4 are recorded with their disposition above.

Re-review: pending CI. `bun run check:security` is the scan; CI runs it and the result is recorded here if it differs.

Status: PASS
