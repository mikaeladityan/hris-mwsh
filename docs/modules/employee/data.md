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
| `employees` | The employee record (BR1–BR5, BR20) | PK `id`; `UNIQUE (employee_number)`; `UNIQUE (account_id)`; FK `company_id` RESTRICT; FK `account_id` RESTRICT; `CHECK (status = 'CANCELLED' OR account_id IS NOT NULL)`; no column for bank, tax, health, or salary (**r2, planned: NIK and the personal columns are added, see "Revision r2"**) | `(company_id, status)`; trigram GIN on `full_name`; `(join_date)` partial `WHERE status = 'PRE_ONBOARDING'` for the start job | `apps/api/migrations/00006_employee.sql` | implemented |
| `employee_status_history` | Append-only status history (BR6) | FK `employee_id` RESTRICT; composite FK (`reason_kind`, `reason_id`) to `reference_list_items` with `CHECK (reason_kind = 'status_change_reason')`; trigger refuses UPDATE and DELETE (as `settings_history`); `actor_account_id` has no FK, with the actor name stored | `(employee_id, created_at DESC)` | same file | implemented |
| `employee_create_requests` | Idempotency of the create (S11, BR8) | `UNIQUE (actor_account_id, idempotency_key)`; `request_hash`; FK `employee_id` RESTRICT | the unique key | same file | implemented |
| `accounts` (existing, `user`) | Adds the flag `must_change_password boolean NOT NULL DEFAULT false` (BR10, BR23) | – | – | `apps/api/migrations/00006_employee.sql` (same file) | implemented |
| `employee_number_counters` | One counter per company for the number sequence (BR3) | PK `company_id` (FK to `companies`, RESTRICT); `last_value integer NOT NULL CHECK (last_value >= 0)` | the PK | same file as `employees` | implemented |

An account created by the User menu keeps the flag false. A password reset of the User menu does not set it.

## Import and password deadline (planned)

Every item in this section is `planned` (plan: [`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)). Migration: one goose file after `00010`, `00035_employee_import.sql` (the number is reserved by the plan, note N1).

**Revision r2 (2026-12-23).** Rows and columns marked "r2" change the contract lock `42959d6` (migration `00035`, committed). The lock migration is not merged, so the plan edits `00035` in place and re-runs `migrate down` and `up` (the alternative is `00036`, which the reservation rule allows only after the orchestrator says yes). The r2 changes are listed in the section "Revision r2 (planned)" at the end of this section. Where the older text below says otherwise, r2 wins: the staged rows go at the final state (not after `retention_days`), the duplicate key is the employee number (not the email), and the file limit is 5 MiB.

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
| `employee_import_batch_companies` | **[r11 new, contract lock]** The company set of a batch (BR25, BR36). The staged rows are deleted at the final state, so a purged batch has no row to scope it. The upload writes one row per company that a row resolved to. The rows stay with the batch header. | PK `(batch_id, company_id)`; FK `batch_id` to `employee_import_batches` RESTRICT; FK `company_id` to `companies` RESTRICT; index on `company_id` (FK, D02) | PK, `company_id` | `00035_employee_import.sql` | implemented in the lock; written by T12 (upload), read by T13 |
| `accounts` (existing, `user`) | **[r3 new]** One more nullable column `username_changed_at timestamptz(3)` (BR59; details under `login_identifiers`). Two nullable columns for BR37–BR39: `default_password_since timestamptz(3)` (the moment the account last became ACTIVE with the flag true; null otherwise) and `locked_for_default_password_at timestamptz(3)` (the mark of BR39; null otherwise) | `CHECK (default_password_since IS NULL OR (must_change_password AND status = 'ACTIVE'))`; `CHECK (locked_for_default_password_at IS NULL OR (must_change_password AND status = 'SUSPENDED' AND default_password_since IS NULL))` (a locked account is suspended, still flagged, and has no running period). The columns have no default, so every existing insert (seed, tests, the User menu) still works (L137 grep: `apps/api/internal/seed/queries.sql`, `dbtest/seed.go`, `accountadmin/queries.sql` insert without them) | partial `(default_password_since) WHERE default_password_since IS NOT NULL` for the deadline job | planned |

Enums (planned): `employee_import_status` = `STAGED`, `SUBMITTED`, `APPROVED`, `PUBLISHING`, `PUBLISHED`, `REJECTED`, `CANCELLED`, `FAILED`, `EXPIRED` (spec `EmployeeImportStatus`); `employee_import_row_state` = `READY`, `DUPLICATE`, `ERROR` (spec `EmployeeImportRowState`). `bun run check:parity` keeps each pair equal (G12, D06). The column list is the spec enum `EmployeeImportColumn`; its test compares the enum with the one ordered Go list that the validator and the template read (BR26, AC53).

Failure codes (`failed_code`, spec enum `EmployeeImportFailure`; migration `00035_employee_import.sql`). The set is a user decision of 2026-12-23. The CHECK, the spec enum, `api.md`, and `ui.md` hold the same 11 values:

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
- `NUMBER_TAKEN` (r2): a file employee number now belongs to an employee (BR42, AC107).
- `JABATAN_CREATE_FORBIDDEN` (r2): the uploader lost `system:position:manage` or `system:role:manage` before a Jabatan was created (BR50, AC97).

With r2 the list has 13 values; the text "11 values" above is the r1 state. The CHECK of `00035`, the spec enum, `api.md`, and `ui.md` change together (the contract lock must change).

The staged rows hold personal data of people who may never become employees. They live in Postgres only (A16), are returned only to the uploader and to the approvers of the companies, are never logged (BR41), and are deleted by the cleanup job (BR36). The uploaded file is not stored.

Parameters (Settings catalog, planned; the delta is in `docs/modules/settings/README.md`): `employee.import.max_rows` (seed 1,000; r2), `employee.import.expiry_days` (seed 7; r2, replaces `employee.import.retention_days`), `employee.import.max_new_positions` (seed 20; r2), `employee.import.credential_ttl_hours` (seed 24, 1 to 72; r2b), `employee.password_change.deadline_days`, `employee.username.self_change_interval_days` (seed 90, 0 to 365; r3 new, **[Guessing]**). Process configuration (not Settings, secret): `IMPORT_CREDENTIAL_KEY` (r2b).

### Revision r2 (planned)

Changes to the tables above and the new tables. The lock migration `00035` takes them (see the intro).

**`employees` (existing, `employee`): new columns.**

| Column | Type | Constraint | Rule |
|---|---|---|---|
| `birth_place` | `VARCHAR(100)` null | length 1 to 100 | BR49 |
| `religion` | enum `religion` null | `ISLAM`, `CHRISTIAN`, `CATHOLIC`, `HINDU`, `BUDDHIST`, `CONFUCIAN`, `OTHERS` | BR49 |
| `marital_status` | enum `marital_status` null | `SINGLE`, `MARRIED`, `DIVORCED`, `WIDOWED` | BR49 |
| `blood_type` | enum `blood_type` null | `A`, `B`, `AB`, `O` | BR49 |
| `nik` | `CHAR(16)` null | `CHECK (nik ~ '^[0-9]{16}$')` | BR44; sensitive |
| `address_id_card`, `address_residential` | `VARCHAR(500)` null | length 1 to 500 | BR44; sensitive |
| `grade`, `employee_class`, `job_level` | `VARCHAR(50)` null | length 1 to 50 | BR49 |
| `resign_date` | `DATE` null | `CHECK (resign_date IS NULL OR (status IN ('OFFBOARDING','INACTIVE') AND resign_date >= join_date))` | BR46 |

The check `employees_employee_number_format_check` changes from the generated shape to `employee_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,39}$'` (BR42: the column holds a generated number or a number from a file). `UNIQUE (employee_number)` stays and is the duplicate key of the import. No new index: nobody searches by NIK (Q3 = A keeps plain text; a NIK search is a non-goal). The enums are spec enums `Religion`, `MaritalStatus`, `BloodType`; `bun run check:parity` keeps each pair equal (G12, D06).

**`login_identifiers` (new table, owner `employee`, written through shared `platform/accountadmin`).**

| Column | Type | Constraint |
|---|---|---|
| `identifier` | `VARCHAR(100)` | `PRIMARY KEY`; `CHECK (identifier = lower(identifier))`; the unique key across both kinds is the PK (BR43) |
| `kind` | enum `login_identifier_kind` | `EMAIL`, `EMPLOYEE_NUMBER`, **`USERNAME` (r3 new)**; `CHECK ((kind = 'EMAIL') = (position('@' in identifier) > 0))`, so an email never equals a number or a username (neither has `@`, BR42, BR58). The PK is shared by all three kinds, so a username can never equal a number or an email either |
| `account_id` | `TEXT` | FK `accounts(id)` `ON DELETE CASCADE`; index on `account_id` |
| `created_at` | `TIMESTAMPTZ(3)` | default `now()` |
| `retired_at` **(r3 new)** | `TIMESTAMPTZ(3)` | null = active. Set only for a replaced USERNAME (`CHECK (retired_at IS NULL OR kind = 'USERNAME')`). A retired row stays so the name is never reused (BR59); the login lookup ignores it (`WHERE retired_at IS NULL`) |

**Username rules in the table (r3 new, BR58, BR59; r11 changed: the 3-letter rule).** `CHECK (kind <> 'USERNAME' OR identifier ~ '^[a-z]{3}$')`: exactly 3 lowercase letters. Because of the CHECK, a username never has the shape of a generated employee number, so no service check is left for it. Partial unique index `login_identifiers_one_username ON (account_id) WHERE kind = 'USERNAME' AND retired_at IS NULL`: at most one active username per account. `accounts` gets `username_changed_at TIMESTAMPTZ(3)` (null until the first self-service change; BR59). The shared function `LoginIdentifier` also serves kind USERNAME (trim, lower-case). Generation: no lock namespace; the registry stays unchanged. The rule lives once, in Go: `UsernameCandidates(fullName)` returns the ordered candidates (BR58 items 3 to 5) and `AllocateUsername(accountID, candidates)` takes the first free one. The read of the allocator is one primary-key lookup: `SELECT identifier FROM login_identifiers WHERE identifier = ANY(@candidates)`, with no filter on `kind` (the primary key is shared by all three kinds, so an employee number `MAD` blocks the username `mad`). The list has at most a few hundred values. The insert is `INSERT ... ON CONFLICT (identifier) DO NOTHING`; 0 rows is a lost race: re-read and take the next free candidate, at most 10 lost races, then 409 `USERNAME_ALLOCATION_FAILED`. When no candidate is free, the allocator returns `ErrUsernameExhausted` and the account gets no row (BR58 item 6). The allocator refuses a candidate outside `^[a-z]{3}$` before any read or write. Retired names count as taken (they stay in the table). No `LIKE` prefix index is needed. The tests (AC124, AC134) run `EXPLAIN` on the read with 100,000 identifier rows and fail when the plan is a sequential scan. New queries: `ListTakenIdentifiers` (primary-key lookup), `RetireUsername`, `SetUsernameConditional` (conditional update of `username_changed_at`, D12). **Backfill:** the SQL migration `00035_employee_import.sql` creates the tables, the CHECKs, the indexes, and the email and employee number backfill (steps 1 to 5 of BR57). The username backfill is the goose Go migration `apps/api/migrations/00036_username_backfill.go`, registered by the `init()` of package `migrations`. It calls the same `UsernameCandidates` and `AllocateUsername` as the live create, for each account without an active USERNAME row, in `ORDER BY created_at, id`. The name is `employees.full_name` for an account with an employee, and `trim(users.first_name || ' ' || coalesce(users.last_name, ''))` for an account without one. An exhausted name gets no row, one log line with the account id (no name), and the run counts it; the account still logs in with its email or number, and HR or the owner sets a username by hand (BR59). A rerun reads only the accounts without a row. The tests are AC128 and AC133.

Every writer of a real `accounts.email` or of an employee number for an employee with an account writes its row in the same transaction (the shared account create, and BR56 for a later real email). A placeholder email has no row. A test fails when a create path skips the row. A CANCELLED employee's account is deleted, so the cascade removes its rows.

**Canonical form and backfill (BR57) [r5 changed, d5b-F1, d5b-F2].**

- Canonical form: the employee number is stored in upper case (the format check enforces it). The identifier of both kinds is `lower(btrim(value))`. **[r6 changed, d6-F1]** The email has one canonical form, `lower(btrim(email))`, and the same function result is written to both `accounts.email` and the EMAIL identifier, so the two values are always equal. One shared function `LoginIdentifier(kind, value)` in `platform/accountadmin` does this for the create, the import publish, BR56, the User menu create and update, the backfill test, and the login lookup. No other code trims or lower-cases an identifier or an email. Two CHECKs guard the result: `CHECK (identifier = lower(btrim(identifier)))` on `login_identifiers`, and `CHECK (email = lower(btrim(email)))` on `accounts` (added by `00035` after the normalization of the backfill below).
- Unique rule of the email: `accounts.email` already has a unique index (`accounts_email_key`, `00001_hris_init.sql:178`), but it is case-sensitive. The employee create and the seed lower-case the value (`create.go:151`, `seed.go:238`). The User menu path is not proved to do it [Likely]. So `00035` adds `CREATE UNIQUE INDEX accounts_email_lower_key ON accounts (lower(btrim(email)))`, and the shared account code writes only the canonical form (trim, then lower-case; r6). A User menu create of a case variant then answers 409.
- Backfill order in `00035` **[r6 changed, d6-F1]**: (1) a preflight `DO` block counts the groups of accounts with the same `lower(btrim(email))`, so a pair that differs only by case or edge spaces counts as a collision; if the count is above 0 it raises an exception that holds only the count (no email value, S03). It also counts the accounts whose stored email differs from `lower(btrim(email))` and reports that count in the migration log (a count, no value); (2) after a clean preflight, `UPDATE accounts SET email = lower(btrim(email)) WHERE email <> lower(btrim(email))` makes every stored email canonical (the login already trims and lower-cases the typed value, so a non-canonical stored email could not match it; `ARC` confirms this step in the DESIGN review [Guessing]); (3) it adds `CHECK (email = lower(btrim(email)))` and creates the unique index; (4) it inserts one EMAIL row (equal to the now canonical `email`) for each account whose email is not a placeholder; (5) it inserts one EMPLOYEE_NUMBER row (`lower(employee_number)`) for each employee with an account. A collision stops the migration; the operator resolves it by hand (merge or rename, with `ARC`). The design does not choose which account wins and does not add a shared-email feature.
- Parity: AC123 compares every row with its source after the backfill and after each create path.

`accounts.email` stays `NOT NULL` and `UNIQUE` (answer Q2 = B). A new check allows the domain `no-email.invalid` only in the placeholder form: `CHECK (email !~ '@no-email\.invalid$' OR email ~ '^[a-z0-9._/-]+@no-email\.invalid$')`. A placeholder derives from the employee number, so it is unique with it.

**`employee_import_credentials` (new table, r2b, planned; BR53, BR55).** One row per published batch: the encrypted credential file.

| Column | Type | Constraint |
|---|---|---|
| `batch_id` | `TEXT` | `PRIMARY KEY`; FK `employee_import_batches(id)` `ON DELETE RESTRICT` (a batch is never deleted) |
| `ciphertext` | `BYTEA NOT NULL` | AES-256-GCM output: nonce (12 bytes) + ciphertext + tag; `CHECK (octet_length(ciphertext) BETWEEN 29 AND 1048576)` |
| `account_count` | `INTEGER NOT NULL` | `CHECK (account_count > 0)` (for the activity line; a count, no value) |
| `created_at` | `TIMESTAMPTZ(3) NOT NULL` | default `now()`; the cleanup job reads it with `credential_ttl_hours` |

Index: `(created_at)` for the cleanup. The plain passwords are never a column and never a query parameter that is logged. The key is not in the database: `IMPORT_CREDENTIAL_KEY` is process configuration (`caarlos0/env`, S04), 32 bytes in base64; a key that is set and is not 32 bytes stops the start; an empty key lets the process start with a warning, and the actions that need it answer 503 `IMPORT_CREDENTIAL_KEY_MISSING`. The additional data of the encryption is the batch id, so a ciphertext cannot be moved to another batch. Key rotation is an open item for `ARC` (the first byte of the stored value can name the key id later). The row goes by the download (BR55) or by the cleanup job; it is the only place where the initial passwords live after the job ends, and only as ciphertext.

Queries (r2b): `InsertImportCredentials` (publish transaction), `LockImportCredentials` (`SELECT ... FOR UPDATE`, download), `DeleteImportCredentials` (download, cleanup older than the TTL).

**`employee_import_batches`: changes.** New columns: `source_format` (enum `employee_import_source`: `HRIS_TEMPLATE`, `TALENTA`), `batch_company_id` (FK `companies`, set for a Talenta batch, null otherwise), `default_work_arrangement_id` (FK to the reference item, set for a Talenta batch), `new_position_count` and `new_jabatan_count` (integers ≥ 0, derived and stored for the list and the dialog; `CHECK (new_jabatan_count >= new_position_count)` is wrong because a Jabatan can be new for an old position, so the only check is `>= 0`). **Batch reference (contract amendment 2026-12-23, `ui.md` names `IMP-3F9A12BC`):** `reference VARCHAR(12) NOT NULL` with `CHECK (reference ~ '^IMP-[0-9A-F]{8}$')` and the unique index `employee_import_batches_reference_key`. The service makes it at staging (`IMP-` and 8 random upper-case hex digits) and retries on a unique violation (D03); no request carries it. The list, the detail, the dialogs, and the credential file name `kredensial-<reference>.csv` show it. **Counts for wizard steps 2 and 3 (contract amendment 2026-12-23):** `resign_count` (creatable rows with a `resign_date`, which become INACTIVE employees, BR46), `file_number_count` (creatable rows with a file number, BR42), and `auto_number_count` (creatable rows that get a generated number); integers ≥ 0, `NOT NULL DEFAULT 0`, set at staging. The CHECK `employee_import_batches_row_kind_counts_check` keeps `resign_count <= ready_rows` and `file_number_count + auto_number_count <= ready_rows` (`ready_rows` includes the warning rows). `failed_code` gains two values, 13 in all: `NUMBER_TAKEN` (a file number now belongs to an employee, AC107) and `JABATAN_CREATE_FORBIDDEN` (the uploader lost `system:position:manage` or `system:role:manage`, BR50, AC97); the CHECK, the spec enum `EmployeeImportFailure`, `api.md`, and `ui.md` change together. `EMAIL_TAKEN` stays. `rows_purged_at` is set in the transaction that deletes the rows (BR36). The partial index for the row purge (`rows_purged_at IS NULL AND status IN (...)`) is dropped; the expiry index stays. `CHECK (created_count = 0 OR status = 'PUBLISHED')` stays.

**`employee_import_rows`: changes.** The columns of the earlier text change as follows.

- Removed: nothing of the earlier columns, except that `email` is no longer a duplicate key (it stays a staged column).
- New raw cells (trimmed text, length ≤ 500 for addresses, ≤ 320 for the other new columns): `employee_number`, `resign_date`, `birth_place`, `religion`, `marital_status`, `blood_type`, `nik`, `address_id_card`, `address_residential`, `grade`, `employee_class`, `job_level`.
- New derived values (BR47, BR45): `full_name_tidy`, `preferred_name_tidy`, `birth_place_tidy`, `position_tidy`; the mapped values `gender_value`, `religion_value`, `marital_status_value`, `blood_type_value` (the enums of BR49; null when the text did not match); `employee_number_value` (upper case, null for an empty cell: generated at publish).
- New flags: `creates_position` and `creates_jabatan` (booleans; the publish creates the object before the first row that needs it, BR50), `is_resigned` (true when `resign_date` parsed).
- The `issues` array may hold the severity `WARNING` for "Jabatan baru" (BR50) and for an unmapped value (BR45).
- `CHECK (state <> 'READY' OR (... all earlier resolved ids ...))` stays; for a row with `creates_jabatan` the `division_id` is required and `position_id` may be null (the position is created).
- The partial unique index on `employee_id` stays as a guard inside the publish transaction. The publish deletes all rows of the batch at its end, so after the commit the row guard is gone and the batch state is the guard (flow rule 12).
- NIK, addresses, and the other raw cells live only here until the batch ends (BR36, BR44); they are never selected into a list response (`api.md`).

**Enums (r2):** `religion`, `marital_status`, `blood_type`, `login_identifier_kind`, `employee_import_source` (spec: `Religion`, `MaritalStatus`, `BloodType`, none for the identifier kind (internal), `EmployeeImportSource`). The spec enum `EmployeeImportColumn` has the 27 columns of BR26. The set of the sensitive columns is one constant list in code (BR44): `nik`, `address_id_card`, `address_residential`.

**Queries (r2).**

| Query (sqlc name) | Used by | Notes | Status |
|---|---|---|---|
| `FindExistingEmployeeNumbers` | upload, publish re-check | `SELECT employee_number FROM employees WHERE employee_number = ANY(@numbers::text[])`; the duplicate key (BR34); replaces `FindExistingEmails` as the duplicate check. `FindExistingEmails` stays for the ERROR "email taken" and reads `login_identifiers` | planned |
| `ListCompanyCodes` | upload | One read of all company codes, active or not, for the generated-shape check (BR42 item 3) | planned |
| `ResolvePositionsAndJabatan` | upload, publish re-check | Positions by tidied name (case-insensitive) and the Jabatan of each (division, position) pair in one query each (D09) | planned |
| `DeleteImportRowsOfBatch` | every transition to PUBLISHED, REJECTED, CANCELLED, EXPIRED | `DELETE FROM employee_import_rows WHERE batch_id = @id` in the transaction of the transition, then `rows_purged_at = now()` | planned |
| `NextEmployeeNumber` (changed) | create | After formatting, a read checks that the number is free; if not, the upsert runs again (at most 10 times, BR42) | planned change of an implemented query |
| `InsertLoginIdentifier` | create, `accountadmin` | One row per identifier; a unique violation maps to 409 | planned |
| `FindCredentialByIdentifier` | login | Joins `login_identifiers` on the lower-case identifier; replaces `FindCredentialByEmail` | planned change of an implemented query |
| `ListBatchesToExpire` | cleanup job | The partial index `(updated_at) WHERE status IN ('STAGED','SUBMITTED')`; `PurgeImportRows` is removed; FAILED batches need no purge because their rows are already deleted (Q6 = A) **[r5 changed, d5b-F3]** | planned |

The shared create code for a position and a Jabatan (`CreatePosition`, `CreateRole`, BR50) keeps its queries; they move with the code to `platform/` (the queries of `rbac` that they use are copied into the shared package, not imported).

**Delete strategy (r11).** `employee_import_batch_companies`: never deleted (history with the batch header, like the header itself). The batch scope and the response `companies` read this table, never the rows (BR25).

**Delete strategy (r2).** `employee_import_rows`: hard delete in the transaction of PUBLISHED, REJECTED, CANCELLED, and EXPIRED, and by the expiry after `employee.import.expiry_days` (the earlier text with `retention_days` is replaced). FAILED: also deleted, in the second transaction that marks FAILED (user answer Q6 = A, 2026-12-23). `employee_import_credentials` (r2b): the row is deleted by the one download or by the cleanup job after `employee.import.credential_ttl_hours` (BR55). `login_identifiers`: the cascade of the account.

**Normalization (r2).** The raw cell, the tidied value, and the mapped enum value of a staged row are three columns on purpose: the raw cell is the evidence (and the input of the content hash), the tidied and mapped values are what the preview showed and the publish writes, so a later change of the tidy function cannot change a previewed row (BR47). `new_position_count` and `new_jabatan_count` are derived and stored like the other counters.

### Platform adoption (implemented, `docs/plans/2026-12-24-employee-import-platform.md`)

Job `employee-import-platform` (README → Import platform adoption delta). No migration and no new table.

- `employee_import_rows.row_number` holds `csvimport.Row.Number`, the source line of the file (BR68). It stays unique in the batch, so the key `(batch_id, row_number)`, the publish order, and the idempotency key of BR35 keep their meaning. A batch staged before the deploy keeps its data-row numbers until it ends (A-ADP1).
- `employee_import_rows.issues` keeps its stored items `{severity, column, code}` and its CHECK (array, at most 30 items). The API adds `row_number` from the row when it answers `ImportRowIssue` (BR64). So a batch staged before the deploy reads without a change.
- The "raw cell" columns hold the trimmed file text (`import_stage.go:64`, `:269`), before the tidy and the mapping; "raw" means "as the file said", not "untrimmed". `csvimport.Read` trims the cells before the module sees them (BR60), so the stored values keep their meaning. `content_hash` (row number and cells, `api.md`) is computed and recomputed from the stored rows, so it stays stable inside one batch. A leading tab or carriage return is removed by the trim, not stored (AC144).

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
| `ListImportBatches`, `CountImportBatches` | batch list | Scope (r11): a batch is visible when the actor uploaded it, or when its set in `employee_import_batch_companies` is not empty and has no company outside `@company_ids` (`NOT EXISTS`); the check never reads the rows, which are gone after the final state; the optional filter `uploader_account_id = @me` only narrows (BR25, design review r1); stable tie-break by `id` (D10) | planned |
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

## Name tidy-up (planned, job `name-tidy-up`)

No table, column, index, or constraint changes, and no goose migration. A stored name changes only when a later write of that field tidies it (BR78); the seed and the migrations do not run the function. The unique keys of the touched columns need nothing new: `positions.name` has no constraint and the `POSITION_ORDER` lock plus `PositionNameTaken` keep it unique on the tidy value (`platform/rbacadmin/position.go:70`). A case change never breaks the `lower(name)` keys of divisions and contract types, which this job does not touch (BR70).

The only data is one Settings parameter, registered in `platform/hrsettings` (catalog sync writes the first value once):

| Part | Value |
|---|---|
| Key | `name_tidy.rules` (design decision D1) |
| Owner module | `settings`; the readers are `employee`, `me`, `user`, `rbac`, and the two import jobs, through `platform/hrsettings` |
| Name, description | "Aturan perapian nama"; "Kata yang ditulis persis seperti daftar dan batas huruf kapital pendek saat nama disimpan." |
| Value type | object |
| Schema | `{"type":"object","required":["fixed_words","short_capitals_max_letters"],"additionalProperties":false,"properties":{"fixed_words":{"type":"array","maxItems":200,"uniqueItems":true,"items":{"type":"string","minLength":1,"maxLength":30,"pattern":"^[^\\s\\p{Z}\\p{C}]+$"}},"short_capitals_max_letters":{"type":"integer","minimum":0,"maximum":10}}}` |
| Scope levels, approval | global only; not sensitive, no approval flow (BR71) |
| First value | `{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}` |

One definition of "a word with no separator" serves the schema, the page, and `Tidy`: `Tidy` splits on `unicode.IsSpace` (`strings.Fields`), and the pattern `^[^\s\p{Z}\p{C}]+$` refuses every character of that set and more: ASCII white space, every Unicode separator (`\p{Z}`: U+00A0 no-break space, U+2003 em space, U+2028, U+2029), and control and format characters (`\p{C}`: U+0085, U+200B zero-width space). So no stored fixed word can be split by `Tidy`, and `dua<U+00A0>kata` is refused with 422 (AC176, AB43). The page applies the same set with a Unicode regular expression (`/[\s\p{Z}\p{C}]/u`). JSON Schema `uniqueItems` compares exact text, so `SE` and `se` pass the schema (the page and the loader compare the match key, so `ı` and `i` count as one word). The loader (`hrsettings.Policy.NameTidyRules`) keeps the first of two words that have the same match key (BR72: per rune `unicode.ToLower(unicode.ToUpper(r))`) and ignores the later one, so the result is the same on every read. The page refuses such a pair before the save (`ui.md` → Name tidy-up page). The validator is `santhosh-tekuri/jsonschema/v6`, which uses the Go regular-expression engine, so `\p{C}` is valid [Likely: the plan adds a catalog test that registers the schema and validates the first value and one bad value].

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
- r2 (planned): the NIK, the two addresses, and every other new raw cell never go to a log, an activity line, a notification, a job argument, or an error message (BR44). The identifier table has one unique key across email and number (BR43). A resigned employee has `resign_date` and status INACTIVE together (the CHECK).
- Import (planned): a batch moves only by a conditional UPDATE (D12). The counters, the status, and the error rows are tied by CHECK constraints, so an SUBMITTED batch with an error row cannot exist (BR31). A staged row creates at most one employee: the partial unique index on `employee_id` (BR35). The staged rows never change after the upload; only the purge deletes them.
- Password deadline (planned): a locked account is SUSPENDED, flagged, and has no running period (the CHECK above). Setting the status ACTIVE through the employee state change does not clear the mark (BR39): the service reads the mark, and the CHECK refuses a row that is ACTIVE with the mark.
- Gender has the values MALE and FEMALE only: ASSUMPTION A7 in the README. [Guessing]

---

# Delta 2026-12-24: no secrets at create (implemented)

The new table `account_links` and the column `accounts.activated_at` belong to `auth`: see [`../auth/data.md`](../auth/data.md) → Account links. This module adds no table and no column.

| Item | Change | Status |
|---|---|---|
| `accounts` row made by the form or the import | `must_change_password` true, `password_hash` is the shared unusable hash (argon2id of random bytes, `platform/auth.UnusableHash`), `activated_at` null. No login can match it | implemented |
| `accounts.default_password_since` | Starts when a flagged account becomes ACTIVE: at create for an ACTIVE employee, at the start job for PRE_ONBOARDING (today's rule). A PENDING account has no period, as today. It now also counts the wait for activation (A8). A redeem clears it with the flag. The deadline job reads a non-null period (`employee/queries.sql:263`), so an ACTIVE flagged account with a null period would never be suspended: the create must set it (aa-s0-F3, aa-s1-F10, aa-s2-F3) | implemented |
| `employee_import_credentials` | **No longer written.** Rows made before the release stay until the uploader downloads them or the cleanup deletes them. The table and the key `IMPORT_CREDENTIAL_KEY` go in a later chore, when the table is empty (A9 step 2) | implemented (drain) |
| `employee_import_batches.credentials_available` (derived) | Unchanged definition: a credential row exists **and** it is not past its expiry (`employee/api.md:111`). A batch published after the release never has a row. A row past its expiry that the cleanup has not deleted yet gives false, so the button never shows for a download that answers 404 (aa-s2-F12) | planned |
| `IMPORT_CREDENTIAL_KEY` | Stays configured until step 2 of A9: the download of an old file needs it to decrypt. The publish no longer reads it (AA-BR16 says it is not needed to *publish*; it is needed to *download*) (aa-s0-F9) | planned |

Data rules:

- One unusable hash may serve many rows. It is not a secret: it matches no password (AA-BR16).
- A PRE_ONBOARDING employee keeps the account status PENDING. A redeem does not change it (AA-BR9).
- The CHECK of the deadline columns is unchanged: a locked account is SUSPENDED, flagged, with no running period (BR39).
