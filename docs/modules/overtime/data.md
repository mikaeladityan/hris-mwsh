# Overtime — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in `apps/api/internal/modules/overtime/queries.sql`. This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Rules: [README](README.md). Flows: [flow.md](flow.md).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Ids are `TEXT` uuids. Times are `TIMESTAMPTZ(3)` in UTC. A date is a `DATE` (local business date of the work location). All overtime tables are in one file: `apps/api/migrations/00048_overtime.sql`.

## Model

```mermaid
erDiagram
    EMPLOYEES ||--o{ OVERTIME_ORDERS : "is ordered"
    OVERTIME_ORDERS ||--o{ OVERTIME_ORDER_STEPS : "decided by"
    OVERTIME_ORDERS ||--o| OVERTIME_REALIZATIONS : "after the window"
    OVERTIME_REALIZATIONS ||--o{ OVERTIME_VERIFICATIONS : "checked by HR"
    EMPLOYEES ||--o{ OVERTIME_HOLIDAY_WORK : "worked on a day off"
    OVERTIME_HOLIDAY_WORK ||--o{ OVERTIME_HOLIDAY_WORK_ORDERS : "ROSTER has 0 links, ORDER has 1 or more"
    OVERTIME_ORDERS ||--o{ OVERTIME_HOLIDAY_WORK_ORDERS : "counted in"
    OVERTIME_ORDERS {
        text id PK
        text reference
        text employee_id FK
        text company_id FK
        text created_by_employee_id FK
        date work_date
        timestamptz window_start
        timestamptz window_end
        string day_type
        string compensation
        string status
        int current_step_order
        text workflow_version_id FK
        text idempotency_key
        text request_hash
    }
    OVERTIME_REALIZATIONS {
        text id PK
        text order_id FK
        int proposed_minutes
        jsonb worked_intervals
        string status
    }
    OVERTIME_VERIFICATIONS {
        text id PK
        text realization_id FK
        int verified_minutes
        text reason
        text verified_by_account_id FK
    }
    OVERTIME_HOLIDAY_WORK {
        text id PK
        text employee_id FK
        date work_date
        string source
        int reference_minutes
        int worked_minutes
        int proposed_units
        string status
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `overtime_orders` | The order (BR1, BR4) | PK `id`; `UNIQUE (reference)` (`LMB-` plus 8 hex digits); FK `employee_id`, `company_id`, `created_by_employee_id` RESTRICT; FK `workflow_version_id` RESTRICT; `CHECK (status IN ('PENDING','APPROVED','ACTIVE','REJECTED','DECLINED','CANCELLED','EXPIRED'))`; `CHECK (day_type IN ('WORKDAY','WEEKLY_REST','PUBLIC_HOLIDAY'))`; `CHECK (compensation IN ('PAY','COMP_LEAVE'))`; `CHECK (day_type <> 'WORKDAY' OR compensation = 'PAY')` (BR1); `CHECK (window_end > window_start)`; `CHECK (window_end - window_start <= interval '24 hours')` (BR6); `CHECK (char_length(reason) BETWEEN 10 AND 1000)`; `CHECK (created_by_employee_id <> employee_id)` (an Atasan does not order self, AB2); **exclusion** `EXCLUDE USING gist (employee_id WITH =, tstzrange(window_start, window_end) WITH &&) WHERE (status IN ('PENDING','APPROVED','ACTIVE'))` (BR7, AC9); `UNIQUE (created_by_account_id, idempotency_key)`; `row_version INTEGER NOT NULL` (+1 on every status change; accept, decline, and cancel carry the version the caller saw, a stale one gives 409); a CHECK that `accepted_at`, `decided_at`, `cancelled_at`, and `expired_at` fit the status (one CHECK per status group, as `permohonan_requests`) | `(employee_id, work_date DESC)`; `(company_id, status, work_date DESC)`; `(status, window_start)` for the expiry job; `(created_by_employee_id)` for the FK | `apps/api/migrations/00048_overtime.sql`; `00051_overtime_order_decline_note.sql` adds `decline_note` (A8) | implemented |
| `overtime_order_steps` | One row per workflow step of an order (BR2). Same shape as `permohonan_steps` | PK `id`; FK `order_id` RESTRICT; `UNIQUE (order_id, step_order)`; `CHECK (status IN ('WAITING','PENDING','APPROVED','REJECTED','SKIPPED'))`; `approver_kind` (`ATASAN` or `PERMISSION`) with a CHECK per status: a step that can be decided (`WAITING`, `PENDING`, `APPROVED`, `REJECTED`) has exactly one of `approver_employee_id` (kind `ATASAN`) or `permission_key` (kind `PERMISSION`); a `SKIPPED` step may have neither; `due_at` is set when the step becomes `PENDING` (not at submit), so a later step never escalates before its turn; `decided_by_account_id` FK RESTRICT | `(order_id)`; `(approver_employee_id, status)` for the worklist; `(permission_key, status)` | same | implemented |
| `overtime_realizations` | The proposal after the window (BR8). One per order | PK `id`; `UNIQUE (order_id)`; FK `order_id` RESTRICT; `CHECK (proposed_minutes >= 0 AND proposed_minutes <= 1440)`; `worked_intervals JSONB NOT NULL` (the list of effective pairs `{in, out}` that the proposal used, as a snapshot: it replaces the single `punch_in` and `punch_out` of the ERD); `CHECK (status IN ('PROPOSED','VERIFIED'))` | `(status, created_at)` for the HR list | same | implemented |
| `overtime_verifications` | HR verification rows, append-only (BR8, BR14, S13). The current value is the row with the largest `revision_no` | PK `id`; FK `realization_id` RESTRICT; FK `verified_by_account_id` RESTRICT; `revision_no INTEGER NOT NULL`, `UNIQUE (realization_id, revision_no)`, assigned as `max + 1` under the lock of the realization row; `CHECK (verified_minutes >= 0)`; `CHECK (char_length(reason) BETWEEN 10 AND 1000)`; the automatic text "Sesuai usulan" is used only for revision 1 when `verified_minutes` equals the proposal, and every later revision stores the reason that HR wrote; the "only lower" rule is checked in the service against `proposed_minutes`; `idempotency_key`, `request_hash`, `UNIQUE (verified_by_account_id, idempotency_key)` | `(realization_id, revision_no DESC)` | same | implemented |
| `overtime_commands` | Idempotency of the other mutations (decline, accept, cancel, holiday work decision), S11. A decision on an order goes through the queue port and is stored here | PK `id`; `UNIQUE (actor_account_id, operation, idempotency_key)`; `request_hash BYTEA`; `target_id`; `result_ref`; same key with another hash gives 409 | the unique key | same | implemented |
| `overtime_holiday_work` | A holiday work record (BR11, BR12). One per employee and date | PK `id`; `UNIQUE (employee_id, work_date)` (AB5, AC15); FK `employee_id` RESTRICT; `CHECK (source IN ('ROSTER','ORDER'))`; the orders behind a record are in the link table `overtime_holiday_work_orders` (PK `(holiday_work_id, order_id)`, both FK RESTRICT, rows only for `source = 'ORDER'`, one or more per record, index `(order_id)`), so a record can hold several `COMP_LEAVE` orders of one date (BR11); `reference_minutes` and `worked_minutes` are recomputed from the linked orders while the status is `PROPOSED` and `source = 'ORDER'` (a `ROSTER` record is never recomputed); `proposal_revision INTEGER NOT NULL DEFAULT 1`, raised by 1 in the same statement whenever a recompute changes units or minutes, and checked by the decision (to3-s0-F5, to3-s1-F2); a `ROSTER` record has zero link rows, an `ORDER` record has one or more; `CHECK (proposed_units IN (0,1,2))`; `CHECK (status IN ('PROPOSED','APPROVED','REFUSED'))`; a CHECK that the decision columns are set exactly when `status <> 'PROPOSED'`; `CHECK (status <> 'REFUSED' OR char_length(decision_note) BETWEEN 10 AND 500)` | `(status, work_date)` for the HR list | same | implemented |

`overtime_orders.created_by_account_id` (FK RESTRICT, indexed) holds the account that created the order. `created_by_employee_id` is the employee row used to resolve the approver (the Atasan of the creator). Both are written by the server from the token (AB8).

## As built in `00048_overtime.sql`

The migration follows the table above. These points add to it or differ from it. Tests: `apps/api/migrations/overtime_migrations_test.go`.

**Added CHECKs and guards**

| Object | Rule |
|---|---|
| `overtime_orders_pending_current_step_check` | `(status = 'PENDING') = (current_step_order IS NOT NULL)`. A PENDING order points at the step that decides now, the HR fallback step included. Every other status has none |
| `overtime_orders_accepted_pair_check` | `accepted_at` and `accepted_by_account_id` are both set or both null (an acceptance is a user action) |
| `overtime_orders_accepted_after_decision_check` | `accepted_at IS NULL OR decided_at IS NOT NULL`. A cancel of an `ACTIVE` order keeps both |
| `overtime_orders_status_timestamps_check` | One group per status. `DECLINED` keeps `decided_at` of the approval. `CANCELLED` and `EXPIRED` may keep `decided_at` of an earlier status |
| `overtime_orders_decline_note_check` | Added by `00051` (amendment A8). `decline_note` is `VARCHAR(500)`, nullable. It is NULL unless `status = 'DECLINED'`. When set, it has 1 to 500 characters. An order of an older migration has NULL. The service stores the `note` of `POST /me/orders/{id}/decline` here, in the transaction that sets `DECLINED`. No response schema returns it (api.md) |
| `overtime_orders_window_whole_minutes_check` | Both ends of the window sit on a whole minute (data rule 2) |
| `overtime_order_steps_status_columns_check` | `APPROVED` and `REJECTED` need `decided_by_account_id` (a user action). `SKIPPED` needs `decided_at` and has no account (a system action). `PENDING` needs `due_at` and `activated_at`. `WAITING` has neither |
| `overtime_holiday_work_minutes_check` | `reference_minutes > 0` and `worked_minutes` between 0 and 1,440. Worked minutes may exceed the reference: an `ORDER` record takes them from the realization proposals, which the order window does not clip |
| `overtime_holiday_work_refused_note_check` | `REFUSED` needs a `decision_note` of 10 to 500 characters. A NULL note is refused |
| `overtime_holiday_work_orders` | The link row holds `employee_id`, `work_date`, and `source` (fixed to `ORDER`). Two composite FKs bind it to the record `(id, employee_id, work_date, source)` and to the order `(id, employee_id, work_date)`. A link never joins another employee, another date, or a `ROSTER` record. `UNIQUE (order_id)` follows from the two bindings |

**`overtime_valid_worked_intervals(jsonb)`.** The CHECK `overtime_realizations_worked_intervals_check` calls this function. It accepts `[]` (a proposal with no complete pair) and a list of objects `{"in", "out"}`. Each value is an RFC 3339 timestamp with `Z` or an explicit offset. The hour is 00 to 23, so `24:00:00` is refused. `out` is later than `in`. An open pair is not stored. The function is `IMMUTABLE` because the offset is explicit, so the cast does not read the session time zone. The file drops it in Down, after its table.

**TRUNCATE guard.** `overtime_verifications` is append-only. A row trigger refuses `UPDATE` and `DELETE`. A statement trigger refuses `TRUNCATE`, using `leave_truncate_guard()` of `00047` (one function, no copy), unless the transaction sets `hris.ledger_maintenance` to `on`. `REVOKE UPDATE, DELETE, TRUNCATE ... FROM PUBLIC` runs too. A test that truncates a parent table (`employees`, `accounts`, `overtime_orders`) with `CASCADE` reaches this table and calls `dbtest.TruncateCascade`.

**Gap notes (decisions of SQL review r1; the service owns the rules the database cannot hold)**

1. **Company scope goes through the employee.** `overtime_holiday_work` has no `company_id`. The list, the detail, and the decision cut the rows by the company access list of the caller through `employees`, for `ROSTER` records too (BR15, ADR 0035). An order keeps its own `company_id`.
2. **A decline is recorded through the command row.** `overtime_orders` has no `declined_at`. The service writes the `DECLINE` row of `overtime_commands` (actor account, `target_id`, `created_at`) in the transaction that sets `DECLINED`. `decided_at` stays the time of the approval. The optional note of the employee is stored in `overtime_orders.decline_note` (amendment A8, `00051`). The command row keeps no note.
3. **`overtime_commands.target_id` is polymorphic.** It holds an order id or a holiday work record id, by `operation`. It has no FK. The service picks the table by `operation`, checks that the target exists and that the caller may act on it, then writes the row in the same transaction as the mutation.
4. **Account and employee checks live in the service.** `accounts` has no employee column, so the database cannot bind `created_by_account_id` to `created_by_employee_id`. The service reads both from one session when it creates an order. At accept and decline it matches the employee of the session with `overtime_orders.employee_id`.

Other rules that stay in the service: a realization exists only for an `ACTIVE` order. `proposed_minutes` and `verified_minutes` do not exceed the window minutes. A record of source `ORDER` has one or more link rows, and every linked order is an `ACTIVE` rest-day `COMP_LEAVE` order.

**Idempotency columns.** `overtime_commands.request_hash` is `BYTEA` (1 to 64 bytes). The `operation` list is `DECISION`, `ACCEPT`, `DECLINE`, `CANCEL`, `HOLIDAY_WORK_DECISION`. Orders and verifications keep `request_hash` as `VARCHAR(128)`, like `permohonan`.

## Queries

| Query | Purpose | Shape | Index used |
|---|---|---|---|
| `LockEmployeeOrders` | The per-employee lock for the weekly sum and the overlap (D12) | `pg_advisory_xact_lock`, namespace "overtime employee orders" | – |
| `DayWeekMinutes` | Sum of `window_minutes` of the employee's `PENDING`, `APPROVED`, `ACTIVE` orders **with `day_type = 'WORKDAY'`**: one total for the local date and one for the local Monday-to-Sunday week, excluding the order being created (BR5, BR6) | one aggregate with two `FILTER` clauses | `(employee_id, work_date DESC)` |
| `ActiveOrderWindows` | The `OvertimeOrderReader` answer: the windows of all `ACTIVE` orders of an employee on a date, ordered by start (BR10) | by `(employee_id, work_date)` and `status = 'ACTIVE'` | `(employee_id, work_date DESC)` |
| `ListOrders` | Order list for the union of the caller's rights: an Atasan (tree), an approver (steps), HR (scope). Paged. N+1 free: employee names by join | One statement: each access path is its own `SELECT` that already carries `company_id = ANY(company access list)`, the three are combined with `UNION` (so one order appears once), and the count and the paging run on the combined set. The tree path uses the CTE from `platform/placement`, the step path joins `overtime_order_steps`, the HR path uses the company list alone. A hidden row never changes a count and never causes a 404 on the list (BR15, AC28) | order indexes, step indexes |
| `DueExpiry` | `PENDING` and `APPROVED` orders whose `window_start <= now` | batch of 200, `FOR UPDATE SKIP LOCKED` | `(status, window_start)` |
| `DueEscalation` | `PENDING` order steps whose `due_at <= now` and not escalated (job `overtime_order_escalate`) | batch of 200, `FOR UPDATE SKIP LOCKED` | `(status, due_at)` on steps |
| `DueRealization` | `ACTIVE` orders whose `window_end + delay <= now` with no realization | batch of 200, `FOR UPDATE SKIP LOCKED` | `(status, window_start)` plus the unique `order_id` of the realization |
| `ListRealizations` | HR list with tabs | by `status`, paged | `(status, created_at)` |
| `CurrentVerification` | The verification row with the largest `revision_no` of one or many realizations (`= ANY`, `DISTINCT ON`) | by `revision_no` | `(realization_id, revision_no DESC)` |
| `ListHolidayWork` | HR list with tabs, paged | by `status` | `(status, work_date)` |
| `RosterHolidayCandidates` | Employees with a roster work day on a calendar OFF date and effective minutes, for one date | batch, reads `plannedwork` and the attendance reader through ports in Go, then `INSERT ... ON CONFLICT (employee_id, work_date) DO NOTHING` | unique key |
| `OrderHolidayCandidates` | Realizations of `ACTIVE` rest-day orders with compensation `COMP_LEAVE` of **any date** (not only yesterday), grouped by `(employee_id, work_date)`. A group with no record is inserted. A group whose record has `source = 'ORDER'`, `status = 'PROPOSED'`, and a realization whose order has no link row is recomputed (BR11). A `ROSTER` record is never selected (to3-s1-F4). This query does **not** compute `ready`, because its groups start from existing realizations and miss an order that has none yet (to5-s0-F2). `ready` has its own query `HolidayWorkReady`: it starts from `overtime_orders`, not from realizations. A group whose record is `APPROVED` or `REFUSED` is left alone | group by `(employee_id, work_date)`, anti-join and a join to `overtime_holiday_work_orders` | unique key of holiday work, `(order_id)` of the link table |
| `HolidayWorkReady` | `ready` of an `ORDER` record, for the list rows (`GET /holiday-work`, batch by record ids) and for the decision under the record row lock (same query, same result) | Reads **all** `ACTIVE` rest-day `COMP_LEAVE` orders of the `(employee_id, work_date)` of the record, left joins the realization and the row of `overtime_holiday_work_orders` for this record. `ready` is true only when no such order lacks a realization or lacks a link row (to4-s0-F1, to5-s0-F2). A `ROSTER` record is always ready. Example (AC30): the 240-minute realization exists and is linked, the second order has no realization, so `ready` is false and no 2-unit credit can pass | `(employee_id, work_date)` of orders, `(order_id)` of the link table |

## Enums

| Enum | Values | Where |
|---|---|---|
| order status | `PENDING`, `APPROVED`, `ACTIVE`, `REJECTED`, `DECLINED`, `CANCELLED`, `EXPIRED` | `overtime_orders.status` |
| day type | `WORKDAY`, `WEEKLY_REST`, `PUBLIC_HOLIDAY` | `overtime_orders.day_type` |
| compensation | `PAY`, `COMP_LEAVE` | `overtime_orders.compensation` |
| step status | `WAITING`, `PENDING`, `APPROVED`, `REJECTED`, `SKIPPED` | `overtime_order_steps.status` |
| realization status | `PROPOSED`, `VERIFIED` | `overtime_realizations.status` |
| holiday work source | `ROSTER`, `ORDER` | `overtime_holiday_work.source` |
| holiday work status | `PROPOSED`, `APPROVED`, `REFUSED` | `overtime_holiday_work.status` |

All enums are text with a CHECK. The OpenAPI enum names are `OvertimeOrderStatus`, `OvertimeDayType`, `OvertimeCompensation`, `OvertimeStepStatus`, `OvertimeRealizationStatus`, `OvertimeHolidaySource`, `OvertimeHolidayStatus`. The CHECK list and the OpenAPI list must match (L261).

## Normalization

| Fact | Where it lives once | Why not repeated |
|---|---|---|
| Employee name, number, company | `employees` | Joined at read |
| Planned window and day status | `plannedwork` (schedule and calendar) | The order stores the derived `day_type` as evidence of the day of the order; the planned window is not copied |
| Worked time | `attendance` (effective punches) | The realization stores a snapshot (`worked_intervals`, `proposed_minutes`) once, because attendance can change after a correction and payroll needs the verified fact |
| Verified minutes | `overtime_verifications` (newest row) | `overtime_realizations` holds no verified value, so no second copy exists |
| Credit units in the ledger | `leave_ledger_entries` | `overtime_holiday_work.proposed_units` is the proposal; the credit lives in `leave` |
| Approval steps | `overtime_order_steps` | Own table, second consumer of the step shape (ADR 0038 moves it to a platform table at the third consumer) |

## Reference check

| Existing table | What this design reads or links | Check made |
|---|---|---|
| `employees` | FKs from orders and holiday work; `status` | RESTRICT. Grep of test and script deletes of `employees` before the plan (L290) |
| `workflow_versions` and `workflow_processes` (settings) | `workflow_version_id` pins the version at submit | RESTRICT. New process rows `overtime.order` and `overtime.order_rest_day` come from the catalog sync |
| `accounts` | `created_by_account_id`, `decided_by_account_id`, `verified_by_account_id` | RESTRICT |
| `leave` | No FK. The credit is called through the port with `reference_type = 'OVERTIME'` and `reference_id` = holiday work id | A03: no cross-module join |
| `attendance` | No FK. Effective punches come through a reader port | A03 |

## Delete strategy (D11)

| Entity | Strategy | Reason |
|---|---|---|
| `overtime_orders` | Never deleted. A status ends it | Evidence for payroll |
| `overtime_order_steps` | Never deleted | Audit |
| `overtime_realizations`, `overtime_verifications` | Never deleted. A correction is a new verification row | S13 |
| `overtime_holiday_work` | Never deleted. A refused record keeps its row and blocks a second candidate for that date | One credit per date |

## Data rules

1. **Day type snapshot.** The service reads the day type from `plannedwork` once at create and stores it. A later calendar change does not change the order (the cap rules of BR5 and BR6 applied on the stored value). [Likely]
1a. **`work_date` is derived.** The service sets `work_date` = the local date of `window_start` in the zone of the work location on that date, and refuses a body whose `work_date` differs (422). The zone comes from the placement of the employee on that date. The form converts the local clock times to UTC with the `time_zone` that the lookup returns for the employee and the start date, and sends UTC (the contract, [api.md](api.md)). The server never trusts the converted values blindly: it derives `work_date` from the UTC `window_start` with the effective placement of the employee, and refuses a body whose `work_date` differs (422 `WORK_DATE_MISMATCH`). So the form owns the conversion and the server owns the validation and the date (S10). The preview and the create call use the same converted values.
2. **Minutes.** `window_minutes` is `EXTRACT(EPOCH FROM window_end - window_start) / 60`, stored as a generated column (integer). The window is whole minutes; seconds in input are refused (422).
3. **Local week.** The weekly sum uses the local date of the work location (`work_date`) and the Monday-to-Sunday week (A8). The week of a date is computed in Go and passed as a date range.
4. **Bounds (L458, L380).** `proposed_minutes` and `verified_minutes` are at most the window minutes (at most 1,440). A CHECK on the realization row: `proposed_minutes <= 1440`. The daily and weekly sums are not stored.
5. **Past date.** The order `work_date` is not before today in the zone of the work location (BR1). The exclusion constraint also stops overlap with an `ACTIVE` order.
6. **Holiday work refused.** A refused record keeps its row. The unique key stops a new candidate for the same date. HR corrects a wrong refusal through a manual adjustment in `leave` (BR15 there), not through a second record. [Guessing]
7. **Settings parameters used** (category Lembur): `overtime.eligible`, `overtime.max_minutes_per_day` (catalog max 240), `overtime.max_minutes_per_week` (catalog max 1,080), `overtime.holiday_work.full_day_min_percent`, `overtime.holiday_work.half_day_min_percent`. The design adds one: `overtime.realization.delay_minutes` (first value 120 [Guessing]), the wait after the window end before the job reads the punches. The README BR16 list gets this row in the plan task.
