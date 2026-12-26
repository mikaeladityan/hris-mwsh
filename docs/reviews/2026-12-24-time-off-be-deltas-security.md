# Security review: time off, track be-deltas (T30)

Branch: `feature/time-off-be-deltas`. Plan: `docs/plans/2026-12-24-time-off.md` (T30). Reviewed diff: `git diff 7c20a275..HEAD`, without the merge of `feature/time-off` (`5a819791`). Check base: `7c20a275` (the be-platform merge).
Commits reviewed: T23 `d3f157f6` (with the lock fix `4df41a84`), T24 `e2e90f9a`, T25 `a5b3fc85`, amendment A4 `568cdd72` and `b7705d23`, T81 `7affea7a`, T26 `b9a6a6f8`, T27 `f59031f2`, T28 `a1458d9c`, T29 `eb8ae5c0`, and the job kind move `6f65e39e`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api (internal/modules/{settings,schedule,attendance}, internal/platform/{settings,jobs}, migration 00049, generated store/ files), packages/contract and packages/shared (amendment A4, one enum member), docs
Skill: backend-security-review
Findings: no high and no medium finding. 5 low findings, all accepted with an owner: L1 (the attendance default time off reader answers "no claim" until T66 binds the real reader; owner T66 and T70), L2 (the status job reads the claims once for a run, outside the record transaction; the rejudge job corrects a late change), L3 (the roster board shows the leave type name of an employee to every reader of the board; the contract fixes this field), L4 (`DayChangeApplier` trusts its caller for the maker rule and the permission; owner T50 to T52 in `permohonan`), L5 (the board reads one time off batch of employees times days; bounded by the board itself). Details are below.
Remediation: none needed in this track. L1 to L4 move to the tasks that bind or call the port. L2 and L5 need no change.
Re-review: see the last `Re-review:` entry of this file (CODE review r1 fixes, scan on commit `a5ae8eab`: `security-quality: PASS (94 changed files, 1 security scope(s))`).
Status: PASS

## Entry points reviewed: 0 new routes

The track adds no route, no handler, no permission key, no dependency, and no environment variable. No `routes.go` and no `go.mod`, `package.json`, or `config.go` is in the diff. One handler line changes: `createWorkflowVersion` in `settings/handler_change.go` now passes the optional `approver_kind` to the service (amendment A3). Its route chain does not change.

The routes of the three touched modules keep the chains of their `routes.go`: Authenticate, RequireActive, RequirePerm, Validate (S01). The scanner `check:security` (BSEC001) checks them again on this diff. Surface that this track adds:

- `settings`: 17 time off catalog keys, the `leave_type` scope level, the `ATASAN` step kind, the percent pair check, the managed list kind (409), and the reference list writes through `platform/referencelist`.
- `schedule`: `DayChangeApplier` (a port, bound later by `internal/app`), the roster board time off cells, and the `EMPLOYEE_ON_TIME_OFF` WARN.
- `attendance`: the `EXCUSED` day status, `EffectivePunchReader`, `RejudgeScheduler` and the rejudge job, and the overtime window list for a day off.
- `platform/jobs`: the job kind `attendance_rejudge` (J07).
- migration 00049: the enum member `EMPLOYEE_ON_TIME_OFF`.

## Point checks (backend-security-review)

1. **Settings workflow steps (S01, S05, S14).** `checkApprover` refuses a `PERMISSION` step without a key, a key outside the list of the process, an `ATASAN` step with a key, and an `ATASAN` step in a process with `allows_atasan = false`. An unknown kind is refused. The change approval process is `ProcessChangeApproval`, and no seeded process allows `ATASAN` (migration 00042 default `false`). So a settings change never gets a step with an empty permission, and `holdsStep` never reads a null key. `workflow_step_kind_test.go` and `workflow_step_kind_db_test.go` cover each branch. Result: pass.
2. **Scope level `leave_type` (S05, D04).** `resolveTarget` reads the item of kind `leave_type` and refuses an inactive item. A leave type is not bound to a company, as `employee_type` is not. A change with no company needs `company:access:all` to be held (`holdsStep`, companyID empty), so the new level fails closed. The history and list queries show `leave_type` rows next to the other company-free levels. All values are bound (`sqlc.arg`, `sqlc.narg`). Result: pass. See observation O2.
3. **Percent pair check (D12, D14, S13).** Every write of the two keys takes the advisory lock `7_312_002` (`lockPair`) before the write and runs `checkPair` after it in the same transaction, so a refusal rolls the write back. The namespace is in the lock registry (the commit `4df41a84` moved it). The lock key is a constant. The check reads live global versions only. Result: pass. `threshold_pair_test` tests the pure rule and `catalog_test.go` the paths.
4. **Reference list writes and managed kinds (T81, D03, S02).** `requireWritableKind` answers 404 for an unknown kind and 409 `MANAGED_BY_MODULE` for a managed kind, on create, update, and delete. The writes go through `platform/referencelist` inside the same transaction (code, name, and sort order are checked there). A duplicate code maps to 409 with no aborted transaction. The create path keeps its idempotency record (`req.finish`, S11). The handler still writes the activity log after the service call (S02). Result: pass.
5. **Day change applier (S10, S11, D12, D14).** `Apply` validates the input against the table CHECK (`dayChangeHours`), takes the employee lock first (`LockEmployeeExclusive`), and returns the first row for the same (request, date) without a second write, also for a cancelled row (the unique key has no `cancelled_at` condition). It refuses a past date, a roster entry, a live exception, and an existing attendance (422). A unique violation maps to 409. Every statement binds its values. The activity line holds ids and the validated kind only, never the reason or any free text (L139). `Remove` cancels by id with `cancelled_at IS NULL` in the `UPDATE`, so a replay changes nothing and writes no second line. Result: pass. See L4.
6. **Roster board and WARN (D09, H04).** `boardTimeOff` and `timeOffFindings` read the claims in one batch call each. The WARN never blocks a save. An unwired port hides the hint and decides nothing. Result: pass, with L3 and L5.
7. **Daily judgment (S13, D12).** `combineClaims` counts only a claim with `ExcusesAttendance`. A half day cuts the planned window. The rebuild still takes the record row lock (`LockRecordForRebuild`) and writes in the record transaction. `SetRecordLateEarly` runs only when the minutes change. The new anomaly kind `PUNCH_ON_EXCUSED_DAY` is in the list of removable kinds, so it clears when the claim goes. An absence set by hand stays (BR20). Result: pass, with L1 and L2.
8. **Rejudge job (J01 to J06, J07).** The args hold employee ids and local dates only (J04). `parse` checks the payload before the first write and a bad payload cancels the job (J06). The job is not unique on purpose: a repeat judgment changes nothing (J03). `RejudgeScheduler.Schedule` refuses a pool (it must be the caller transaction) and inserts with `InsertTx`, so the job exists only when the approval commits (J02). Batches are chunked at `jobBatchSize`. The kind constant now sits in `platform/jobs` (J07). Result: pass.
9. **Effective punch reader (D09, S22).** One statement reads the batch (`unnest` join, one day either side). The caller keeps the pairs it asked for. It takes no lock and writes nothing. The result is bounded by the number of pairs. Result: pass.
10. **Overtime windows for a day off (S05).** `overtimeWindows` joins the new reader (a nil reader answers none) with the old single order port. A day off with no window stays closed, so the default fails closed. Two windows make two occurrences. Result: pass.
11. **Migration 00049 (L214).** The migration rebuilds the enum with the thirteenth member and the CHECK of the one column. Up keeps every old row valid. Down deletes the rows of the new code first. It is the only schema path. Result: pass.
12. **Generated files.** The `store/` files come from `sqlc generate`; `models.go` grows by one line in each copy (the leave type column). `api.gen.go` changes by the A4 enum member and generator output order. No hand edit is visible. `go tool sqlc diff` and the parity check run in CI. Result: pass (CI proves it).
13. **No secrets, no outbound call, no unsafe log.** The new files add no HTTP client, no file access, no config, and no log call with a user value. The only new `fmt.Sprintf` calls build activity text from ids and counts (day change), a validation message from a date (pair check), and a JSON schema from integer constants (catalog). None builds SQL (BSEC003). Result: pass.

## Backend checklist (backend-security-review)

### 0. Business rules
The rules of this track are in `docs/modules/{settings,attendance,schedule}/delta-time-off.md`. Each has a test: settings (`catalog_test.go`, `leave_type_scope_test.go`, `workflow_step_kind_test.go`, `workflow_step_kind_db_test.go`, `reference_managed_test.go`, `threshold_pair` cases), schedule (`day_change_test.go`, `roster_time_off_test.go`), attendance (`timeoff_test.go`, `timeoff_internal_test.go`, `rejudge_punches_test.go`). DB tests run in CI only (user decision 2026-12-23, temporary deviation).

### 1. Authorization (S01, S05)
No route added or changed. The ATASAN rule is in point check 1, the new scope level in point check 2. The two ports (`DayChangeApplier`, `RejudgeScheduler`) have no route and no actor of their own; the caller passes the account id from its token (S10).

### 2. SQL (D04, D05, D09)
All SQL is in `queries.sql` and sqlc output. The writes of reference items moved to `platform/referencelist`; the delete stays in settings. No query runs in a loop over rows: the status job reads one claim batch, the rejudge job one batch for each chunk, the day change `Remove` uses `ANY($ids)`.

### 3. Input (H02, H03, S06)
No request schema changed except the optional `approver_kind` (amendment A3) and the enum member (A4); both are enums in the spec. The ports validate their own input (`dayChangeHours`, `RejudgeArgs.parse`, the `referencelist` checks).

### 4. Data exposure (H04, E04, S03)
Responses are mapped generated types. The board adds `time_off` claims (employee id, date, type name, slot). See L3. Errors use fixed Indonesian text with no database text.

### 5. Configuration (S04, S07, S08)
No config, secret, or dependency change.

### 6. Jobs and integrations (J04, J06, C04)
One new job, checked in point 8. No outbound call.

### 7. Organization scope (S09)
No organization or tenant boundary added. The company access list stays a caller duty.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
No new endpoint takes a balance, money, or a document. The day exception is written once for each (request, date) and never changes after the approval (cancel only). Settings changes keep the maker and checker rule and the one-pending-per-scope index.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
No credential, route group, or outbound call. No debug route. Cost: L5.

## Findings

| ID | Severity | Rule | Where | Disposition |
|---|---|---|---|---|
| L1 | low | N2, S13 | `attendance/timeoff.go` `noTimeOff`; `attendance/deps.go` `Services.TimeOff` | Accepted, owner T66 and T70. A nil `TimeOff` reads as "no claim". This is the behavior before time off (assumption A4 of attendance) and never excuses a day, so the failure direction is a stricter judgment, not a grant. The platform default `UnwiredTimeOffReader` fails closed; the attendance module must not use it, because an error would stop the status job. T66 binds the real reader in `internal/app` and `cmd/worker`. |
| L2 | low | D12 | `attendance/jobs.go` `rebuildStatus` | Accepted. The status job reads the claims once for a run, before the record transactions. A claim that changes during the run is judged by the next run, and an approval or cancellation also starts the rejudge job inside its own transaction. No stale result survives one more run. |
| L3 | low | H04 | `schedule/time_off.go` `boardTimeOff`; contract `ScheduleTimeOffClaim.type_name` | Accepted. The board shows the leave type name of an employee to every reader of the roster board. The contract (amendment A1, design review r8) fixes the field and its reader permission, so a change needs ARC work. The board read already limits employees to the company access list of the actor. If HR wants a generic label for a sensitive leave type, ARC adds a `show_on_roster` flag to the leave type in a later contract change. |
| L4 | low | S14 | `schedule/day_change.go` `Apply`, `Remove` | Accepted, owner T50 to T52. The applier is a port. It checks the data it writes, not who may approve. The caller (`permohonan` approval) owns the permission, the maker rule, the company access list, and the transaction. The doc comment of the port says so. T52 records this in its evidence. |
| L5 | low | D09, S22 | `schedule/time_off.go` `boardTimeOff` | Accepted. The pair list holds employees times days of one board period. The board already lists the same employees, and one batch call reads the claims. The cost grows with the board, not with the request. |

## Observations

- O1: `rebuildRecord` in the rejudge job aborts on the first record error and returns it, so River retries the whole job (5 attempts). The rebuild is idempotent, so a retry repeats finished records without harm.
- O2: the impact preview of a change at `leave_type` scope has no employee count (`impactOf` has no case for the level). This is a display gap, not a security gap. The affected versions list is complete.
- O3: DB tests of this track run in CI only (user decision 2026-12-23, temporary deviation). Verification: CI only. This review read the code and ran no Go test. The checks run in this session were `go build ./...`, `go vet` and `gofmt -l` on the touched packages for the job kind move.

## Abuse-case walk

This track adds no endpoint. The walk covers the mutating paths it changes.

| Endpoint or port | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST settings workflow version (ATASAN kind) | ok (kind and key checked against the process, S10) | ok (one pending change per scope, D12) | ok (existing RequirePerm chain, S01) | ok (no key opens an ATASAN step, S05) | n/a | n/a | n/a |
| POST, PATCH, DELETE settings reference item | ok (code, name, order checked in the writer) | ok (create keeps the idempotency record, S11) | ok (existing chain, S01) | ok (pair kind and id, 404) | ok (order 0 to 9999) | n/a | n/a |
| managed list kind through the generic route | ok (409 `MANAGED_BY_MODULE`) | ok (no write) | ok | ok | n/a | n/a | n/a |
| settings parameter write, percent keys | ok (value schema, pair check) | ok (pair lock, then one version) | ok (existing chain) | ok (global key) | ok (bounds 0 to 100 by schema) | ok (history rows stay, S13) | n/a |
| `DayChangeApplier.Apply` / `Remove` | ok (input checked against the table CHECK; actor from the caller) | ok (same request and date returns the first id; replay of `Remove` changes nothing) | caller duty (L4) | caller duty (L4); the employee must exist | n/a | ok (a cancelled row is never revived) | n/a |
| `RejudgeScheduler.Schedule` and the job | ok (ids and dates only, J04) | ok (a repeat judgment changes nothing) | no route | no route | n/a | ok (an absence set by hand stays) | n/a |

## Coverage (owasp.md)

- Idempotency: not found. Reference create keeps its idempotency record. The day exception is unique for (request, date) and a replay returns the first id. No new balance or money effect.
- Race conditions: not found. Checked: the pair check under the advisory lock, the employee lock before the day exception write, the conditional `UPDATE` of `Remove`, the record row lock in the rebuild. Race tests of the pair lock and the exception are in CI.
- N+1: not found. Checked: batch reads in the status job, the rejudge job, the board, the WARN, and the effective punch reader. L5 is a size note.
- API1 object level authorization: not found. No lookup by a client id in this track. The leave type scope target reads an item by kind and id.
- API2 authentication: n/a. No credential change.
- API3 object property level authorization: found, low (L3): the board shows the leave type name.
- API4 resource consumption: found, low (L5). The jobs chunk their batches.
- API5 function level authorization: not found. No route added. The step kind rules refuse an ATASAN step where the process does not allow it.
- API6 sensitive business flows: not found. The applier never revives a cancelled exception. The judgment never excuses a day without a claim.
- API7 SSRF, API10 unsafe consumption: n/a. No outbound call.
- API8 misconfiguration: n/a. No config.
- API9 inventory: not found. No route change. The pending parity list holds the operations of later tracks.
- A01 access control: not found. Checked: point checks 1, 2, 5 and the unchanged route chains.
- A02 misconfiguration: n/a. No config or header change.
- A03 supply chain: n/a. No dependency change.
- A04 cryptography: n/a. No crypto code.
- A05 injection: not found. Checked: every statement binds its values; the `Sprintf` calls build text, not SQL.
- A06 insecure design: not found. Checked: fail-closed defaults of the ports and the closed day off without a window.
- A07 authentication: n/a. No token or session code.
- A08 data integrity: not found. Checked: the pair check rolls back with the write; the rejudge job is inserted with the approval transaction.
- A09 logging and alerting: not found. Checked: the activity lines hold ids, counts, and validated kinds only.
- A10 exceptional conditions: not found. Checked: a unique violation maps to 409, a bad job payload cancels the job, an unwired port has a defined result.

Re-review r2: after the CODE review r2 fixes (head `9217bdd5`). The judgment now runs each record in its own savepoint, so one failing record cannot roll back a good record. The half day cut reads the stored windows of the records, and the planned work once for each employee and date; the one new query `ListPeriodsOfPairs` takes ids from the job as typed arrays. The overtime occurrence number never goes above 3, and a Clock In with no free number answers 422 and writes nothing. No route, permission key, or grant changed. No finding. The last line of `bun run check:security -- --base 7c20a275 --head HEAD` is `security-quality: PASS (94 changed files, 1 security scope(s))`.

Re-review: after the CODE review r1 fixes (head `a5ae8eab`). Four changes touch an integrity or security path, and none adds a route, a permission key, or a grant. (1) The status and rejudge jobs lock the records of a chunk first and read the time off after the lock, in the same transaction (D03): a job cannot write a result from claims that it read before the lock. (2) A rejudge job that meets a held record ends with `ErrRejudgeLocked`, so River runs it again; no stale status stays. (3) `DayChangeApplier.Apply` refuses a `SHIFT` pattern with no roster entry with 422 `PATTERN_NOT_ALLOWED` under the exclusive employee lock (stricter, no new grant). (4) The pair check reads its fallback values from one argument and runs in one pass; the refusal rules are the same. The new query `LockRecordsForRebuild` takes ids from the job and uses `= ANY` with a typed array; the changed `ListRecordsOfDates` adds two columns. No finding. The last line of `bun run check:security -- --base 7c20a275 --head HEAD` on that commit is `security-quality: PASS (94 changed files, 1 security scope(s))`. The full Go gates run in CI probe C3.

Re-review r3: after the CODE review r3 fixes and amendment A7 (commits `5b224b5f`, `d0c05a5e`, `b53d8f74`, `f9581a95`). (1) A7: `attendance_records.overtime_order_id` (migration 00050, written by the orchestrator) is written at the first punch from the overtime window port and read to match an occurrence to its order. The value comes from the port, never from the request. A replacement order with an identical window no longer meets the record of a cancelled order. `InsertRecordIfAbsent` and `ListRecordsOfDates` take or return the one new column; no string-built SQL. (2) The Clock In target search keeps looking past a window with no free number; the cap still answers 422 and writes nothing when no candidate can be used. (3) A failed planned work read in the status job is held by its own savepoint: only the records of that pair count as failed, and no record keeps a half-written result. (4) The test changes add no route. No route, permission key, or grant changed. No finding. Verification: CI only (user decision 2026-12-23, temporary deviation). `check:security` did not run in this session; CI probe C3 runs it.

Re-review r4: after the CODE review r4 fixes, batch 1 (finding `tobd-r4-r4-s0-F1`). An overtime order that has an id now matches a record only by id; it never matches an unlinked record from before the migration by window. A pre-migration record of a cancelled order can no longer give its occurrence number to an identical replacement order. An order with no id (the old port) still matches by window. The change only removes a match path: no query, route, permission key, or grant changed, and no input comes from the request. The comment fix of `export_test.go` (`tobd-r4-r4-s0-F2`) changes no behavior. No finding. Verification: CI only (user decision 2026-12-23, temporary deviation). `check:security` did not run in this session; CI probe C3 runs it.

Status: PASS
