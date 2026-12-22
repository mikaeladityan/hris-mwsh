# Security review: hr-core be, worker A (T8-T21 and the fixes)

Branch: `feature/hr-core-be`. Reviewed commits: T8 `aa917c2`, T9 `9f24dda`, T10 `cd6849a`, T11 `5c28e1f`, T12 `d815cc7`,
T13 `d84d448`, T14 `9362479`, T15 `8208903`, `0bf8f9b` (archtest), T16 `688490d`, T17 `222b522`, `84e40b8` (migration 00010),
T18 `c090b6a`, T19 `d8e63b6`, fix `38a5996`, T20 `3908cc4`, T21 `f14fc18`.
Reviewer: claude:sonnet-5-5 (BE worker A, task T31). Plan: `docs/plans/2026-12-22-hr-core.md`.
The organization tasks (T22 and later) are worker B's and have their own evidence file.

Scope: apps/api/internal/modules/employee, apps/api/internal/platform/accountadmin, apps/api/internal/platform/placement, apps/api/internal/platform/httpx/middleware, apps/api/internal/platform/config, apps/api/internal/platform/jobs, apps/api/internal/platform/db/dbtest, apps/api/internal/archtest, apps/api/cmd/worker
Skill: backend-security-review

Section result: review done. Routes reviewed: 7 employee routes plus the changed guard (`RequireActive`).

## Routes

| Route | Chain | Key |
|---|---|---|
| `GET /api/app/employee/form-config` | Authenticate, RequireActive, RequirePerm, Validate | `employee:manage` |
| `GET /api/app/employee/employees` | same | `employee:read` |
| `POST /api/app/employee/employees` | same | `employee:manage` |
| `GET /api/app/employee/employees/{id}` | same | `employee:read` |
| `PATCH /api/app/employee/employees/{id}` | same plus `BodyLimit` 64 KiB | `employee:manage` |
| `GET /api/app/employee/employees/{id}/status-history` | same | `employee:read` |
| `POST /api/app/employee/employees/{id}/status` | Authenticate, RequireActive, ForbidActAs then RequirePerm, BodyLimit, Validate | `employee:status:change` |

The periodic job `employee-start` has no route.

## Checklist

### 1. Authorization (S01, S05, S14)
- Every route above chains Authenticate, RequireActive, a permission check, and Validate in `routes.go`. The `route` helper builds the chain, so no route can skip a step. The T02 tests (401, 403, scope 404) exist per route.
- The status change has its own key. `employee:manage` alone cannot move a state (S14). `ForbidActAs` runs before the permission check, so an act-as token answers `ACT_AS_BLOCKED` (test in `status_test.go`).
- Company scope: `rbac.CompanyScope` runs in create (`checkCompany`), list (`ids` in the query), get, edit, status change, and status history. An out-of-scope or unknown id answers the same 404 `Karyawan tidak ditemukan` (BR14, S05). The edit reads the scope after it locks the row, from the locked `company_id`.
- Separation of duties: the status change refuses an employee that owns the actor's own account (403). The create uses `accountadmin.AssertRoleAssignable`, so the actor cannot assign a Jabatan with keys they do not hold (S2-F2) or a protected one.
- The actor comes from `auth.UserFrom(ctx)`. No body or path field names an actor or an owner (S10). The history row stores the actor id and email from the token.
- T11: `RequireActive` denies every `/api/app` route to an account with `must_change_password`, except the two routes of `MustChangeAllowlist`. An unmatched pattern is denied. `mustchange_test.go` (archtest) keeps the list and the table in step, and keeps every route file on `RequireActive`.

### 2. SQL (D04, D05, D09, D10)
- All SQL is in `queries.sql` (sqlc). `sqlc diff` is clean in the gate. No `fmt.Sprintf` into SQL.
- The list sort is a fixed `CASE` over the spec enum (`employee_number`, `full_name`, `join_date`, `status`) with `e.id` as the tie break.
- The search is a bound parameter. `searchPatterns` escapes `\`, `%`, and `_` before `ILIKE`. `TestE_AC34_*` sends `%` and gets no match.
- No query in a loop over rows. The list is one query plus one count (join with a correlated primary assignment). `ListDueStarts` is a keyset batch of 200 with a hard `LIMIT`; the per-row work in the job runs one transaction per due employee, which is bounded by the batch and by the daily count of start dates (D09 accepts a job loop of single-row transactions; the due set is the join dates of one day plus a missed tick).
- The list has `take` maximum 100 in the spec and `httpx.CheckListWindow` in the handler (D10).

### 3. Input (H02, H03, S06)
- Every route chain has `d.Validate`. Create has `additionalProperties: false`, `maxLength` on every string (full name 200, names 100, phone 20, email 100), and enums for the state and the gender. The status body has `note` `maxLength` 500.
- Body limit: the app wide `DefaultBodyLimit` of 1 MiB covers the create (a body of ten short fields). The edit and the status change have their own 64 KiB limit.
- The `{id}` path values are `Guid` in the spec. A malformed id never reaches a query.
- The create trims and rejects a blank full name after the validator (`required_field_empty`). The edit refuses a blank name and refuses to clear a required field.

### 4. Data exposure (H04, E04, S03)
- Responses are mapped contract types. The account summary holds `id`, `email`, `status`. No password, hash, token, or the `must_change_password` flag of another account.
- **The default password** (`NEW_ACCOUNT_DEFAULT_PASSWORD`) is read from the process environment into `Config`, checked against the password policy at start, and passed to `employee.NewService`. `Create` hashes it with argon2id before the transaction. It is never in a response, a log call, an activity line, a history row, an error text, or a test fixture. `grep -rn defaultPassword` finds only the config, `employee/service.go`, `employee/create.go` (hash), and `me/service.go` (a comparison on the new password). No code logs the `Config` struct. `.env.example` holds a placeholder, not a real value.
- Activity lines (BR17) hold the employee number, the id, and the field names or the two states. They never hold the email, the phone, the note, a reason text, or a value. The T21 job writes `system@system.local` as the actor and the same kind of line.
- The T21 warn log of a row that fails the required-field check holds the employee number, the id, and the field names, no value.
- Errors are `AppError` types. A database error is wrapped with `%w` and rendered as a generic 500 by the error handler.

### 5. Configuration (S04, S07, S08)
- T10: `NEW_ACCOUNT_DEFAULT_PASSWORD` is required, and a value that breaks the password policy stops the process with a message that names the rule and not the value. `.env.example` holds a placeholder.
- No new dependency in T8-T21. No `vulncheck` or `check:audit` run is needed for this scope.
- The API stays on `127.0.0.1` behind the BFF credential. No route, CORS, or header change.

### 6. Jobs (J02, J04, J06, J09)
- `employee-start` args are empty (`StartArgs{}`): no id, secret, or content. The worker reads the due ids from the database.
- A fixed periodic ID `employee-start`, unique by non-completed states, and a lock on each employee row (step 3) with a conditional update make two parallel runs start an employee once (test `TwoRunsAtTheSameTime`).
- A failed row makes the run return an error, so River retries (`MaxAttempts` 3). A row that fails the required-field check stays and retries on the next day.
- Registration uses `river.AddWorkerSafely`; a duplicate kind fails at start.

### 7. Organization scope (S09)
- The change adds no tenant boundary. The company access list is a scope inside one deployment (ADR 0035). The report claims no isolation between deployments.

### 8. Fraud and integrity (S10-S19, D12-D14)
- Idempotency (S11): the create carries `idempotency_key`. The key row (actor, key, `request_hash`, employee id) has a unique constraint and is inserted last in the transaction of the effect. A replay answers 201 with the first result and no second activity line. Another payload answers 409 `IDEMPOTENCY_KEY_REUSED`. Parallel identical requests resolve to one winner through the request lock (tests `TestE_AC13_*` and `TestE_AC43_*` in `idempotency_test.go`). The edit and the status change are not balance, money, or document posts; the status change is a conditional write (D12), so a repeat answers 422 or 409 and has no second effect.
- Races (D12, D14): the status change reads the state, then locks the employee row and compares (E-AC8); a changed state answers 409 `Status karyawan sudah diubah`. `UpdateEmployeeStatus` is conditional on the from-state and checks the row count. Lock order: 1 request lock (preceded by a key share lock on the actor account), 2 company lock, 3 employee row, 4 account session lock, 5 RBAC_GRANT, 6 counter row. The create inserts the employee in step 3 and skips step 4 (the account is new). Race tests: `TestE_AC43_*` (same key), `TestE_AC5_TwoParallelCreates*` (one counter), `TestE_AC8_TwoMoves*` (status change), `TestE_AC40_TwoRunsAtTheSameTime*` (start job).
- The number counter is one row per company, locked last (step 6) and rolled back with the transaction; the number is unique by a constraint (D13). A sequence past the width answers 422 `EMPLOYEE_NUMBER_EXHAUSTED`.
- History (S17): `employee_status_history` is append-only by a trigger (`restrict_violation`). No update or delete path exists in the module. `TestS17_TheStatusHistoryRefusesUpdateAndDelete` checks the trigger.
- Account effects (BR12) run in the transaction of the state change. A suspend takes the session lock, sets the status, and revokes the refresh tokens with the revocation time from the database clock (S25). A CANCELLED employee deletes its account with a status check in the DELETE (TOCTOU safe, `accountadmin.Delete`).
- Advisory lock namespaces: this scope uses `7_307_001` (employee request lock), `7_305_001` (placement company lock), `7_301_003` and `7_302_001` (accountadmin). All are in the registry of `backend-database/references/queries.md`. Each has its own key. The code comments point to the registry. The next free namespace is `7_308_001`.
- Rate limit (S15): the employee routes are not login, refresh, export, or message routes. No rate limit is added.

### 9. Identity, outbound calls, cost, surface (S20-S26)
- No new credential type. No outbound call. No new public route. No document or debug route.
- T11 adds the first-login rule to the password change: the new password must pass the policy and differ from the default. A password change clears the flag and writes one activity line without the password.
- The archtest change `0bf8f9b` makes the settings key rule match `platform/settings` by import path, so an import alias cannot hide a bypass. A test fixture covers the alias. It only tightens a gate.
- The dbtest change (max Redis slot 14, slot 14 for `modules/employee`) touches test code only. It does not touch production code and the slot rule stays one slot per package.
- Free text values reach logs as `slog` attributes. The activity lines carry no user text.

## Findings detail

Findings: 4 informational (F1 lock before scope check, F2 email taken 409, F3 actor email in history, F4 no act-as guard on create and edit). No high or medium finding is open.

1. **Informational, S01/D14:** `Edit` takes the row lock (step 3) before the company scope check, because the scope check reads `company_id` from the locked row. An actor with `employee:manage` can hold a row lock on an employee outside their scope for the length of one short transaction, and the answer is 404. Disposition: accepted. The transaction ends at once on the 404, the id is unguessable (a `Guid`), and the actor needs `employee:manage`.
2. **Informational, S15:** the create answers 409 `Email sudah digunakan` for a taken email. It tells an actor with `employee:manage` that an account exists. Disposition: accepted. The same answer exists in the User module for the same role, the route is not public, and the actor can already list accounts.
3. **Informational, S03:** the history response returns `actor_name`, the email of the actor, to every holder of `employee:read`. Disposition: accepted: the history shows who moved the state, and the holder of `employee:read` already sees the account email in the detail. The system actor shows `system`.
4. **Informational, S14:** the create and the edit have no `forbid-act-as` guard. Disposition: accepted. The contract lists the guard for the status change only, and the User module routes have none. The activity log records the act-as actor and the target.

## Coverage (owasp.md)
- Idempotency: found: none open. Checked: the create key row, the request lock, replay, conflict, and parallel tests; the edit and the status change are not a balance, money, or a document post.
- Race conditions: not found: checked the conditional status write, the row lock and compare (E-AC8), the lock order of the create, the counter row, and the start job lock; each has a parallel or held-lock test.
- N+1: not found: checked the list (one query and one count), the detail views, and the start job (a keyset batch, one transaction per due employee, bounded by the batch size).
- A01 Access control / API1 / API5 / API7: not found: checked 7 routes for the chain and the key, the company scope 404 on every read and write, `ForbidActAs` on the status change, and the role assignment rules in the create. API7: no outbound call.
- A02 Misconfiguration / API8: not found: checked the body limits (1 MiB default, 64 KiB on edit and status), the unchanged `127.0.0.1` bind, and no CORS or header change.
- A03 Supply chain: n/a: no dependency change in this scope.
- A04 Cryptography: not found: checked that the default password is hashed with argon2id before the transaction, that it never reaches the database in clear text, and that the config check names no value.
- A05 Injection: not found: checked sqlc only, the fixed `CASE` sort, the escaped `ILIKE` search, and that no user value is in a log message string or an activity line.
- A06 Insecure design / API6: not found: checked the abuse-case walk below, the own-account rule, the own key for the state change, and the DB constraints (unique number, unique key row, history trigger).
- A07 Authentication / API2: not found: checked T11 deny by default for a flagged account, the policy on the new password, and the session revocation on suspend. Login is unchanged.
- A08 Data integrity: not found: checked the activity line on every mutation (create, edit, status change, start job), the append-only history, and that no job is lost (the job reads the database, so no insert is needed).
- A09 Logging and alerting: found, accepted: no alerting rule exists (known gap of the repo). Checked: the activity log, no secret in any log, user values as attributes.
- A10 Exceptional conditions: not found: checked `AppError` for 401, 403, 404, 409, 422; a database error becomes a generic 500; the start job returns an error for a failed row.
- API3 Object properties: not found: checked that `additionalProperties: false` rejects unknown keys, that the response types hold no credential field, and that status, number, actor, and timestamps come from the server.
- API4 Resource consumption: not found: checked `take` 100, `CheckListWindow`, the string caps, the body limits, the 60 s request context, and the job batch of 200.
- API9 Inventory: not found: checked that the route table matches `employee.yaml` for the 7 operations. Parity fails today only for organization operations that worker B has not built.
- API10 Third-party APIs: n/a: no third-party call.

## Abuse-case walk
| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /employees | ok (number, status, actor from the server, S10) | ok (key row, replay 201, S11) | ok (403 without `employee:manage`; a Jabatan above the actor is refused) | ok (404 for a company outside the list) | ok (width overflow 422) | n/a | n/a |
| PATCH /employees/{id} | ok (company, number, status are not in the body) | ok (same values, same result) | ok (403) | ok (404) | n/a | ok (409 for a final state) | n/a |
| POST /employees/{id}/status | ok (from-state read from the database) | ok (a repeat answers 422 or 409, one effect) | ok (403; `employee:manage` alone is refused; act-as 403) | ok (404) | n/a | ok (final states have no exit) | n/a |
| GET list, detail, history | n/a | n/a | ok (403 without `employee:read`) | ok (list is filtered; detail and history 404) | ok (take 100, window 10,000) | n/a | n/a |
| job `employee-start` | n/a (no input) | ok (second run changes nothing) | n/a | n/a | n/a | ok (only PRE_ONBOARDING moves) | n/a |

Remediation: none needed. The four findings are informational and accepted with the reasons above.

Re-review: no high or medium finding, so no fix to re-check. Scan of this branch (base `080dcd8`): 0 source findings. One evidence error remains: `Evidence is missing frontend-security-review`. The cause is `apps/web/src/lib/api-paths.ts`, a generated file that the contract lock commit `4f659e0` changed. It is outside this record (backend scope). The frontend evidence belongs to the FE track.

Status: PASS
