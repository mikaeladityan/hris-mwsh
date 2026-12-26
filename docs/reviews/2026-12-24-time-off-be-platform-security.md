# Security review: time off, track be-platform (T21)

Branch: `feature/time-off-be-platform`. Plan: `docs/plans/2026-12-24-time-off.md` (T21). Reviewed diff: `git diff 2cf9e3a9..HEAD` (commits T79 `2320507d`, T16 `8a6b83aa`, T17 `658d224c`, T18 `19480c4b`, T19 `20fd654c`, T20 `25661055`, T78 `457c51c2`, T80 `eb59e380`). Check base: `2cf9e3a9` (the contract SHA).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api (internal/platform/{approval,approvalinbox,attendanceports,timeoffports,placement,employeestatus,plannedwork,referencelist}, internal/platform/db, sqlc.yaml and the generated store/ files of the three time off modules), scripts (check-security-quality.ts and its test), .agents/skills/backend-dev-flow/references (rules.md, rules/security.md)
Skill: backend-security-review
Findings: no high and no medium finding. 4 low findings, all accepted with an owner: L1 (`SubordinateTree` has no row cap, owner T39 and T61 callers), L2 (`IsActiveOn` takes an unbounded date list, owner T39), L3 (the calendar port of `internal/app/app.go` has no range read yet, so a range reads the calendar once for each date, bounded by 732; owner T70), L4 (`dbtest.ResetAccessData` does not name `schedule_day_exceptions`; test hygiene, no gap found). Details are below.
Remediation: none needed in this track. L1 to L3 move to the tasks that add the first caller or route. L4 needs no change: `TRUNCATE accounts ... CASCADE` reaches the table through its foreign key, and the plannedwork fixture also truncates it.
Re-review: after the CODE review r1 fixes (head `e1cb9fed`), the fixes change platform code only and add no route. Two changes touch a security-relevant path: `CanDecide` now refuses a step kind that is not `PERMISSION` or `ATASAN` (s0-F2, stricter, no new grant), and `SetItemActive` keeps `updated_at` and `updated_by` of the first change on a repeat (s10-F1, a better audit trail). The new Atasan tree query keeps the effective-row rule of `GetManagerOfOnDate` (s4-F2) and the inbox detail adds the active step number only (s1-F1). No finding. After the last commit, `bun run check:security -- --base 2cf9e3a9 --head HEAD` printed `security-quality: PASS (61 changed files, 1 security scope(s))`. Earlier: `bun test scripts` passed (283 tests). The full `check:security` and the Go gates run in CI probe C2.
Status: PASS

## Entry points reviewed: 0 routes

The track adds no route, no handler, no permission key, no migration, no dependency, and no environment variable. Every new Go symbol is a platform port, a platform reader, or a writer that a later module task calls inside its own transaction. The only security gate that changes is the script `scripts/check-security-quality.ts` (BSEC001).

Surface that a later task can reach:

- `platform/timeoffports`: five ports with fail-closed defaults (`UnwiredLedger`, `UnwiredCompCreditor`, `UnwiredTimeOffReader`, `UnwiredDayChangeApplier`, `UnwiredTypeReader`).
- `platform/approvalinbox`: the registry of approval sources for the shared queue.
- `platform/attendanceports`: the effective punch, overtime window, and rejudge ports.
- `platform/approval`: `PlanSteps`, `CanDecide`, the `ATASAN` step kind.
- `platform/placement`: `ManagerOf`, `IsDirectReport`, `SubordinateTree`.
- `platform/employeestatus`: `IsActiveOn`.
- `platform/plannedwork`: `PlannedWindows`, `CountWorkDays`, the day exception read.
- `platform/referencelist`: `Create`, `Update`, `Activate`, `Deactivate`.

## Point checks (backend-security-review)

1. **No route without a gate (BSEC001, S01).** No `routes.go` changed. T80 adds the 14 exact `x-permission: "-"` pairs to the BSEC001 and S01 catalogs. `scripts/__tests__/check-security-quality.test.ts` pins the pairs: `the 14 time off self-service pairs pass without RequirePerm`, `a time off self-service pair in the wrong module still needs RequirePerm`, `a time off route outside the 14 pairs fails without RequirePerm`, and `a time off self-service pair must still authenticate and require an active account`. The 14 pairs equal the 14 pairs of N12 that the contract test `time-off-permissions.test.ts` already checks. Result: pass.
2. **Ports fail closed (N2).** Every default of `timeoffports` returns `ErrNotWired`. `UnwiredTimeOffReader` never answers "no time off" (that would mark an excused day as absent), and `UnwiredCompCreditor` never reports a credit that does not exist. `ports_test.go` (`TestTimeOffPortsDefaultsFailClosed`, `TestTypeReaderDefaultFailsClosed`) checks them. Result: pass.
3. **ATASAN decision rule (S05, S14).** `approval.CanDecide` opens an `ATASAN` step only to the stored approver employee: a permission key never opens it, and an empty `ApproverEmployeeID` never matches. A step that is not `WAITING` is never decidable. `PlanSteps` fails the plan when the manager reader fails (it never skips on error), skips only when there is no Atasan or the Atasan is the subject (self approval is refused, S14), and adds one HR step so a request never has zero waiting steps (no auto approval). `atasan_test.go` covers each branch. The caller still owes the maker rule, the company access list, and the conditional write (D12); the code comment says so. Result: pass.
4. **Manager reads follow one rule.** `GetManagerOfOnDate` uses the predicate of `GetEffectivePlacement` (highest priority, latest start, cancelled rows ignored, the effective row decides even with an empty manager). `SubordinateTree` ends a cycle with the path check. Every statement binds its values with `sqlc.arg` (BSEC003). Result: pass, with finding L1.
5. **Reference list writer (S06, D04).** `referencelist` validates the code (`^[A-Z0-9_-]{1,20}$`), the name (1 to 200 code points), and the sort order (0 to 9999) before the write. Every statement names the pair (kind, id), so an id of another kind never matches. A duplicate code uses `ON CONFLICT DO NOTHING`, with no aborted transaction (D03). The package opens no transaction and writes no activity log; the caller does (S02). The actor is the email label, not a client value (S10). Result: pass.
6. **Planned work range reads (D09, S22).** `PlannedWindows` checks the range first (`checkRange`: end not before start, at most 732 dates), then reads the employment period, roster entries, day exceptions, and placement boundaries in four queries, plus six queries for each part where the placement does not change. The number of queries depends on the number of placement changes, never on the number of dates. `range_internal_test.go` and `range_test.go` compare the range answer with `ResolveWork` for the same dates. Every range query takes a closed date window and the employee id. Result: pass, with finding L3.
7. **Soft-cancelled rows never apply.** `ListLiveDayExceptionsRange` and `GetLiveDayException` read live rows only (`cancelled_at IS NULL`); the unique index `schedule_day_exceptions_one_live_per_day` allows one live row for each employee and date. Result: pass.
8. **Generated files only by the generator.** The three `store/` folders, the `employeestatus`, `referencelist`, `placement`, `plannedwork`, and `db` store files come from `sqlc generate` over the new `sqlc.yaml` entries. No hand edit is visible: `models.go` is the same 4,109 lines in all copies. `go tool sqlc diff` runs in CI (probe C2). Result: pass (CI proves it).
9. **No secrets, no log, no outbound call.** The diff adds no `slog` call, no HTTP client, no file or Redis access, and no config. Result: pass.
10. **Integrity of the leave ledger ports (S11, S13).** The `Ledger` and `CompCreditor` doc comments state the idempotency reference (request id; source and record id) and the caller-owned transaction. The ports hold no write path of their own, so no update or delete path of posted rows appears (S13). The leave module task (T41) owns the unique constraint, the race tests (T07), and the idempotency tests (T08). Result: pass for this track.

## Judgement of the two open notes

### Note 1: the calendar is read per date until be-wire adds `RangeEntries`

**[Certain]** The risk is bounded and not a medium finding.

- `PlannedWindows` calls `calendarRange`. When the calendar port has `RangeEntries`, one call reads the part. Otherwise `DayEntries` runs once for each date of the part (`range.go:210`).
- `checkRange` caps one call at 732 dates, so one call makes at most 732 calendar reads plus the fixed queries. The sum over the parts of a range is still at most 732.
- No route calls it in this track. `internal/app/app.go:161` builds the reader with no calendar, so the default `NoCalendar` answers from memory (it implements `RangeCalendar`) and makes no query.
- A request path that calls `CountWorkDays` also has a request cap: the Settings key `leave.type.max_days_per_request` (366) is checked before the call (leave BR9, owner T39).

This is finding L3. The owner is T70 (`be-wire`): bind a calendar that implements `RangeCalendar` in `internal/app`, and the `calendar` module adds `RangeEntries` as one query for the range. Without it a 366 day request could run up to 366 calendar queries. That is a latency risk, not a bypass, and the 60 s request timeout stays on (S22). T70 must record the query count in its evidence.

### Note 2: `dbtest.ResetAccessData` lacks `schedule_day_exceptions` (L144)

**[Likely]** This is no gap. DB tests are CI only in this launch, so the claim is read from the SQL and not run.

- `ResetAccessData` truncates `accounts ... CASCADE`. `TRUNCATE ... CASCADE` also truncates every table that has a foreign key to a truncated table, whatever the `ON DELETE` rule is. `schedule_day_exceptions` has foreign keys to `employees`, to `created_by_account_id` and to `cancelled_by_account_id` (migration 00044), and `employees` links to `accounts`. A comment in `seed.go:29` already relies on the same effect for the leave ledger tables.
- The plannedwork fixture also runs `TRUNCATE schedule_day_exceptions` before the reset (`reader_fixture_test.go:52`), so its own tests do not depend on it.
- A table that no cascade reached would make a later `TRUNCATE accounts` fail with a foreign key error, not leak data between tests. The effect would be a failing test, and the CI run (probe C2) shows it.

This is finding L4, accepted. If probe C2 reports a foreign key error in `ResetAccessData`, add the table to the list in `seed.go` and record a lesson.

## Backend checklist (backend-security-review)

### 0. Business rules
No business rule changes here. The rules of the new modules belong to the module tracks. This track holds the ports they use, and each port has a unit test: `timeoffports` (`ports_test.go`), `attendanceports` (`ports_test.go`), `approvalinbox` (`registry_test.go`), `approval` (`atasan_test.go`), `placement` (`manager_test.go`), `employeestatus` (`employeestatus_test.go`), `plannedwork` (`range_test.go`, `range_internal_test.go`), `referencelist` (`writer_test.go`, `validate_test.go`).

### 1. Authorization (S01, S05)
No route added or changed. The ATASAN rule is in point check 3. `ManagerOf` and `IsDirectReport` take the employee id and the date from the caller; the module caller reads the subject from the token or the stored request, never from the body (S10).

### 2. SQL (D04, D05, D09)
All SQL is in `queries.sql` files and sqlc output. No `fmt.Sprintf` into SQL and no `database/sql`. No query runs inside a loop over rows: `planPart` loops over placement parts (not rows), and `IsActiveOn` answers all dates in one `unnest` query. Findings L1 and L2 are caps on input and output size.

### 3. Input (H02, H03, S06)
No request schema changed. The writer functions validate their inputs (`referencelist`, `checkRange`).

### 4. Data exposure (H04, E04, S03)
Nothing reaches a response in this track. Errors are wrapped with `%w` and fixed text; no database text goes to a client until a handler maps them.

### 5. Configuration (S04, S07, S08)
No config, secret, or dependency change. `go.mod` and `package.json` are not in the diff.

### 6. Jobs and integrations (J04, J06, C04)
n/a. No job, no outbound call.

### 7. Organization scope (S09)
No organization or tenant boundary added. The company access list stays a caller duty; `CanDecide` says so.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
No write path with client input. `referencelist` writes with caller supplied values inside the caller transaction. The ledger ports carry idempotency by request id; T41 proves it.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
No credential, route group, or outbound call. No debug route. Cost: findings L1 to L3.

## Findings

| ID | Severity | Rule | Where | Disposition |
|---|---|---|---|---|
| L1 | low | S22, D10 | `placement/queries.sql` `SubordinateTree`; `placement/manager.go:51` | Accepted. User decision Q12 sets no depth cap, and the recursion ends because each level adds an employee that is not on the path. The result is bounded by the number of employees, not by a constant. The first caller (the Atasan queue of `permohonan`, T39 and `overtime`, T61) must page or cap the list it returns to a client and must not run a query for each subordinate. T39 and T61 record this in their evidence. |
| L2 | low | S22 | `employeestatus.IsActiveOn` | Accepted. It takes a list of dates, and the query uses `unnest`, so the cost grows with the list and not with a loop. The first caller passes the dates of one request (at most 366, `leave.type.max_days_per_request`). T39 records the bound. |
| L3 | low | D09, S22 | `plannedwork/range.go:210`; `internal/app/app.go:161` | Accepted, owner T70 (judgement above). |
| L4 | low | T-rules (L144) | `dbtest/seed.go:30` | Accepted, no change (judgement above). |

## Abuse-case walk

This track has no mutating endpoint. The walk applies to the later module tracks.

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| none in this track | n/a | n/a | n/a | n/a | n/a | n/a | n/a |

The ports that a later endpoint uses answer the walk questions as follows. A caller that sends a different approver or status never reaches `CanDecide`: the approver is the stored `ApproverEmployeeID` (1). `PlanSteps` is a pure function of the stored workflow and the reader, so a repeat gives the same plan (2). A key never opens an `ATASAN` step (3, 4). The writers refuse a code, name, or sort order out of range (5).

## Coverage (owasp.md)

- Idempotency: not found. No effect with money or a document is added in this track. The ledger ports state the reference; T41 owns the test.
- Race conditions: not found. `referencelist.Create` is one statement with `ON CONFLICT DO NOTHING`. No check-then-act is added.
- N+1: found, low, accepted (L3: per date calendar read, bounded by 732, no caller yet). `PlannedWindows` itself makes a fixed number of queries.
- API1 object level authorization: not found. No lookup by client id. The Atasan rule is in point check 3.
- API2 authentication: n/a. No credential change.
- API3 object property level authorization: not found. No response.
- API4 resource consumption: found, low, accepted (L1, L2, L3).
- API5 function level authorization: not found. No route added. BSEC001 stays enforced by the script.
- API6 sensitive business flows: not found. `PlanSteps` never approves and never leaves a request with no waiting step.
- API7 SSRF, API10 unsafe consumption: n/a. No outbound call.
- API8 misconfiguration: n/a. No config.
- API9 inventory: not found. The 14 pairs are listed in the script catalogs.
- A01 access control, A03 injection, A04 insecure design, A09 logging: not found.
- A02 crypto, A05 misconfiguration, A06 components, A07 authentication, A08 integrity, A10 exceptional conditions: n/a. No change. (`platform/` imports no `modules/` path: the archtest A08 rule runs in CI.)

## Observations

- O1: the generated `store/models.go` files grow by 4,109 lines in each of five packages. They hold the types of all tables and no logic. A reader cannot review them by hand. Disposition: accepted. `sqlc diff` in the CI job `sop-gate` proves they match the migrations.
- O2: `timeOffPendingOperations` in `internal/parity/registered_test.go` stays as it is. This track registers no route, so it removes no operation (user decision 2026-12-25).
- O3: DB tests of this track run in CI only (user decision 2026-12-23, temporary deviation). Verification: CI only. This review read the code and ran no Go test.

Status: PASS
