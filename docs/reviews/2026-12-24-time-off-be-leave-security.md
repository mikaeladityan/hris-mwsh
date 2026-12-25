# Security review: time off, track be-leave (T41)

Branch: `feature/time-off-be-leave`. Plan: `docs/plans/2026-12-24-time-off.md` (T41). Reviewed diff: `git diff 7c20a275..HEAD -- apps/api/internal/modules/leave` plus the other API files of the track. Commits: T32 `09fd137e`, T83 `87dc58f6`, T33 `ede73689`, T34 `78da817e`, T35 `9f8b07cf`, T36 `cff6ecfc`, T37 `e37cc70a`, T38 `c3289107`, T82 `2175359c`, T39 `4ef1b7e8`, T40 `270d6e20`. Check base: the Platform SHA `7c20a275`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/leave (routes, handlers, services, jobs, `queries.sql`, `store/`), apps/api/internal/platform/jobs/jobs.go (three job kinds), apps/api/internal/platform/timeoffports (one port addition), apps/api/internal/parity/registered_test.go (11 operations removed from the pending list)
Skill: backend-security-review
Findings: no high and no medium finding. 4 low findings, all accepted with an owner: L1 (the import job rechecks the active account and the company access list of the uploader, but not the `leave:balance:adjust` key; owner T70, no code change needed in this track), L2 (single-employee reads of the store have no `LIMIT`; bounded by the data of one employee), L3 (the lookup `search` has no minimum length; bounded by `take` 50 and the company scope), L4 (the leave routes are not mounted by `internal/app` yet; owner T65 and T70). Details are below.
Remediation: none needed in this track. L1 is a decision for the be-wire evidence (T70). L2 and L3 need no change. L4 is the wiring task.
Re-review: (tobl-r4 fixes batch 1, slices s00, s01) the fixes add no route, no permission key, no migration, and no query. Changes: (1) the expiry job no longer guesses the first start date when an old adjustment lot has several possible period starts and the grant marks name none (s0-F1, BR5). The lot stays whole and the run counts it as deferred, not failed. The next run settles it after the grant job writes the mark. This keeps the carry limit key right, so an employee cannot carry more than the limit. (2) The type list test runs a marker statement on the DBTX of `TypeNumbersFor` and shows with the transaction tracer that the marker and the page query share one repeatable-read transaction (s1-F1, D03). No new finding. After the fixes `go test -race ./internal/modules/leave/`, `./internal/parity/`, and the archtest passed locally, and `go vet`, `gofmt -l`, and `golangci-lint` on the module were clean. Earlier: (tobl-r3b fixes batch 1, slices s00, s01, s03) the fixes add no route, no permission key, and no migration. One new read query, `ListKnownPeriodStarts`, reads the grant marks of one employee by id and a date list; it has no user input and it needs no new permission. Changes: (1) the expiry job finds the target period of an old adjustment lot that has no period dates from the grant marks, because month subtraction does not invert at a month end (s0-F2, BR5). This keeps the carry limit key right, so an employee cannot carry more than the limit. (2) The tests number each transaction from BEGIN to COMMIT and prove that the HR list reads the scope and the rows in one repeatable-read transaction, and that the adjustment reads the balance in the transaction of its write (s0-F1, S05, D03). (3) The test of the type list proves that the type numbers read on the page transaction (s3-F1). (4) The other findings change tests only (s1-F1, s3-F2). No new finding. After the fixes `go test -race ./internal/modules/leave/` and `./internal/parity/` passed locally, and `go vet`, `gofmt -l`, `golangci-lint` on the module, `sqlc diff`, and the archtest were clean. Earlier: (tobl-r2 fixes batch 1, slices s00 to s13 except s05 and s09) the fixes add no route, no permission key, and no migration. Security-relevant changes: (1) the HR balance list now reads the company access list inside its REPEATABLE READ snapshot (s8-F1, S05), so a revoked access cannot show newer balances. A statement tracer test proves the scope read and the adjustment response read run inside a transaction. (2) The grant job reads the employee status with `FOR SHARE` (s6-F1, D03), so a deactivation that is still open commits first and the job writes no grant for that employee. A test holds the deactivation open and shows the wait. (3) The expiry job settles a carry lot that has lapsed already and sorts before the page end (s1-F1), dates the carry target of an old adjustment lot from its creation day (s2-F1), and names no bucket in the lapse text (s1-F2). (4) An import preview with a formula cell still reports the balance issues, and still stores no payload (s10-F1). (5) The leave type list reads its page and its total in one snapshot (s12-F2). (6) A positive annual adjustment reads the period months history once through the new `Settings.PeriodMonthsHistory` port method (s7-F1, D09). The wiring task must bind this method. (7) The batch entry check compares the calendar date of each entry (s11-F1). The other findings change tests only (s0-F1, s0-F2, s2-F2, s3-F1, s4-F1, s4-F2, s12-F1, s13-F1). No new finding. After the fixes `go test -race ./internal/modules/leave/` and `./internal/parity/` passed locally, and `go vet`, `gofmt -l`, `golangci-lint` on the module, `sqlc diff`, and the archtest were clean. Earlier: (tobl-r1 fixes batch 2, slices s20 to s37) the fixes add no route, no permission key, and no migration. Security-relevant changes: (1) the HR ledger and detail reads (s23-F1) and the manual adjustment (s24-F2) now check the company scope inside the same transaction as the data. The reads use one REPEATABLE READ snapshot. The adjustment takes a share lock on the employee row, so the company cannot change before commit, and the audit line uses the company of that same read. A test holds a company move open and shows that the adjustment waits and answers 404 with no entry. (2) A file with a formula cell now stores no row for execute (s29-F2, AC21, AB6), which is stricter. (3) The cursor id must be a UUID text, so a NUL byte gives 422 before the query (s23-F4). (4) `unitsFromDays` refuses a second sign (s31-F1). (5) A repeat of an equal activate or deactivate with one key replays the first result and writes one activity line (s37-F1). (6) The ledger entries of one operation are written in one statement with one head update per bucket (D09); the head CHECKs still see the end state. No new finding. After the fixes `go test -race ./internal/modules/leave/` passed, and `go vet`, `gofmt -l`, `golangci-lint` on the module, `sqlc diff`, the archtest, and the parity test were clean. Earlier: this review read the code and ran no Go test. Verification: CI only (user decision 2026-12-23, temporary deviation). The scan `bun run check:security` runs in CI probe C4. The orchestrator runs it on the committed refs.
Status: PASS

## Entry points reviewed: 17 routes

All routes are in `apps/api/internal/modules/leave/routes.go`. Every route chain is Authenticate, RequireActive, a permission step, the body limit where the route has one, and Validate (S01, BSEC001). Each `x-permission` of `packages/contract/openapi/paths/leave.yaml` equals the key in the code.

| Route | Key (spec = code) | Guards beyond the key |
|---|---|---|
| `GET /me/balances` | `-` (exact pair, plan N12) | reads the employee from the token |
| `GET /me/ledger` | `-` (exact pair, plan N12) | reads the employee from the token; keyset cursor, `limit` max 100 |
| `GET /balances` | `leave:balance:read` | company scope in SQL, `CheckListWindow` |
| `GET /balances/{employee_id}` | `leave:balance:read` | scope check, 404 out of scope |
| `GET /balances/{employee_id}/ledger` | `leave:balance:read` | scope check, 404 out of scope, `CheckListWindow` |
| `GET /lookups/employees` | `leave:balance:read` | company scope in SQL, `take` max 50 |
| `POST /balances/{employee_id}/adjustments` | `leave:balance:adjust` | `forbid-act-as`, body limit 64 KiB, idempotency key, scope 404 |
| `GET /adjustment-imports` | `leave:balance:adjust` | own rows only (`actor_account_id`) |
| `GET /adjustment-imports/template` | `leave:balance:adjust` | no data |
| `GET /adjustment-imports/{import_id}/status` | `leave:balance:adjust` | run scope by owner account, 404 for another owner |
| `POST /adjustment-imports/preview` | `leave:balance:adjust` | `forbid-act-as`, two limiters (S15), multipart check, body cap of file plus 64 KiB |
| `POST /adjustment-imports/execute` | `leave:balance:adjust` | `forbid-act-as`, two limiters (S15), body limit 64 KiB, owner scope on the run |
| `GET /types`, `GET /types/{id}` | `master-data:manage` | none |
| `POST /types`, `PATCH /types/{id}`, `POST /types/{id}/activate`, `POST /types/{id}/deactivate` | `master-data:manage` | `forbid-act-as`, body limit, all-company access checked in the service (403), idempotency key |

The order of `writeGuard` gives 403 `FORBIDDEN` before 403 `ACT_AS_BLOCKED` for a caller without the key. The two `/me/` pairs are the exact pairs of the T80 catalog; the rest of the module has a key.

## Point checks (backend-security-review)

1. **Authorization (S01, S05).** Every route above has the right key. HR reads and the adjustment call `employeeInScope`, which gives a missing employee and an out-of-scope employee the same 404 `EMPLOYEE_NOT_FOUND`, with the scope read fresh from the database (`rbac.CompanyScope`, ADR 0035). The list and the lookup filter by scope in SQL (`@scope_all OR company_id = ANY(...)`). The own routes read the employee from `auth.UserFrom` and have no id in the path. Result: pass.
2. **Actor and client fields (S10).** The actor is `auth.UserFrom(ctx)` in every handler. The adjustment body (`contract.RequestLeaveAdjustment`) holds `idempotency_key`, `bucket`, `days`, and `reason` only. The server converts `days` to half-day units (`unitsFromDays`), checks the step 0.5 and the maximum of 1,000 days (`maxAdjustUnits`), and writes the kind, the lot, the actor, and the date. `TestLeaveAdjustClientFieldsRejected_AB1` covers a body with `units`, `balance`, or `kind`. Result: pass.
3. **Idempotency (S11).** A single adjustment stores `ADJUST_KEY` = actor id + `:` + key (lowercased) in `leave_operations` with a `request_hash`. The hash has a length prefix for each field, and covers the employee, bucket, units, and reason. The same key and body replay the stored entries (200, no second activity row). Another body gives 409 `IDEMPOTENCY_CONFLICT`. The actor prefix stops a key of another actor from matching. The upload rows use `<import_id>:<row>`. The type writes use `leave_commands` with a unique key (actor, operation, key), the insert is `ON CONFLICT DO NOTHING`, and the loser reads the stored result (`errCommandRaced`). Hold, use, release, reverse, and credit take their reference from the request, the cancellation, or the overtime record, never from the body. Result: pass.
4. **Races (D12, D14, T07).** Every function that writes entries takes `pg_advisory_xact_lock(7312001, hashtext(employee))` first, then reads the replay record under the lock. The namespace is in the registry. An upload chunk locks its employees in one statement in id order. The head has `FOR UPDATE` and CHECK constraints (`held <= balance`, `balance >= 0`) as the second guard. The jobs map a unique violation to a skip (`isGrantRace`). Tests: `TestLeaveHoldParallel_AC8`, `TestLeaveUseTwice_AC9`, `TestLeaveAdjustCounterConcurrent_AC27`, `TestGrantTwoWorkers_AB9`. Result: pass.
5. **Append-only ledger (S13, S17).** Migration 00047 puts row triggers on `leave_ledger_entries` and `leave_lots` that refuse UPDATE and DELETE, and a TRUNCATE guard. The module has no update or delete statement for them (`ApplyHead` changes the head only). A correction is a new entry. Result: pass.
6. **Self-adjust and act-as (S14).** `Ledger.Adjust` refuses an actor whose own employee is the target (403 `SELF_ADJUST`). The preview marks the row `SELF_ADJUST`. The adjustment, the upload preview and execute, and the type writes refuse an act-as session. The type writes also refuse a holder without the access to all companies. Result: pass.
7. **Fraud limits (S12, S15, BR18).** Units are integers with a bound; the head CHECKs refuse a negative balance. The reason is trimmed and counted in characters (10 to 1,000). A count of 20 adjustment operations for one actor in one date raises one alert line (the counter is an upsert, so the alert fires once). The preview and execute have an account limiter and an IP limiter, each with its own namespace. Result: pass.
8. **SQL (D04, D05, D09, S22).** All SQL is in `queries.sql`. The only dynamic part is the sort in `ListBalanceRows`: fixed `CASE` branches over a spec enum, with `e.id` as the tie break. Search patterns come from `db.SubstringSearchText`. The upload preview reads the employees, the usable units, and the companies of the whole file in one query each (no query in a loop). Paged reads use `LIMIT` with `CheckListWindow`; the own ledger uses a keyset with a bound. Result: pass, with findings L2 and L3.
9. **Upload (S06, S18, S19).** The preview checks the media type, caps the body at the file limit plus framing, and reads through `platform/csvimport` (whole-file limits, formula cells refused per row, row cap). Nothing is stored outside `import_runs` (no file on disk, no storage key). A row outside the company access list gets the same issue as an unknown number, so the file does not reveal other employees (AC23). The execute reads the run by owner (404 for another account, 409 for a second execute, the summary row has a unique import id as the second guard). Result: pass.
10. **Jobs (J01 to J04, J06).** The three kinds are in `platform/jobs/jobs.go`. The grant and expiry jobs are periodic with a fixed id, unique by args (run date), and read pages of 200 with a keyset. The import args hold the import id and the owner account id only. `Run` validates the payload and cancels the job when the run is gone. Each chunk is one transaction with its own progress, and the job rereads the company access list of the uploader (S05). Result: pass, with finding L1.
11. **Data exposure (H04, E04, S03).** Responses are generated contract types. The actor name is the employee name or the email of an HR actor; HR holds `leave:balance:read`. The own routes show the reason and the kind, no actor. Errors use `httpx` helpers; database text is wrapped with `%w` and never sent. Result: pass.
12. **Logs and activity (S02, S26, L139).** Every mutating handler writes the activity line in the transaction of the write (adjustment, alert, execute, finish, type writes). A user value (the reason) reaches an activity text; `platform/activity` removes control characters from every text (`activity.go:82`, test at `activity_test.go:200`). Result: pass.
13. **Dependencies and config (S04, S07, S08).** No config key, secret, dependency, or migration is added by this track (`go.mod`, `package.json`, `config.go`, and `migrations/` are not in the track diff; `00049` came from a merge of the contract track). Result: pass.
14. **Parity.** `timeOffPendingOperations` lost exactly the 11 operations of T40 in the same commit (the 6 of T39 in its commit). Result: pass.

## Backend checklist (backend-security-review)

### 0. Business rules
The test names of the plan rows cover BR1 to BR21 of the leave module (one test file per service and per handler). No rule without a test was found. The rows for AB2 to AB9 map to tests (below). AB10 (reason spam) is covered by `TestLeaveAdjustReasonRequired` and the output escaping of the JSON writer; the task row for QA (T124) repeats the BR table with `path:line`.

### 1. Authorization (S01, S05)
17 routes, all gated as in the table. 15 have a key; 2 are the `/me/` exact pairs. The T02 route tests are in `handler_balance_test.go`, `handler_types_test.go`, and `handler_import_test.go` (401, 403, 404 out of scope, own-row scope for `/me`, act-as 403). Result: pass.

### 2. SQL
See point check 8.

### 3. Input
Spec bounds: `take` max 100 (50 for the lookup), `limit` max 100, `search` max 100 (lookup 200), keys and strings have `maxLength`. The preview body has its own cap in `UploadPaths()`. Result: pass.

### 4. Data exposure
See point check 11.

### 5. Configuration
No change.

### 6. Jobs and integrations
See point check 10. No outbound call in this track.

### 7. Organization scope (S09)
The track adds no tenant boundary. The company access list is a scope inside one deployment (ADR 0035), checked in the service and rechecked by the job.

### 8. Fraud and integrity
See point checks 2 to 7. No float in the ledger (integer half days). `days` is a `float32` in the request only, converted to a string and parsed to units; a value that is not a multiple of 0.5 gives 422 `INVALID_ADJUSTMENT`.

### 9. Identity and surface (S20 to S26)
The routes live under `/api/app/leave` and accept the access token only (the shared `Authenticate`). No outbound URL, no debug route, no password path. No revocation is written by this track.

## Findings

| ID | Severity | Rule | Where | Disposition |
|---|---|---|---|---|
| L1 | low | S25, S14 | `job_import.go:311` (`writeChunk`, `ownerScope`) | Accepted. The execute route checks the key. The job rereads the account (active) and the company list when it writes each chunk, so a removed account or a narrowed list stops the writes. It does not read the key `leave:balance:adjust` again, so a holder who loses only the key between the execute and the run still finishes the queued run (minutes, at most 2,000 rows, own scope, never own balance). Owner T70 (be-wire): decide whether to add a key recheck through `rbac.ReadActAsActor`. The contract and the task row do not ask for it. |
| L2 | low | S22, D10 | `queries.sql`: `ListHeads`, `ReplayBalance`, `ListOpenLots`, `ListOperationEntries`, `ListEntriesByReference`, `ListActiveLeaveTypes` | Accepted. None is a client list. Each reads the rows of one employee (and bucket, or one operation), or the active leave types of Data Master, which only an administrator creates. The row count follows the data of one employee, not the request. |
| L3 | low | S22 | `GET /lookups/employees`, `LookupBalanceEmployees` | Accepted. `search` has no minimum length in the frozen spec (the list route has 2). The result is capped by `take` (50) and the company scope, and the query orders by name. A change needs the contract (ARC), so it stays. |
| L4 | low | S24, A09 | `internal/app/app.go` | Accepted, owner T65 and T70. `leave.Register`, `leave.UploadPaths()`, and the job workers are not mounted in this track's `app.go` yet, so the routes are unreachable until be-wire. The parity test lists the operations as registered by the module. T70 records the mount in its evidence. |

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /balances/{employee_id}/adjustments | ok (S10, AB1) | ok (S11, 200 replay, 409 on another body) | ok (key, act-as, self 403) | ok (404) | ok (step 0.5, max 1,000 days, 422) | ok (new entry only, S13) | n/a |
| POST /adjustment-imports/preview | ok (server reads the file) | ok (a new run each time, limiter) | ok (key, act-as) | ok (same issue as unknown) | ok (row issues) | n/a (no write) | ok (formula, size, rows, media type) |
| POST /adjustment-imports/execute | ok (import id only) | ok (AB8, unique run and job) | ok (key, act-as) | ok (404 for another owner, scope recheck in the job) | ok (rechecked in the job) | ok (entries only) | n/a |
| POST /types | ok | ok (`leave_commands`) | ok (`master-data:manage`, act-as, all companies) | n/a | ok (spec bounds) | n/a | n/a |
| PATCH /types/{id}, POST /types/{id}/activate, POST /types/{id}/deactivate | ok | ok (`leave_commands`) | ok | n/a | ok | ok (no delete, D11) | n/a |
| GET routes | n/a | n/a | ok | ok (404) | n/a | n/a | n/a |

Abuse cases of the module table and their tests: AB1 `TestLeaveAdjustClientFieldsRejected_AB1`; AB2 `TestLeaveHoldParallel_AC8`; AB3 `TestLeaveUseTwice_AC9`; AB4 `TestLeaveMeRoutesOwnRows_AC24` and the scope cases of `TestLeaveBalanceRoutes`; AB5 `TestLeaveAdjustSelf403_AC19`, `TestAdjustImportSelfAdjust_AC22`; AB6 `TestAdjustImportPreviewFormula_AC21`, `TestAdjustImportSizeLimit_AC21`, `TestAdjustImportCap`; AB7 `TestLeaveBalanceEqualsLedgerRecompute_AC26` and the migration triggers; AB8 `TestAdjustImportExecuteTwice_AB8`; AB9 `TestGrantTwoWorkers_AB9`; AB10 `TestLeaveAdjustReasonRequired`.

## Coverage (owasp.md)

- Idempotency: not found. Every effect with a balance carries a stored reference with a hash, and a unique key in the same transaction (adjustment, upload row, hold, use, release, reverse, credit, type writes). Checked: `service_adjust.go`, `service_hold.go`, `service_reverse.go`, `ports.go`, `service_types_write.go`.
- Race conditions: not found. One advisory lock per employee, ordered locks in a chunk, head `FOR UPDATE`, CHECK constraints, and unique violations mapped to a replay or a skip.
- N+1: not found. The preview reads the file in three queries. `ListBalanceRows` joins the heads in one query. `service_types.go` reads Settings once for each row of a page of at most 100 rows (bounded, noted in the code).
- A01 Access control / API1 / API5 / API7: not found. Keys and the 404 scope in point check 1. API7 (SSRF): n/a, no outbound call.
- A02 Misconfiguration / API8: not found. No config change. The limiters are off only in the `test` environment.
- A03 Supply chain: n/a. No dependency change.
- A04 Cryptography: n/a. The only hash is SHA-256 of the request for the idempotency record, not a secret.
- A05 Injection: not found. All values are bound; the sort is a fixed `CASE`; a search pattern is escaped by the platform helper; a CSV cell with a formula is refused.
- A06 Insecure design / API6: not found. A balance change needs a reason, an idempotency key, a daily alert, and no self-adjust. Upload rows are bounded and previewed first.
- A07 Authentication / API2: n/a. No credential change. The routes accept the access token through the shared guard.
- A08 Data integrity: not found. The ledger is append-only by trigger; the head matches the ledger (`TestLeaveBalanceEqualsLedgerRecompute_AC26`).
- A09 Logging and alerting: not found. Every mutating handler writes one activity row; the alert row has a fixed text; control characters are removed centrally.
- A10 Exceptional conditions: not found. Errors are wrapped; a job failure ends in a fixed error code in the run row; `errCommandRaced` resolves to the stored result.
- API3 Object properties: not found. Request bodies are generated types with no unexpected field; responses are mapped types.
- API4 Resource consumption: found, low, accepted (L2, L3). Pages, lookups, limiters, body caps, and the row cap are bounded.
- API9 Inventory: not found. The 17 operations are in the spec and in the parity test; L4 notes the mount.
- API10 Third-party APIs: n/a. No third-party call.

## Observations

- O1: T65 and T70 own the mount in `internal/app` and `cmd/worker` (L4). Their evidence must show the three periodic and queued jobs registered.
- O2: DB tests of this track run in CI only (user decision 2026-12-23, temporary deviation). This review read the code and the test names and ran no Go test. The test names above are taken from the files in the tree.

Status: PASS
