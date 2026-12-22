# Security review: settings backend, T8 to T17 (be-settings, T18)

Branch: `feature/settings-be`. Reviewed diff: `git diff d6d69ec..HEAD -- apps/api scripts` (HEAD ac5e209).
Reviewer: claude:sonnet-5-5 (Orca worker, BE position), skill `backend-security-review`.

Scope: apps/api/internal/modules/settings, apps/api/internal/modules/rbac, apps/api/internal/platform/rbac, apps/api/internal/platform/settings, apps/api/internal/platform/db, apps/api/internal/platform/notify, apps/api/internal/platform/config, apps/api/internal/platform/jobs, apps/api/internal/app, apps/api/internal/archtest, apps/api/cmd

Skill: backend-security-review

Section result: T14 first version (commit fbdea14) covered the pending change, workflow version, and approval limiter routes. This version replaces it and covers the whole diff of T8 to T17. The T14 findings stay valid: none.

## Routes reviewed

All routes of `apps/api/internal/modules/settings/routes.go` (31) and the three company routes of the rbac module. Chain column: A = `Guard.Authenticate`, R = `Guard.RequireActive`, P = `RequirePerm`, V = `d.Validate`. S02 column: the activity log of the mutating handler.

| Route | Chain | Key | S02 |
| --- | --- | --- | --- |
| GET /parameters | A R P V | `settings:read` | n/a (read) |
| GET /parameters/{key} | A R P V | `settings:read` | n/a |
| GET /parameters/{key}/versions | A R P V | `settings:read` | n/a |
| GET /parameters/{key}/impact | A R P V | `settings:manage` | n/a |
| POST /parameters/{key}/versions | A R P V | `settings:manage` | `service_version.go:639`; sensitive: `service_change.go:289` |
| PUT /parameters/{key}/versions/{versionId} | A R P V | `settings:manage` | `service_version.go:755`; sensitive: `service_change.go:289` |
| POST /parameters/{key}/versions/{versionId}/cancel | A R P V | `settings:manage` | `service_version.go:836`; sensitive: `service_change.go:289` |
| GET /history | A R P V | `settings:read` | n/a |
| GET /scope-targets | A R P V | `settings:read` | n/a |
| GET /changes, GET /changes/{changeId} | A R P V | `settings:read` | n/a |
| POST /changes/{changeId}/approve | A R P ForbidActAs RateLimit V | `settings:approve` | `service_change.go:849` |
| POST /changes/{changeId}/reject | A R P ForbidActAs V | `settings:approve` | `service_change.go:849` |
| GET /workflows, /workflows/{key}, /workflows/{key}/versions, /workflows/{key}/versions/{versionId} | A R P V | `settings:read` | n/a |
| POST /workflows/{key}/versions | A R P ForbidActAs V | `settings:manage` | `service_change.go:289` (shared `submit`) |
| GET /templates, /templates/{key}, /templates/{key}/versions | A R P V | `settings:read` | n/a |
| POST /templates/{key}/versions | A R P ForbidActAs V | `settings:manage` | `service_change.go:289` (shared `submit`) |
| GET /companies, /locations, /reference-lists/{kind}/items | A R P V | `master-data:manage` | n/a |
| POST, PATCH, DELETE /companies, /companies/{id} | A R P V | `master-data:manage` (create and delete also need `company:access:all` in the service) | `service_masterdata.go:175, 221, 253` |
| POST, PATCH, DELETE /locations, /locations/{id} | A R P V | `master-data:manage` | `service_masterdata.go:387, 449, 479` |
| POST, PATCH, DELETE /reference-lists/{kind}/items, /items/{id} | A R P V | `master-data:manage` | `service_masterdata.go:591, 644, 669` |
| GET /lookups/companies | A R V (no P) | none, BSEC001 named exception (ADR 0036 decision 8) | n/a (read) |
| GET /lookups/locations | A R V (no P) | none, same exception | n/a (read) |
| GET /lookups/reference-lists/{kind} | A R V (no P) | none, same exception | n/a (read) |
| GET /api/app/rbac/accounts/{id}/companies | A R P V | `system:account:assign` | n/a (read) |
| PUT /api/app/rbac/accounts/{id}/companies | A R P BodyLimit V | `system:account:assign` | `handler_account.go` (`logActivity`, skipped on replay) |

For task T29 (S01 rule text and the BSEC001 exception), the three lookup routes with no `RequirePerm` are:

- `GET /api/app/settings/lookups/companies`
- `GET /api/app/settings/lookups/locations`
- `GET /api/app/settings/lookups/reference-lists/{kind}`

Each is registered directly in `routes.go:115-120` with a full literal pattern. No helper hides the missing permission.

The catalog (`/parameters`) and the history have no write route. A write method on those paths gets 405 from the router (BR2, BR20).

## Orchestrator items

Each item: verdict, evidence, and a proposal when a change helps.

- **BE-1 (two lock namespaces on `settings_requests`): rejected as a security finding. One 🟢 nit.**
  Evidence: the table key is `(account_id, idempotency_key)` (`migrations/00003_settings.sql:434`). Settings locks 7_303_001 (`idempotency.go:17`) and rbac locks 7_304_001 (`service_account_companies.go:22`). Both read the row by account and key.
  - Sequential reuse of one key across the two modules: the second request finds the row. The hashes differ (`operation` prefix in settings, `account.companies.replace:` in rbac), so it answers 409 `IDEMPOTENCY_KEY_REUSED`. No bypass.
  - Parallel reuse by the same account of one key on a settings route and on the rbac PUT: the two locks do not exclude each other. Both read no row. The second insert hits the primary key. The error is not mapped (`wrap` in rbac and `begin`/`finish` in settings pass it up), so the client gets 500 and the transaction rolls back. There is no double effect.
  - Scope: the key is per account, so another account cannot collide.
  - Proposal: map `23505` on `settings_requests_pkey` to 409 in both `finish` and `InsertCompanyAccessRequest`, or use one shared namespace. Low value: the case needs a client that reuses one key on two endpoints at the same time.

- **BE-2 (cancel restores the previous end date): rejected. No finding.**
  Evidence: `FindPreviousVersion` selects the live version whose `effective_to` equals the start of the current version (`queries.sql:418-424`), so the link is exact, not a guess. `insertVersion` closes the open version with `effective_to = from` (`service_version.go:426`), and `correctVersion` moves `previous.effective_to` with `from` in both directions (`service_version.go:479-495`). After any number of corrections the equality `previous.effective_to = current.effective_from` still holds. A cancelled row is excluded by `cancelled_at IS NULL`. Cancel gives the previous version the end date of the cancelled one (`service_version.go:537-541`), so an open end is open again and a later version stays adjacent. A gap or an overlap is refused by the exclusion constraint (`mapVersionWrite`). The cancel runs under the scope lock (D14).

- **BE-3 (soft-deleted division in the reader): rejected. No finding.**
  Evidence: `scopeKeys` adds no level for a deleted division and goes on to its parent (`platform/settings/reader.go:183-205`). Test `TestResolveSkipsADeletedDivisionAndContinuesUp` (`reader_test.go:255`). A trigger raises the revision when `deleted_at` or `parent_id` changes (`migrations/00003_settings.sql:483-489`), so the cache is not stale.

- **BE-4 (404 equal for a missing and an out-of-scope company): confirmed. No enumeration.**
  Evidence: company reads and writes use one scope-filtered query (`GetCompany`, `UpdateCompany` with `scope_all` and `company_ids`) and answer `notFound("Perusahaan tidak ditemukan")` when no row matches (`service_masterdata.go:214, 238, 251, 362`, `service_workflow.go:112`). The same applies in rbac: the scope check runs before the 422 check (`service_account_companies.go:165-171`), so an actor with a limited scope gets 404 for an unknown and for an out-of-scope company alike. An actor with the all scope sees every company, so nothing hides.
  - Difference from the orchestrator text: the code message is `Perusahaan tidak ditemukan`, not `Perusahaan tidak ditemukan atau di luar akses Anda.` The message is the same for both cases, so there is no security effect. If `api.md` or `ui.md` quotes the longer text, one side needs a change (documentation task, not a finding).

- **BE-5 (lookup routes without `RequirePerm`): confirmed. Reference data only.**
  Evidence: the chain is Authenticate, RequireActive, Validate (`routes.go:115-120`). Each response item has four fields only: `id`, `code`, `name`, `active` (`service_lookup.go:44, 75, 98`). The queries return active rows only. Company and location queries filter by the company scope of the actor (`queries.sql:189-230`, `scope_all OR id = ANY(company_ids)`), including the count query, so the total leaks nothing. A `company_id` filter outside the scope returns an empty list with 200, the same as a company with no location. The reference list is global by design (BR32). An unknown `kind` answers 404. The page size has a window check (`handler.go:42`) and `LIMIT` in every query.

- **BE-6 (password step-up): confirmed, with a correction of the premise.**
  The password check is on **approve**, not on the sensitive create, correct or cancel (BR16, AC22). The maker's three writes use `idempotency_key` and the act-as block, with no password. This follows BR14 and BR16.
  Evidence for approve (`service_change.go:730, 914-929`): `auth.VerifyPassword` (argon2id) against the hash read from the database; a wrong password answers 401 `Kata sandi salah`; an empty password answers 422. The password is not in the request hash (`newRequest` gets the note only, line 699), not in the payload, and not in any activity or notification text (descriptions at `service_change.go:289, 849` carry the target key only; the error bodies carry fixed texts). A replay takes the `peek` path before the password check (`service_change.go:706`), so a replay returns the first answer and writes no second row. The limiter: see BE-7. The password check runs before the transaction, so no lock waits on argon2.

- **BE-7 (approval limiter): confirmed. No bypass.**
  Evidence: `config.go` default 10 per 300 s, and `Load` fails when a value is below 1 (`config_test.go`). `approveLimiter` falls back to the same defaults when the config is zero (`routes.go:26-33`). The limiter is on when `Env != "test"`, with `EnableBlocking: false` (a sliding window that refuses the call with 429). The identity is the account of a valid access token (`limits.go:97-104`), else the IP. The route refuses act-as before the limiter (`ForbidActAs`, `routes.go:77`) and again in the service (`service_change.go:688`), so an act-as session cannot use the target's account to start or decide an approval (BR37, AC50). The limiter runs after `RequirePerm`, so a 403 does not use the budget.
  - Note: `Env = test` turns every limiter off. Use that value on a test host only. This is the same rule as the existing limiters.

- **BE-8 (template bodies): confirmed. Plain text, JSON only.**
  Evidence: `WriteSuccess` and the error writer set `Content-Type: application/json; charset=utf-8` (`platform/httpx/errors.go:133, 138`, `response.go`). No handler renders HTML. The service parses only `{name}` placeholders and stores the rest verbatim (`service_template.go:25-48`). Unknown placeholders answer 422. The body is stored as a bound parameter. Rendering as text is the task of the web track (frontend security review).
  - Observation (🟢, not a finding of this change): the API sets no `X-Content-Type-Options: nosniff` header. A JSON response has no risk in a browser that does not call the API (BFF, ADR 0033).

- **BE-9 (expiry job and escalation job against a parallel decision): confirmed safe. One 🟢 nit.**
  Evidence: every end state is a conditional write with a row-count check (D12).
  - Approve: `DecideChangeStep` is conditional on `status = 'waiting'`, then `FinishChange` is conditional on `status = 'pending'`, and `n == 0` answers 409 and rolls the whole transaction back (`service_change.go:860-869`). If the expiry job commits first, the approve sees a started date and goes to the expiry branch, or its `FinishChange` finds 0 rows and rolls back. The apply never commits for an expired change.
  - Reject: the same, through `finishChange`.
  - Expiry: `ExpireBegunChanges` uses `FOR UPDATE SKIP LOCKED` and `AND c.status = 'pending'` (`queries.sql:936-954`). A change that a decision holds is skipped and runs in the next hour. It takes no scope lock, so it joins no lock cycle.
  - Escalation: `EscalateChangeStep` is conditional on pending, current step, waiting, and not yet escalated (`queries.sql:911-919`), so a double run notifies once.
  - 🟢 nit: the escalation `UPDATE ... FROM settings_changes c` does not lock the change row. If an expiry commits between the check and the notice, one escalation notice can reach a holder for a change that just expired. No data effect. Proposal: add `FOR SHARE` of the change row, or leave as is.

- **BE-10 (salary or personal data to a `settings:read` holder): rejected. No finding.**
  Evidence: the design lets every `settings:read` holder read all values and the history of the catalog (README Roles; `api.md:19`). `sensitive` marks maker-checker only, not hiding. No production catalog entry exists: the keys `test.max_items` and `test.rate` appear only in `archtest/testdata/` and in `_test.go` files, and the seed holds no personal data (N3, AC43). Every read that could show a company-bound value filters by scope: `ListVersions`, `CountVersions` (`queries.sql:295-380`), `ListHistory`, `CountHistory` (`queries.sql:550-585`), `ListChanges`, `CountChanges`, `ListWorkflowVersions`, `ListScopeTargets`, and `versionHead` for a single version (404). The impact preview needs `settings:manage`.
  - Forward note for the task that adds the `employee` scope: `ListHistory` and `ListVersions` filter `company` and `location` rows only (`queries.sql:582`). `checkLevel` refuses the `employee` level today (`service_version.go:107-114`), so no such row exists. The task that enables it must add its company to these filters (BR26).

## Business rules without a test

Not checked line by line in this launch. The T14 to T17 tasks each ran a table of rules with tests, and the full suite is green (see Verification). QA runs the white-box check per BR.

## Coverage (owasp.md)

- Idempotency: not found (one 🟢 nit, BE-1). Every mutating Settings endpoint with an effect carries `idempotency_key` in the spec (create, correct, cancel, approve, reject, company, location, reference item, workflow version, template version, company access PUT). Key, account, and hash are stored in `settings_requests` in the transaction of the effect. Tests: `idempotency_test.go` (replay, reuse 409, parallel, held lock).
- Race conditions: not found. One conditional write or a locked check-then-act per end state, with a database constraint behind it (exclusion constraint on version periods, one pending change per scope). Lock order is documented (D14). Tests: parallel approve and reject, held scope lock, held change row, parallel idempotent create.
- N+1: not found. `n1_test.go` runs a fixed statement count for 1 and 50 rows on the lists. The holder list, step list and worklist use one query each. The expiry job runs one `UPDATE` per batch of 500 and one notification insert per expired change (bounded by the batch; hand review).
- A01 Access control / API1 / API5 / API7: not found. S01 chain on every route (table above), the three lookup routes are the named exception (BE-5). Company scope filters in SQL and 404 for out of scope (BE-4). The S2-F2 subset rule and the protected-role rule hold for the company access routes (`assertCompanyAccessManageable`). An actor changes links only inside its own scope, so the PUT cannot grant a company the actor lacks, nor the all-companies flag. Actor from `auth.UserFrom`, never from the body (S10). API7: no outbound call, n/a.
- A02 Misconfiguration / API8: not found. New env keys are validated in `config.Load`, are in `.env.example` with placeholders, and fail closed (BE-7). The new body limit is on the rbac PUT. No debug route.
- A03 Supply chain: not found. `apps/api/go.mod` moves `santhosh-tekuri/jsonschema/v6 v6.0.3` from indirect to direct. Checked: the version is the same and no module is new. `go.sum` is unchanged. No JS dependency changed. Go `vulncheck` runs in the continuation launch with the final checks.
- A04 Cryptography: not found. The only secret operation is the existing argon2id verifier. No new key, token or hash scheme. The request hash is SHA-256 over the operation and the body (not a secret).
- A05 Injection: not found. All SQL is in `queries.sql` with bound parameters; `sqlc diff` is clean (gate). Search uses `strpos(lower(...))`, not `ILIKE`, so no pattern characters need escaping. Sort is a fixed `ORDER BY`. Activity descriptions pass through the writer that strips control characters (`platform/activity/activity.go:82-84`, L139).
- A06 Insecure design / API6: not found. Maker-checker is enforced in the service (maker cannot decide the own change, step permission, company scope), act-as refused for approval flows (BR37), the approval password is rate limited (AB9). Abuse-case walk below.
- A07 Authentication / API2: not found. Wrong password 401, limiter 429, one credential type for `/api/app/*` (no new route group). The company access change applies on the next request because the scope reads Postgres each time (ADR 0035 §4).
- A08 Data integrity: not found. History rows are append-only (trigger, BR20). Apply of an approved change runs in the transaction of the last decision. Every mutating handler writes the activity log in the same transaction (S02, table above); the rbac PUT writes none on replay. The two jobs insert with `InsertTx` and use unique args (J02, J09).
- A09 Logging and alerting: not found. Activity log and notifications carry no password, no value of a parameter, and no token. User text reaches the log writer, which strips control characters. Alerting on 5xx and auth failures has no rule; the 429 of the limiter logs a warning in production.
- A10 Exceptional conditions: not found. `AppError` is used for every business error. An unexpected error returns the 500 envelope with no internal text. A job with a payload that cannot work is cancelled (J06). A replay whose result is gone answers 409 (`errReplayGone`). The BE-1 case is mapped to 409 in the Continuation; the deadlock case of nit 6 stays.
- API3 Object properties: not found. Handlers bind the generated request types. Maker, status, step, actor and timestamps are server fields. Responses are mapped contract types with no credential field.
- API4 Resource consumption: not found. Lists are paged with `CheckListWindow` (10 000) and a `LIMIT` in each query. The spec holds `maxLength` and `maxItems` (parity gate green). Search has no ILIKE pattern. The rbac PUT has a body limit. Jobs work in batches of 500 and stop on context end. The database has no `statement_timeout` (known gap, S22).
- API9 Inventory: not found. Every route is in the OpenAPI spec; `check:parity` reports 0 error and 0 warn.
- API10 Third-party APIs: n/a. No outbound call in this diff.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST/PATCH/DELETE /companies | ok: id, active flags only from the body, `updated_by` from the session | ok: `idempotency_key` on create; patch and delete are conditional | ok: 401/403; create and delete need the all key (BR27) | ok: 404 | n/a | n/a | n/a |
| POST/PATCH/DELETE /locations | ok | ok: key on create | ok | ok: company checked in scope | n/a | ok: a used location answers 409 | n/a |
| POST/PATCH/DELETE /reference-lists/{kind}/items | ok | ok: key on create | ok | n/a: global data | n/a | ok: a used item answers 409 | n/a |
| POST /parameters/{key}/versions | ok: maker, status, scope key are server fields | ok: key and hash | ok: 401/403, write scope rule (BR27) | ok: 404, scope check | ok: value checked against `value_schema` and `limits` | ok: a begun version is refused (BR11) | n/a |
| PUT /parameters/{key}/versions/{versionId} | ok: the scope cannot change | ok | ok | ok: 404 | ok: same schema check | ok: only a future version | n/a |
| POST /parameters/{key}/versions/{versionId}/cancel | ok | ok | ok | ok: 404 | n/a | ok: only a future version | n/a |
| POST /changes/{id}/approve | ok: password and step checked | ok: replay or 409 | ok: 401/403; the maker gets 403; act-as 403 | ok: scope in `holdsStep` | n/a | ok: a decided change answers 409; a begun start date expires it | n/a |
| POST /changes/{id}/reject | ok | ok | ok | ok | n/a | ok | n/a |
| POST /workflows/{key}/versions | ok: steps validated; the company comes from the actor scope | ok | ok: 401/403, act-as 403 | ok: a company outside the scope answers 404 | ok: time limit 1 to 720 hours | ok: the old version closes in the same transaction | n/a |
| POST /templates/{key}/versions | ok | ok | ok: act-as 403 | n/a: global data | ok: body length bound | n/a | ok: plain text, unknown placeholders 422 (AB10) |
| PUT /rbac/accounts/{id}/companies | ok: the link list is replaced only inside the actor scope | ok: key and hash, replay writes no second log | ok: 401/403, S2-F2 | ok: 404 before 422 | ok: list bounded in the spec | n/a | n/a |
| GET /lookups/* | n/a | n/a | n/a: any active session by design | ok: scope filter | n/a | n/a | n/a |
| GET list and detail routes | n/a | n/a | ok: 401/403 | ok: scope filter | n/a | n/a | n/a |

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `bun run --cwd apps/api gate` | 0 | go vet, gofmt, golangci-lint 0 issues, sqlc diff clean, archtest ok |
| `go test -race -count=1 ./internal/modules/settings/... ./internal/modules/rbac/... ./internal/platform/... ./internal/app/... ./cmd/...` (apps/api) | 0 | 21 packages ok |
| `bun run --cwd apps/api typecheck` | 0 | go build ./... |
| `bun run check:parity` | 0 | 0 error, 0 warn |

## Findings list

All findings are 🟢 nit. None blocks the gate.

1. 🟢 `apps/api/internal/modules/settings/idempotency.go:17`, `apps/api/internal/modules/rbac/service_account_companies.go:22` (S11, D14): two advisory lock namespaces for one table. A parallel request with one key on a settings route and on the rbac PUT gives 500, with no double effect. Proposal: map the `settings_requests_pkey` unique violation to 409, or share one namespace.
2. 🟢 `apps/api/internal/modules/settings/queries.sql:911` (D12): the escalation update does not lock the change row, so one stray notice can follow an expiry. Proposal: `FOR SHARE` on the change row, or accept.
3. 🟢 `apps/api/internal/modules/settings/queries.sql:582` (S05): history and version filters do not cover the future `employee` scope. Proposal: the task that enables the `employee` level adds its company filter.
4. 🟢 `apps/api/internal/modules/settings/jobs.go:20` : the cron string names the zone `Asia/Jakarta` as a literal. The schedule is hourly at minute 0, so the zone has no effect. Proposal: drop `CRON_TZ=` from the string.
5. 🟢 BE-4 message text differs from the orchestrator text (see BE-4). Proposal: align `api.md` and `ui.md` with the code text, or the reverse.

Findings: 5 nits (🟢), no 🔴 and no 🟡; rules S11 and D14 (item 1), D12 (item 2), S05 (item 3). Listed above.

Dispositions (orchestrator): items 1, 2 and 4 accepted and fixed (see Continuation). Item 3 stays a forward note for the task that enables the `employee` scope. Item 5: no action; the equal answer for a missing and an out-of-scope company is the security property, and the shorter text `Perusahaan tidak ditemukan` stays.

## Continuation

Fixes of the accepted nits. Each fix has its test and its commit. RED means the new test failed on the old code.

| Item | Fix | Test | RED | Commit |
| --- | --- | --- | --- | --- |
| 4 (`jobs.go`) | `expireCron` is `0 * * * *`. The `CRON_TZ=Asia/Jakarta` part is removed, so no zone is hard-coded. | `TestExpiryCronNamesNoTimeZone` (`jobs_test.go`); `TestExpiryJobHasOneFixedPeriodicJobThatRunsEveryHour` stays green | `expire cron "CRON_TZ=Asia/Jakarta 0 * * * *" names a time zone` | `dd776a6` |
| 2 (`queries.sql` `EscalateChangeStep`) | The query already required `status = 'pending'`. It now reads the change row through a CTE with `FOR SHARE`, so an expiry or a decision in flight finishes first and the status is read again. | `TestEscalationSendsNothingForAnExpiredChange` (sequential: expire, then escalate, zero notices); `TestEscalationWaitsForAnExpiryInFlightAndSendsNothing` (an uncommitted expiry, then the escalation, zero notices) | The sequential test passed on the old code, because the status condition was already there. The in-flight test failed: `target has 1 notifications for a change that expired first, want 0` | `ee73b65` |
| 1 (`idempotency.go`, `service_account_companies.go`) | A unique violation on `settings_requests_pkey` in `finish` (settings) and in `InsertCompanyAccessRequest` (rbac) answers 409 `IDEMPOTENCY_KEY_REUSED`. The two lock namespaces stay separate. | `TestOneKeyOnASettingsRouteAndTheRbacRouteInParallelAnswers409NotAnError` (`internal/app`, 40 rounds, one company create and one company access PUT per key: one success and one 409 every round) | `round 1: status 500, want 2xx or 409 IDEMPOTENCY_KEY_REUSED` | `680a192` |

The test of item 1 sits in `internal/app`, the one package that mounts both modules (A02: a module never imports another module). It passed in four runs after the fix.

Fixes of the two nits that stayed open (user decision at the end stop, 2026-12-22):

| Item | Fix | Test | RED | Commit |
| --- | --- | --- | --- | --- |
| 6 (`idempotency.go`, `queries.sql` `LockRequestAccount`) | `request.begin` takes a `FOR KEY SHARE` lock on the account row of the actor before the request lock and before the first insert. The rbac route locks the same row first, so both paths take the account row before the request row and no wait cycle exists. No cross-module import is needed, so the 409 mapping of `40P01` is not used. | `TestOneKeyOnASettingsRouteAndTheRbacRouteForTheActorOwnAccountNeverDeadlocks` (`internal/app`, 50 rounds, the actor is the target account: no 5xx and exactly one stored request per key); `TestOneKeyOnASettingsRouteAndTheRbacRouteInParallelAnswers409NotAnError` stays green | `round 2: status 500` with the log `deadlock detected (SQLSTATE 40P01)` | `a547403` |
| 3 (`queries.sql` `ListHistory`, `CountHistory`, `ListVersions`, `CountVersions`) | The company clause lists the levels that no company binds (`global`, `division`, `position`, `employee_type`) instead of excluding `company` and `location`. A level that is not listed, such as `employee`, is visible only with `company:access:all`. | `TestAnEmployeeLevelHistoryRowIsVisibleOnlyWithTheAllCompaniesKey` (`version_test.go`). The history table accepts `employee`, so the test inserts the row directly; the versions table refuses it, so no version row can exist yet and the version filters follow the same list as defense. | `company actor: reasons map[Employee change:true X change:true] total 2, want the X change only` | `23512cf` |

Q6 of the QA report (template version description): the spec text of `settingsCreateTemplateVersion` now says that the service needs `company:access:all` and answers 403 without it (BR27). Commit `c9c03c5`.

New nit found while testing item 1 (not fixed, no double effect):

6. 🟢 `apps/api/internal/modules/rbac/service_account_companies.go:139` and `apps/api/internal/modules/settings/idempotency.go` (S11, D14): when the actor is also the target account of the rbac PUT, and the same key arrives at a settings route at the same time, Postgres detects a deadlock (SQLSTATE 40P01) and one request answers 500. The rbac route holds a row lock on the target account; the settings insert takes a foreign-key share lock on the same account row while the other insert waits on the primary key. The client can send a retry. Proposal: take the settings request lock after the account lock in one order, or map `40P01` to a retryable 409. It needs a client that reuses one key on two endpoints at once for its own account, so the order of effort is low.

Remediation: items 1, 2, 3, 4 and 6 fixed and tested. Item 5 needs no action. No 🔴 and no 🟡 finding exists.

Re-review: scan `bun run check:security -- --base d6d69ec --head HEAD`, exit 0: `security-quality: PASS (92 changed files, 1 security scope(s))`. After the fixes of items 3 and 6: `bun run --cwd apps/api test` (full suite) exit 0; `bun run --cwd apps/api gate` exit 0; `bun run --cwd packages/contract gate` exit 0; `bun run --cwd apps/api typecheck` exit 0; `bun run check:parity` exit 0.

Status: PASS
