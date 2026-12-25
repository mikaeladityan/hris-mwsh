# Leave — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in `apps/api/internal/modules/leave/queries.sql`. This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Rules: [README](README.md). Flows: [flow.md](flow.md).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Ids are `TEXT` uuids. Times are `TIMESTAMPTZ(3)` in UTC. A date is a `DATE` (local business date of the work location). Migration numbers come after `00040`; the plan assigns them: one file for the leave tables, one for the Settings scope level `leave_type` and the seed (see [`settings/delta-time-off.md`](../settings/delta-time-off.md)).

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
        int period_no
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
| `leave_lots` | One group of days with one lapse date (BR3 to BR6, BR14). Insert only | PK `id`; FK `employee_id` RESTRICT; `CHECK (bucket IN ('ANNUAL','COMPENSATORY'))`; `CHECK (source IN ('GRANT','CARRY','COMP_CREDIT','ADJUST','OPENING'))`; `CHECK (granted_units > 0)`; `CHECK (expires_on >= period_start)`; partial `UNIQUE (employee_id, period_start) WHERE source = 'GRANT'` (one grant per period, identified by its start date, which stays stable when `leave.annual.period_months` changes; BR3, AB9); `period_no` int (1, 2, 3 in settle order, display only); `CHECK ((source = 'GRANT') = (period_no IS NOT NULL))`; `period_start` and `period_end` are `NOT NULL` for a `GRANT` lot (`leave_lots_grant_period_check`) and nullable for every other source; `UNIQUE (id, employee_id, bucket)` (target of the composite FK of an entry) and `UNIQUE (id, employee_id, period_start)` (target of the composite FK of a grant mark); the append-only triggers (see Delete strategy) | `(employee_id, bucket, expires_on)` for first-expiring-first and the expiry job; `(expires_on)` for the daily job | `apps/api/migrations/<NNNNN>_leave.sql` | implemented |
| `leave_ledger_entries` | The append-only ledger (BR1). Insert only | PK `id`; FK `employee_id` RESTRICT; composite FK `(lot_id, employee_id, bucket)` RESTRICT to `leave_lots (id, employee_id, bucket)`, `lot_id` NOT NULL for every kind (a `HOLD` and a `RELEASE` are written per lot, so the held units of each lot are known: see rule 3; the composite key keeps the employee and the bucket of an entry equal to those of its lot, D13); FK `actor_account_id` RESTRICT, null only for system kinds. A user action needs an actor (`CHECK (kind NOT IN ('HOLD','USE','COMP_CREDIT','ADJUST','REVERSAL') OR actor_account_id IS NOT NULL)`); the system kinds are `GRANT`, `EXPIRE`, `CARRY`, and the `RELEASE` that the request expiry job writes, which have no deciding account; `CHECK (kind IN ('GRANT','HOLD','USE','RELEASE','EXPIRE','ADJUST','COMP_CREDIT','CARRY','REVERSAL'))`; `CHECK (kind <> 'ADJUST' OR (reason IS NOT NULL AND char_length(reason) BETWEEN 10 AND 1000))` (a NULL reason is refused: the NULL case of a CHECK passes, so `IS NOT NULL` is explicit); `CHECK (balance_units <> 0 OR held_units <> 0)`; one CHECK per kind on the signs (see Data rules); composite FK `(operation_id, employee_id)` RESTRICT to `leave_operations (id, employee_id)` (every entry belongs to one operation of the same employee); `transfer_id` TEXT null, set only for `CARRY`, with partial `UNIQUE (transfer_id, (balance_units > 0)) WHERE kind = 'CARRY'` (one out entry and one in entry per transfer). Idempotency lives on the operation, not on the entry (see `leave_operations`) | `(employee_id, occurred_on DESC, id DESC)` for the ledger read (keyset and page); `(lot_id, employee_id, bucket)` for the composite FK and the lot balance (the leading `lot_id` serves a read by lot); `(operation_id, employee_id)` for the composite FK and the replay read; `(actor_account_id, occurred_on)` | same | implemented |
| `leave_operations` | One row per port or HR operation. It is the idempotency record: replay returns the entries of the first run (BR7, AB3, S11). Insert only | PK `id`; `operation_kind` `CHECK IN ('HOLD','USE','RELEASE','REVERSE','CREDIT','ADJUST','EXPIRE','GRANT','CARRY')`; FK `employee_id` RESTRICT; `reference_type` (`REQUEST`, `OVERTIME`, `ADJUST_KEY`, `SYSTEM`) and `reference_id` TEXT (a request id, a holiday work record id, `<actor id>:<idempotency key>` for a single HR adjustment, `<import_id>:<csv row number>` for one upload row, or `<lot id>:<run date>` and `<employee id>:<period start>` for system jobs); **`UNIQUE (reference_type, reference_id, operation_kind)`**; `request_hash BYTEA` set for `ADJUST` (same key with another hash gives 409, S11; for an upload row the hash covers employee, days, and reason, so a retry of a chunk replays the row and never conflicts with a row of another employee); `actor_account_id` FK RESTRICT null for a system operation (`EXPIRE`, `GRANT`, `CARRY`, and the request-expiry `RELEASE`); `CHECK (operation_kind NOT IN ('HOLD','USE','REVERSE','CREDIT','ADJUST') OR actor_account_id IS NOT NULL)`; `CHECK (operation_kind <> 'ADJUST' OR request_hash IS NOT NULL)`; `UNIQUE (id, employee_id)` (target of the composite FK of an entry); `as_of DATE` (the business date used for usable balance); `adjustment_run_id` FK RESTRICT null | `(employee_id, created_at)` for the FK; `(adjustment_run_id)` for the FK | same | implemented |
| `leave_grant_marks` | One row per employee and period that the grant job has settled, also when the grant is zero or the employee is not eligible (no lot, no entry) (BR3). It is also the chain of periods: each mark stores the date of the next period. Insert only | PK `(employee_id, period_start)`; FK `employee_id` RESTRICT; `period_no` int (0 for the opening mark that has no grant); `period_months` int (the length read at `period_start`); `next_due_on DATE` (`period_start` plus `period_months`); `granted_units >= 0`; `lot_id` null for a zero or skipped grant; composite FK `(lot_id, employee_id, period_start)` RESTRICT to `leave_lots (id, employee_id, period_start)`, so a mark never points at a lot of another employee or another period (a null `lot_id` skips the check: MATCH SIMPLE); `CHECK ((granted_units > 0) = (lot_id IS NOT NULL))` | PK; index `(employee_id, period_start DESC)`. The latest mark of an employee is the first row of that index (`DISTINCT ON (employee_id)`), so no "latest" flag or partial index exists and an older mark drops out of the query when a newer mark is inserted (to3-s0-F7) | same | implemented |
| `leave_adjust_counters` | Count of adjustment operations per actor per business date for the audit alert (BR18, BR21) | PK `(actor_account_id, day)`; `count > 0`; `alerted_at` null until the alert is raised | PK | same | implemented |
| `leave_commands` | Idempotency of the other HR writes (type create, change, activate, deactivate) (S11) | PK `id`; `UNIQUE (actor_account_id, operation, idempotency_key)`; `operation` is one stable constant per action, listed in a CHECK: `TYPE_CREATE`, `TYPE_UPDATE`, `TYPE_ACTIVATE`, `TYPE_DEACTIVATE`; `request_hash BYTEA`; `result_ref` (the leave type item id) | the unique key | same | implemented |
| `leave_balance_heads` | The balance and the held units per employee and bucket, kept in the same transaction as each entry. A derived value that a test replays from the ledger (AC26). It is also the row the list screen sums | PK `(employee_id, bucket)`; FK `employee_id` RESTRICT; `CHECK (balance_units >= 0)`; `CHECK (held_units >= 0)`; `CHECK (held_units <= balance_units)` (never overdrawn, BR7) | PK only (the list reads by PK range and a join) | same | implemented |
| `leave_types` | The attributes of one item of the list `leave_type`, 1:1 (BR11, user decision Q3) | PK `item_id`; composite FK `(item_kind, item_id)` → `reference_list_items (kind, id)` with `CHECK (item_kind = 'leave_type')`; `CHECK (deducts IN ('NONE','ANNUAL','COMPENSATORY'))`; `CHECK (document_rule IN ('NEVER','FROM_NTH_DAY','ALWAYS'))`; `CHECK (count_basis IN ('WORK_DAYS','CALENDAR_DAYS'))`; `CHECK (eligible_gender IS NULL OR eligible_gender = 'FEMALE')` | PK; the composite FK is covered by the PK plus the unique `(kind, id)` of the item table | same | implemented |
| `leave_adjustment_runs` | One summary row per upload run, created in the execute transaction (at enqueue) and kept after the run record is cleaned (BR16, BR18). It holds the final state, so the history never reads `import_runs` | PK `id`; `UNIQUE (import_id)` (one summary per run, AB8); FK `actor_account_id` RESTRICT; `state` `CHECK IN ('QUEUED','ACTIVE','COMPLETED','FAILED')`; `error_code` text null, set with `FAILED`; `CHECK (char_length(reason) BETWEEN 10 AND 1000)`; `CHECK (applied_rows >= 0 AND skipped_rows >= 0)`; `CHECK ((state = 'FAILED') = (error_code IS NOT NULL))` | `(actor_account_id, created_at DESC)` for the history of the owner and the FK | same | implemented |
| `leave_cursors` | Fixed go-live date of the grant job (open item O1). Holds one row: `grant_from` date, never updated after the seed. The migration inserts no row: the post-sync seed of `cmd/migrate` (plan T68) inserts `('annual_grant', <business date of BUSINESS_TIME_ZONE>)` with `ON CONFLICT DO NOTHING` (`CURRENT_DATE` follows the session time zone, not the business time zone). Job progress lives in `leave_grant_marks.next_due_on` per employee | PK `name`; `CHECK (name = 'annual_grant')` | PK | same | implemented |

`leave_operations.adjustment_run_id` links an upload operation to its run. It is null for a single adjustment. The run row is created at enqueue with `state = 'QUEUED'` and counts at zero. It is the only table here that the service updates: `state`, the two counts, and `error_code` change as the job advances, and the plan task writes that one `UPDATE` and nothing else (BR1 covers the ledger only). The history keeps `state` after the run record is deleted (7 days), also for a `FAILED` run.

## Settings scope level and parameters

The table `settings_parameter_versions` gets a new scope column `leave_type_id` (composite FK `(leave_type_kind, leave_type_id)` → `reference_list_items (kind, id)`, constant kind `leave_type`) and the scope level `leave_type`. The delta is in [`settings/delta-time-off.md`](../settings/delta-time-off.md). `leave` owns no Settings table. It reads values through `settings.Reader` with the employee and the type as the scope.

| Parameter key | Type | Scope levels used | First value |
|---|---|---|---|
| `leave.annual.period_months` | months | global | 12 (the length of a period is read on its `period_start` date and stored on the mark. The first grant is one period after `join_date`. A change applies to periods that start after its effective date; a running period keeps its length) |
| `leave.annual.days` | days | global | 12 |
| `leave.annual.eligible` | bool | global, employee type | true |
| `leave.annual.expiry_months` | months | global | 6 |
| `leave.annual.carry_over_max_days` | days | global | 0 |
| `leave.comp.expiry_days` | days | global | 90 |
| `leave.adjust_import.max_rows` | integer | global | 2,000 [Guessing, HR must confirm before go-live] |
| `leave.type.max_days_per_request` | days, 1 to 366 | global, leave type | seed per type, global about 30 [Guessing] |
| `permohonan.backdate.max_work_days` | work days | global, leave type | 1, annual 0, sick 3 |
| `permohonan.attachment.from_day` | day number | global, leave type | 3 |

The last two keys belong to the category Permohonan (owner: `permohonan`). One key name, `permohonan.attachment.from_day`, is used in the catalog, the seed, and BR13 of `permohonan`. A seed migration inserts the scoped versions with a `system` actor and an effective date at go-live.

## Queries

| Query | Purpose | Shape | Index used |
|---|---|---|---|
| `LockEmployeeLedger` | Take the employee lock before a write (D12) | `pg_advisory_xact_lock` with the namespace "leave employee ledger" and the employee id hash | – |
| `GetHeadForUpdate` | Read the head after the lock; create it first with `INSERT ... ON CONFLICT DO NOTHING` | by PK | PK |
| `ListOpenLots` | Lots with units left, first-expiring-first (BR6) | `leave_lots` joined to the sum of entries per lot, `HAVING left > 0`, `ORDER BY expires_on, id` | `(employee_id, bucket, expires_on)` |
| `GetOperation` | Replay check under the lock: the operation by `(reference_type, reference_id, operation_kind)` and its entries | by the unique key, then by `operation_id` | unique key, `(operation_id)` |
| `InsertOperation`, `InsertEntry` | Append one operation and its entries (BR1, BR7) | `INSERT` returning the row. The unique key on the operation is the second guard against a lost lock (D03) | unique key |
| `UsableBalance` | The usable units for a new hold on a business date (data rule 3a). Net of held units: the caller compares it with the requested units and subtracts nothing | sum over lots with `expires_on > $asOf` of units left minus `held_in_lot` (entries per lot) | `(employee_id, bucket, expires_on)` |
| `ApplyHead` | Update the head with the delta of an entry in the same transaction | one `UPDATE ... SET balance_units = balance_units + $, held_units = held_units + $` guarded by the CHECKs | PK |
| `ListBalances` | HR list, paged (N+1 free) | `leave_balance_heads` pivoted per employee, joined to `employees` and the company access list, filtered by search and company | PK, employee indexes |
| `NextExpiry` | The earliest lot with units left per employee, for the list and the tab | lateral join on `ListOpenLots` limit 1, batched with `= ANY($ids)` | `(employee_id, bucket, expires_on)` |
| `ListLedger` | Ledger of one employee | page and take for HR, keyset on `(occurred_on, id)` for the employee tab | `(employee_id, occurred_on DESC, id DESC)` |
| `DueAnniversaries` | Active employees whose latest `leave_grant_marks` row has `next_due_on <= today`, plus active employees with no mark (they get an opening mark first). **Eligibility is not a filter here**: an ineligible or zero-grant period is still selected so that the settle step writes its mark (BR3, AC3, AC29) | batch of 200, `FOR UPDATE SKIP LOCKED` on a work row set. The latest mark per employee comes from `DISTINCT ON (employee_id) ... ORDER BY employee_id, period_start DESC`, then the filter `next_due_on <= today` applies to that row only | the mark PK and the index `(employee_id, period_start DESC)` |
| `DueExpiryLots` | Lots whose `expires_on` is today or earlier with units left, by keyset `(expires_on, id)` after the last lot of this run | batch of 200 per page; the run keeps its last key, so held lots are visited once per run (J03) | `(expires_on, id)` |
| `BumpAdjustCounter` | Atomic upsert of the counter and the alert flag (BR18, BR21) | `INSERT ... ON CONFLICT DO UPDATE SET count = count + 1 RETURNING count, alerted_at` | PK |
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
| reference type | `REQUEST`, `OVERTIME`, `ADJUST_KEY`, `SYSTEM` | `leave_operations.reference_type` |
| operation kind | `HOLD`, `USE`, `RELEASE`, `REVERSE`, `CREDIT`, `ADJUST`, `EXPIRE`, `GRANT`, `CARRY` | `leave_operations.operation_kind` |
| run state | `QUEUED`, `ACTIVE`, `COMPLETED`, `FAILED` | `leave_adjustment_runs.state` |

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
| `leave_ledger_entries`, `leave_lots` | Never deleted, never updated, never truncated. A row trigger refuses `UPDATE` and `DELETE` for every role, the owner included. A statement trigger refuses `TRUNCATE` unless the transaction sets `hris.ledger_maintenance` to `on` (`SET LOCAL`); only the test cleanup (`dbtest.TruncateCascade`) sets it. `REVOKE UPDATE, DELETE, TRUNCATE ... FROM PUBLIC`. The app role has `INSERT` and `SELECT` only: see the Operations note (BR1, AC26) | Audit, S13 |
| `leave_balance_heads` | Updated by the service in the ledger transaction. Never deleted | Derived value |
| `leave_types` and its item | Deactivate (`active = false`). Hard delete only when nothing references it | Requests keep the snapshot; history stays |
| `leave_adjustment_runs` | Kept. A retention window is a later decision | Summary for audit |

## Operations note (deployment)

The migration cannot grant the app role its limits, because the role name is deployment configuration and is not in the repo. It owns two guards that hold for every role: the triggers of the Delete strategy. The deployment adds the third guard as a step of its own:

1. Create a separate owner role for the leave tables. The migration runs as that role.
2. Give the app role `SELECT` and `INSERT` on `leave_ledger_entries` and `leave_lots` and nothing else on them. The service also needs `SELECT` and `INSERT` on `leave_operations`, `leave_grant_marks`, and `leave_commands`, and `SELECT`, `INSERT`, and `UPDATE` on `leave_balance_heads`, `leave_adjust_counters`, and `leave_adjustment_runs`.
3. Never give the app role membership in the owner role. The owner can drop a trigger.
4. Never set `hris.ledger_maintenance` in application code or in a role default. Only a maintenance session of an operator sets it.

A test that runs `TRUNCATE` on `employees`, `accounts`, or a leave table calls `dbtest.TruncateCascade`. The CASCADE of such a statement reaches the ledger tables through their foreign keys.

## Data rules

1. **Signs per kind.** `GRANT`, `COMP_CREDIT`: `balance_units > 0`, `held_units = 0`. `CARRY`: `balance_units <> 0`, `held_units = 0`; it always comes as a pair with the same `transfer_id` (out of the source lot, negative, and into the carry lot, positive) with the same absolute value, written in one statement. The pair changes the head by zero. A test replays the ledger after a carry (AC5). `HOLD`: `balance_units = 0`, `held_units > 0`. `RELEASE`: `balance_units = 0`, `held_units < 0`. `USE`: `balance_units < 0`, `held_units <= 0` (it converts a hold). `EXPIRE`: `balance_units < 0`, `held_units = 0`. `ADJUST` and `REVERSAL`: `balance_units <> 0`, `held_units = 0`. A CHECK per kind enforces this (no hand-built entry can break the head).
2. **Periods (L238).** A balance per period is a lot per period. The grant job writes the lot and its `GRANT` entry for each new anniversary, one transaction per employee. The row that carries the period is `leave_lots` (`period_start`, `period_end`, `period_no`). A balance read sums the heads, and the lot list reads exact lots. No read assumes a lot for "this year": the screen shows lots by `expires_on`.
3. **Expiry and holds, per lot.** A `HOLD` allocates its units to lots first-expiring-first among the usable lots and writes one `HOLD` entry per lot (`lot_id`, `held_units`). `USE` converts the held units of the same lot, `RELEASE` frees them from the same lot, and no call moves a hold to another lot. So `held_in_lot = Σ held_units of the lot entries` is exact. The expiry job expires `min(units left in the lot, units left − held_in_lot)` of each lot. A lot that is fully held stays whole and the job tries again the next day (ARC decision O-L1 in [flow.md](flow.md)). A new lot that appears later (a grant or a carry) never takes over the protection of an older hold (BR4, AC30).
3a. **Usable balance by business date.** A lot is usable for a new hold only when `expires_on` is after the business date of the transaction (BR4). `usable(asOf) = Σ over lots with expires_on > asOf of (units left − held_in_lot)`. This value is already net of held units, so a `HOLD` of N units needs `usable(asOf) >= N` and subtracts nothing a second time (to2-s0-F1). A new `HOLD` checks `usable`, not `balance − held`, and stores `as_of` on its operation. A lot past its `expires_on` that the job has not yet expired is balance but not usable, so a request at 00:15 on `expires_on` cannot take it, with or without a late job. A hold made before the lapse stays protected: its `USE` may take units from a lot that lapsed after the hold's `as_of` (O-L1). A `REVERSE` returns units to the original lot. If that lot is past `expires_on`, the units are balance but not usable and the next expiry run expires them (AC28).
4. **Opening balance.** The first load comes from the adjustment upload. It writes an `ADJUST` entry and a lot with `source = 'ADJUST'` whose `expires_on` is the next anniversary plus the expiry months. A negative adjustment takes units from lots first-expiring-first and writes one `ADJUST` entry per lot. Each lot gives at most `units left − held_in_lot`, so a held unit is never taken (BR4, to3-s0-F1). The total it may take is the sum of those free units, the same value as the free part of `UsableBalance`, not the plain balance. Example: lot A has 4 units, all held. Lot B has 4 free units. An adjustment of −4 skips A, takes 4 from B, and the approval of the hold still uses A (AC34). More than the free units gives 422 `INSUFFICIENT_BALANCE`.
5. **Idempotency (BR7, S11).** Every write first takes the employee lock, then looks up its `leave_operations` row by `(reference_type, reference_id, operation_kind)`. If the row exists, the call returns the entries of that operation as stored, with their lots. It never selects lots again, so a replay after lot A was used up cannot move to lot B. If the row does not exist, the call inserts the operation, then the entries. For an HR adjustment the reference is the actor id and the idempotency key, and the stored `request_hash` decides: same hash replays (200), another hash is 409. An entry keeps `reference_type`, `reference_id`, and `reference_date` only for display. A hold is one operation per request. `USE` is one operation per request that writes one entry per lot and per day. A `REVERSE` is one operation per cancellation request.
5a. **Carry transfer (BR5).** The limit is the value of `leave.annual.carry_over_max_days` in force on the `expires_on` date of the lapsing lot (not on the run date). The carry limit left for a target period is `max(0, limit − Σ CARRY-in units already stored for that employee and target period)` (the sum of the transfers, not a run counter). A lower limit set between two runs never gives a negative carry. A second run after a hold release carries only the rest. Units that `Reverse` returned to the lot on or after its `expires_on` are not carry-eligible, and they lapse first (the lot is already lapsed from 00:00 of `expires_on`, BR4). The carry base is only the **free** units: `expirable = units left − held_in_lot`. Two aggregates, both stated by column and sign (to4-s0-F3): `R = Σ balance_units of REVERSAL entries of the lot with occurred_on >= expires_on` (the business date of the return, `>=`, so a cancellation on the `expires_on` date before the job counts, to4-s0-F2; positive values), and `E = −Σ balance_units of EXPIRE entries of the lot` (an `EXPIRE` entry stores a negative `balance_units`, so `E` is a positive magnitude). Then `returned_left = max(0, R − E)`, `eligible_free = max(0, expirable − returned_left)`, and `carry = min(limitLeft, eligible_free)` (to2-s0-F5, to3-s0-F2, AC28, AC33). Example: a lapsed lot has 4 held units and a cancellation returns 2. Then `left = 6`, `expirable = 2`, `returned_left = 2`, `eligible_free = 0`. The job expires 2, carries 0, and 4 stay held. After the first run the ledger holds `EXPIRE −2`, so `R = 2`, `E = 2`, `returned_left = 0`. After the hold is released, the 4 free units may carry up to the limit left. Same-day case: a cancellation on the `expires_on` date at 09:00, before the job at 01:30 of the next run date, returns 2 units with `occurred_on = expires_on`; they count in `R`, so 2 units lapse and 0 carry. Tests use signed ledger entries through the whole sequence (AC28, AC33). The carry lot is a new lot of `source = 'CARRY'`. Its `expires_on` is computed from `join_date`, the period length, and `leave.annual.expiry_months`: the `expires_on` the next grant lot has or would have. It does not read the next grant lot, so a missing or used-up grant does not matter.
5b. **Period settled.** The grant job writes a `leave_grant_marks` row for every settled period. A zero grant (`leave.annual.days` = 0) writes a mark with `granted_units = 0` and no lot and no entry. `DueAnniversaries` excludes periods that have a mark.
5c. **Adjust counter.** One adjustment operation (a single call or one upload row) adds 1 to `leave_adjust_counters` in an atomic upsert in the same transaction. When the count first passes 20 for the actor and day, the service sets `alerted_at` and writes the alert. Nothing is refused (BR21). An adjustment over several lots counts once.
6. **No cross-module FK from the entries to requests.** `reference_id` is text with no FK. `permohonan` tables must not be referenced from `leave` (A03). The service checks the request through the port arguments only.
7. **Bounds (L458, L380).** `leave.type.max_days_per_request` has the catalog maximum 366. A hold is at most 2 × 366 units, so a request that the type limit accepts always fits the entry bound. An adjustment is at most 2 × 1,000 units (a code invariant with a reason: it protects the integer). The reason text is at most 1,000 characters.
9. **Leave type authority.** A leave type is one catalog for every company of the deployment: it has no company column. Its management therefore needs the key `master-data:manage` and the all-company access (`company:access:all`, ADR 0035). A manager with one company only reads the types and cannot write them (403).
8. **Gender.** `eligible_gender` reads the employee `gender` column. A null gender on the employee refuses a type with `eligible_gender` (422 `TYPE_NOT_ALLOWED`). [Likely]: the employee form requires gender; check `docs/modules/employee/data.md` before the plan.
