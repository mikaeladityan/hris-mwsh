# Employee — Flow

Every item is `implemented`, except the items marked `planned` (job `employee-import`). Rules: [README](README.md) (BR, AC). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

**Revision r2 (2026-12-23).** The section "Revision r2 (planned)" at the end of the batch part lists what r2 changes in the flows. Where an older line below says 500 rows, 2 MiB, 120 s, `retention_days`, or a purge by the cleanup job, r2 wins (1,000 rows, 5 MiB, 300 s, `expiry_days`, rows deleted in the transition).

## State machine (BR5, BR12)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> PRE_ONBOARDING: create, join date in the future
    DRAFT --> ACTIVE: create, join date today or past
    DRAFT --> CANCELLED
    PRE_ONBOARDING --> ACTIVE: start job on join date
    PRE_ONBOARDING --> CANCELLED
    ACTIVE --> SUSPENDED
    ACTIVE --> OFFBOARDING
    SUSPENDED --> ACTIVE
    SUSPENDED --> OFFBOARDING
    OFFBOARDING --> INACTIVE
```

The form never leaves a record in DRAFT. The create function writes the first history row (`DRAFT` to the first state) in the same transaction.

| From → To | Actor | Account effect | Sessions |
|---|---|---|---|
| DRAFT → PRE_ONBOARDING | create function | Account created `PENDING`, flag `must_change_password` = true | none |
| DRAFT → ACTIVE | create function | Account created `ACTIVE`, flag = true | none |
| DRAFT → INACTIVE (r2, planned; import only, a row with a Resign Date, BR46) | create function (import path) | Account created `SUSPENDED`, flag = true, no password period | none |
| PRE_ONBOARDING → ACTIVE | start job, or HR | Account set `ACTIVE`; required fields re-checked (BR9) | none |
| PRE_ONBOARDING → CANCELLED | HR | Account deleted (BR12) | none |
| ACTIVE → SUSPENDED / OFFBOARDING | HR | Account set `SUSPENDED` | revoked |
| SUSPENDED → ACTIVE | HR | Account set `ACTIVE`, no password input | none |
| SUSPENDED → OFFBOARDING | HR | Account stays suspended | none |
| OFFBOARDING → INACTIVE | HR | Account stays suspended | none |

The two job-owned moves use the reason item `START_DATE`. The first history row of a create (`DRAFT` to the first state) uses the reason item `EMPLOYEE_CREATED` (migration `00010`, `data.md`). An HR move needs a reason (BR6). A self state change gives 403 (BR16).

## Business date

The business date is "today" in the zone `BUSINESS_TIME_ZONE` (process configuration, default `Asia/Jakarta`). The list, the detail, the edit, `GET /api/app/employee/form-config`, and the daily jobs read it in that zone. A create reads it in the time zone of the chosen first location: this decides ACTIVE or PRE_ONBOARDING and the date part of the number. Settings values that a write reads (priority, backdate limit, fixed-term cap) use the business date of the write, not the start date of the assignment.

## Create sequence (BR8, BR10, BR11)

```mermaid
sequenceDiagram
    participant HR as HR user
    participant API as POST /employees
    participant DB as Postgres
    HR->>API: body + idempotency_key
    API->>DB: BEGIN (db.InTx)
    API->>DB: 1. request lock (advisory xact lock on actor + key); waits if the first request still runs
    API->>DB: read employee_create_requests (actor, key)
    alt row exists, same hash
        API->>DB: COMMIT (nothing written)
        API-->>HR: replay of the committed result (201, same body)
    else row exists, other hash
        API->>DB: ROLLBACK
        API-->>HR: 409 IDEMPOTENCY_KEY_REUSED
    else no row
        API->>DB: check company scope
        API->>DB: 5. RBAC_GRANT lock, assignable Jabatan check (organization BR13)
        API->>DB: read company code (companies.code, plain read)
        API->>DB: 6. counter upsert (employee_number_counters of the company; row lock until COMMIT)
        API->>DB: format number: code + join date YYYYMMDD + sequence padded to the width (422 EMPLOYEE_NUMBER_EXHAUSTED on overflow, rollback)
        API->>DB: accountadmin.Create (hash default password, flag true; new account, no contention)
        API->>DB: INSERT employee with the number (new row, no contention; step 3 is this insert)
        API->>DB: INSERT profile, company access row, status history
        API->>DB: placement.CreatePrimary (first assignment)
        API->>DB: INSERT employee_create_requests (key, hash, employee id)
        API->>DB: COMMIT
        API-->>HR: 201 (no password in the body)
    end
```

The key row is inserted in the same transaction as every create record. A failed create rolls back all of it, so no key row remains and a retry runs as a new request. A replay reads only a committed row. A parallel request with the same key waits on step 1, then finds the committed row and replays it.

## Lock order (D14, one order for every employee and assignment transaction)

Every transaction of `employee` and `organization` that takes more than one lock takes them in this order. It also holds for the Jabatan job. [`organization/flow.md`](../organization/flow.md) cites this section.

| Step | Lock | Taken by |
|---|---|---|
| 1 | Request lock (advisory xact lock on actor + idempotency key) | create employee, add assignment, add contract |
| 2 | Company advisory lock (manager cycle check) | add assignment with a manager |
| 3 | Employee row (`FOR UPDATE`) | state change, add assignment, add contract, start job, Jabatan job |
| 4 | Account session lock of the employee account | state change (suspend), Jabatan change |
| 5 | `RBAC_GRANT` | create, Jabatan change |
| 6 | Number counter row of the company (`employee_number_counters`, locked by the upsert) | create only |

Step 6 is the last step and only the create transaction takes it. The counter row is held until COMMIT. A second create of the same company waits on it after it took steps 1 and 5 in ascending order. The holder of the counter row needs no lock of steps 1 to 5 any more, so it always finishes and releases the row. No transaction takes a lower step after step 6, so no wait cycle can form. Creates of two companies use two counter rows and do not wait on each other for the number.

The User menu takes only steps 4 and 5 in that same relative order, so it cannot deadlock with these transactions. The create transaction skips step 4 on purpose: the account is new in the same transaction, so it has no session and no other transaction can hold its session lock. The create path takes step 1, then step 5 (`RBAC_GRANT`, before `accountadmin.Create`). The new employee row is also uncontended, so step 3 is the insert itself. Every other transaction keeps the full order, steps 1 to 5 in ascending order, for the steps it needs.

## Restricted session (BR23)

1. The account logs in with the default password. The login answer holds `must_change_password: true`.
2. `RequireActive` reads the flag with the account status. A true flag gives 403 `PASSWORD_CHANGE_REQUIRED` on every route except an allowlist: change password, own profile, refresh, logout.
3. The BFF sends the browser to `/me/change-password`.
4. `PATCH /api/app/me/password` clears the flag, revokes the other sessions, and writes the log line "password changed at first login".

A missing allowlist entry fails closed. A new route is blocked until someone adds it on purpose.

## Import batch (planned)

### Batch state machine (BR29)

```mermaid
stateDiagram-v2
    [*] --> STAGED: upload
    STAGED --> SUBMITTED: submit
    STAGED --> CANCELLED: cancel
    STAGED --> EXPIRED: cleanup job
    SUBMITTED --> APPROVED: approve
    SUBMITTED --> REJECTED: reject
    SUBMITTED --> CANCELLED: cancel
    SUBMITTED --> EXPIRED: cleanup job
    APPROVED --> PUBLISHING: worker starts
    PUBLISHING --> PUBLISHED: commit
    PUBLISHING --> FAILED: row or system failure
```

PUBLISHED, REJECTED, CANCELLED, FAILED, and EXPIRED are final. A final batch changes no more; only its rows are purged (BR36). A FAILED batch is not retried: the uploader fixes the cause and uploads the file again (the duplicate rule then skips anything that was created, so the second upload creates only the missing rows; AC73).

| From → To | Actor | Guard |
|---|---|---|
| (new) → STAGED | uploader | file valid (BR24, BR26); rows staged in one transaction |
| STAGED → SUBMITTED | uploader (`employee:import`, own batch) | 0 error rows, at least 1 READY row, warnings acknowledged when `warning_rows` > 0, `content_hash` equal (BR31, BR34) |
| SUBMITTED → APPROVED | holder of `employee:import:approve`, any account with the key (BR31) | `content_hash` equal; every company of the batch in the actor's list; the publish job is inserted in the same transaction (`InsertTx`, unique by batch id) |
| SUBMITTED → REJECTED | holder of `employee:import:approve` | reason required |
| STAGED or SUBMITTED → CANCELLED | uploader | own batch |
| APPROVED → PUBLISHING → PUBLISHED or FAILED | publish worker | conditional updates (D12) |
| STAGED or SUBMITTED → EXPIRED | cleanup job | not updated for `employee.import.retention_days` |

Check order for `submit` and `cancel`: 401, 403 permission, 404 company scope, 403 not the uploader, then the guard of the rows above (409 or 422). An account outside the company scope never learns that the batch exists (BR30, AC83).

### Upload and staging sequence (BR24–BR28, BR34)

```mermaid
sequenceDiagram
    participant U as Uploader
    participant API as POST /import/batches
    participant DB as Postgres
    U->>API: multipart file
    API->>API: check size 2 MiB, text type, header list (BR26), row cap (BR24), comment rows skipped
    API->>DB: BEGIN
    API->>DB: read Settings (required_fields, max_rows) and the uploader scope
    API->>DB: ResolveImportMasterData, FindExistingEmails, FindNameBirthMatches (one batched query each)
    API->>API: per row validation with the rules of the create function (BR28), pure code, no query in the loop
    API->>DB: InsertImportBatch and InsertImportRows (one statement), activity line "upload"
    API->>DB: COMMIT
    API-->>U: 201 batch summary (counts, content_hash, no cell values in issues)
```

The validation functions are the ones that the create function calls (required fields of BR9, formats, the delegation rule), so a row that passes the staging passes the publish unless data changed in between (BR33). The staging reads no lock. A parse failure or a header error rolls nothing back because nothing was written yet.

### Upload with the CSV import platform (implemented, `docs/plans/2026-12-24-employee-import-platform.md`)

Job `employee-import-platform` (README → Import platform adoption delta). It replaces the first two steps of the upload and staging sequence above; the staging transaction does not change.

```mermaid
sequenceDiagram
    participant U as Uploader (BFF handleCsvUpload)
    participant H as POST /import/batches
    participant C as csvimport.ReadUpload
    participant S as StageImport
    U->>H: multipart file, company_code, work_arrangement
    H->>H: read Settings employee.import.max_rows (1 to 2,000)
    H->>C: HRIS Spec with Choose, Limits{5 MiB, max_rows}, Fields
    C->>C: header line: Choose → Talenta spec when the 35 Talenta headers match in order without case, else the HRIS spec; matchHeader (bad header → FileError with line)
    C-->>H: Table (canonical headers, trimmed cells, Row.Number = source line) or FileError
    H->>H: FileError → fe.AppError() (400 or 413)
    H->>S: Table and fields
    S->>S: Talenta → map to the 27 cells and drop the 12 discarded columns at once (S19)
    S->>S: the staging sequence above (BR28 checks, csvimport.CheckFormula with the BR48 phone rule)
```

The check order is the platform order: size, text type, column and cell limits per line, header (with `Choose`), cells per row, row count (approach B, BR69). A module without `Choose` reads as before.

### Submit, approve, and publish sequence (BR31–BR35)

```mermaid
sequenceDiagram
    participant M as Approver
    participant API as POST /batches/{id}/approve
    participant DB as Postgres
    participant W as River worker (employee-import-publish)
    M->>API: content_hash
    API->>DB: BEGIN, lock the batch row (step 0), check scope and state SUBMITTED
    API->>DB: recompute hash of the rows, compare with stored and body value
    API->>DB: TransitionImportBatch SUBMITTED to APPROVED, store decision and approved hash
    API->>DB: InsertTx publish job (unique by batch id), activity line "approve"
    API->>DB: COMMIT
    API-->>M: 202 state APPROVED
    W->>DB: BEGIN, lock the batch row (step 0), TransitionImportBatch APPROVED to PUBLISHING (no row = already done, stop)
    W->>DB: re-check (BR33): hash, scope of the uploader, assignable Jabatan, free emails, master data, required fields, row cap
    W->>DB: for each READY row in order (company_id, row_number): createRecords (BR8, BR10), SetImportRowEmployee
    W->>DB: counters, PUBLISHED, created_count, activity line "publish", COMMIT
    Note over W,DB: Any row error rolls the whole transaction back. A second transaction then marks FAILED with failed_row_number and failed_code
```

Rules of the publish transaction:

1. One transaction holds all rows (BR32). Its length is bounded by `employee.import.max_rows`.
2. The actor of the create function is the uploader. The worker loads the uploader's permissions and company access list fresh from Postgres (the shape of the `auth.User` that `createRecords` takes). A uploader without an account, without `employee:import`, or without the keys of a Jabatan fails the batch (BR33, AC70). The approver is only recorded.
3. **[r2b changed: replaced by the random passwords below, BR53]** (r1 text, no longer valid:) The default password is hashed once per job, before the transaction, and the same hash string is stored for every new account (S25). The hash is of the shared default password, so the shared value reveals nothing that the default does not reveal (accepted risk R1). One hash replaces up to `max_rows` hash calls of about 50 ms each inside the lock window.
4. Rows are processed in the order `(company_id, row_number)`. The counter row of each company is then taken in ascending company id (lock step 6), and the numbers inside one company follow the file order (AC66). The companies of rows with a manager take the company advisory lock (step 2) first, in ascending id.
5. SOP deviation of D09 (a per-row call of a shared helper inside a bulk writer, L145), accepted for this job: the rules of BR32 require the same create function as the form (DRY, BR8). The rows hold resolved ids, so the loop reads no master data. Each row still runs the statements of `createRecords` (counter, account, profile, access row, employee, history, assignment). The bound is the row cap and the job context (not a request, J01). The measurement is a plan task (rule 9); the design phase cannot run code, so rules 6 to 8 give an estimate, hard limits, and a fallback instead (DESIGN review r1, finding d3-F1).
6. Estimate (reasoned, not measured). One row runs about 25 to 30 statements in `createRecords` (read on the lines of `apps/api/internal/modules/employee/create.go`: company and location checks, required-field read, `RBAC_GRANT` lock, Jabatan resolve and assignable check, number counter upsert, account, profile, access row, employee, two reference reads, history, the assignment of `placement.Add`, the activity line) plus 1 statement to set `employee_import_rows.employee_id`. At 30 statements per row, 500 rows are about 15,000 statements. One round trip costs about 0.3 ms on the same host and about 1 ms to a separate database host, so the transaction lasts about 5 s to 15 s (one hash call is outside it, rule 3). Locks held until COMMIT: the batch row, the `RBAC_GRANT` advisory lock (other Jabatan changes, user creates, and employee creates wait that long), the counter row of each company, and the company advisory lock of each company that has a manager row. The expected wait of another writer is therefore 5 s to 15 s at the seed row cap. [Guessing]: the per-statement times come from general experience with pgx on Postgres, not from a measurement of this code.
7. Hard limits on the publish transaction. The worker runs `SET LOCAL lock_timeout = '10s'` and `SET LOCAL statement_timeout = '30s'` at the start of the transaction, and the job has a River `Timeout` of 120 s (the context of the whole transaction). The job is unique by batch id (J03). A lock wait over 10 s (SQLSTATE 55P03) is a transient error: River retries, and on the last attempt the batch becomes FAILED with `failed_code` `LOCK_TIMEOUT`. A statement over 30 s or the job timeout cancels the transaction and marks the batch FAILED with `failed_code` `TIMEOUT` at once, without a retry (a retry repeats the same work, J05). In every case the transaction has rolled back, so no employee, account, or counter change exists, and the batch page shows FAILED with the fixed reason (AC67). The failed codes `LOCK_TIMEOUT`, `TIMEOUT`, and `INTERNAL` join the spec enum `EmployeeImportFailure` (`data.md`).
8. Fallback that keeps the user decision "all or nothing" (BR32): lower the Settings parameter `employee.import.max_rows`. HR then splits a big file into several batches, and each batch has its own approval. A chunked publish (several transactions for one batch) is not a fallback: it breaks BR32 and the issue #18 rule "one failed row cancels the publish".
9. Plan hand-off (for `ARC`, `feature-plan`): the first `be` task after the contract lock is a measurement task that runs before any `fe` task starts. It publishes a fixture batch of 500 READY rows over three companies (with some manager rows) on the test database through the real worker, and records the elapsed time and the statement count per row. Pass threshold: total time at most 30 s and at most 40 statements per row. If it fails, the task lowers the seed of `employee.import.max_rows` to the largest multiple of 50 that passes, and reports the change to the orchestrator, because the example numbers of AC46 (500 and 501 rows) then change and the rule is reopened. The `fe` tasks start after this task passes.
10. A transient error (database down, a lost connection) returns the error, so River retries (J05). The state check at the start makes a retry safe: a batch that already moved past APPROVED stops. On the last attempt the worker marks the batch FAILED with `failed_code` `INTERNAL` (or `LOCK_TIMEOUT`, rule 7) in a separate transaction, so the batch never stays in PUBLISHING (J10).
11. A business failure (a row that no longer passes) marks FAILED and ends the job with a cancel result (`river.JobCancel`), because a retry cannot succeed (J05).

Design note on BR35: the create function stores an `employee_create_requests` row only for a request that carries a key. The import carries none per row. The same outcome comes from two guards: the batch state moves APPROVED to PUBLISHING to PUBLISHED inside the same transaction as the employees (a rerun of a committed job stops at the state check), and `employee_import_rows.employee_id` has a partial unique index. Both fail closed, so a retry never makes a second employee for a row (AC74).

### Lock order of the import (planned; extends the table above)

| Step | Lock | Taken by |
|---|---|---|
| 0 | Batch row (`FOR UPDATE`) | submit, approve, reject, cancel, publish worker, expiry. No other transaction of `employee` or `organization` takes it |
| 2 | Company advisory lock of each company that has a row with a manager, ascending company id | publish worker |
| 5 | `RBAC_GRANT` | publish worker (taken by `createRecords` on the first row, held to COMMIT) |
| 6 | Number counter row of each company, ascending company id (by the row order) | publish worker |

Step 0 comes before every other step and no step takes a lower number after a higher one, so no wait cycle forms with the create or the state change. The publish worker takes no step 1 (no request key), 3, or 4 (new employees and new accounts only). The deadline job and the reactivation take step 3 (employee row) and then touch the account row with a conditional UPDATE; the reactivation sets no session state, so it needs no step 4. The deadline job takes step 4 (`LockSessions`) before it revokes the sessions, as the state change does. This design takes no new advisory namespace; `ARC` registers none in the lock registry.

### Revision r2 (planned)

**Upload sequence changes (BR24, BR42–BR51).**

1. The parser reads the header line, finds the separator (comma or semicolon), and detects the format: the 35 Talenta headers in order, or the HRIS template (BR45). A Talenta upload needs `company_code` and `work_arrangement`; the batch stores them and the format.
2. Per row, in pure code and in this order: tidy (BR47); map the fixed lists (BR45); check the formats (NIK 16 digits, phone, dates, the formula rule with the `+` exception, BR28, BR48); check the file number (format and the generated shape against `ListCompanyCodes`, BR42); then the batched reads: existing employee numbers (duplicate key), existing emails, positions and Jabatan, locations, employee types, managers, name and birth date matches. One query per list, no query per row (D09).
3. A row that needs a position or a Jabatan gets `creates_position` or `creates_jabatan` and a WARNING; the batch counts them (`new_position_count`, `new_jabatan_count`). Over `max_new_positions` the rows beyond it get an ERROR (BR50). The uploader needs `system:position:manage` and `system:role:manage` for such a row, else ERROR.
4. A row with a `resign_date` is checked against the always-required fields only (BR46).
5. Nothing of RBAC is written at upload.

**Publish transaction changes.** Between the re-check and the first row the worker adds one step: **create the missing positions and Jabatan** (BR50).

```mermaid
sequenceDiagram
    participant W as River worker (employee-import-publish)
    participant DB as Postgres
    W->>DB: BEGIN, lock the batch row (step 0), APPROVED to PUBLISHING
    W->>DB: re-check (BR33): hash, scope, uploader keys (including the two RBAC keys when a creation is needed), numbers and emails free, master data
    opt the batch has creates_position or creates_jabatan rows
        W->>DB: DIVISION_TREE lock, then POSITION_ORDER lock (the order of the RBAC screen)
        W->>DB: create each missing position at the last rank, then each missing Jabatan with no key (shared platform code)
    end
    W->>DB: rows in (company_id, row_number) order: createRecords (file number or generated number, account, profile, personal columns, assignment; a resign row goes to INACTIVE directly)
    W->>DB: delete the staged rows (DeleteImportRowsOfBatch), PUBLISHED, created_count, activity lines, COMMIT
```

Changed rules of the publish transaction:

- Rule 1 (r2): one transaction holds all rows, up to 1,000.
- Rule 6 (r2, estimate): the statements per row stay about 25 to 30 plus the number read, the identifier insert (one more insert per account, one more for a real email), and the one set of `employee_id`. At 35 statements per row, 1,000 rows are about 35,000 statements: about 10 s to 35 s at 0.3 ms to 1 ms per round trip. [Guessing]: not measured. A row with a file number takes no counter row; a row with an empty number takes the counter row of its company as before.
- Rule 7 (r2): `lock_timeout` 10 s and `statement_timeout` 30 s stay; the River `Timeout` is 300 s. The batch holds `RBAC_GRANT` and, when a creation is needed, `DIVISION_TREE` and `POSITION_ORDER` until COMMIT, so the RBAC screen waits for a position or division write during the publish (at most about a minute at the measured pass limit). Failure codes added: `NUMBER_TAKEN` (a file number was taken after approve, 23505 on `employees_employee_number_key`) and `JABATAN_CREATE_FORBIDDEN`.
- Rule 9 (r2): the measurement runs with 1,000 rows (BR52): total at most 60 s and at most 40 statements per row. A fail lowers `employee.import.max_rows` to the largest multiple of 50 that passes and stops the task (AC46, AC57, AB22 reopen).
- Rule 12 (r2, new): the staged rows are deleted at the end of the same transaction (BR36). After the commit the partial unique index on `employee_id` no longer guards a rerun, because the rows are gone; the batch state guards it: a rerun finds PUBLISHED and stops (AC105). A crash before the commit rolls back the delete with everything else.
- Rule 13 (r2, new): a REJECTED, CANCELLED, or EXPIRED transition deletes the rows in its own transaction (`DeleteImportRowsOfBatch` after the conditional update). FAILED deletes them in the second transaction that marks FAILED (user answer Q6 = A, 2026-12-23).

**Lock order (r2, r5 changed, d5a-F2).** The publish takes the locks in one fixed order (BR50 item 7): step 0 batch row; step 2 company advisory locks of the companies with manager rows, ascending; only when a creation is needed, `DIVISION_TREE` (4.1) then `POSITION_ORDER` (4.2), the order that `rbac` `CreateRole` uses; step 5 `RBAC_GRANT`, taken explicitly before the first row; step 6 counter rows. All locks stay until COMMIT. Inside the locks the job re-reads: the division is still visible (else the batch is FAILED with `ROW_INVALID`), a position of the same name is reused, a Jabatan of the pair is reused, and the last rank is the maximum under `POSITION_ORDER`. The created position has `is_cross_division` false. No new namespace. The lock-registry test (AC122) fails when an `rbac` path takes `RBAC_GRANT` before `DIVISION_TREE` or `POSITION_ORDER`.

**Set a real email (BR56) [r5 new, d5a-F1].** `POST /employees/{id}/account/email` runs one transaction: scope check (404), own-account check (403), lock the employee row (step 3), lock the account sessions (step 4), `UPDATE accounts SET email = @email WHERE id = @id AND email ~ '@no-email\.invalid$'` (0 rows is 409), `InsertLoginIdentifier` (EMAIL; a unique violation is 409), revoke the account sessions, write the activity line (employee id and number, no email). The index `accounts_email_lower_key` and the identifier primary key are the race guards (D03).

**Username change (BR59) [r3 new].** Two entry points, one shared function `accountadmin.SetUsername(actor, accountId, value, mode)`. Self: `PUT /me/username`: session (not act-as), read the interval from Settings, validate the value (exactly 3 lowercase letters a-z; 422), then one transaction: lock the account sessions (step 4), `UPDATE accounts SET username_changed_at = now() WHERE id = @id AND (username_changed_at IS NULL OR username_changed_at <= now() - @interval)` (0 rows is 409 `USERNAME_CHANGE_TOO_SOON`; interval 0 skips the condition), `UPDATE login_identifiers SET retired_at = now()` for the active row, `INSERT` the new row (a unique violation is 409 `USERNAME_TAKEN` and the transaction rolls back, so the old name is active again), revoke the other sessions, write one activity line (mode, no name). HR: `POST /users/{id}/username`: scope (404), own account (403), the same validation and transaction, without the limit and without `username_changed_at`. The lock registry gets no new namespace.

**Username generation (BR58) [r3 new; r11 changed: the 3-letter rule].** Inside the create transaction of the account, after the number: build the ordered candidates of the full name (tidy the name; split on white space only; inside each word fold accents, lower-case, delete every character outside a to z, skip an empty word; the base is the initials of the first three words, filled by the smallest unused letter positions; then every 3-letter subsequence with the first letter fixed, in the order of BR58 item 5). A name with fewer than 3 letters has no candidate. Read which candidates are taken in one primary-key lookup (any identifier kind counts as taken) and take the first free one. Insert with `ON CONFLICT DO NOTHING`; 0 rows means a lost race: re-read and take the next free candidate, at most 10 lost races, then roll back and answer 409 `USERNAME_ALLOCATION_FAILED` (retryable, nothing written). When no candidate is free, the account is created with no USERNAME row (BR58 item 6). The import publish calls the same create function for each row; a row that loses 10 races rolls the transaction back with a retryable error, River retries the job, and the last attempt marks the batch FAILED with `INTERNAL`; a resign row also gets a username (the account exists, SUSPENDED).

**Create function with an optional email and a file number (BR42, BR43).**

1. The number: a file number is used as is; else the generator runs (BR3, with the skip of BR42 item 4). The company advisory lock and the counter row are taken only for a generated number.
2. The account: the email is real, or the placeholder `<number lower>@no-email.invalid`. `accountadmin.Create` inserts the account and then the identifier rows (EMAIL for a real email, EMPLOYEE_NUMBER always) in the same transaction.
3. A resign row: the employee is inserted INACTIVE with `resign_date`, one history row DRAFT → INACTIVE (reason `EMPLOYEE_CREATED`), the assignment ends on the resign date, the account is inserted SUSPENDED with the flag and no period (`default_password_since` null).

**Login by identifier (BR43, security).**

1. The request carries `identifier` (or the deprecated `email`). The service applies `LoginIdentifier` (trim, lower-case; BR57) **[r5 changed, d5b-F2]**. The stored employee number stays upper case; the identifier row holds `lower(employee_number)`, so a login with any case reaches the same account (AC123).
2. The rate-limit counters (identifier + IP, and IP) run first, as today, with the lower-case identifier as the key.
3. One query joins `login_identifiers` to the account, for any of the three kinds and only for rows with `retired_at IS NULL` **[r3 changed]**. If no row exists, the service verifies the password against the dummy hash, so the time is the same, and answers the same message as for a wrong password.
4. The rest (flag, status check, session) is unchanged.

### Revision r2b (planned): random initial passwords, one-time delivery, restricted session

**Publish with random passwords (BR53, BR55).** Order inside the job:

1. Load the batch (read only) and count the accounts that can log in (rows without a Resign Date).
2. **Before BEGIN:** make one random password per such row, hash each with argon2id in a bounded pool (the pool size is at most the CPU count and at most 4; each hash uses the memory cost of the existing hash function, so the pool bounds memory). 1,000 hashes of about 50 ms are about 50 s of CPU, about 13 s with 4 workers [Guessing]. This phase holds no lock and no transaction. A job retry makes new passwords.
3. BEGIN (the transaction of rule 1 to 13), re-check, create positions and Jabatan, then each row through `createRecords` with the hash of its own password (a resign row gets one shared hash of random bytes that nobody holds). The employee numbers and the plain passwords are kept in memory in row order.
4. Before the commit the worker builds the credential CSV in memory, encrypts it with AES-256-GCM (key `IMPORT_CREDENTIAL_KEY`, random 12-byte nonce, the batch id as additional data), and inserts one row into `employee_import_credentials`. The plain values are then dropped from memory.
5. COMMIT. The employees, the accounts, the encrypted file, and PUBLISHED commit together. A rollback leaves nothing.

Rule 6 and rule 9 of the publish transaction change: the hash phase is outside the lock window. The measurement of BR52 reports two numbers: the **transaction window** (BEGIN to COMMIT; pass at most 60 s and 40 statements per row, as before) and the **whole job** (hash phase included; pass at most 150 s, well below the `Timeout` of 300 s) **[Guessing: both limits are proposals for the DESIGN review]**. A fail lowers `employee.import.max_rows` as BR52 says.

**Credential download (BR55).**

```mermaid
sequenceDiagram
    participant U as Uploader
    participant API as GET /import/batches/{id}/credentials
    participant DB as Postgres
    U->>API: request (session, not act-as)
    API->>DB: scope check (404), uploader check (403), state PUBLISHED (409)
    API->>DB: BEGIN, SELECT ciphertext FROM employee_import_credentials WHERE batch_id = id FOR UPDATE
    alt no row (second call, expired, or none)
        API-->>U: 404
    else row
        API->>API: AES-GCM decrypt (key from configuration); a failure rolls back and answers 500 (the row stays)
        API->>DB: DELETE the row, activity line (batch id, count, actor; no value), COMMIT
        API-->>U: 200 text/csv, Cache-Control no-store, fixed file name
    end
```

Note: a transient failure must not lose the file. The service runs `SELECT ... FOR UPDATE`, decrypts, deletes the row, writes the activity line, and commits; a decrypt failure rolls back and leaves the row (AC118), and two parallel calls serialize on the row lock so only one returns the file. The reply body is written after the commit. If the connection breaks after the commit, the file is lost and HR resets the passwords (BR55).

The cleanup job deletes `employee_import_credentials` rows older than `employee.import.credential_ttl_hours` (seed 24; BR55) and writes one activity line per run with the count. The accounts stay.

**Restricted session on the server (BR54).** One request path, for every `/api/app/*` route: `Authenticate` → `RequireActive` (reads the account status and `must_change_password` from the database on each request) → `RequirePerm` → guards → `Validate`. When the flag is true and the route is not on the allowlist of `api.md`, `RequireActive` answers 403 `PASSWORD_CHANGE_REQUIRED` before any permission or data code runs. The routes outside `/api/app` that a flagged session may call are `GET /api/auth/me`, `POST /api/auth/refresh`, and `POST /api/auth/logout`; `GET /api/auth/me` returns the own permission list and no employee data. The login reply (and the refresh reply) hold `must_change_password`, so the web app sends the session to `/me/change-password`. This is a test of the route table (AC112) and not only a UI redirect (AC114). The new credential download is an `/api/app` route, so a flagged account cannot call it.

**Cleanup job (r2, r2b).** The job `employee-import-cleanup` has two tasks (the second is r2b: delete `employee_import_credentials` rows older than `credential_ttl_hours`, with one activity line of the count). The first task: move STAGED and SUBMITTED batches that no one touched for `employee.import.expiry_days` to EXPIRED and delete their rows in the same transaction (a conditional update, then the delete). The purge of final batches is removed (the transition does it). The job does not purge FAILED batches either: their rows are already deleted in the second transaction (Q6 = A) **[r5 changed, d5b-F3]**. Idempotency: the conditional update; a rerun finds no row.

### Cleanup job (BR36)

| Job | Schedule | Work | Idempotency |
|---|---|---|---|
| `employee-import-cleanup` | daily 00:20 `BUSINESS_TIME_ZONE`, fixed periodic ID | 1. Move STAGED and SUBMITTED batches not updated for `retention_days` to EXPIRED (conditional update). 2. For final batches older than `retention_days` with `rows_purged_at` null, delete the rows in chunks and set `rows_purged_at`. One activity line per run with the counts | The conditional update and the `rows_purged_at` guard make a rerun safe |

## Password deadline (planned)

```mermaid
stateDiagram-v2
    [*] --> Running: account ACTIVE with the flag (since set)
    Running --> Cleared: password changed (flag false, since null)
    Running --> Locked: deadline passed, job (SUSPENDED, mark set)
    Locked --> Running: HR reactivates (ACTIVE, mark cleared, since = now)
    Locked --> Locked: employee state change to ACTIVE (mark stays, account stays SUSPENDED)
```

| Event | Effect on `default_password_since` | Source |
|---|---|---|
| Create or start job makes the account ACTIVE with the flag | set to now | BR10, BR37 |
| Employee moves SUSPENDED to ACTIVE, account has the flag and no mark | set to now (a new period) | BR12, BR37 |
| Employee moves to ACTIVE and the account carries the mark | unchanged; the account stays SUSPENDED | BR39, AC80 |
| Password changed | set to null | BR23, BR37 |
| Deadline job locks the account | set to null, mark set | BR37 |
| HR reactivates | mark cleared, set to now | BR39 |

The deadline job processes each account in its own transaction: employee row lock (step 3), session lock (step 4), the conditional `LockAccountForDeadline`, `RevokeSessions`, one activity line, and the notification through `notify.Pusher.InsertAndPush` to the holders of `employee:manage` of the company (BR38; the recipients query is `ListEmployeeManageHolders`). A row whose conditional update affects 0 rows is skipped (an account that changed its password a second earlier). The notification is inserted in the same transaction; the push send jobs follow after the commit through the existing fan-out job (J02). The job runs once a day at one fixed time, and `ListAccountsPastDeadline` uses the cutoff `now − deadline_days`, so an account is locked at the first run on or after its deadline and never before it (BR37, AC76). A failed account is logged and the next runs; the job returns an error at the end when any account failed, so River retries and the conditional update keeps the rerun safe (J03).

An employee in a final state (INACTIVE, CANCELLED) has a SUSPENDED or deleted account, so the job never selects it. The recipient list can be empty (no holder in the company); the account is still locked and the activity line is written.

## Name tidy-up (job `name-tidy-up`)

Rules: README → Name tidy-up delta, BR70 to BR82. One shared function, one rule loader, nine write paths, and one read-only command. Nothing here is a state machine.

**The function.** `platform/nametidy` exposes `Rules` (the fixed words as a map from the match key of a word to its listed spelling, and the short-capitals limit; the match key is per rune `unicode.ToLower(unicode.ToUpper(r))`, BR72) and `Tidy(raw string, rules Rules) string`. `Tidy` is pure and has no database or module import (A08). The package keeps no word and no number (BR71). `NewRules(words []string, maxLetters int) Rules` builds the map and keeps the first of two words that have the same match key (`data.md` → Name tidy-up). The steps are BR72; the first value of the parameter gives the results of AC99 (BR77).

**The loader.** `hrsettings.Policy.NameTidyRules(ctx, d, businessDate) (nametidy.Rules, error)` resolves the parameter `name_tidy.rules` at the global scope through the Settings reader and builds the `Rules`. A missing or invalid value returns an error; the code holds no default (BR79). `platform/hrsettings` imports `platform/nametidy`; both are platform packages (A08).

**The write paths (BR74).** Each service does the same three steps:

1. Only when the request sends at least one BR70 field (`present` names it, or the create always has `full_name`), and before it opens its transaction, it calls `NameTidyRules` once with the pool and the business date (today in `Config.BusinessTimeZone`). A request with no BR70 field does not read the rules, so a PATCH of `phone` cannot fail on a missing parameter (BR75, AC178). Decision D2: the read stays outside the write transaction and takes no `FOR SHARE`. The rules decide a spelling only; a stale read cannot break an invariant, so the mode-gate rule of L356 does not apply.
2. It tidies each BR70 field that the request sends, after the trim and before the required check, the unique-name check, and the store. On the JSON routes the length limit is checked earlier, on the raw request, by the route validator (BR74). The employee import is the exception: its names come from CSV cells, which the route validator does not read. `ValidateImportRow` checks the raw cell (`import_validate.go:91`, limit `importCellLimit`, 320 runes for a name column) and marks a longer cell as an error row `TOOLONG`. `evaluateImportRow` tidies the raw row (`import_stage.go:129`) and has no length check on the tidy value.
3. It stores and returns the tidy value.

| Path | Where the call goes | Note |
|---|---|---|
| Employee create | `employee/create.go` before `inTx`, on `full_name`, `preferred_name`, `birth_place` | `splitName` runs on the tidy full name (BR76). The idempotency hash (`newRequest`) stays on the raw payload, so a replay of the same raw request matches the stored request |
| Employee edit | `employee/edit.go` before `inTx`, for each name field that `present` names | `UpdateProfileName` receives the split of the tidy full name |
| Own profile | `me` `updateProfile` | each of `first_name`, `last_name` by itself |
| User menu create and profile update | `user` service | the same |
| Account create with a profile | `platform/accountadmin` create input | the caller passes tidy names; the function takes the rules from its caller, never from Settings itself |
| Position create and update | `rbac/service_position.go`, and `rbacadmin.CreatePosition` for the shared create | the unique check `PositionNameTaken` and the slug read the tidy name |
| Employee import | `TidyImportRow(row, rules)` in `import_values.go`; its two callers `evaluateImportRow` (`import_stage.go:126`) and `collectImportKeys` (`import_resolve.go:108`) | the upload reads the rules once per file and puts them in `importEnv`; a staged row stores its tidy values (`data.md` → `*_tidy` columns), and the publish uses the stored values and does not tidy again (BR47) |
| Data Master import of positions | `rbac/import_position.go`: `reviewPositions` (preview) and `writePositionChunk` (job) | the position name is not tidied today. The cache of the preview keeps the **typed** name cell (`importRow.Cells["name"]`, as today). The preview reads the rules once, tidies the name only to build the key of the `KEY_EXISTS` and duplicate checks, and caches no tidy value. The job reads the rules once at its start, tidies the cached typed name, and writes it; the existing-name check runs again in the job on the key of the tidy result, with the rules in force when the job runs. The key is the match key of BR72 (not SQL `lower`). A rule change moves only letter case and listed spellings, which have the same key, so a rule change between the preview and the job changes only the spelling of a new row (ASSUMPTION A6, AC164, AC181) |

A service that has no `hrsettings.Policy` yet receives it through its constructor, like `employee.NewService` and `me` do today (`app.go:138`, `employee/service.go:69`, `me/service.go:74`). `rbac.NewService(pool, log, policy)` gets the same argument; its three callers are `rbac/routes.go:36`, `rbac/import_job.go:326` (the worker), and `rbac/import_division_test.go:53`. The `user` module has no `Service` type: `user.Register` builds the Policy from `settings.NewReader()` and puts it in `handler` (`user/routes.go:19`). `app.go` does not change. The seed does not call the function (BR78).

**The command `cmd/nametidy` (BR80 to BR82).** Environment: `DATABASE_URL`. Flags: `--out <file name>` (a plain name, no path: the command makes a new directory with `os.MkdirTemp("/tmp", "nametidy-")`, mode 0700, opens an `os.Root` on it, and creates the file there once with `O_CREATE|O_EXCL`, mode 0600; it uses no staging file, link, or rename, and a failed run removes the file and the directory; the sticky `/tmp` and the mode 0700 stop other users from renaming the directory or changing its entries; an attacker with the operator's own OS user is out of scope, because that user can already read the process and its database credentials), `--counts-only`, `--batch-size` (default 500). No write flag exists.

1. Open the pool and one transaction with `pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}`. Every read below, the rules read included, runs in it. `ReadOnly` stops a write (AC172); `RepeatableRead` gives every batch the same snapshot, so a rename that commits between two batches cannot create or hide a collision (AC171). The snapshot holds back vacuum for the run, so an operator runs it outside the busy hours.
2. Load the rules with `NameTidyRules` in that transaction. An error prints one line and exits 1 (AC174).
3. For each of the six columns, read keyset batches `WHERE id > $last ORDER BY id LIMIT $n` (no query per row, no full table in memory). Tidy each non-null value; count scanned and changed.
4. For each changed row, write the line `table.column<TAB>id<TAB>%q before<TAB>%q after` to the output (`%q` quotes control characters, so a name cannot forge a report line). `--counts-only` skips these lines.
5. For `positions.name` only, find collisions with bounded memory, in the same snapshot (AB46, AC171). The key of a position is the match key (BR72) of its tidy result, built with the rules read in step 2, and compared with the same Go function as the position-name checks (not SQL `lower`; the pair `ı` and `I` has one key). The command makes K = 64 passes, one per bucket, where the bucket of a key is its 64-bit `hash/fnv` value modulo K. Pass b reads all positions in batches of `--batch-size` ordered by id, computes the key, skips a key of another bucket, and keeps the keys of bucket b in a map from key to a count (an integer, never a list of ids). At the end of the read the keys with a count above 1 are the collision groups of the bucket. With `--counts-only` each pass only adds its number of groups to a total, and the command prints the total once after the last pass (not one line per bucket). For the full report the pass reads the bucket once more in batches, and for each row whose key has a count above 1 it writes the report line at once (`positions.name<TAB>id<TAB>%q name<TAB>group number`, group numbers from the map), so a group of any size is streamed and never held as a list. Then it frees the map. Memory is one batch plus one bucket (about 1/K of the positions, one count per key), so it does not grow with the size of one group, and it does not grow with the number of positions beyond that fraction. A map that passes 100,000 keys ends the run with exit code 1 and the bucket number; it never drops a key. Every row is read K times (up to 2 × K times in a full report, which reads each bucket again), which is acceptable for a one-time read-only run. Each group appears in one pass only, because a key has one bucket. The case where every position has a partner (all rows are candidates) uses the same memory bound (AC171). With `--counts-only` the command prints the number of collision groups and no id, no name, and no member (BR81, AC173).
6. Print the counts per table and column, and with `--out` the line `report file: <path>`, then exit 0. `slog` receives the start, the end, the counts, and the batch size only; never a value or a person id (BR81).

The command is built and run by an operator: `go run ./cmd/nametidy` from `apps/api`. It has no route, no permission key, no activity line (it reads only, S02 does not apply), and no River job.

**Failure and order.** The loader error stops the command before any scan. A database error in a batch ends the run with exit 1 and a partial report is not valid: the command prints the error first and writes no counts. A write path that cannot read the rules answers 500 and stores nothing (AC168).

## Jobs

| Job | Schedule | Work | Idempotency |
|---|---|---|---|
| `employee-start` | daily, `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`), fixed periodic ID | Select `PRE_ONBOARDING` rows with `join_date <= today`. For each, one transaction: conditional UPDATE, account `ACTIVE`, history row `START_DATE`. A row that fails the BR9 check stays and gets a log line. Planned: the account that becomes ACTIVE with the flag also gets `default_password_since` = now | The conditional UPDATE (D12) makes a rerun safe |
| `employee-import-publish` (planned) | on demand: `InsertTx` in the approve transaction, unique by batch id (args hold the batch id only, J04) | The publish transaction above; `MaxAttempts` 3 | The state check, the unique job, and the partial unique index (BR35) |
| `employee-import-cleanup` (planned) | daily 00:20 `BUSINESS_TIME_ZONE`, fixed periodic ID | Expiry and row purge (BR36) | Conditional update and `rows_purged_at` |
| `employee-password-deadline` (planned) | daily 00:30 `BUSINESS_TIME_ZONE`, fixed periodic ID (after `employee-start`, 00:05) | Lock the accounts past the deadline, revoke sessions, notify (BR37, BR38) | The conditional update (D12) |

## Cross-module calls

| Caller | Callee | Rule |
|---|---|---|
| `employee` | `platform/accountadmin` (create, set status, delete, revoke) | A02: the module imports shared code, never `user` |
| `employee` | `platform/placement` (first primary assignment, Jabatan resolve) | Shared with `organization` |
| `user` | `platform/accountadmin` | Role, status, and delete answer 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` for a linked account (BR13) |
| `auth`, `me` | `accounts.must_change_password` | Expose the flag; the password change clears it |
| `employee` (planned) | `platform/notify` (`Pusher.InsertAndPush`) | The deadline job writes the notification and the push through the shared package (A02, A08); no `me` import |
| `employee` (planned) | `platform/hrsettings` (new keys), `platform/accountadmin` (`SetStatus`, `RevokeSessions`, `LockSessions`) | The reader of the three new parameters; the new `accountadmin` function sets the two deadline columns, so `user` and `employee` share it |
| `employee` (planned) | `platform/jobs` (kind constants `KindEmployeeImportPublish`, `KindEmployeeImportCleanup`, `KindEmployeePasswordDeadline`), `cmd/worker/jobs.go` | J07 |

The caller passes `store.DBTX`; the shared code never opens its own transaction (A08).

---

# Delta 2026-12-24: create and publish without a password (implemented)

The link flows (issue, redeem, bulk run, lock order) are in [`../auth/flow.md`](../auth/flow.md). This section lists only what changes in the employee flows.

## EA Changes per flow

| Flow | Today | After |
|---|---|---|
| Create by the form (`createRecords`) | Hashes `NEW_ACCOUNT_DEFAULT_PASSWORD` once per call | Takes the unusable hash from `platform/auth.UnusableHash` (moved from `employee/import_password.go`). The account has the flag and `activated_at` null. The answer holds no token |
| Publish of an import batch | `prepareImportPasswords` makes a random password per row, hashes it, and writes an encrypted credential file in the same transaction | Calls `UnusableHash` once per publish and passes it to `createRecords`. No password per row, no worker secret, no credential file, no read of `IMPORT_CREDENTIAL_KEY` |
| Credential download | One download per file, then the row is deleted | Unchanged, for files made before the release only (A9 step 1) |
| Password deadline job (BR37) | Suspends a flagged ACTIVE account after the period | The rule stays. It also catches an account that waits for activation (A8): the period starts when the flagged account becomes ACTIVE, at create for an ACTIVE employee or at the start job for PRE_ONBOARDING (`default_password_since`). The query uses `LEFT JOIN employees` so an account with no employee is selected too (A11). The job calls `LockForDeadline` and does **not** void the live link: the redeem answers the uniform 404 while the account is SUSPENDED, and the link works again after BR39 if it has not expired (auth flow.md → Cross-module calls; aa-s3-F3) |
| Reactivate (BR39) | Sets ACTIVE and starts a new period | Unchanged. HR may then issue a new link |
| Issue or void a link for an employee (`POST` and `DELETE /employees/{id}/account-link`) | – | Under the two locks the order is: scope 404 (an unknown id and a scope miss share one body), no account 404, own account 403. The scope check comes before the own-account check, as in `POST /employees/{id}/account/email` (BR56). Full order: [`../auth/flow.md`](../auth/flow.md) |

## EA Retirement in two steps (A9)

| Step | Where | What |
|---|---|---|
| 1 | This job | The import stops making password files. The download route, the table, the key, and the cleanup of old rows stay while rows can exist |
| 2 | A later chore, after the table is empty in every deployment | Drop the route, the table (goose migration), `IMPORT_CREDENTIAL_KEY`, and `credentials_available` |

The plan of this job records step 2 as a follow-up row in `docs/prd/README.md`.

## EA Cross-module calls

| Caller | Callee | Purpose |
|---|---|---|
| `employee` | `platform/accountlink` | Issue, void, bulk issue, and read the link state for employee accounts (`employee:manage`) |
| `employee` | `platform/auth` (`UnusableHash`) | The hash for a new account |
| `employee` | `platform/accountadmin` (`SetStatus`) | Unchanged; the status change voids a live link through `accountlink` |

`employee` calls the platform package, never `auth` or `user` (A02, A08).
