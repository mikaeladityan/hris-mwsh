# Security review: employee-import be (T8 to T21, T37 to T45, T49)

Branch: `feature/employee-import-be`. Reviewed head: T21 `7302327d` plus the two fixes of this review (commit of T22).
Reviewer: claude:sonnet-5-5 (BE worker, task T22). Plan: `docs/plans/2026-12-22-employee-import.md`. Self-review of the author:
the code reviewer of another model family (T23) reads the same range.

Scope: apps/api/internal/modules/employee, apps/api/internal/modules/me, apps/api/internal/modules/user, apps/api/internal/modules/auth, apps/api/internal/modules/rbac, apps/api/internal/platform/accountadmin, apps/api/internal/platform/rbacadmin, apps/api/internal/platform/hrsettings, apps/api/internal/platform/jobs, apps/api/internal/platform/config, apps/api/internal/platform/httpx/middleware, apps/api/cmd/worker, apps/api/migrations
Skill: backend-security-review

Section result: review done. Routes reviewed: 16 employee routes (7 of the core module, the reactivate route, 8 import routes), `PUT /api/app/me/username`, `POST /api/app/users/{id}/username`, and the changed login. The jobs `employee-start`, `employee-import-cleanup`, `employee-password-deadline`, and `employee_import_publish` have no route.

The checks ran by reading the code and the tests of the range. CI runs the tests, the gate, and `check:security`; no local gate ran (verification policy of the plan).

## Routes

| Route | Chain | Key |
|---|---|---|
| `GET /api/app/employee/import/config` | Authenticate, RequireActive, RequirePerm, Validate | `employee:import` |
| `GET /api/app/employee/import/template` | same | `employee:import` |
| `POST /api/app/employee/import/batches` | same plus `BodyLimit` 6 MiB | `employee:import` |
| `GET /api/app/employee/import/batches` and `/{id}` and `/{id}/rows` | same | `employee:import` or `employee:import:approve` |
| `POST .../batches/{id}/submit` and `/cancel` | same (submit: plus 64 KiB limit) | `employee:import` |
| `POST .../batches/{id}/approve` and `/reject` | Authenticate, RequireActive, ForbidActAs, RequirePerm, 64 KiB limit, Validate | `employee:import:approve` |
| `GET .../batches/{id}/credentials` | Authenticate, RequireActive, ForbidActAs, RequirePerm, Validate | `employee:import` (uploader only) |
| `POST /api/app/employee/employees/{id}/account/reactivate` (T21) | Authenticate, RequireActive, ForbidActAs, RequirePerm, Validate | `employee:manage` |
| `GET /api/app/employee/employees/{id}/sensitive`, `POST .../account/email` | same pattern | `employee:sensitive:read`, `employee:manage` |
| `PUT /api/app/me/username` | self-service route of `me/` (S01 exception), ForbidActAs | none (own account rows only) |
| `POST /api/app/users/{id}/username` | Authenticate, RequireActive, ForbidActAs, RequirePerm | `user:update` |

The `route` helper of `routes.go` builds every chain, so a route cannot skip a step. The T02 tests exist per route (401, 403, 404 and the main error paths).

## Checklist

### 1. Authorization (S01, S05, S14)
- Every route above chains Authenticate, RequireActive, a permission check, and Validate. The approve, reject, credential download, reactivate, email set, and username routes refuse act-as before the key check, so an act-as token answers `ACT_AS_BLOCKED`.
- Company scope 404: batch readers use one scope clause in SQL over the stored company set (BR25). An unknown batch, a batch outside the scope, and a purged batch answer the same 404. The reactivate service locks the employee row, then reads the scope from the locked `company_id`. The outside reply and the unknown reply differ only by the request id (`TestAB24_AnEmployeeOfAnotherCompanyAnswers404`).
- Uploader check order of the credential download: permission 403, scope 404, not the uploader 403, state 409, then the read (AC116). `employee:import:approve` alone never reaches the file.
- Separation of duties: the approve and reject keys are separate from the upload key; the publish checks the uploader again from the database in the transaction (account ACTIVE, key `employee:import`, company scope, and the two RBAC keys for a creation) and never the token (S14).
- The actor comes from `auth.UserFrom(ctx)` (S10). No body or path field names an actor or an owner.
- The restricted session (BR23): `RequireActive` denies every `/api/app` route to a flagged account except `PATCH /api/app/me/password` and `GET /api/app/me` (`MustChangeAllowlist`, deny by default). An unmatched pattern is denied. No import route and no new route is on the list. The deadline job and the reactivation keep the flag, so a re-enabled account stays restricted until it changes its password.

### 2. SQL (D04, D05, D09, D10)
- All SQL is in `queries.sql` files (sqlc). No `fmt.Sprintf` reaches SQL. `SetImportTimeouts` binds the two timeout strings as parameters.
- No query in a loop over rows. The publish reads the rows once, resolves the lookups in batches, and runs the creates by one function per row inside one transaction (one statement budget is measured by T10). The deadline job and the start job list a keyset batch of 200 and run one transaction per account.
- `ListAccountsPastDeadline`, `ListEmployeeManageHolders`, and the batch and row lists have a fixed order and a hard `LIMIT` or the take maximum of 100 with `httpx.CheckListWindow`. `ListEmployeeManageHolders` has no `LIMIT`: it returns the holders of one company. The count of holders is bounded by the count of accounts of one role set. Accepted (see Findings 5).

### 3. Input (H02, H03, S06)
- Every route chain has `d.Validate`. The upload body is limited to 6 MiB by `BodyLimit` and the path is in `uploadPaths`. The file is read with `io.LimitReader(5 MiB + 1)`, so a larger file answers 413 without a full read.
- The parser refuses an XLSX or ZIP header (`PK\x03\x04`), a NUL byte, and invalid UTF-8. It reads CSV only. The row cap is the Settings value (`employee.import.max_rows`), checked before the row rules. Each cell has a rune limit.
- The decision bodies have a 64 KiB limit. The reactivate route takes no body.

### 4. Data exposure (H04, E04, S03)
- Responses are mapped contract types. A row shows the NIK masked, never an address, never a password. The credential file is the only place with a password, and the response of every other route holds none (`TestE_AC80_TheDetailShowsThePasswordChangeDueDateAndTheLockFlag` scans the detail for password text).
- Logs and errors: the import code logs the batch id, a failure code, a row number, and counts. The publish worker logs only the SQLSTATE of a database error, because a Postgres error can carry a cell value in its detail (BR41). Row and failure errors name a row number, never a cell. A grep of `s.log.`, `fmt.Errorf`, and `httpx.*` in `import_*.go` found no cell value, email, NIK, address, or username.
- Activity lines hold the batch id, counts, the employee number and id, and the code of a failure. The deadline job, the reactivation, the credential download, and the cleanup follow it. **Finding 1** fixed one line that held a position name (a cell value).
- The deadline notification holds the employee number and a fixed text. It holds no email, no name, and no password.

### 5. Configuration (S04, S07, S08)
- `IMPORT_CREDENTIAL_KEY` is optional in `config.Load`. When it is set, it must decode to 32 bytes, and the error names the variable, never the value. `.env.example` holds an empty placeholder. No key or password is in code, tests, or fixtures (test key: a repeated pattern in the test files only).
- The key lives in the service as bytes and never reaches a log, an error, a job argument, or a database row. The credential file is sealed with AES-256-GCM, a random 12-byte nonce, and the batch id as additional data, so a file cannot move to another batch.
- No new dependency in this range. No `vulncheck` or `check:audit` run is needed for it.
- The API stays on `127.0.0.1` behind the BFF credential. No CORS or header change.

### 6. Jobs and integrations (J04, J06, C04)
- The args of the four jobs hold no secret and no file content: the publish job holds the batch id; the start, cleanup, and deadline jobs hold nothing.
- Double publish: the worker locks the batch row (step 0) and moves APPROVED to PUBLISHING by a conditional update. A second run reads another status and returns. The job is unique by args, and the approve inserts it in the transaction of the status change (`InsertTx`). A failed batch creates nothing.
- The deadline job: a fixed periodic ID, unique by non-completed states, one transaction per account, the conditional `LockForDeadline`, and an error at the end when an account failed, so River retries and the rerun is safe. `TestL381_AnAccountThatChangesItsPasswordBeforeTheUpdateIsSkipped` holds the employee row, changes the password, and shows that the update skips the account.
- Retention: the cleanup job expires idle batches and deletes their rows in one transaction, and deletes credential files past the TTL. The publish and fail paths stamp `rows_purged_at`. A final batch is never purged by the cleanup.
- No outbound call from the import. The push fan-out is the shared job of `platform/notify`.

### 7. Organization scope (S09)
- The change adds no tenant boundary. The company set is a scope inside one deployment (ADR 0035). The report claims no isolation between deployments.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- S10: the request holds no actor, status, number, hash, or count. The server makes them. The approve sends the content hash that the client saw, and the service compares it with the stored hash (409 `IMPORT_CONTENT_CHANGED`).
- S11, D12: each decision is one conditional update of the batch row under the step-0 lock. A repeat answers 409 and writes one effect. The reactivation is a conditional update (`ReactivateLockedAccount`); two calls at once give one 200 and one 409 (`TestL381_TheReactivationWaitsForAHeldEmployeeRowAndTwoCallsLeaveOneWinner`).
- S14: sensitive actions have their own key and refuse act-as (approve, reject, reveal, email set, username set, reactivate, credential download). The creation of a position and a Jabatan by the import needs both existing RBAC keys of the uploader, and the new Jabatan holds no key, so no key is granted (BR50). The role assignment rules of `AssertRoleAssignable` stay on the create path.
- S15: login by email, number, or username shares one canonical identifier for the rate limit key and the lookup. An unknown identifier, a wrong password, and a suspended or locked account verify one password hash (the dummy hash for an unknown one) and answer the same `Invalid credentials`, so neither the timing nor the message tells which one failed or that an account is locked. The global `RateLimit` covers the import routes.
- S17: the status history and the activity log have no update or delete path in this range.
- S18, S19: the upload checks the size and the type before it parses. **Finding 2** closed a formula start that an edge space hid. The credential file and the template are CSV; every user cell that reaches the credential file (number, name, username) passed the formula rule, and the password alphabet has no formula start (`= + - @` are not in it).
- S25: the deadline job revokes the sessions of a locked account in the same transaction, with the revocation time from the database clock, after it took the session lock (step 4). The password change clears the period before the flag (`ClearPeriod`).
- D14 lock order: batch row (0), company advisory locks (2), employee row (3), session lock (4), `DIVISION_TREE` and `POSITION_ORDER` (4.1, 4.2), `RBAC_GRANT` (5), counters (6). The new T20 and T21 code takes step 3 only, or steps 3 and 4. No new advisory namespace exists. Held-lock tests exist for the start job, the deadline job, and the reactivation.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No new credential type, no outbound call, no new public route, no debug or document route.
- The one-time download: the route is `GET` with `Cache-Control: no-store` and an attachment name from the batch reference. The service locks the file row, decrypts, deletes the row, and writes the activity line in one transaction, then the handler writes the body after the commit, so a failed commit never hands out a file that stays stored. A file that does not open answers 500 and stays (AC118). The body slice is cleared after the write.
- Passwords of the import: each from `crypto/rand`, hashed before the transaction in a worker pool, wiped after the use. No password is in a response, a log, an error, a job argument, or an activity line.
- User values reach logs as `slog` attributes. The activity text is built from ids and counts only.

## Findings detail

Findings: 2 fixed (F1 position name in an activity line, F2 formula start after an edge space), 3 informational and accepted (F3, F4, F5). No high or medium finding is open.

1. **Low, S03, BR41, fixed:** `import_positions.go` wrote `Posisi baru <name> dibuat oleh impor batch <id>`. The name is a cell value of the uploaded file, and the neighbor line for a Jabatan already used the id. The line now names the object by its id. `TestAC96_TheWorkerCreatesThePositionAtTheLastRankAndTheJabatanWithNoKey` (`import_positions_test.go`) asserts that no line holds the cell text.
2. **Medium, S18, AB16, fixed:** `cellIssue` tested the first character of the raw cell. A cell such as ` =HYPERLINK("x")` or `\u00a0@SUM(A1)` passed, because the tidy step trims it. The trimmed name then went into `employees.full_name` and into the credential CSV that HR opens in a spreadsheet. The check now reads the raw cell and the trimmed cell (the phone rule keeps its plus). `TestAB16_AFormulaStartAfterEdgeSpaceIsAnError` failed before the fix and passes after it.
3. **Informational, S15:** the upload route has no per-route rate limit. Accepted: it needs `employee:import`, a 6 MiB limit, a row cap, and the global rate limit; it is not a login, refresh, export, or message route.
4. **Informational, BR55:** the credential body is written after the commit. When the network write fails, the file is already deleted and the uploader cannot download it again. Accepted by design (one-time download, AC116): HR resets the passwords through the existing account flows. A kept copy would break the retention rule.
5. **Informational, S22:** `ListEmployeeManageHolders` returns every holder of one company without a `LIMIT`. Accepted: the set is the accounts that hold one key for one company, and the insert reads it once per disabled account inside the job transaction. The push fan-out already splits large writes into chunks of 100 ids.

## Coverage (owasp.md)
- Idempotency: found, none open. Checked: the batch decisions and the reactivation are conditional updates under the batch or employee row lock, a repeat answers 409 with one effect; the upload creates a new batch each time by design (a batch is not a posted document); the publish is guarded by the status move.
- Race conditions: not found: checked the step-0 lock and the conditional moves of the import, the two-call reactivation test, the deadline job against a password change, and the held-lock tests of the start job, the deadline job, and the reactivation.
- N+1: not found: checked the publish (batched reads, one write function per row in one transaction), the readers, and the jobs (keyset batches).
- A01 Access control / API1 / API5 / API7: not found: checked 16 employee routes plus the 2 username routes for the chain and the key, the company scope 404, `ForbidActAs` on the sensitive routes, the uploader-only download, and the publish recheck from the database. API7: no outbound call.
- A02 Misconfiguration / API8: not found: checked the body limits (6 MiB on the upload only, 64 KiB on the decisions), the optional but validated credential key, and the unchanged bind.
- A03 Supply chain: n/a: no dependency change in this range.
- A04 Cryptography: not found: checked AES-256-GCM with a random nonce and the batch id as additional data, `crypto/rand` for the passwords, argon2id for the hash, and that no key or password reaches a log or an error.
- A05 Injection: found, fixed: F2 (CSV formula start). Checked: sqlc only, no string-built SQL, the escaped `ILIKE`, the fixed sort `CASE`, and that no user value is in a log message string.
- A06 Insecure design / API6: not found: checked the abuse-case walk below, the RBAC creation rules (keys of the uploader, no key on the new Jabatan), and the DB constraints (the two CHECKs of the period columns).
- A07 Authentication / API2: not found: checked the single hash verify for found and unknown identifiers, the identical error, the rate limit key, the restricted session by deny by default, and the session revocation of the deadline job.
- A08 Data integrity: not found: checked one activity line per step in the same transaction, the content hash at approve and at publish, and the conditional status moves.
- A09 Logging and alerting: found, accepted: no alerting rule exists (known gap of the repo). F1 closed a personal-value risk in the activity log. Checked: no secret in any log.
- A10 Exceptional conditions: not found: checked `AppError` for 401, 403, 404, 409, 413, 422, and 503 (`IMPORT_CREDENTIAL_KEY_MISSING`); a database error becomes a generic 500; the jobs return an error for a failed row.
- API3 Object properties: not found: checked `additionalProperties: false`, the masked NIK, no address, no credential field in a response, and server-made status, hashes, and counts.
- API4 Resource consumption: found, accepted: F3 and F5. Checked: the file, row, and cell limits, `take` 100, the 60 s request context, the job batches of 200, and the cap of new positions per batch.
- API9 Inventory: not found: the route table matches the operations of `employee.yaml`; `check-parity` runs in CI.
- API10 Third-party APIs: n/a: no third-party call.

## Abuse-case walk
| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /import/batches | ok (status, hash, counts, uploader from the server) | ok (a new batch each time; the row cap and the rate limit hold) | ok (403 without `employee:import`) | ok (company outside the list is a row error; Talenta company answers the same 400 as unknown) | ok (row cap, 5 MiB, cell length) | n/a | ok (XLSX refused, NUL and UTF-8 checked, formula start rejected after F2) |
| POST /batches/{id}/submit, /cancel | ok | ok (409 on a repeat) | ok (403; own batch only) | ok (404) | n/a | ok (state guard) | n/a |
| POST /batches/{id}/approve, /reject | ok (content hash compared) | ok (conditional move, 409) | ok (403; act-as 403; the uploader may approve only with the key and the rule of BR31) | ok (404) | n/a | ok (final states have no exit) | n/a |
| GET /batches/{id}/credentials | ok | ok (second call: file gone, 404) | ok (403; not the uploader 403; act-as 403) | ok (404) | n/a | n/a | ok (no formula start in any column) |
| POST /employees/{id}/account/reactivate | ok (no body) | ok (one winner, one 409) | ok (403; act-as 403) | ok (404, same reply as unknown) | n/a | ok (409 unless ACTIVE employee and marked account) | n/a |
| job `employee-password-deadline` | n/a (no input) | ok (second run changes nothing) | n/a | ok (notifies holders of the company only) | ok (cutoff = clock minus the Settings days) | ok (only ACTIVE flagged accounts) | n/a |
| job `employee_import_publish` | n/a | ok (status move under the lock) | n/a (rechecks the uploader) | ok | ok (row limit rechecked) | ok | n/a |

Remediation: F1 and F2 fixed in the commit of T22, each with a test. F3, F4, and F5 are accepted with the reasons above.

Re-review: after the fixes the changed packages ran with `go test -race -count=1`: `internal/modules/employee` (the full package, exit 0). The scan `check:security` and the gates run in CI; no local scan ran.

Status: PASS
