# Employee — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in
`apps/api/internal/modules/employee/queries.sql`. This file shows the tables and the decisions,
not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Tables of the assignments and contracts are in
[`organization/data.md`](../organization/data.md). Every item is `implemented`.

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

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `employees` | never hard delete; status `INACTIVE` or `CANCELLED` | kept; the retention window waits for OD-011 (HR, Legal) | Audit and later modules refer to the id |
| `employee_status_history` | never (append-only, S17) | follows `employees` | Audit |
| `employee_create_requests` | hard delete after 90 days by the existing retention pattern | 90 days (target; no task deletes the rows yet: see the open items in the README) | A key older than a day is never replayed; the row only needs to outlive client retries |
| `accounts` of a CANCELLED employee | hard delete in the state change transaction | – | The account never worked (BR12) |

## Data rules

- Exactly one account per employee, one employee per account: `UNIQUE (account_id)` and the CHECK above (BR1).
- The number is unique: `UNIQUE (employee_number)`; no UPDATE path sets it (BR3).
- The company never changes: no query updates `company_id` (BR4).
- A transition is a conditional UPDATE; the history row is in the same transaction (D12, BR6).
- The activity log line holds the number, the id, and field names only (BR17).
- Gender has the values MALE and FEMALE only: ASSUMPTION A7 in the README. [Guessing]
