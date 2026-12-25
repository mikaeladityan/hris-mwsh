# Security review: time off, track be-permohonan (T52)

Branch: `feature/time-off-be-permohonan`. Plan: `docs/plans/2026-12-24-time-off.md` (T52). Reviewed diff: the track commits T43 `a4ff9ec4`, T44 `857de788`, T84 `1770acf0`, T45 `cf872eda`, T46 `ac6ad761`, T86 `c6dfe5a9`, T47 `192733bf`, T48 `4aebc011`, T49 `8b374db8`, T50 `7b23ff16`, T51 `230979db`, T85 `054eafe8`, and the small fixes and amendments between them (A4 to A8). Check base: `7c20a275` (the Platform SHA).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api (internal/modules/permohonan, internal/platform/{attendanceports,timeoffports,jobs}, internal/parity, migrations 00049 to 00051)
Skill: backend-security-review
Findings: no high and no medium finding. 3 low findings, all accepted with an owner: L1 (the overtime inbox routes are not mounted yet, owner T66 and T67), L2 (the module routes answer 404 in the real app handler until T66 mounts them, owner T66), L3 (`canRead` reads the subordinate tree for each detail read of an approver, bounded by the number of employees, owner T66 evidence). Details are below.
Remediation: none needed in this track. L1 to L3 move to the be-wire tasks.
Re-review: the code review tobp2-r1 (REVISE) led to fixes in three batches. Batch 3 (slices s34 to s49) changed these security-relevant paths, each with a test: the HR preview and form-options read the company scope check and the data in one repeatable-read snapshot, so an employee who moves between the two reads cannot leak (S05, BR11); the attachment audit line names the attachment id (BR22, AB15); the resubmit parent is read by id and employee in one query, so a foreign header is never read (BR9, S05); a path in an attachment name is refused with 422 from the raw multipart header (AB8, S19); the page window and the list offset cannot overflow or wrap (S22); a failed waiting count makes the inbox partial instead of a null count with partial false. No finding of this review changed in severity: still no high and no medium finding. The batch 3 run did not run `check:security` or the full gates (user decision 2026-12-23, CI only, temporary deviation): CI runs them on the branch head, and the evidence of the first run stays above. Batch 4 (review r1 Q1 and Q2, user decisions of 2026-12-25) changed two paths, each with a test: the BR13 chain read of the approved days goes on range by range on an open side, up to 732 calendar days each side, so the read is bounded and an employee who works on Monday only cannot slip under the attachment duty (BR13, AB8; the number is now 3); the review window of a back-dated request is read from the Settings key `permohonan.expire_after_days` through the production reader, and a missing value fails the expire job closed (BR18, BR23). Neither change adds a route, a permission key, or a query. Still no high and no medium finding. Review tobp2-r2 batch 1 (slices s01 to s15; one high, medium, and low findings, all accepted) changed these security-relevant paths, each with a test: a failed submit deletes the stored attachment objects only when the transaction surely rolled back, and keeps them when the COMMIT result is unknown, so a row never points to a deleted object (D03, s9-F1); the case check of property names goes into nested objects and array elements (AC29, s1-F1); a failed savepoint rollback of the punch opener is an error, not a silent success (D03, s2-F1); the HR list date filter of a CANCELLATION tests the two bounds on one chosen claim day (BR17, s4-F1); the notice to a named Atasan needs `permohonan:approve` and the company scope, through the key holders of the platform, so the notice text cannot reach an account with no right to read the request (S05, BR20, s10-F1); the list offset beyond the 32-bit range answers an empty page (s12-F1); the BR13 chain walk stops at the first and the last approved date of the type, which replaces the fixed 732-day bound of batch 4 and adds one read-only query (BR13, s14-F1). The other findings changed tests only. This batch ran the module tests, archtest, parity, sqlc diff, and lint locally; CI runs the full gates on the branch head (user decision 2026-12-23, temporary deviation). No route and no permission key changed. Still no high and no medium finding open. Review tobp2-r3 batch 1 (slices s00 to s03; four medium and two low findings, all accepted) changed these security-relevant paths, each with a test: the case check of property names reads every occurrence of a repeated property, so a wrong-case field in the first of two `days` arrays no longer passes (AC29, s0-F1); a failed submit now also deletes the stored attachment objects when PostgreSQL itself refuses COMMIT, because the transaction surely aborted, and still keeps them when the COMMIT answer is lost (D03, s1-F1). The other findings changed tests only: the BR10 duplicate with a failed savepoint rollback (s0-F2), the AC29 overlap tied to the second decision and a release of the held applier on every path (s2-F1, s2-F2), and the BR13 bounds with two different approved dates (s3-F1). No route, permission key, or query changed. Still no high and no medium finding open.
Status: PASS

## Entry points reviewed: 17 routes

The module registers 17 routes in `routes.go` (`mount`). Each chain is Authenticate, RequireActive, the permission step, the body limit where the route has one, and Validate (S01).

| Route | Gate | Note |
|---|---|---|
| `GET /me/form-options` | none (S01 exact pair) | employee read from the token |
| `POST /me/requests/preview` | none, rate limit, 64 KiB | |
| `POST /me/requests` | `ForbidActAs`, rate limit, 16 MiB | multipart; `UploadPaths()` lists it |
| `GET /me/requests`, `GET /me/requests/{id}`, `GET /me/requests/{id}/attachments/{aid}` | none | own rows only |
| `POST /me/requests/{id}/cancel`, `.../cancellations` | `ForbidActAs`, rate limit, 64 KiB | |
| `GET /inbox` | `RequireAnyPerm` (approve, hr-step approve, overtime order approve, overtime hr-step approve) | |
| `GET /requests` | `permohonan:read` | company access list |
| `POST /requests`, `POST /requests/preview`, `GET /form-options`, `GET /lookups/employees` | `permohonan:create:onbehalf` | create also `ForbidActAs`, rate limit |
| `GET /requests/{id}`, `GET /requests/{id}/attachments/{aid}` | `RequireAnyPerm` (read, approve, hr-step approve) | service read scope |
| `POST /requests/{id}/decisions` | `RequireAnyPerm` (approve, hr-step approve), `ForbidActAs`, rate limit | |

The 8 `/me/` routes equal the 8 pairs of the S01 and BSEC001 catalog (T80). Every key matches the `x-permission` of `packages/contract/openapi/paths/permohonan.yaml`. The two overtime inbox operations (`GET /inbox/overtime-orders/{id}` and `POST .../decisions`) have no route yet and stay in `timeOffPendingOperations` (finding L1).

## Point checks (backend-security-review)

1. **No route without a gate (BSEC001, S01).** The `route` helper adds Authenticate, RequireActive, the permission step, and Validate to every pattern. The only gate-free routes are the 8 exact `/me/` pairs. A write `/me/` route and every write HR route also chain `ForbidActAs`. Result: pass.
2. **Subject from the token (S10).** `handler_me.go` reads the employee with `ownEmployee` (the account of the token). The body carries no employee for a `/me/` route. The on-behalf routes take the employee from the body but call `employeeInScope` first, and `CreateOnBehalf` sets `OnBehalf` and `CreatorAccountID` from the token. The server computes status, reference, steps, and timestamps. Result: pass.
3. **Organization scope and IDOR (S05, AB5, AB11).** `readableRequest`, `employeeInScope`, `ListHR`, and the decision read the company access list now (`rbac.CompanyScope`). A missing row and an out-of-scope row give the same 404. `canRead` then needs `permohonan:read`, or a step that names the caller, or the subordinate tree. `signAttachment` reads the attachment by (id, request id), so an attachment id of another request gives 404. Result: pass, with finding L3.
4. **Maker and checker (S14, BR5).** `authorizeStep` refuses the requester account and the creator account for both step kinds. An `ATASAN` step needs the queue key and the stored employee (`approval.CanDecide`). A `KEY` step needs the key of that step. The inbox queries exclude the own requests of the caller. Result: pass.
5. **Idempotency (S11).** Create stores `created_by_account_id` + `idempotency_key` + `request_hash` on the request row with a unique index (migration 00046). Decide, cancel, and cancellation use `permohonan_commands` with the account, scope, key, target, and body hash. Each runs under the command-key advisory lock (namespace 7_312_005) before the replay read. A replay returns the first result. Another target or body gives 409 `IDEMPOTENCY_CONFLICT`. Result: pass. DB tests of this are CI only.
6. **Races and state (D03, D12, D14).** A decision locks the header with `LockPendingRequest`, then the step, then the employee lock (T86), the order of `flow.md`. `DecideCurrentStep` is a conditional update; no row means 409 `STALE_STEP`. Submit takes the employee lock before the claim check. The jobs use `LockPendingRequestSkipLocked` per item in its own transaction. No check-then-act without a lock or a unique index. Result: pass.
7. **Money and balance (S12, S13).** The module holds and releases leave through the `Ledger` port inside the caller transaction. It writes no ledger row itself, and the ledger has no update or delete path (T41). Units are positive by the `permohonan_time_off_units_check`. Result: pass.
8. **SQL (D04, D05, D09, S22).** All SQL is in `queries.sql`; the generated `store/` is from sqlc. The HR list sorts with a fixed branch of the query for a closed key list. The lookup escapes `%`, `_`, and `\` before `ILIKE`. Every inbox, expire, escalate, lookup, and list statement has a `LIMIT`. The statements without a limit read the rows of one request (at most 11 steps, 3 files, 366 day claims). The names of a page come from one `ANY` statement. Result: pass.
9. **Input (H02, H03, S06).** Every route has Validate. The write routes have a body limit (64 KiB; 16 MiB for create, computed from 3 files of 5 MiB). The decision checks the key length (64), the note length (500), the decision value, and the step order. Result: pass.
10. **Files (S19).** The create route checks the count and size of the attachments and the attachment type before it stores. The download is a presigned URL with a short TTL and a storage key read from the database. An HR reader who is not the owner writes one activity line for each URL (BR22). Result: pass.
11. **Data exposure (H04, E04, S03).** Responses are mapped contract types. The lookup returns id, number, and name only. Errors use `domainError`, `httpx.Conflict`, `httpx.Forbidden`, and `httpx.Storage` with fixed Indonesian text. Database errors are wrapped with `%w` and never go to the client. Activity lines hold the reference, the kind label, and the employee name from the database; no free user text and no token. Result: pass.
12. **Rate limit (S15, S22).** The preview, create, cancel, cancellation, and decision routes share the `permohonan-write` bucket of 60 for each minute. The 60 s request timeout stays on. Result: pass.
13. **Jobs (J04, J06).** The expire and escalate jobs take no args from a client; they read candidates from the database and act in one transaction for each item. The system actor email is a constant. Result: pass.
14. **Migrations 00049 to 00051 (D13).** They add a schedule rule code, the attendance link to the overtime order, and the decline note, each with its constraint. Migration tests pin them. This track did not edit an old migration. Result: pass.
15. **Generated files (BSEC).** `store/queries.sql.go`, `models.go`, and `api.gen.go` come from sqlc and oapi-codegen. `go tool sqlc diff` and the parity checks run in CI (probe C5). Result: pass (CI proves it).
16. **Secrets and outbound calls (S03, S21).** The diff adds no config, no dependency, no secret, and no outbound HTTP call. The storage presign is the only external contact. Result: pass.

## Findings

| ID | Severity | Rule | Where | Disposition |
|---|---|---|---|---|
| L1 | low | S01, API9 | `routes.go` (mount comment); `registered_test.go` | Accepted. The two overtime inbox routes wait for the `approvalinbox` port to carry the order fields. They have no route, so no gate gap exists. Owner T66 and T67 (be-wire). The pending list stays until then. |
| L2 | low | S24 | `internal/app`; `timeOffUnmountedPrefixes` | Accepted. The module is not mounted in the app handler, so the 17 routes answer 404 until T66. No exposure in the meantime. Owner T66. |
| L3 | low | S22, D09 | `service_hr.go` `canRead` → `teamDepth` | Accepted. For a holder of `permohonan:approve` without `read`, a detail read computes the subordinate tree (carried over from platform L1). The tree is bounded by the number of employees and runs once for each read, not for each row. T66 records the query count in its evidence. |

## Backend checklist (backend-security-review)

### 0. Business rules
The module docs name BR1 to BR25. Each rule has a test in the service, route, job, or port test files of this track (`service_*_test.go`, `service_*_db_test.go`, `routes_*_db_test.go`, `job_*_test.go`, `ports_*_test.go`). DB tests are CI only. The QA white-box task T124 maps each BR to `path:line`.

### 1. Authorization (S01, S05)
17 routes gated; see the route table and point checks 1 to 4. Route tests cover 401 and 403 and the own-row scope of `/me/` (`routes_me_db_test.go`, `routes_hr_db_test.go`, `handler_me_test.go`, `handler_hr_test.go`).

### 2. SQL (D04, D05, D09)
Point check 8.

### 3. Input (H02, H03, S06)
Point check 9.

### 4. Data exposure (H04, E04, S03)
Point check 11.

### 5. Configuration (S04, S07, S08)
No config, secret, dependency, or environment change. `go.mod` and `package.json` are not in the track diff.

### 6. Jobs and integrations (J04, J06, C04)
Point check 13. The presign runs outside the decision transaction path of the write; it is a local signing call.

### 7. Organization scope (S09)
The company access list applies to every read and write (point check 3). The change adds no tenant boundary.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
Point checks 2, 4, 5, 6, 7, and 10.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
`/api/app/*` keeps the Bearer access token. No new route group, no debug route, no outbound call. Cost: findings L2 and L3.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /me/requests | ok (S10: employee from token) | ok (S11 unique index) | ok (own row only) | ok (404) | ok (units check, day cap) | n/a | ok (S19) |
| POST /me/requests/{id}/cancel, /cancellations | ok (S10) | ok (S11 command) | ok (own row only) | ok (404) | n/a | ok (cancellation is a new request, no edit of an approved row) | n/a |
| POST /requests | ok (scope check, creator from token) | ok (S11) | ok (403 without the key) | ok (404) | ok | n/a | ok (S19) |
| POST /requests/{id}/decisions | ok (step from the database) | ok (S11 command, 200 replay) | ok (403; maker refused) | ok (404) | n/a | ok (409 when not PENDING) | n/a |

## Coverage (owasp.md)

- Idempotency: not found. Create, decide, cancel, and cancellation each carry a key with a unique index or a stored command (point check 5).
- Race conditions: not found. Header lock, employee lock, command-key lock, and conditional updates (point check 6).
- N+1: not found. The inbox, the list, and the names use one statement for each page. Finding L3 is one read of the tree for each detail read, low and accepted.
- API1 object level authorization: not found. Every id read goes through the scope and key rule (point check 3).
- API2 authentication: n/a. No credential change.
- API3 object property level authorization: not found. `can_decide` is computed for the caller; the lookup returns three fields.
- API4 resource consumption: found, low, accepted (L3). Body limits, rate limit, and `LIMIT` on each list hold.
- API5 function level authorization: not found. Each route has its key or the S01 exact pair.
- API6 sensitive business flows: not found. A request never leaves with no waiting step, and the maker never decides.
- API7 SSRF, API10 unsafe consumption: n/a. No outbound call to a user URL.
- API8 misconfiguration: n/a. No config change.
- API9 inventory: found, low, accepted (L1, L2). Two operations have no route yet, and the module is not mounted.
- A01 access control, A03 injection, A04 insecure design, A09 logging: not found.
- A02 crypto, A05 misconfiguration, A06 components, A07 authentication, A08 integrity, A10 exceptional conditions: n/a. No change. The archtest A08 rule runs in CI.

## Observations

- O1: `timeOffPendingOperations` in `internal/parity/registered_test.go` lost the operations that T50 and T51 register (user decision 2026-12-25). Two permohonan operations remain, listed in L1.
- O2: DB tests of this track run in CI only (user decision 2026-12-23, temporary deviation). Verification: CI only. This review read the code and ran no Go test.
- O3: The track branch holds merges of `feature/time-off` and `origin/staging` with employee app changes. They are outside this track and carry their own evidence files.

Status: PASS
