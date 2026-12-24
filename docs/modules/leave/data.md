# Leave — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in `apps/api/internal/modules/leave/queries.sql`. This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Rules: [README](README.md). Flows: [flow.md](flow.md).

Every item is `planned` (no plan file yet). Ids are `TEXT` uuids. Times are `TIMESTAMPTZ(3)` in UTC. A date is a `DATE` (local business date of the work location). Migration numbers come after `00040`; the plan assigns them: one file for the leave tables, one for the Settings scope level `leave_type` and the seed (see [`settings/delta-time-off.md`](../settings/delta-time-off.md)).

## Model

```mermaid
erDiagram
    EMPLOYEES ||--o{ LEAVE_LOTS : owns
    EMPLOYEES ||--o{ LEAVE_BALANCE_HEADS : has
    LEAVE_LOTS ||--o{ LEAVE_LEDGER_ENTRIES : "moves units of"
    EMPLOYEES ||--o{ LEAVE_LEDGER_ENTRIES : has
    REFERENCE_LIST_ITEMS ||--o| LEAVE_TYPES : "kind leave_type"
    LEAVE_ADJUSTMENT_RUNS ||--o{ LEAVE_LEDGER_ENTRIES : "writes ADJUST"
    LEAVE_LOTS {
        text id PK
        text employee_id FK
        string bucket
        string source
        int granted_units
        date period_start
        date period_end
        date expires_on
        int anniversary_no
    }
    LEAVE_LEDGER_ENTRIES {
        text id PK
        text employee_id FK
        text lot_id FK
        string bucket
        string kind
        int balance_units
        int held_units
        string reference_type
        text reference_id
        date reference_date
        date occurred_on
        text actor_account_id FK
        text reason
    }
    LEAVE_BALANCE_HEADS {
        text employee_id PK
        string bucket PK
        int balance_units
        int held_units
    }
    LEAVE_TYPES {
        text item_id PK
        string deducts
        bool paid
        string document_rule
        string count_basis
        bool allows_half_day
        bool excuses_attendance
        string eligible_gender
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `leave_lots` | One group of days with one lapse date (BR3 to BR6, BR14). Insert only | PK `id`; FK `employee_id` RESTRICT; `CHECK (bucket IN ('ANNUAL','COMPENSATORY'))`; `CHECK (source IN ('GRANT','CARRY','COMP_CREDIT','ADJUST','OPENING'))`; `CHECK (granted_units > 0)`; `CHECK (expires_on >= period_start)`; partial `UNIQUE (employee_id, anniversary_no) WHERE source = 'GRANT'` (one grant per period, BR3, AB9); `CHECK ((source = 'GRANT') = (anniversary_no IS NOT NULL))` | `(employee_id, bucket, expires_on)` for first-expiring-first and the expiry job; `(expires_on)` for the daily job | `apps/api/migrations/<NNNNN>_leave.sql` | planned |
| `leave_ledger_entries` | The append-only ledger (BR1). Insert only | PK `id`; FK `employee_id` RESTRICT; FK `lot_id` RESTRICT, null only for `HOLD` and `RELEASE`; FK `actor_account_id` RESTRICT, null only for system kinds; `CHECK (kind IN ('GRANT','HOLD','USE','RELEASE','EXPIRE','ADJUST','COMP_CREDIT','CARRY','REVERSAL'))`; `CHECK (kind <> 'ADJUST' OR char_length(reason) BETWEEN 10 AND 1000)`; `CHECK (balance_units <> 0 OR held_units <> 0)`; one CHECK per kind on the signs (see Data rules); partial `UNIQUE (reference_id, kind, reference_date, bucket, lot_key) WHERE reference_type = 'REQUEST'`, where `lot_key` is a generated column `COALESCE(lot_id, '')` (a use that spans two lots on one date writes two rows) (idempotent hold, use, release, reverse; BR7, AB3) | `(employee_id, occurred_on DESC, id DESC)` for the ledger read (keyset and page); `(lot_id)` for the FK and the lot balance; `(reference_type, reference_id)`; `(actor_account_id, occurred_on)` for the daily adjust count (BR18) | same | planned |
| `leave_balance_heads` | The balance and the held units per employee and bucket, kept in the same transaction as each entry. A derived value that a test replays from the ledger (AC26). It is also the row the list screen sums | PK `(employee_id, bucket)`; FK `employee_id` RESTRICT; `CHECK (balance_units >= 0)`; `CHECK (held_units >= 0)`; `CHECK (held_units <= balance_units)` (never overdrawn, BR7) | PK only (the list reads by PK range and a join) | same | planned |
| `leave_types` | The attributes of one item of the list `leave_type`, 1:1 (BR11, user decision Q3) | PK `item_id`; composite FK `(item_kind, item_id)` → `reference_list_items (kind, id)` with `CHECK (item_kind = 'leave_type')`; `CHECK (deducts IN ('NONE','ANNUAL','COMPENSATORY'))`; `CHECK (document_rule IN ('NEVER','FROM_NTH_DAY','ALWAYS'))`; `CHECK (count_basis IN ('WORK_DAYS','CALENDAR_DAYS'))`; `CHECK (eligible_gender IS NULL OR eligible_gender = 'FEMALE')` | PK; the composite FK is covered by the PK plus the unique `(kind, id)` of the item table | same | planned |
| `leave_adjustment_runs` | One summary row per upload run, kept after the run record is cleaned (BR16, BR18). Insert only after the run ends | PK `id`; `UNIQUE (import_id)` (one summary per run, AB8); FK `actor_account_id` RESTRICT; `CHECK (char_length(reason) BETWEEN 10 AND 1000)`; `CHECK (applied_rows >= 0 AND skipped_rows >= 0)` | `(created_at DESC)` for the history; `(actor_account_id)` for the FK | same | planned |
| `leave_cursors` | Go-live cursor of the grant job (open item O1). Holds one row: `grant_from` date | PK `name`; `CHECK (name = 'annual_grant')` | PK | same | planned |

`leave_ledger_entries.adjustment_run_id` (nullable FK to `leave_adjustment_runs`, RESTRICT, indexed) links an upload `ADJUST` to its run. It is null for a single adjustment. The run row is written first with the counts at zero, so the column name in the ERD is the link. A run row is the only table here that the service updates (counts at the end), so it is not insert only: the plan task writes one `UPDATE` for the counts and nothing else (BR1 covers the ledger only).

## Settings scope level and parameters

The table `settings_parameter_versions` gets a new scope column `leave_type_id` (composite FK `(leave_type_kind, leave_type_id)` → `reference_list_items (kind, id)`, constant kind `leave_type`) and the scope level `leave_type`. The delta is in [`settings/delta-time-off.md`](../settings/delta-time-off.md). `leave` owns no Settings table. It reads values through `settings.Reader` with the employee and the type as the scope.

| Parameter key | Type | Scope levels used | First value |
|---|---|---|---|
| `leave.annual.days` | days | global | 12 |
| `leave.annual.eligible` | bool | global, employee type | true |
| `leave.annual.expiry_months` | months | global | 6 |
| `leave.annual.carry_over_max_days` | days | global | 0 |
| `leave.comp.expiry_days` | days | global | 90 |
| `leave.adjust_import.max_rows` | integer | global | 2,000 [Guessing] |
| `leave.type.max_days_per_request` | days | global, leave type | seed per type, global about 30 [Guessing] |
| `permohonan.backdate.max_work_days` | work days | global, leave type | 1, annual 0, sick 3 |
| `permohonan.attachment.from_day` | day number | global, leave type | 2 |

The last two keys belong to the category Permohonan (owner: `permohonan`). A seed migration inserts the scoped versions with a `system` actor and an effective date at go-live.

## Queries

| Query | Purpose | Shape | Index used |
|---|---|---|---|
| `LockEmployeeLedger` | Take the employee lock before a write (D12) | `pg_advisory_xact_lock` with the namespace "leave employee ledger" and the employee id hash | – |
| `GetHeadForUpdate` | Read the head after the lock; create it first with `INSERT ... ON CONFLICT DO NOTHING` | by PK | PK |
| `ListOpenLots` | Lots with units left, first-expiring-first (BR6) | `leave_lots` joined to the sum of entries per lot, `HAVING left > 0`, `ORDER BY expires_on, id` | `(employee_id, bucket, expires_on)` |
| `InsertEntry` | Append one entry (BR1) | `INSERT` returning the row. The unique key makes a replay a no-op that reads the first result (D03) | unique key |
| `ApplyHead` | Update the head with the delta of an entry in the same transaction | one `UPDATE ... SET balance_units = balance_units + $, held_units = held_units + $` guarded by the CHECKs | PK |
| `ListBalances` | HR list, paged (N+1 free) | `leave_balance_heads` pivoted per employee, joined to `employees` and the company access list, filtered by search and company | PK, employee indexes |
| `NextExpiry` | The earliest lot with units left per employee, for the list and the tab | lateral join on `ListOpenLots` limit 1, batched with `= ANY($ids)` | `(employee_id, bucket, expires_on)` |
| `ListLedger` | Ledger of one employee | page and take for HR, keyset on `(occurred_on, id)` for the employee tab | `(employee_id, occurred_on DESC, id DESC)` |
| `DueAnniversaries` | Employees whose anniversary is today or between the cursor and today, eligible, with no grant row for that period | batch of 200, `FOR UPDATE SKIP LOCKED` on a work row set | `employees (join_date)`; the unique grant key |
| `DueExpiryLots` | Lots whose `expires_on` is today or earlier with units left | batch of 200 | `(expires_on)` |
| `CountAdjustsToday` | Adjust entries per actor per day (BR18) | count by `actor_account_id` and `occurred_on` | `(actor_account_id, occurred_on)` |
| `ReplayBalance` | Test and audit read: sum the ledger per bucket and compare with the head | `SUM` grouped by bucket | `(employee_id, ...)` |

## Enums

| Enum | Values | Where |
|---|---|---|
| bucket | `ANNUAL`, `COMPENSATORY` | `leave_lots`, `leave_ledger_entries`, `leave_balance_heads` |
| lot source | `GRANT`, `CARRY`, `COMP_CREDIT`, `ADJUST`, `OPENING` | `leave_lots.source` |
| entry kind | `GRANT`, `HOLD`, `USE`, `RELEASE`, `EXPIRE`, `ADJUST`, `COMP_CREDIT`, `CARRY`, `REVERSAL` | `leave_ledger_entries.kind` |
| deducts | `NONE`, `ANNUAL`, `COMPENSATORY` | `leave_types.deducts` |
| document rule | `NEVER`, `FROM_NTH_DAY`, `ALWAYS` | `leave_types.document_rule` |
| count basis | `WORK_DAYS`, `CALENDAR_DAYS` | `leave_types.count_basis` |
| reference type | `REQUEST`, `ANNIVERSARY`, `EXPIRY`, `ADJUSTMENT`, `OVERTIME` | `leave_ledger_entries.reference_type` |

All enums are text with a CHECK, like the other modules. The OpenAPI enum names are `LeaveBucket`, `LeaveEntryKind`, `LeaveDeducts`, `LeaveDocumentRule`, `LeaveCountBasis`. The CHECK list and the OpenAPI list must match (L261).

## Normalization

| Fact | Where it lives once | Why not repeated |
|---|---|---|
| Name, code, active, sort order of a type | `reference_list_items` | Data Master list engine owns it |
| Attributes of a type | `leave_types` | 1:1 with the item, so no nullable attribute columns on the shared item table |
| Numbers of a type (days limit, backdate, attachment day) | `settings_parameter_versions` at scope `leave_type` | Versioned and maker-checked; user decision Q3 |
| The balance | `leave_ledger_entries` (truth), `leave_balance_heads` (derived) | The head is a cache of the sum with a replay test; the list screen cannot sum 5,000 ledgers per page |
| Employee name and number | `employees` | Joined at read |
| Type snapshot of a request | `permohonan_time_off.type_snapshot` | A request keeps its own copy (BR12); leave stores no snapshot |

## Reference check

| Existing table | What this design reads or links | Check made |
|---|---|---|
| `employees` | `join_date`, `status`, `gender`, `employee_type_id`, company | FK from `leave_lots` and `leave_ledger_entries` is RESTRICT. Tests and scripts that delete employees: grep before the plan (L290). The inactive rule (BR20) uses `status` |
| `reference_list_kinds` and `reference_list_items` | New kind `leave_type`, the composite FK | The catalog or a migration inserts the kind. Item delete is refused when a row references it (409, existing rule BR31 of settings) |
| `settings_parameter_versions` | New scope column, new CHECK branch, new `scope_key` formula | See the settings delta. The existing `EXCLUDE` constraint stays. A migration test checks the old rows still satisfy the CHECK |
| `accounts` | `actor_account_id` FK | RESTRICT |
| `import_runs` | `leave_adjustment_runs.import_id` is a plain text column, no FK | The run record is hard deleted after 7 days; the summary row must survive |

## Delete strategy (D11)

| Entity | Strategy | Reason |
|---|---|---|
| `leave_ledger_entries`, `leave_lots` | Never deleted, never updated. The app role has `INSERT` and `SELECT` only (BR1, AC26) | Audit, S13 |
| `leave_balance_heads` | Updated by the service in the ledger transaction. Never deleted | Derived value |
| `leave_types` and its item | Deactivate (`active = false`). Hard delete only when nothing references it | Requests keep the snapshot; history stays |
| `leave_adjustment_runs` | Kept. A retention window is a later decision | Summary for audit |

## Data rules

1. **Signs per kind.** `GRANT`, `CARRY`, `COMP_CREDIT`: `balance_units > 0`, `held_units = 0`. `HOLD`: `balance_units = 0`, `held_units > 0`. `RELEASE`: `balance_units = 0`, `held_units < 0`. `USE`: `balance_units < 0`, `held_units <= 0` (it converts a hold). `EXPIRE`: `balance_units < 0`, `held_units = 0`. `ADJUST` and `REVERSAL`: `balance_units <> 0`, `held_units = 0`. A CHECK per kind enforces this (no hand-built entry can break the head).
2. **Periods (L238).** A balance per period is a lot per period. The grant job writes the lot and its `GRANT` entry for each new anniversary, one transaction per employee. The row that carries the period is `leave_lots` (`period_start`, `period_end`, `anniversary_no`). A balance read sums the heads, and the lot list reads exact lots. No read assumes a lot for "this year": the screen shows lots by `expires_on`.
3. **Expiry and holds.** The expiry job expires `min(units left in the lot, balance - held)` units. Units of a lot that are under a hold stay and the job tries again the next day (ARC decision O-L1 in [flow.md](flow.md)).
4. **Opening balance.** The first load comes from the adjustment upload. It writes an `ADJUST` entry and a lot with `source = 'ADJUST'` whose `expires_on` is the next anniversary plus the expiry months. A negative adjustment takes units from lots first-expiring-first (`ADJUST` entries per lot). It cannot go below the available balance.
5. **Idempotency.** A hold, use, release, or reversal carries the request id and the request date in `reference_id` and `reference_date`. A replay hits the unique key and returns the first result. A hold is one entry per request and bucket, so `reference_date` is the request start date for `HOLD` and `RELEASE`. `USE` and `REVERSAL` write one entry per lot and per day date, so `reference_date` is the day date.
6. **No cross-module FK from the entries to requests.** `reference_id` is text with no FK. `permohonan` tables must not be referenced from `leave` (A03). The service checks the request through the port arguments only.
7. **Bounds (L458, L380).** `units` per entry is at most 2 × 366 for a request and 2 × 1,000 for an adjustment (a code invariant with a reason: it protects the integer). The reason text is at most 1,000 characters.
8. **Gender.** `eligible_gender` reads the employee `gender` column. A null gender on the employee refuses a type with `eligible_gender` (422 `TYPE_NOT_ALLOWED`). [Likely]: the employee form requires gender; check `docs/modules/employee/data.md` before the plan.
