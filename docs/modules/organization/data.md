# Organization — Data

Source of truth after migration: `apps/api/migrations/` and `apps/api/internal/modules/organization/queries.sql`. Every item is `implemented`. The tables are in `00007_organization.sql`. The seeds of the lists and the Settings first values are in `00009_hr_core_seed.sql` and the catalog code (`apps/api/internal/platform/hrsettings/hrsettings.go`). Employee tables: [`employee/data.md`](../employee/data.md).

## Model

```mermaid
erDiagram
    EMPLOYEES ||--o{ EMPLOYEE_ASSIGNMENTS : has
    EMPLOYEES ||--o{ EMPLOYEE_ASSIGNMENTS : "manages (manager_id)"
    EMPLOYEES ||--o{ EMPLOYEE_CONTRACTS : has
    CONTRACT_TYPES ||--o{ EMPLOYEE_CONTRACTS : classifies
    EMPLOYEE_CONTRACTS ||--o{ CONTRACT_EXPIRY_NOTICES : notifies
    EMPLOYEE_ASSIGNMENTS {
        text id PK
        int priority "snapshot"
        daterange period "[from, to)"
        timestamptz cancelled_at
    }
    EMPLOYEE_CONTRACTS {
        text id PK
        text category "snapshot"
        daterange period "[start, last day]"
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `contract_types` | Contract type master data (BR16) | `UNIQUE (lower(name))`; `CHECK (category IN ('PERMANENT','FIXED_TERM','OTHER'))`; `CHECK (default_months IS NULL OR default_months > 0)`; `UNIQUE (id, category)`; the composite FK `employee_contracts (contract_type_id, category) → contract_types (id, category) ON UPDATE RESTRICT` refuses a category change of a used type (no trigger); the service maps SQLSTATE 23503 of that constraint to 409 `CONTRACT_TYPE_IN_USE` | – | implemented |
| `employee_assignments` | Assignment rows (BR1–BR10) | FK `employee_id`, `manager_id` (employees), `division_id`, `position_id`, `location_id`, `employee_type_id`, `work_arrangement_id`, `assignment_type_id` all RESTRICT; `CHECK (manager_id IS DISTINCT FROM employee_id)`; `EXCLUDE USING gist (employee_id WITH =, priority WITH =, period WITH &&) WHERE (cancelled_at IS NULL)`; `CHECK (cancelled_at IS NULL OR cancel_reason IS NOT NULL)`; column `decided_by_account_id` NOT NULL (the deciding actor, BR13) | `(employee_id, lower(period))`; `(manager_id)` | implemented |
| `employee_contracts` | Contract rows (BR17–BR20) | FK `employee_id`, `contract_type_id` RESTRICT; `category` snapshot; `EXCLUDE USING gist (employee_id WITH =, period WITH &&) WHERE (cancelled_at IS NULL)` with inclusive `'[]'` range; `CHECK` end date present when `category = 'FIXED_TERM'`; `UNIQUE (employee_id, contract_number)` | `(upper(period))` partial `WHERE cancelled_at IS NULL` for the job | implemented |
| `contract_expiry_notices` | Notification dedupe (BR22) | `UNIQUE (contract_id, last_day, recipient_account_id)` | the unique key | implemented |
| `organization_requests` | Idempotency of the two POSTs (S11) | `UNIQUE (actor_account_id, idempotency_key)`; `request_hash`; result id | the unique key | implemented |

Requires the `btree_gist` extension (Settings already uses it for `settings_parameter_versions`). Contract `period` is stored inclusive of the last day. Assignment `period` is half-open. The two conventions are on purpose (BR8, BR17).

## Queries

| Query | Used by | Notes | Status |
|---|---|---|---|
| `ListAssignments`, `ListAssignmentsAsOf` | Tab | One query, `period @> @as_of::date` | implemented |
| `InsertAssignment` | create | Unique violation of the exclusion → 409 | implemented |
| `CloseLiveAssignment` | create | `UPDATE … SET period = daterange(lower(period), @d) WHERE id = @id AND cancelled_at IS NULL AND upper_inf(period)` (D12) | implemented |
| `CancelAssignment`, `CancelContract` | cancel | Conditional on `cancelled_at IS NULL` | implemented |
| `SumFixedTermDays` | contract create | Sums days of live FIXED_TERM rows of one employee; runs after the employee row lock | implemented |
| `ManagerChainCycle` | assignment create | `WITH RECURSIVE` up the manager chain on the start date; per-company advisory lock first | implemented |
| `ListExpiringContracts`, `ListContractsExpiringIn` | worklist, job | `ANY(@company_ids)`; stable order by `last_day, id` | implemented |
| `ListJabatanSyncCandidates` | sync job | Employees whose effective primary pair differs from the account Jabatan | implemented |
| `LookupDivisions` | lookups | Selects `id, name, active` only | implemented |
| `LookupPositionRoles` | lookups | Selects the position `id, name` with each Role slug and its `is_system` flag, ordered by position; the service leaves out a position whose every Role is protected (`rbac.IsProtectedRole`, BR24) | implemented |

## Reference list kinds and Settings keys

| Item | Value | Status |
|---|---|---|
| Kind `assignment_type` | Seeds: Primary, Temporary | implemented |
| Kind `work_arrangement` | Seeds: Full WFO, Hybrid | implemented |
| Key `organization.assignment.priority` | One value per type | implemented |
| Key `organization.contract.expiry_window_days` | Seed 30 | implemented |
| Key `organization.assignment.backdate_max_days` | Seed 90 | implemented |
| Key `organization.contract.fixed_term_max_years` | Seed 5 | implemented |

## Normalization

| Table | Check | Form |
|---|---|---|
| `employee_assignments` | `priority` is a stored snapshot of a Settings value on purpose, so a later priority change does not move old rows (BR2, BR11) | BCNF with one named snapshot |
| `employee_contracts` | `category` is a stored snapshot of the type; the composite FK to `contract_types (id, category)` keeps it equal | BCNF with one named snapshot |
| `contract_types` | Depends on `id` only | BCNF |

## Delete strategy (D11)

| Table | Strategy | Reason |
|---|---|---|
| `employee_assignments`, `employee_contracts` | never delete; cancel with `cancelled_at` | History (BR8, BR10) |
| `contract_types` | hard delete when unused; else deactivate | BR16 |
| `contract_expiry_notices`, `organization_requests` | hard delete after 90 days (target; no task deletes the rows yet, see the open items in the README) | Dedupe only needs recent rows |

## Data rules

- Same-priority overlap is a database invariant: the exclusion constraint (BR3, D13).
- A history row has no UPDATE path except the close and the cancel queries above (S17 does not apply: rows are domain data, not an audit table).
- Manager cycle: advisory lock per company plus the recursive check; the DB cannot express it (BR6).
- Fixed-term cap (BR19): decision (design review r1). A cross-row sum cannot be a CHECK or an EXCLUDE constraint. The invariant is kept by the employee row lock (step 3 of the lock order in [`employee/flow.md`](../employee/flow.md)) plus the sum query in the same transaction; every writer of a FIXED_TERM row goes through the one `AddContract` function. A parallel-write test proves it (plan task). A constraint trigger that re-sums the employee rows would double the check and is not added.
- `employee_assignments.decided_by_account_id` (no FK, the actor may be deleted; the account id is stored with the actor name) records the deciding actor of a row for the Jabatan job recheck (BR13, AC41).
