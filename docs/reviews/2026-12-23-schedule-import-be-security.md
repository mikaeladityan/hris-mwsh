# Security review: schedule assignment CSV import (be)

Branch: `feature/schedule-import-be`. Plan: `docs/plans/2026-12-22-schedule.md` (T44 to T48). Reviewed range: `678f61f0..HEAD` (commits `435fa6b9` T44, `d011dda3` T45, `3488b8af` T46, `1b6587fd` T47, `e4c4292f` rate limit, `67767f20` access re-check, and this review).
Reviewer: claude:sonnet (the worker that built the track; self-review, ledger row `self-review BE import`). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/schedule, apps/api/internal/platform/plannedwork, apps/api/internal/platform/jobs, apps/api/internal/app, apps/api/cmd/worker
Skill: backend-security-review
Findings: 2 should-fix (S05 and S14 access re-check at execute; S15 rate limit), both fixed; 2 nits accepted (S05 job, D09 zone read); no must-fix

Routes reviewed: 5 new (`GET /assignments/import/template`, `GET /assignments/import/config`, `POST /assignments/import/preview`, `POST /assignments/import/execute`, `GET /assignments/import/status/{import_id}`) and the 4 write routes of the same module that share the rule functions (`POST /assignments`, `/assignments/{id}/end`, `/assignments/{id}/cancel`, and the pattern routes, unchanged except `requireUnbegun`). Workers reviewed: 1 (`schedule_assignment_import`).

## Findings

One should-fix finding, fixed. Two deviations were closed earlier in the track. No must-fix finding.

1. **should-fix, `assignment_import_execute.go` `ExecuteAssignmentImport` (S05, S14)**: the preview stores the valid rows of the companies that the actor reached at that time. Execute did not read the access list again. An actor whose access to a company was removed in the preview window (30 minutes) could still queue the write for that company. Disposition: accepted and fixed in `67767f20`. Execute reads the access list, checks every company of the payload, and answers 404 (the same as an unknown run, S05) with no job and the run still `previewed`. Test, red first (`want AppError 404 "NOT_FOUND", got <nil>`): `TestAssignmentImportExecuteChecksTheCompanyAccessAgain`.
2. **closed deviation, rate limit (S15, API4)**: the preview and the execute had no rate limit, unlike the calendar import. Disposition: accepted and fixed in `e4c4292f` with `middleware.RateLimit` (20 calls in 5 minutes for each account, one namespace for each route). Test, red first (`no 429 on the preview after 30 calls`): `TestAssignmentImportPreviewAndExecuteAreRateLimited`. The status, config, and template routes take no limit, because the status poll runs every second.

Nits (accepted, no change):

3. **nit, `assignment_import_job.go` (S05)**: the job reads the run with the owner account id from its args and does not read the access list. The execute check (finding 1) covers the window, and the job runs from the queue at once. A long queue backlog widens the window by its length. Disposition: accepted. The row re-check of the job (begun, overlap) is the real guard, and the company access list is not a business rule that the job can reason about without an actor session.
4. **nit, `assignment_import_preview.go` (D09)**: `latestToday` runs one query for each company that the file names (at most the companies of the access list), not one for each row. The preview and the chunk read the live periods, the patterns, and every target kind in one query each. Disposition: accepted. The count is bounded by the number of companies, not by the file.

## Business rules without a test (L007)

None. BR40 to BR45 map to tests: BR40 (`TestAssignmentImportPreviewValidRowsWriteNothing`, `TestAssignmentImportExecuteWritesTheRows` compares an imported row with the manual row), BR41 (`TestAssignmentImportTemplate`, `TestAssignmentImportFileLimitsAndFormat`), BR42 (`TestAssignmentImportPreview*`), BR43 (`TestAssignmentImportExecuteGuards`, `TestAssignmentImportJob*`), BR44 (no roster import exists: no route), BR45 (`TestAssignmentImportLimitsFollowSettings`, `TestAssignmentImportJobClosesAndLogsEachChange`). AC86 to AC100 and AB12 to AB17 each have a named test (plan ledger rows T45, T46, T47).

## Checklist coverage

### 1. Authorization (S01, S05)
- All five routes chain Authenticate, RequireActive, `RequirePerm(schedule:manage)`, Validate (`routes.go`; the parity test reads the route table). `TestAssignmentImportRoutesRequireAuthenticationAndTheManageKey` gives 401 without a token and 403 for no key, `schedule:read`, and `schedule:roster:manage` on each route. No new permission key (Q-I3).
- The run belongs to the account id of the actor (`importrun.Scope{schedule, assignments, account id}`). Another account, an unknown id, a malformed id, and a `previewed` run on the status route all give 404 (`TestAssignmentImportExecuteGuards`, `TestAssignmentImportExecuteAndStatusOverHTTP`). The actor comes from `auth.UserFrom(ctx)`, never from the body (S10).
- The company of every row is read from the access list (`rbac.CompanyScope`). A company outside it gives the same `COMPANY_NOT_FOUND` issue as an unknown code, and the patterns and locations of such a company are never read (`TestAssignmentImportPreviewCompanyScopeAndOwner`). An employee of a company outside the list gives `TARGET_NOT_FOUND`, and one of another company inside the list gives `TARGET_COMPANY_MISMATCH` (`TestAssignmentImportPreviewTargetRules`). Finding 1 closes the execute window.

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql` (sqlc); `sqlc diff` is clean. No string-built SQL. Every lookup uses `= ANY($1)` with bound arrays; the two bulk writes use `unnest ... WITH ORDINALITY`.
- No query runs in a loop over rows. The preview runs one read for each key kind. A chunk runs one read of the live periods, one close statement, and one insert statement. The replay on `23P01` or `23503` is the exception path (one savepoint for each row, `TestAssignmentImportJobReplaysAChunkOnAnOverlap`). Finding 4 notes the per-company zone read.
- Reads are bounded by the row cap (Settings, platform ceiling 5,000 rows and 10 MiB) and the issue list keeps 200 items with the exact total.

### 3. Input (H02, H03, S06)
- The preview body is a multipart file. The platform reader refuses a non-text file, a wrong header, a cell over 4,096 bytes, more than 100 columns, and more rows than the cap before row validation (`TestAssignmentImportFileLimitsAndFormat`, HTTP: 413 and 400). The route has `BodyLimit` (platform ceiling plus framing), `requireMultipart` (415), and an entry in `uploadPaths` (`app.go`, `UploadPaths()`).
- The execute body is `{import_id}` (a GUID, `additionalProperties: false`). The status path value is a GUID.
- A cell that starts with `=`, `+`, `-`, `@`, tab, or CR is a row error (`FORMULA_CHARACTER`, AB12). No column is a number or a phone, so no sign is allowed. The row is not read any further.

### 4. Data exposure (H04, E04, S03)
- Row issues carry a code, a row number, and a column name, never cell text. The sample rows echo cells to the uploader only. The web renders them as text (AB12, fe track).
- The status shows a fixed `failed_code` (`INTERNAL` or `INVALID_PAYLOAD`); the raw error never leaves the worker (`HandleWorkError`, `TestAssignmentImportJobResumesAtTheFailedChunk`).
- The result of the status is the typed `ScheduleAssignmentImportResult`. A partial result of an active run is never shown. The payload is cleared at `completed` and `failed` (platform BR15).
- Activity lines hold the level, the dates, the row number, the import id, and counts; no cell text, no name. `describe` strips control characters.

### 5. Configuration (S04, S07, S08)
- No new variable, no secret, no new dependency (River, pgx, and uuid were in `go.mod`). `vulncheck` and `check:audit` do not apply. The two Settings keys have a value schema and a range inside the platform ceiling.

### 6. Jobs and integrations (J04, J06, C04)
- Args: `{import_id, owner_account_id}`; ids only. An empty arg is cancelled (`JobCancel`). The worker reads the run with the owner from the args; a missing run cancels the job; an unreadable payload fails the run with `INVALID_PAYLOAD`; any other error retries and, on the last attempt, fails the run with `INTERNAL`.
- The job is unique by args in the live states and is inserted with `InsertTx` in the transaction of the state move, so two parallel executes make one job (`TestAssignmentImportExecuteGuards`, `-race`). `MaxAttempts` is 3. A retry resumes at `chunks_done` and keeps the partial result (`SavePartialTx`).
- No outbound call. No Redis key except the rate limiter namespaces.

### 7. Organization scope (S09)
- No tenant or organization boundary is added. The company access list is the only scope (ADR 0035).

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- The server resolves every id, date, and company from names; the file never carries an id, an actor, a status, or a timestamp (S10). The execute carries only `import_id`.
- Repeat and race: the conditional update of the run state has one winner (D03, D12); a second execute answers 409. A job retry never writes a chunk twice (the offset commits with the chunk, `AdvanceTx` is conditional). The exclusion constraint of `schedule_assignments` is the backstop of the overlap rule for the import as for the manual create (D13); a race that appears after the re-check makes the chunk replay and skip the row (`23P01`).
- The rule functions are shared with the manual create (`assignment_rules.go`), so the import never writes a row that the manual path refuses (the begun date, the end after the start, the overlap, the target of the company).
- No update or delete path is added for a posted record: the import only creates rows and closes the open end of the previous live row, as BR3 allows (AC4). A begun start date is refused at the preview and skipped at execute (AB16).
- Activity log: one line for each assignment written or closed under the uploader, one line at execute (S02), and one summary line with the result counts (AC100). No notification is sent (AC81).
- Rate limit (S15): 20 calls in 5 minutes for each account on the preview and on the execute (finding 2).

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- The routes accept only the PASETO access token (`Guard.Authenticate`). No identity is read from a header, a path, or the body.
- No outbound request. No new public or debug route.
- Resource use: row cap and byte cap from Settings under the platform ceilings, 20 previews in 5 minutes for each account, the 60 s request timeout stays, and the write runs in a worker in chunks of 200 rows. User values reach the log only as `slog` attributes.

## Coverage (owasp.md)

- Idempotency: found and covered. The execute needs no key: the run state move and the unique job give one effect (S11 note in api.md); a retry of the job resumes at the committed chunk. `TestAssignmentImportExecuteGuards` (sequential and parallel), `TestAssignmentImportJobResumesAtTheFailedChunk`.
- Race conditions: found and covered. Two parallel executes (one winner, `-race`), a manual assignment between preview and execute (re-check and replay, AC96), a failure in chunk 3 (resume).
- N+1: not found. Checked every query of the preview and the chunk (one read for each key kind, bulk write statements). The zone read is one query for each company named in the file (finding 4).
- A01 Access control / API1 / API5 / API7: found once (finding 1, fixed). All five routes gated with 401 and 403 tests; owner scope on the run gives 404; the company scope is read at preview and at execute.
- A02 Misconfiguration / API8: not found. No new variable or header; the preview has a body limit and a media type guard.
- A03 Supply chain: n/a. No new dependency.
- A04 Cryptography: n/a. No secret, token, or hash is handled by the change.
- A05 Injection: not found. All SQL is sqlc with bound arrays; CSV formula characters are refused; no cell reaches a log or a query as text.
- A06 Insecure design / API6: not found. The preview writes nothing, the review step shows valid and invalid counts, and execute handles valid rows only (Q-I2). The rate limit covers the costly routes.
- A07 Authentication / API2: not found. The chain is the same as every other route; no credential is added.
- A08 Data integrity: not found. The exclusion constraint backs the overlap rule; the chunk offset and the rows commit in one transaction; the payload hash is stored by the platform.
- A09 Logging and alerting: not found. One activity line for each change, one at execute, one summary; no secret or cell text; 429 is logged by the limiter in production.
- A10 Exceptional conditions: not found. A bulk failure falls back to a row-by-row replay in savepoints; any other error rolls back the chunk and retries; the last attempt fails the run with a fixed code; no raw error reaches the client.
- API3 Object properties: not found. The responses are typed (`ScheduleAssignmentImportPreview`, `ScheduleAssignmentImportResult`) and the response validator of the spec runs in the HTTP tests.
- API4 Resource consumption: found and fixed (finding 2). Row cap, byte cap, rate limit, and chunked writes bound the cost of one account.
- API9 Inventory: not found. The five paths are in the spec and in the parity test; the literal `import` segment does not collide with `/assignments/{id}/end` (`TestAssignmentImportRouteSegmentAndUploadPath`).
- API10 Third-party APIs: n/a. No third-party call.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| GET /assignments/import/template | n/a | n/a | ok, 403 (S01) | n/a | n/a | n/a | n/a |
| GET /assignments/import/config | n/a | n/a | ok, 403 | n/a | n/a | n/a | n/a |
| POST /assignments/import/preview | ok, the file carries names only (S10) | ok, each call is a new previewed run, rate limited (S15) | ok, 403 | ok, company out of scope gives the unknown-code issue (S05, AB14) | n/a | n/a | ok, formula, size, rows, header, separator (AB12, AB13) |
| POST /assignments/import/execute | ok, body is `import_id` only | ok, one job, second gives 409 (AB17) | ok, 403 | ok, another account 404 (AB15); access removed 404 (finding 1) | n/a | ok, a begun date is skipped (AB16) | n/a |
| GET /assignments/import/status/{import_id} | n/a | n/a | ok, 403 | ok, another account 404 (AB15) | n/a | n/a | n/a |

Remediation: findings 1 and 2 fixed with a failing test first; nits 3 and 4 accepted without a change.
Re-review: after both fixes, `go test -race -count=1 ./internal/modules/schedule/` (0, the whole package, alone), `bun run --cwd apps/api lint` (0), `check:arch` (0), `sqlc:diff` (0), and `bun run check:security -- --base 678f61f0 --head HEAD` (0): `security-quality: PASS (24 changed files, 1 security scope(s))`. The scan from the merge base with `origin/staging` (`c5337ded`) also counts the web files of the contract lock T43 and asks for `frontend-security-review` evidence; that evidence belongs to the fe track (T53) and is not part of this file.
Status: PASS
