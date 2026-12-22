# Security review: hr-core be-organization (T22 to T30)

Branch: `feature/hr-core-be-organization`. Plan: `docs/plans/2026-12-22-hr-core.md`, track `be-organization`. Reviewed range: `4f659e0..HEAD`, without the commits of worker A that arrived by the merge `b627288` (employee module, T15, T16, migrations 00005 and 00010).
Reviewer: claude:sonnet-5-5 (BE worker B, the builder of the track). This is a self-review of the builder. It does not close the CODE gate.

Scope: apps/api/internal/modules/organization, apps/api/internal/platform/placement, apps/api/internal/platform/hrsettings, apps/api/internal/platform/jobs, apps/api/internal/platform/accountadmin (read only), apps/api/internal/modules/rbac (T30), apps/api/internal/app, apps/api/cmd/worker, scripts/check-security-quality.ts, apps/web/src/lib/api-paths.ts (contract lock entry map, read only)
Skill: backend-security-review, frontend-security-review (api-paths.ts only)

Commits covered: T22 `d0daa85`, T23 `87d6cf0`, T25 `49070ee`, scanner fix `855d56e`, T26 `46b0345`, T27 `65cb41c`, T29 `ea9f3f5` and `1711b6f`, T30 `44fd028`, parity literals `30130b7`, stub swap `ea5dba7`, T24 `c46d873`, priority fix `4982dc6`, T28 `dca3d35`, o4-F1 fix `4b55f25`. T13 and T14 (`placement`) are worker A work and only read here.

Routes reviewed: 13. Workers reviewed: 2.

| # | Route | Key | Test of 401 and 403 |
|---|---|---|---|
| 1 | `GET /employees/{id}/assignments` | `employee:read` | assignment_request_test, handler_test |
| 2 | `POST /employees/{id}/assignments` | `employee:manage` | same |
| 3 | `POST /assignments/{id}/cancel` | `employee:manage` | same |
| 4 | `GET /employees/{id}/contracts` | `employee:read` | contract_handler_test |
| 5 | `POST /employees/{id}/contracts` | `employee:manage` | same |
| 6 | `POST /contracts/{id}/cancel` | `employee:manage` | same |
| 7 | `GET /contracts/expiring` | `employee:read` | expiry_test (401, 403, 422) |
| 8 | `POST /contract-types` | `master-data:manage` | contract_type_test |
| 9 | `PATCH /contract-types/{id}` | `master-data:manage` | same |
| 10 | `DELETE /contract-types/{id}` | `master-data:manage` | same |
| 11 | `GET /lookups/contract-types` | none (S01 exception, BR24) | lookup_test (401 and the shape) |
| 12 | `GET /lookups/divisions` | none (S01 exception, BR24) | lookup_test |
| 13 | `GET /lookups/positions` | none (S01 exception, BR24) | lookup_test |

Workers: `organization_jabatan_sync` (00:10 WIB) and `organization_contract_expiry` (00:15 WIB). T30 adds a delete guard to the `rbac` division and position deletes (no new route).

Findings: no 🔴. Three 🟡 found and fixed during the work (items 1 to 3; item 3 is review o4-F1). Five 🟢 notes, accepted (items 4 to 8). Details below.

### 🟡 Should fix

1. **apps/api/internal/platform/placement/placement.go:157 (before the fix) — the Settings priority was read on the start date of the row (BR2, BR25, D13). Disposition: accepted and fixed in `4982dc6`.**
   The first Settings version starts on the catalog sync day. A backdated first assignment (an employee who joined in 2020; BR9 allows a past start for the first row) answered 422 `PRIORITY_NOT_SET`. This is an availability and integrity defect of a data write, not a leak.
   Fix: the write reads the priority on the business date of the write (`refs.today`, the same date as the backdate limit). The row stores the priority that it got. Test: `TestTheOrganizationWiringReadsThePriorityFromTheSeededSettings` seeds the catalog today and posts a first row that starts 2020-01-06. It failed first (422) and passes now. The tests of `placement`, `hrsettings`, `organization`, and `employee` pass.

2. **scripts/check-security-quality.ts (before `855d56e`) — the BSEC001 scan read only `routes.go` of a module (S01, sec:BSEC001). Disposition: accepted and fixed in `855d56e`.**
   A route file with another name, such as `contract_type_routes.go`, was not scanned, so a route without `RequirePerm` could pass. The scanner now reads every `*routes.go` of a module and names the three lookup exceptions. The test of the scanner has a case for each. Parity needs a full route literal in each file; `30130b7` made the three contract type routes literal.

3. **apps/api/internal/modules/organization/jabatan_job.go:242 (before the fix) — `reject` returned when any recipient already had the notification of the row and day (BR13, AC41, review o4-F1). Disposition: accepted and fixed in `4b55f25`.**
   An account that became a holder of `employee:manage` later the same day got no notification. Risk: a missed warning for a stale Jabatan change, not a leak. Fix: each eligible account without the notification gets its own; the log line is written only when no account had it. Test: `TestO_AC41_ALaterHolderOfTheSameDayIsNotifiedOnceAndTheLogLineStaysOne` (two holders in run 1, a third added, run 2 notifies only the third, run 3 nobody, one log line). It failed first (hr3 got 0) and passes now.

### 🟢 Notes

4. **organization/jabatan_job.go, ListJabatanSyncRecipients — an account on a system position gets the rejection notification as a holder.** The rule of BR13 says "holder of `employee:manage` in scope"; a system account holds every key and the all scope (`rbac.CompanyScope`). Accepted. ARC may limit it.
5. **organization/jabatan_job.go, `reject` — the activity log line is written only when no account had the notification of the day.** With no holder in scope, nothing marks the day, so the line repeats on each run. The job runs once a day, so the cost is one line per run. Accepted.
6. **organization/expiry.go — the worklist answers an empty page, not 404, for a `company_id` outside the actor scope.** No row, name, or count of that company leaves the API. Accepted. A 404 would also be valid; the contract lists 422 only for a bad value.
7. **Docs conflict: `README.md` BR22 says `employee:manage` holders get the expiry notification; `flow.md` says `employee:read`.** The code follows BR22 (the rule table). The worklist route uses `employee:read`. ARC should align `flow.md`.
8. **The 90-day delete of `contract_expiry_notices` and `organization_requests` (data.md, delete strategy) is not built.** No task of this track holds it. The tables grow by one row per contract and recipient, or per POST. No sensitive data is stored. Accepted; a later task adds the retention job.

## Checklist walk

### 0. Business rules
Every rule has a test: BR2 (priority), BR8 to BR12 (assignment cancel and Jabatan), BR12 and BR13 (T24: AC17, AC41, AC42), BR16 to BR20 (contract types and contracts, AC24 to AC29, AC40), BR21 and BR22 (T28: AC30, AC31, AC32), BR23 (company scope, AC33), BR24 (lookups, AC43), the T30 delete guard. No gap known.

### 1. Authorization (S01, S05)
- All 13 routes have `Authenticate`, `RequireActive`, then `RequirePerm` (or the three named lookup exceptions), then `d.Validate`. `bun run check:security` passes BSEC001 on every routes file.
- Scope: every employee-based read and write calls `employeeInScope` (company list read fresh from Postgres, ADR 0035). An out-of-scope employee, assignment, or contract answers 404 (AC33). The worklist filters by company in SQL; a non-system actor with no company gets a non-nil empty list so the query never reads it as the all scope (test `TestTheWorklistIsEmptyForAnActorWithNoCompany`).
- The actor comes from `auth.UserFrom(ctx)`. The deciding actor of an assignment is `user.ID`; the body has no actor field (S10).
- Jabatan change: `accountadmin.AssertRoleAssignable` runs in the write (T14) and again in the job (own account 403, protected Jabatan 403, S2-F2 subset 403, inactive actor 403).

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql`. No string-built SQL. `sqlc diff` is clean.
- No query in a loop over request rows. The jobs read in keyset batches of 200 and do per-row work in a transaction (the pattern of J03). The worklist has `LIMIT`, a fixed `ORDER BY (last day, id)`, and `httpx.CheckListWindow`. Search input is not used.

### 3. Input (H02, H03, S06)
- Every route has `d.Validate`. Query values have bounds in the spec (`within_days` 1 to 365, `page_size` at most 100). Test: 422 for `within_days=0`, `366`, `page_size=101`, `page=0`, a bad `company_id`, and a window over 10,000 rows.
- Body strings have `maxLength`; the activity log writer strips control characters from every description (L139), so a contract type name cannot forge a log line.

### 4. Data exposure (H04, E04, S03)
- Lookups return `id`, `name`, `active` only. The position lookup leaves out protected positions. The worklist returns employee number and full name only to an `employee:read` holder in scope.
- Notification text holds the employee number and a reason text of the rules; no password, token, or personal field. The default password is not used in this track.
- Errors use `httpx.AppError`. No database text.

### 5. Configuration (S04, S07, S08)
- No new variable, secret, or dependency. No `.env` change.

### 6. Jobs (J04, J06, C04)
- Both args are empty structs (J04). The workers read their rows themselves, in batches, and stop on a cancelled context.
- `UniqueOpts` without `completed` (J03, J05). Fixed periodic IDs `organization-jabatan-sync` and `organization-contract-expiry` (J09).
- No outbound call.

### 7. Organization scope (S09)
- The change adds no tenant boundary. The company is a level of the structure with an access list (ADR 0035).

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- S10: no price, status, or actor in a request body.
- S11: the assignment and contract POSTs carry `idempotency_key` with the replay check after the scope check and before the other rules (L232). A cancel is a conditional `UPDATE`; a second cancel answers 409.
- S13, S17: assignments and contracts have no edit route. A cancel keeps the row with a reason. A contract add that closes the open row uses a conditional `UPDATE`.
- D12: the overlap rules are database constraints (exclusion on the period) as well as service checks; a violation maps to 409.
- D14: the lock order is request lock, company lock, employee row, session lock, `RBAC_GRANT`. The Jabatan job takes the employee row, the session lock, then `RBAC_GRANT`, and reads the target again under the locks. Held-lock test: `TestTheJobWaitsForTheLocksOfAJabatanChange`. The expiry job takes none of these locks: it writes only the notice rows and the notifications and never changes an employee or a contract (BR21). In its place, `TestTwoParallelExpiryRunsSendOneNotificationPerAccount` proves one notification per account when two runs overlap (the unique key of the notice).
- Revocation: the Jabatan change writes the revocation in the same transaction (`accountadmin.RevokeSessions`).

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- All routes are under `/api/app/*` with the access token. No new public route. No outbound request.
- Resource use: bounded pages, bounded batches, no unbounded read. The worklist count query reuses the same filter.

## Coverage (owasp.md)
- Idempotency: found and fine. The assignment and contract POSTs store the key and the request hash with the effect row; replay returns the first result. The jobs are idempotent by their candidate query and the unique key of the notice.
- Race conditions: checked. Held-lock test for the Jabatan job, parallel-run test for the expiry job, the exclusion constraint and conditional `UPDATE` for assignment and contract writes. Not found.
- N+1: checked. No query inside a loop over request rows. The job loops run one transaction per candidate by design, bounded by the batch.
- A01 Access control / API1 / API5 / API7: checked. Key per route, scope 404, the S2-F2 subset rule for Jabatan. Not found.
- A02 Misconfiguration / API8: checked. No config change. Not found.
- A03 Supply chain: n/a. No dependency changed.
- A04 Cryptography: n/a. No token or secret handling.
- A05 Injection: checked. sqlc only; control characters stripped from log text. Not found.
- A06 Insecure design / API6: checked. Item 1 (priority read date) was a design defect, fixed. Abuse cases of the module doc have tests. 
- A07 Authentication / API2: n/a. No auth change. The deciding actor is read again from the database in the job.
- A08 Data integrity: checked. Database constraints back the rules; no edit path on history rows (S13, S17).
- A09 Logging and alerting: checked. One activity line per mutation and per job decision; no secret in a line.
- A10 Exceptional conditions: checked. A 4xx answer of a recheck is a rejection with state kept; any other error rolls back and River retries.
- API3 Object properties: checked. Response types are the generated types; lookups hold three fields.
- API4 Resource consumption: checked. Page maximum 100, window 10,000, batches of 200, `LIMIT` on every list read.
- API9 Inventory: checked. The route table test (`internal/parity`) passes: spec and mux match.
- API10 Third-party APIs: n/a.

## Abuse-case walk (mutating endpoints)

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /employees/{id}/assignments | ok (S10) | ok (S11, replay) | ok (403) | ok (404) | n/a | ok (no edit route) | n/a |
| POST /assignments/{id}/cancel | ok | ok (409 on the second) | ok | ok | n/a | ok (row kept) | n/a |
| POST /employees/{id}/contracts | ok | ok (S11) | ok | ok | ok (cap L, 422) | ok | n/a |
| POST /contracts/{id}/cancel | ok | ok (409) | ok | ok | n/a | ok | n/a |
| POST, PATCH, DELETE /contract-types | ok | ok (unique name, 409) | ok (`master-data:manage`) | n/a (not company data) | ok (months 1 to 1200) | ok (RESTRICT FK refuses a used type) | n/a |
| Jabatan job | ok (reads the database) | ok (idempotent) | n/a | n/a | n/a | n/a | n/a |
| Expiry job | n/a | ok (unique notice key) | n/a | ok (company scope in the recipient query) | n/a | n/a | n/a |

## Frontend file in the range (frontend-security-review)

The range holds one file under `apps/web/src`: `apps/web/src/lib/api-paths.ts` (commit `4f659e0`, the contract lock of ARC). It adds 15 entries to the static map of the paths and methods that the BFF may call (`/api/app/employee/*` and `/api/app/organization/*`). It holds no logic, no secret, and no URL from a user. The BFF refuses a path or a method outside the map, so an entry only allows a call that the spec already defines. `bun scripts/check-parity.ts --strict` reports 0 error and 0 warn (spec, Go, and web agree). Nothing else of `apps/web` changed on this track. No finding.

Remediation: item 1 fixed in `4982dc6` (test first, RED: 1 failure, status 422). Item 2 fixed in `855d56e`. Item 3 fixed in `4b55f25` (test first, RED: 1 failure). Items 4 to 8 accepted, no change. Items 6 to 8 go to ARC in the report of the worker.

Re-review: checked again after the fixes with the full `bun run --cwd apps/api test` (exit 0, parity green), `bun run --cwd apps/api gate` (0 issues), `bun scripts/check-parity.ts --strict` (0 error), and this scan:

`bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD` printed: `security-quality: PASS (218 changed files, 2 security scope(s))`.

Status: PASS
