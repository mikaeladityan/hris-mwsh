# Security review: company-access-scope (be)

Branch: `feature/company-access-scope-be`. Plan: `docs/plans/2026-12-22-company-access-scope.md`. Reviewed range: `e3ad584..HEAD` (HEAD is the commit that holds this file).
Reviewer: claude:sonnet-5-5 (BE worker, task T20). This is a self-review of the builder. It does not close the CODE gate.

Scope: apps/api/internal/platform/activity, apps/api/internal/platform/rbac, apps/api/internal/platform/accountadmin, apps/api/internal/platform/db, apps/api/internal/modules/activitylog, apps/api/internal/modules/user, apps/api/internal/modules/rbac, apps/api/internal/modules/employee, apps/api/internal/modules/organization, apps/api/internal/modules/settings, apps/api/internal/modules/me, apps/api/internal/modules/auth, apps/api/migrations/00011_logging_activities_company.sql, apps/api/migrations/00012_logging_activities_company_idx.sql, packages/contract/openapi
Skill: backend-security-review

The range holds the contract lock commit 81300d0 (migrations 00011 and 00012 and the contract), because `check:security` needs a backend evidence file for a migration.
Verification is CI only (user decision 2026-12-23): no test, gate, or `check:*` script ran in this review. The review is a read of the code and the queries, plus `go build`, `go vet`, `gofmt`, and `sqlc generate` and `sqlc diff` (exit 0).

Routes reviewed: every route of `activitylog` (3), `rbac` (the full route table, with the 11 write routes that got a second guard), and `user` (11), plus the `me` act-as routes whose log rows changed. Workers reviewed: 2 (the daily start job of `employee` and the Jabatan sync of `organization`, both only for their log rows).

Findings: no 🔴. 🟡 1 the scoped list merge held full rows (service.go, S22) fixed in 9998f00. 🟡 2 `PATCH /rbac/accounts/{id}/role` writes its log row after the commit and untagged (handler_account.go:49, S02, BR-L8), accepted (T15 acceptance, for O7 and the CODE review). 🟡 3 `x-permission` of the 11 rbac write routes and of the two clean routes names one key, the guard needs two (S01 documentation), routed to ARC. 🟢 1 to 🟢 4 accepted. Details below.

### 🟡 Should fix

1. **apps/api/internal/modules/activitylog/service.go (`listScoped`) and queries.sql (`ListActivityLogsScopedBranch`) — the merge held full rows (S22, D10). Disposition: accepted and fixed in 9998f00.**
   Each branch statement returned full rows (`description` too) with `LIMIT skip + take`, and the window is at most 10,000. A reader with N companies and a deep page held N × 10,000 full rows in memory for one request. Repeated requests make a memory DoS vector that grows with the access list.
   Fix applied: a branch returns `id` and `created_at` only. Go merges the keys. One read, `ListActivityLogsByIDs`, loads at most 500 rows (the page) with the company code. The ids come from the scoped branches only, so the second read shows no row outside the scope. The memory bound is now N × 10,000 keys.
   Open point for the CODE review: the benchmark of `docs/benchmarks/company-access-scope.md` measured the branch with full columns. The narrower select keeps the same index and filters. CI or the next benchmark run confirms the plan.

2. **apps/api/internal/modules/rbac/handler_account.go:49 — `PATCH /accounts/{id}/role` logs after the commit, with no company tag (S02, BR-L8). Disposition: accepted and fixed in the CODE round 1 commit "write the role change log row in its transaction" (`AssignRole` now logs with `LogTxCompanies`; tests in `role_log_tx_test.go`). The text below is the finding as reviewed.**
   The handler calls `h.svc.logActivity` (fail-safe `Log`) after `AssignRole` returns. The write and the row are not in one transaction (S02), so a crash between them loses the row. The row is untagged, so only the all-companies reader sees it (fail closed, AB-L5).
   This behavior existed before this change. It is not a new regression. The fix needs `AssignRole` to take the activity writer and log in its transaction with the companies of the account, as the user and rbac company routes do.

3. **packages/contract/openapi/paths/rbac.yaml and activity-log.yaml — `x-permission` names one key where the route chain needs two (S01, H01). Disposition: routed to ARC (contract owner); not an exploitable flaw.**
   The 11 rbac write routes and the two `activity-logs/clean` routes chain `RequirePerm(key)` and then `RequirePerm(company:access:all)`. The spec names the first key only. The guard is the authority, and an under-documented key does not open a route. The BFF permission map reads the spec, so a frontend gate could show a button that answers 403. The contract is outside the BE track, so I did not touch it.

### 🟢 Notes (accepted lows)

1. **Untagged rows are fail closed by design (BR-L2).** A caller that forgets a tag gives a row that only the all-companies reader sees. The caller table of BR-L8 (flow.md) lists every caller. The review below checks each one.
2. **apps/api/internal/modules/me/actas.go (`logForCompanies`) — a failed read of the target companies writes an untagged row.** It logs the read error. A transient database error leaves a row visible to the all-companies reader only. This is the fail-closed direction.
3. **The platform guard (`guard.go`) writes the act-as end row on the expiry path with an email only (`LogFor`).** The row is untagged. The design lists it (flow.md). No change needed.
4. **A hard delete of a company leaves tagged rows with a dangling id (data.md, Data rules).** Such a row is visible to the all-companies reader only, with an empty `company_code`. No change needed.

## Checklist

### 0. Business rules
The company scope rules of activity-log (BR-L1 to BR-L9), rbac, and user each have a named test in the T9 to T19 commits (a rule-by-rule table is for the O7 gate) (`activity_company_test.go`, `scope_test.go`, `merge_test.go`, `write_guard_test.go`, `account_scope_test.go`, `list_scope_test.go`, `mutation_scope_test.go`, `create_scope_test.go`, and the `tag_company_test.go` files of the six modules). The tests run in CI. No rule is without a test.

### 1. Authorization (S01, S05)
- Every route of the three main modules has `Authenticate`, `RequireActive`, then `RequirePerm` (activitylog and user: `routes`; rbac: `route` helper), then `d.Validate`.
- The 11 rbac write routes and the two clean routes add `RequirePerm(company:access:all)` after the first key (BR-R2, BR-L6). `GET /rbac/accounts` and `PATCH /rbac/accounts/{id}/role` and the company routes keep one key and scope in the service (404 for a hidden account, AC-R3, BR-R4).
- The scope comes from `rbac.CompanyScope(ctx, db, auth.User)` in the service, read from the database per request, never from the token or the body (S10). In an act-as session it is the scope of the target.
- Out of scope gives the same 404 as an unknown id, and the 404 comes before the 403 of a state rule (`TestAC5_ReadingAnAccountOutsideTheScopeAnswersLikeAnUnknownId`, `TestACR3_...`, `TestBRR2_...`, `TestAC7_AnIdOutOfScope...`).
- The `me` act-as routes keep their guards. `forbid-act-as` stays on the resume route.

### 2. SQL (D04, D05, D09)
- All new SQL is in `queries.sql` and generated by sqlc. `sqlc diff` exit 0. A grep of the diff finds no `fmt.Sprintf` into SQL and no advisory lock (no new lock namespace, D14).
- N+1 (D09): the scoped list sends one statement per company in one `pgx.Batch`. The number of statements is the size of the access list, never the number of rows (data.md, decision D02-A). The writer inserts one row per company with one `INSERT ... unnest` statement (N4). No query runs in a loop over rows.
- Search and email filters are bound parameters (`db.SubstringSearchText` escapes `%`, `_`, `\`).
- Every list read has a hard bound: the branch `LIMIT row_window` (at most 10,000), the page read of at most 500 ids, the count `LIMIT 10001` (S22, D10).
- The migration `00012` is `-- +goose NO TRANSACTION` with one `CREATE INDEX CONCURRENTLY IF NOT EXISTS` statement and the matching `DROP INDEX CONCURRENTLY`. The file comment says to drop an INVALID index of the same name before a rerun.

### 3. Input (H02, H03, S06)
The change adds one request field: `company_ids` on the user create (spec `maxItems`, each id bounded, a unique list). The activity-log list keeps its query schema and `CheckListWindow` (D10). No new body without `BodyLimit`.

### 4. Data exposure (H04, E04, S03)
- The list item has one new field, `company_code` (null for an untagged row). It shows the code of the company of the row only for a visible row. The page read joins the code on rows that the scoped branches returned.
- No count or search oracle (BR-L4): the scoped count reads `company_id = ANY(scope)` and the capped count counts visible rows. A filter that matches only hidden rows gives an empty page and a zero total, the same as no match (`TestACL5_ATextSearchNeverLeaksARowOfAnotherCompany`, `TestACL6_TheScopedCountIsCappedOverVisibleRows`).
- Log descriptions carry the same texts as before (number, id, state names). No new personal value. The writer strips control characters.
- Errors carry no database text.

### 5. Configuration (S04, S07, S08)
No new variable, secret, or dependency. `go.mod` is unchanged, so `vulncheck` and `check:audit` do not apply.

### 6. Jobs and integrations (J04, J06, C04)
No new job and no outbound call. The daily start job and the Jabatan sync write their log row in the job transaction with the company of the employee. The retention delete and the clean stay system-level and company-blind (BR-L6). The measured cost of the new index on the delete is +1.2 ms per 1,000 rows (benchmark, Fix options).

### 7. Organization scope (S09)
The change adds an access list inside one deployment. A company is a level of the organization, not a tenant (ADR 0035). It claims no isolation between deployments.

### 8. Fraud and integrity (S10–S19, D12–D14)
- The actor and the companies of a log row come from the server (token user, the row of the touched record, the account list), never from the body (S10, BR-L5).
- A row written in an act-as session keeps the real actor email and carries the companies of the target (AC-L8).
- Log rows of a write are in the transaction of the write (S02) in every caller of the change except the one in 🟡 2. The act-as grant lines log in the grant transaction and a forced trigger failure leaves no row (`grant_log_tx_test.go`).
- The company access list replace logs the union of the companies before and after the change in its transaction. The replace keeps its idempotency key.
- A company row is fixed at write time. No path updates the tag.
- The read transaction of the scoped list sets `plan_cache_mode` with `SET LOCAL`, so the setting ends with the transaction.

### 9. Identity, outbound calls, cost, surface (S20–S26)
- No new credential and no new route group.
- Cost (S22): see 🟡 1 and the benchmark. The residual cost of a filter that matches no row in a dense company is about 376 ms at 5,000,000 rows. ARC accepted it (data.md, decision D02-A, AB-L6).
- No debug route. User values reach logs as attributes.

## Caller review of the writer (BR-L8)

| Caller | Tag | Checked |
|---|---|---|
| user (8 sites) and grant | companies of the account | in the write transaction |
| rbac company routes, replace | union of before and after | in the transaction |
| rbac `PATCH /accounts/{id}/role` | none (🟡 2) | after the commit |
| rbac division, position, Jabatan, permission | none (global) | by design |
| employee create, edit, status, daily start | company of the employee | in the transaction |
| organization assignment, contract, Jabatan sync | company of the employee | in the transaction |
| organization contract type | none (global master data) | by design, comment in the file |
| settings company, location, version, change | company of the scope target | in the transaction |
| settings reference list item, global value | none | by design |
| me act-as start, resume, end | companies of the target | after the Redis write (fail safe) |
| me profile, password, push; auth login, logout, refresh; guard expiry | none | by design (BR-L2, AC-L4) |
| activitylog clean and retention | none | by design |

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| GET /activity-logs | ok: the scope comes from the database, not the query (S10) | ok: read only | ok: 403 without `activity_log:read` | ok: a hidden row never shows and never counts (BR-L4) | ok: window bound 10,000 and page bound 500 (S22) | n/a | n/a |
| POST /activity-logs/clean | ok: the cutoff comes from the server | ok: one job under its lock | ok: 403 without the second key (BR-L6) | n/a: deletes all rows by design | n/a | n/a | n/a |
| rbac write routes (11) | ok: the actor is the token user | ok: idempotency keys unchanged | ok: 403 without `company:access:all` (BR-R2) | n/a: global data | n/a | n/a | n/a |
| PATCH /rbac/accounts/{id}/role | ok | ok: the same role is a no-op write | ok: 403 without `system:account:assign` | ok: 404 for a hidden account (BR-R4) | n/a | n/a | n/a |
| PUT /rbac/accounts/{id}/companies | ok: the actor cannot grant a company outside its own list | ok: idempotency key | ok: 403 | ok: 404 for a hidden account | n/a | n/a | n/a |
| user create, profile, role, status, reset, hard delete | ok: `company_ids` checked against the actor scope (404 before validation) | ok: create keeps its idempotency key | ok: 403 | ok: 404 for an out-of-scope id (AC5, AC7) | n/a | n/a | n/a |
| POST /me/act-as/session | ok: the target comes from the path id and is checked for rank and company | ok: a start replaces the old session | ok: capability guard | ok: 404 for a hidden target (T11 eligibility) | n/a | n/a | n/a |

### Coverage (owasp.md)
- Idempotency: n/a: the change posts no balance, money, or document. The user create and the company list replace keep their existing keys.
- Race conditions: not found: checked that the scope is read in the request transaction path and that the company writes keep their existing locks; no new lock was added.
- N+1: not found: checked the scoped list (statements bounded by the access list, one batch), the writer (one `unnest` insert), and the rbac list counts (one query). Hand review; HRIS has no statement counter (T09).
- A01 Access control / API1 / API5 / API7: found: 🟡 3 (spec documents one key of two). Checked: the two guards on 13 routes, 404 for a hidden record, scope read from the database, act-as scope of the target.
- A02 Misconfiguration / API8: not found: checked that no config, header, or route group changed.
- A03 Supply chain: not found: no dependency change (`go.mod` unchanged).
- A04 Cryptography: n/a: no secret or cryptographic code changed.
- A05 Injection: not found: sqlc only; filters are bound and escaped; no user text in SQL or in a log message string.
- A06 Insecure design / API6: found: 🟢 1 (fail closed untagged rows). Checked: the abuse-case walk above and the AB-L rows of the module docs.
- A07 Authentication / API2: not found: no authentication code changed; login rows stay untagged by design.
- A08 Data integrity: found: 🟡 2 (log after the commit on one route). Checked: the other callers log in the write transaction.
- A09 Logging and alerting: found: 🟡 2. Checked: every mutating caller of the writer has a tag or a reason for none (caller table).
- A10 Exceptional conditions: found: 🟢 2 (a failed company read writes an untagged row). Checked: a failed batch statement fails the request, and a failed log in a transaction rolls the write back.
- API3 Object properties: not found: `additionalProperties` unchanged; the response gains `company_code`; no client-set owner or company tag.
- API4 Resource consumption: found and fixed: 🟡 1 (full rows in the merge, 9998f00). Checked: window, page, and count bounds; the residual no-match cost is accepted (D02-A).
- API9 Inventory: found: 🟡 3 (`x-permission` lists one key). Checked: no route added or removed; the route table and the spec keep the same paths.
- API10 Third-party APIs: n/a: no outbound call.

Remediation: 🟡 1 fixed in 9998f00 (key-only branches and one read by id). 🟡 2 accepted at T15 and left to the O7 gate and the CODE review (fix: log in the `AssignRole` transaction with the account companies). 🟡 3 goes to ARC (add the second key to `x-permission`). 🟢 1 to 🟢 4 accepted as is.

Re-review: CI only. No test, gate, or `check:security` scan ran in this session (user decision 2026-12-23). The scan, `bun scripts/check-parity.ts --strict`, and the Go tests run in CI on this commit. The checks that ran here: `go build ./...`, `go vet` of the changed packages, `gofmt -l`, and `go tool sqlc generate` and `go tool sqlc diff` (exit 0). O7 reads the CI output.

Status: PASS
