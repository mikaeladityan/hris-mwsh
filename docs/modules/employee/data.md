# Employee — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in
`apps/api/internal/modules/employee/queries.sql`. This file shows the tables and the decisions,
not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Tables of the assignments and contracts are in
[`organization/data.md`](../organization/data.md). Every item is `implemented`, except the items marked `planned` (job `employee-import`).

## Model

```mermaid
erDiagram
    COMPANIES ||--o{ EMPLOYEES : employs
    ACCOUNTS ||--o| EMPLOYEES : "logs in as"
    EMPLOYEES ||--o{ EMPLOYEE_STATUS_HISTORY : records
    EMPLOYEES ||--o{ EMPLOYEE_CREATE_REQUESTS : "idempotency of"
    REFERENCE_LIST_ITEMS ||--o{ EMPLOYEE_STATUS_HISTORY : "reason"
    EMPLOYEES ||--o{ EMPLOYEE_ASSIGNMENTS : "see organization"
    EMPLOYEES {
        text id PK
        text employee_number UK
        text company_id FK
        text account_id FK "unique, null only when CANCELLED"
        enum status
        date join_date
    }
    EMPLOYEE_STATUS_HISTORY {
        text id PK
        text employee_id FK
        enum from_status
        enum to_status
        text reason_id FK
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `employees` | The employee record (BR1–BR5, BR20) | PK `id`; `UNIQUE (employee_number)`; `UNIQUE (account_id)`; FK `company_id` RESTRICT; FK `account_id` RESTRICT; `CHECK (status = 'CANCELLED' OR account_id IS NOT NULL)`; no column for NIK, bank, tax, health, or salary | `(company_id, status)`; trigram GIN on `full_name`; `(join_date)` partial `WHERE status = 'PRE_ONBOARDING'` for the start job | `apps/api/migrations/00006_employee.sql` | implemented |
| `employee_status_history` | Append-only status history (BR6) | FK `employee_id` RESTRICT; composite FK (`reason_kind`, `reason_id`) to `reference_list_items` with `CHECK (reason_kind = 'status_change_reason')`; trigger refuses UPDATE and DELETE (as `settings_history`); `actor_account_id` has no FK, with the actor name stored | `(employee_id, created_at DESC)` | same file | implemented |
| `employee_create_requests` | Idempotency of the create (S11, BR8) | `UNIQUE (actor_account_id, idempotency_key)`; `request_hash`; FK `employee_id` RESTRICT | the unique key | same file | implemented |
| `accounts` (existing, `user`) | Adds the flag `must_change_password boolean NOT NULL DEFAULT false` (BR10, BR23) | – | – | `apps/api/migrations/00006_employee.sql` (same file) | implemented |
| `employee_number_counters` | One counter per company for the number sequence (BR3) | PK `company_id` (FK to `companies`, RESTRICT); `last_value integer NOT NULL CHECK (last_value >= 0)` | the PK | same file as `employees` | implemented |

An account created by the User menu keeps the flag false. A password reset of the User menu does not set it.

## Import and password deadline (planned)

Every item in this section is `planned` (plan: [`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)). Migration: one goose file after `00010`, `00013_employee_import.sql` (the number is reserved by the plan, note N1).

```mermaid
erDiagram
    EMPLOYEE_IMPORT_BATCHES ||--o{ EMPLOYEE_IMPORT_ROWS : stages
    EMPLOYEE_IMPORT_ROWS }o--o| EMPLOYEES : "created as"
    ACCOUNTS ||--o{ EMPLOYEE_IMPORT_BATCHES : "uploaded by (no FK)"
    EMPLOYEE_IMPORT_BATCHES {
        text id PK
        enum status
        text content_hash
        int template_version
        int total_rows
    }
    EMPLOYEE_IMPORT_ROWS {
        text id PK
        text batch_id FK
        int row_number
        enum state
        text employee_id FK "unique, null until created"
    }
```

| Table | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `employee_import_batches` | One uploaded file and its life (BR24, BR29–BR36, BR40). Holds: `status` (enum), `uploader_account_id` and `uploader_name` (no FK: the name is stored because the account may be deleted, as `employee_status_history`), `template_version`, `content_hash`, the counters `total_rows`, `ready_rows`, `duplicate_rows`, `warning_rows`, `error_rows`, `created_count`, `warnings_ack_at` and `warnings_ack_by`, `submitted_at` and `submitted_by`, `decided_by_account_id`, `decided_by_name`, `decided_at`, `decision_reason`, `approved_content_hash`, `publish_started_at`, `publish_finished_at`, `failed_row_number`, `failed_code`, `rows_purged_at`, `created_at`, `updated_at` | PK `id`; `CHECK (total_rows >= 0 AND ready_rows + duplicate_rows + error_rows = total_rows)` (a row is in exactly one of the three states; `warning_rows` counts READY rows with a warning, so `CHECK (warning_rows <= ready_rows)`); `CHECK (status NOT IN ('SUBMITTED','APPROVED','PUBLISHING','PUBLISHED') OR error_rows = 0)` (an error batch cannot go on); `CHECK (status <> 'REJECTED' OR decision_reason IS NOT NULL)`; `CHECK (status <> 'FAILED' OR failed_code IS NOT NULL)`; `CHECK (failed_code IS NULL OR failed_code IN ('ROW_INVALID', 'EMAIL_TAKEN', 'LOCATION_INVALID', 'JABATAN_NOT_ASSIGNABLE', 'UPLOADER_UNAVAILABLE', 'SCOPE_LOST', 'CONTENT_CHANGED', 'ROW_LIMIT', 'TIMEOUT', 'LOCK_TIMEOUT', 'INTERNAL'))` (11 values, listed below) (the fixed codes of BR32 and BR33 plus the system codes `TIMEOUT`, `LOCK_TIMEOUT`, and `INTERNAL` of `flow.md` rule 7; the list is the spec enum `EmployeeImportFailure`); `CHECK (created_count = 0 OR status = 'PUBLISHED')`; `CHECK (char_length(decision_reason) <= 500)` | `(uploader_account_id, created_at DESC, id DESC)`; `(status, created_at DESC, id DESC)`; partial `(updated_at) WHERE status IN ('STAGED','SUBMITTED')` for the expiry job; partial `(updated_at) WHERE rows_purged_at IS NULL AND status IN ('PUBLISHED','REJECTED','CANCELLED','FAILED','EXPIRED')` for the row purge | planned |
| `employee_import_rows` | The staged rows (BR26, BR28, BR34). The raw cells as typed columns, trimmed text (`company_code`, `full_name`, `preferred_name`, `email` stored lower case as the account email is, `join_date` as text because a bad date is a row error, `birth_date` text, `gender`, `phone`, `personal_email`, `division_name`, `position_name`, `location_code`, `employee_type`, `work_arrangement`, `manager_number`). The resolved ids: `company_id`, `division_id`, `position_id`, `location_id`, `employee_type_id`, `work_arrangement_id`, `manager_id` (each null when its cell did not resolve). Also `row_number`, `state` (enum), `has_warning`, `issues` (`jsonb` array of `{severity, column, code}`), `employee_id` | PK `id`; FK `batch_id` RESTRICT; `UNIQUE (batch_id, row_number)`; partial `UNIQUE (employee_id) WHERE employee_id IS NOT NULL`; FK `employee_id` to `employees` RESTRICT; `CHECK (state <> 'READY' OR (company_id IS NOT NULL AND division_id IS NOT NULL AND position_id IS NOT NULL AND location_id IS NOT NULL AND employee_type_id IS NOT NULL AND work_arrangement_id IS NOT NULL))`; `CHECK (jsonb_typeof(issues) = 'array' AND jsonb_array_length(issues) <= 20)` (bound: 15 columns, a few issues each); `CHECK (state <> 'ERROR' OR jsonb_array_length(issues) >= 1)`; `CHECK (employee_id IS NULL OR state = 'READY')`; each text column has `CHECK (char_length(col) <= 320)` (the longest allowed email is 254) | `(batch_id, state, row_number)` for the tab and page query; `(batch_id, row_number)` is the unique key; `(email)` is not indexed (duplicate checks read `accounts.email`) | planned |
| `accounts` (existing, `user`) | Two nullable columns for BR37–BR39: `default_password_since timestamptz(3)` (the moment the account last became ACTIVE with the flag true; null otherwise) and `locked_for_default_password_at timestamptz(3)` (the mark of BR39; null otherwise) | `CHECK (default_password_since IS NULL OR (must_change_password AND status = 'ACTIVE'))`; `CHECK (locked_for_default_password_at IS NULL OR (must_change_password AND status = 'SUSPENDED' AND default_password_since IS NULL))` (a locked account is suspended, still flagged, and has no running period). The columns have no default, so every existing insert (seed, tests, the User menu) still works (L137 grep: `apps/api/internal/seed/queries.sql`, `dbtest/seed.go`, `accountadmin/queries.sql` insert without them) | partial `(default_password_since) WHERE default_password_since IS NOT NULL` for the deadline job | planned |

Enums (planned): `employee_import_status` = `STAGED`, `SUBMITTED`, `APPROVED`, `PUBLISHING`, `PUBLISHED`, `REJECTED`, `CANCELLED`, `FAILED`, `EXPIRED` (spec `EmployeeImportStatus`); `employee_import_row_state` = `READY`, `DUPLICATE`, `ERROR` (spec `EmployeeImportRowState`). `bun run check:parity` keeps each pair equal (G12, D06). The column list is the spec enum `EmployeeImportColumn`; its test compares the enum with the one ordered Go list that the validator and the template read (BR26, AC53).

Failure codes (`failed_code`, spec enum `EmployeeImportFailure`; migration `00013_employee_import.sql`). The set is a user decision of 2026-12-23. The CHECK, the spec enum, `api.md`, and `ui.md` hold the same 11 values:

- `ROW_INVALID`: a row no longer passes the required fields, the formats, or the master data (BR33).
- `EMAIL_TAKEN`: a login email now belongs to an account (AC69).
- `LOCATION_INVALID`: a location is no longer valid for its company (AC67).
- `JABATAN_NOT_ASSIGNABLE`: the Jabatan of a row is missing or the uploader lacks its keys (AC70).
- `UPLOADER_UNAVAILABLE`: the uploader has no account or no import key (BR33).
- `SCOPE_LOST`: the uploader lost access to a company of the batch (BR33).
- `CONTENT_CHANGED`: the staged rows differ from the approved hash (BR31, BR33).
- `ROW_LIMIT`: the rows are over `employee.import.max_rows` (BR24, BR33).
- `TIMEOUT`: a statement or the job passed its limit (`flow.md` rule 7).
- `LOCK_TIMEOUT`: a lock wait passed its limit on the last attempt (`flow.md` rule 7).
- `INTERNAL`: an unexpected error on the last attempt (`flow.md` rule 10).

The staged rows hold personal data of people who may never become employees. They live in Postgres only (A16), are returned only to the uploader and to the approvers of the companies, are never logged (BR41), and are deleted by the cleanup job (BR36). The uploaded file is not stored.

Parameters (Settings catalog, planned; the delta is in `docs/modules/settings/README.md`): `employee.import.max_rows`, `employee.import.retention_days`, `employee.password_change.deadline_days`.

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `ListEmployees`, `CountEmployees` | list | Joins the effective primary assignment as of today (organization table, read-only); `ANY(@company_ids)` for the scope; stable order tie-break by `id` (D10) | implemented |
| `GetEmployee` | detail, state change | Joins the account (email, status) | implemented |
| `LockEmployee` | state change | `FOR UPDATE` at step 3, before the account session lock (lock order in `flow.md`) | implemented |
| `LockCreateRequest`, `GetCreateRequest` | create | `pg_advisory_xact_lock` on a hash of (actor, key), then read the row; step 1 of the lock order in `flow.md` | implemented |
| `InsertEmployee`, `InsertCreateRequest` | create | The request row is inserted last, in the same transaction as every create record. A rollback leaves no row | implemented |
| `TransitionEmployee` | state change, start job | `UPDATE … SET status = @to WHERE id = @id AND status = @from` and a row count check (D12) | implemented |
| `InsertStatusHistory` | state change, start job | – | implemented |
| `ListStatusHistory` | tab Riwayat Status | One query, no loop (D09) | implemented |
| `ListEmployeesToStart` | start job | `WHERE status = 'PRE_ONBOARDING' AND join_date <= @today` | implemented |
| `NextEmployeeNumber` | create | One atomic statement: `INSERT INTO employee_number_counters (company_id, last_value) VALUES (@company_id, 1) ON CONFLICT (company_id) DO UPDATE SET last_value = employee_number_counters.last_value + 1 RETURNING last_value` (D03: no read-then-write). The service formats the result as company code + join date `YYYYMMDD` + the value zero-padded to the width. A value above `10^width - 1` rolls the transaction back and answers 422 `EMPLOYEE_NUMBER_EXHAUSTED`, so the counter does not move | implemented |

Import and deadline queries (planned):

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `InsertImportBatch`, `InsertImportRows` | upload | One batch row and one bulk insert of all rows (`unnest` arrays, one statement; D09), in one `db.InTx` | planned |
| `ResolveImportMasterData` | upload (and the publish re-check) | One query per master list with `= ANY(@codes::text[])` (companies by code in the actor's scope, locations by code, divisions and positions by name, employee types and work arrangements by code or name, managers by employee number); no query per row | planned |
| `FindExistingEmails` | upload (and the publish re-check) | `SELECT email FROM accounts WHERE email = ANY(@emails::text[])`; returns the existing set (BR34, BR28) | planned |
| `FindNameBirthMatches` | upload | Employees of the batch companies with `(lower(full_name), birth_date)` in the batch tuples (`unnest` of two arrays); trigram index of `full_name` exists; returns row keys only (the warning, BR34) | planned |
| `ListImportBatches`, `CountImportBatches` | batch list | Scope: the `NOT EXISTS` check of resolved row companies outside `@company_ids` for every reader; the optional filter `uploader_account_id = @me` only narrows (BR25, design review r1); stable tie-break by `id` (D10) | planned |
| `GetImportBatch` | detail, submit, approve, reject, cancel | Same scope clause; `FOR UPDATE` for the five write calls (lock step 0 of `flow.md`) | planned |
| `ListImportRows`, `CountImportRows` | rows list | `WHERE batch_id AND (state tab)`; the tab maps to a fixed branch (D05); order `row_number` | planned |
| `TransitionImportBatch` | submit, approve, reject, cancel, publish, expiry | `UPDATE … SET status = @to … WHERE id = @id AND status = @from` and a row-count check (D12) | planned |
| `ListImportRowsForPublish` | publish job | The READY rows of the batch ordered by `(company_id, row_number)` (BR32) | planned |
| `SetImportRowEmployee` | publish job | Sets `employee_id` of one row in the publish transaction; the partial unique index guards a second set | planned |
| `ListBatchesToExpire`, `PurgeImportRows` | cleanup job | Select by the partial indexes above; the purge is one `DELETE … WHERE batch_id = ANY(...)` per chunk, then `rows_purged_at` | planned |
| `ListAccountsPastDeadline` | deadline job | `WHERE a.status = 'ACTIVE' AND a.must_change_password AND a.default_password_since <= @cutoff` joined to `employees` and `companies`; `@cutoff = now − deadline_days` (BR37) | planned |
| `LockAccountForDeadline` (conditional update) | deadline job | `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now, default_password_since = NULL WHERE id = @id AND status = 'ACTIVE' AND must_change_password AND default_password_since <= @cutoff`; row count 0 means skip (D12) | planned |
| `ListEmployeeManageHolders` | deadline job | Active accounts whose Jabatan holds `employee:manage` (or `company:access:all` holders and system positions) and whose access list holds the company; returns account ids only | planned |
| `ReactivateAccount` | reactivate | `UPDATE accounts SET status = 'ACTIVE', locked_for_default_password_at = NULL, default_password_since = now WHERE id = @id AND locked_for_default_password_at IS NOT NULL AND status = 'SUSPENDED'` (D12) | planned |

Parameter `employee.number.format` (Settings catalog): a JSON object `{"width": <integer 1..9>}` with seed `{"width": 4}`. It holds no company code, no prefix, and no date, so nothing in it names a company. The `ValueSchema` rejects any other key. The company code comes from the `code` column of the Settings table `companies`. `employees.employee_number` stays `UNIQUE`. The number stores the company code of the create moment, so a later code change does not change it (BR3, AC45).

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/employee.yaml`) | Values | Status |
|---|---|---|---|
| `employee_status` | `EmployeeStatus` | `DRAFT`, `PRE_ONBOARDING`, `ACTIVE`, `SUSPENDED`, `OFFBOARDING`, `INACTIVE`, `CANCELLED` | implemented |
| `gender` | `Gender` | `MALE`, `FEMALE` | implemented |

`bun run check:parity` fails when the two lists differ. The gender values are ASSUMPTION A7 of the README.

## Reference list kinds (Settings master data)

| Kind | Seeds | Managed in | Status |
|---|---|---|---|
| `status_change_reason` | none by the product; the deployment adds its reasons. Two technical items: `START_DATE` ("Tanggal bergabung tiba", migration `00009_hr_core_seed.sql`) for the start job, and `EMPLOYEE_CREATED` ("Karyawan dibuat", migration `00010_employee_created_reason.sql`) for the first history row of a create (DRAFT to the first state) | Settings master data screen `status-change-reasons` (URL value; the kind name is `status_change_reason`) | implemented |

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `employees` | `id`, `employee_number`, `account_id` | Each column depends on the employee; the company name and the account email are read by join, not stored | BCNF |
| `employee_status_history` | `id` | Reason name is read by join; actor name is stored because the actor may be deleted later | BCNF (one stored derived value, named) |
| `employee_create_requests` | `(actor_account_id, idempotency_key)` | `request_hash` is derived and stored on purpose (S11) | BCNF |
| `employee_import_batches` (planned) | `id` | The counters are derived from the rows and stored on purpose: the list and the tabs read them without a scan, and a CHECK ties them together. `uploader_name` and `decided_by_name` are stored on purpose (the account may be deleted). `content_hash` is derived and stored on purpose (BR31) | BCNF (named derived values) |
| `employee_import_rows` (planned) | `id`, `(batch_id, row_number)` | The raw cells and the resolved ids are both stored: the raw cell is the evidence of what the file said, the id is what the publish uses. The `issues` array is a bounded `jsonb` value that is never filtered or joined; the tabs filter by `state` and `has_warning` | BCNF (one bounded `jsonb` column, named) |
| `accounts` (planned columns) | `id` | `default_password_since` and `locked_for_default_password_at` depend on the account only | BCNF |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `employees` | never hard delete; status `INACTIVE` or `CANCELLED` | kept; the retention window waits for OD-011 (HR, Legal) | Audit and later modules refer to the id |
| `employee_status_history` | never (append-only, S17) | follows `employees` | Audit |
| `employee_create_requests` | hard delete after 90 days by the existing retention pattern | 90 days (target; no task deletes the rows yet: see the open items in the README) | A key older than a day is never replayed; the row only needs to outlive client retries |
| `accounts` of a CANCELLED employee | hard delete in the state change transaction | – | The account never worked (BR12) |
| `employee_import_batches` (planned) | never hard delete (a status per batch; the header is the audit record of the import) | the header stays; its rows go by the next line | BR36, S17 pattern (no update path changes a final batch) |
| `employee_import_rows` (planned) | hard delete by the cleanup job after `employee.import.retention_days` from the final state of the batch; `rows_purged_at` marks the batch | 30 days (seed). The deletion is a task of the plan, not an open item | Personal data of people who may never be created (BR36). The created employee rows stay: they have their own record (`employee_id` is lost with the staged row, the activity log keeps the batch id and counts) |

## Data rules

- Exactly one account per employee, one employee per account: `UNIQUE (account_id)` and the CHECK above (BR1).
- The number is unique: `UNIQUE (employee_number)`; no UPDATE path sets it (BR3).
- The company never changes: no query updates `company_id` (BR4).
- A transition is a conditional UPDATE; the history row is in the same transaction (D12, BR6).
- The activity log line holds the number, the id, and field names only (BR17).
- Import (planned): a batch moves only by a conditional UPDATE (D12). The counters, the status, and the error rows are tied by CHECK constraints, so an SUBMITTED batch with an error row cannot exist (BR31). A staged row creates at most one employee: the partial unique index on `employee_id` (BR35). The staged rows never change after the upload; only the purge deletes them.
- Password deadline (planned): a locked account is SUSPENDED, flagged, and has no running period (the CHECK above). Setting the status ACTIVE through the employee state change does not clear the mark (BR39): the service reads the mark, and the CHECK refuses a row that is ACTIVE with the mark.
- Gender has the values MALE and FEMALE only: ASSUMPTION A7 in the README. [Guessing]
