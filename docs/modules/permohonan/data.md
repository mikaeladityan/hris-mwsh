# Permohonan — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in `apps/api/internal/modules/permohonan/queries.sql`. This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Rules: [README](README.md). Flows: [flow.md](flow.md).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Ids are `TEXT` uuids. Times are `TIMESTAMPTZ(3)` in UTC. A date is a `DATE` (local business date of the work location). The request tables are in `apps/api/migrations/00046_permohonan.sql` (T7). The Settings scope level that `leave` owns is in `00042` (see [`leave/data.md`](../leave/data.md)). Every table, column, constraint, and index name below is the one of that file. A test (`TestMigrationsPermohonanConstraints`) lists them exactly.

## Model

```mermaid
erDiagram
    EMPLOYEES ||--o{ PERMOHONAN_REQUESTS : makes
    PERMOHONAN_REQUESTS ||--o| PERMOHONAN_TIME_OFF : "kind TIME_OFF"
    PERMOHONAN_REQUESTS ||--o| PERMOHONAN_DAY_CHANGE : "kind DAY_CHANGE"
    PERMOHONAN_REQUESTS ||--o| PERMOHONAN_ATTENDANCE : "kind ATTENDANCE"
    PERMOHONAN_REQUESTS ||--o{ PERMOHONAN_STEPS : "decided by"
    PERMOHONAN_REQUESTS ||--o{ PERMOHONAN_ATTACHMENTS : has
    PERMOHONAN_REQUESTS ||--o{ PERMOHONAN_DAY_CLAIMS : occupies
    PERMOHONAN_REQUESTS ||--o| PERMOHONAN_REQUESTS : "previous or cancels"
    PERMOHONAN_REQUESTS {
        text id PK
        text reference
        text employee_id FK
        text company_id FK
        string kind
        string status
        int current_step_order
        text workflow_version_id FK
        date submit_date
        text previous_request_id FK
        text cancels_request_id FK
        text idempotency_key
        text request_hash
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `permohonan_requests` | The header of every request (BR1, BR7) | PK `id`; `UNIQUE (reference)` (`PMH-` plus 8 hex digits, as the import batch reference); FK `employee_id`, `company_id` RESTRICT; `CHECK (kind IN (...))`; `CHECK (status IN (...))`; a CHECK that `decided_at`, `cancelled_at`, and `expired_at` are all null exactly when `status = 'PENDING'`, and that exactly one is set otherwise (`APPROVED` and `REJECTED` use `decided_at`); `CHECK (created_on_behalf_by IS NULL) = (on_behalf_reason IS NULL)`; `previous_request_id` self FK, partial `UNIQUE (previous_request_id) WHERE previous_request_id IS NOT NULL` (one re-submit, BR9); `cancels_request_id` self FK, `CHECK (kind = 'CANCELLATION') = (cancels_request_id IS NOT NULL)`; `UNIQUE (created_by_account_id, idempotency_key)`. Extra columns: `submitted_at` (timestamp) and `submit_date` (the local business date, BR3), `reason` (the free text of the form, 1 to 1,000 characters, null when none), `created_by_account_id` (FK, not null). Both `kind` and `status` are Postgres enums (see Enums), so no separate `CHECK (kind IN ...)` exists. Keys for composite FKs of other tables: `UNIQUE (id, employee_id)` (details and claims name the employee of their header, D13) and `UNIQUE (id, cancels_request_id)` (the cancellation days name the request that the header cancels, BR17). Also CHECKs: no self link on `previous_request_id` and `cancels_request_id`, `on_behalf_reason` 10 to 1,000 characters | `(employee_id, submitted_at DESC)`, `(company_id, status, submitted_at DESC)`, `(status, current_step_order)` for the jobs; FK indexes on `workflow_version_id`, `created_by_account_id`, and partial on `cancels_request_id` and `created_on_behalf_by` | `apps/api/migrations/00046_permohonan.sql` | implemented |
| `permohonan_time_off` | Detail of `TIME_OFF` (1:1) | PK and FK `request_id` CASCADE-free (RESTRICT); composite FK `(leave_type_kind, leave_type_id)` → `reference_list_items (kind, id)` RESTRICT, with `CHECK (leave_type_kind = 'leave_type')` (the table `leave_types` is created later by the `leave` migration, so T7 points at the item; `leave` adds an FK to `leave_types (item_id)` RESTRICT in its own migration and drops it in its Down); `type_snapshot jsonb` (BR12); `CHECK (units > 0)`; `CHECK (end_date >= start_date)`; `CHECK (day_part = 'FULL' OR start_date = end_date)` | `(leave_type_kind, leave_type_id)` for the FK check | same | implemented |
| `permohonan_day_change` | Detail of `DAY_CHANGE` (1:1) | PK and FK `request_id`; `work_date`; `change_kind` (`DAY_OFF`, `CUSTOM_HOURS`); `custom_start`, `custom_end` local times; explicit CHECKs: `DAY_OFF` has both times null, `CUSTOM_HOURS` has both times set and `custom_start <> custom_end` (an overnight span is allowed and ends on the next day) | none | same | implemented |
| `permohonan_attendance` | Detail of `ATTENDANCE` (1:1) | PK and FK `request_id`; `employee_id` (FK, copied from the header); composite FK `(request_id, employee_id)` → `permohonan_requests (id, employee_id)` so the detail never names another employee than its header (D13); `work_date`; `occurrence_no` 1–3; `attendance_kind` (enum of the six kinds, `attendance_request_kind`); `proposed_in`, `proposed_out`; `punch_id` text null (for `OUT_OF_ZONE_REVIEW`, no FK: attendance owns it); `correction_id` text null (written at approval); partial `UNIQUE (employee_id, work_date, attendance_kind) WHERE open` (BR10) through a denormalized `open` flag, see Data rules | `(punch_id)` partial (`WHERE punch_id IS NOT NULL AND open`) for the `OpenRequestReader`; `(employee_id, work_date)` and `(request_id, employee_id)` for the FK checks | same | implemented |
| `permohonan_steps` | One row per workflow step instance (BR2, BR3) | PK `id`; `UNIQUE (request_id, step_order)`; `CHECK (step_order BETWEEN 1 AND 11)` (a workflow holds at most 10 steps; the HR fallback step of BR4 can be the 11th); `approver_kind` (`ATASAN`, `KEY`); `approver_permission` text null (an HR step stores `permohonan:hr-step:approve`); `resolved_approver_employee_id` FK null (the Atasan at submit, BR3; it decides the step for its whole life); `CHECK ((approver_kind = 'ATASAN') = (approver_permission IS NULL))`; status enum (`WAITING`, `APPROVED`, `REJECTED`, `SKIPPED`, `EXPIRED`, `CANCELLED`); `decided_by_account_id`, `decided_at`, `decided_step_order`, `note` (≤ 500); `due_at` null until the step becomes current; `activated_at`; `escalated_at`; CHECK per status: `WAITING` has no `decided_at`, `APPROVED` and `REJECTED` have `decided_at` and `decided_by_account_id`, `SKIPPED` has an `ATASAN` kind and no `decided_by_account_id`, and it may keep the stored `resolved_approver_employee_id` (the Atasan found who is the requester or the creator, BR4, AC35), `EXPIRED` and `CANCELLED` have `decided_at` and no `decided_by_account_id`; `CHECK (approver_kind <> 'ATASAN' OR status <> 'WAITING' OR resolved_approver_employee_id IS NOT NULL)` | `(request_id)`, `(resolved_approver_employee_id) WHERE status = 'WAITING'` (the queue), `(resolved_approver_employee_id) WHERE resolved_approver_employee_id IS NOT NULL` (the FK check for every status), `(decided_by_account_id)` partial (FK check), `(due_at) WHERE status = 'WAITING' AND escalated_at IS NULL` (the escalation job; only the current step of a `PENDING` request has `due_at`) | same | implemented |
| `permohonan_commands` | Idempotency record of a decision, a cancel, and a cancellation (BR25, S11) | PK; `UNIQUE (account_id, scope, idempotency_key)`; `scope` (`DECISION`, `CANCEL`, `CANCELLATION`); `request_id` FK (the target); `request_hash` (hash of the scope, the target id, and the canonical body, so the same key and body on another target never match); `response_snapshot jsonb`; `created_at`. The create route keeps its own key on `permohonan_requests` | `(request_id)` | same | implemented |
| `permohonan_cancellation_days` | The claims that a `CANCELLATION` request names (BR17) | PK `(request_id, claim_id)`; `target_request_id`; FK `request_id` RESTRICT; composite FK `(claim_id, target_request_id)` → `permohonan_day_claims (id, request_id)` RESTRICT, so each chosen claim belongs to the target request; a second composite FK `(request_id, target_request_id)` → `permohonan_requests (id, cancels_request_id)` RESTRICT, so `target_request_id` equals `cancels_request_id` of the cancellation header in the database (no service rule needed); the claims are stored at submit, so the approval releases exactly the claims that the approver saw | `(claim_id, target_request_id)` and `(request_id, target_request_id)`, one per composite FK (D02) | same | implemented |
| `permohonan_day_claims` | One row per employee, date, and half-day slot that a live request holds (BR15) | PK `id`; `UNIQUE (id, request_id)` (the target of the composite FK above); FK `request_id` RESTRICT; `employee_id`, with the composite FK `(request_id, employee_id)` → `permohonan_requests (id, employee_id)` so a claim names the employee of its request and the exclusion below checks the right employee (D13); `work_date`; `slot int4range` (`[0,2)` full, `[0,1)` morning, `[1,2)` afternoon); `released_at`; `EXCLUDE USING gist (employee_id WITH =, work_date WITH =, slot WITH &&) WHERE (released_at IS NULL)` | `(employee_id, work_date)` for the readers; `(request_id)`; `(request_id, employee_id)` for the composite FK | same | implemented |
| `permohonan_attachments` | Files of a request (BR13) | FK `request_id` RESTRICT; `storage_key` UNIQUE; `mime` in (jpeg, png, pdf); `size_bytes` 1–5,242,880; `name` sanitized, ≤ 120; at most 3 per request by a trigger-free rule: `UNIQUE (request_id, position)` with `position` 1–3 | `(request_id)` | same | implemented |

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `InsertRequest`, `InsertTimeOff`, `InsertDayChange`, `InsertAttendance`, `InsertSteps`, `InsertDayClaims` | create service | one `db.InTx`; the idempotency row first | implemented |
| `LockPendingRequest` | decision, cancel, expire | `SELECT ... FOR UPDATE` of the header with `status = 'PENDING'`; 0 rows is 409. A **new** command takes it before any step or claim write (BR24). The command lookup and the access check come before it (see `GetCommand`) | implemented |
| `LockApprovedTarget` | approval of a `CANCELLATION` | `SELECT ... FOR UPDATE` of the target header with `status = 'APPROVED'`, then the chosen claims `FOR UPDATE` ordered by `id`. Lock order: the cancellation header (`PENDING`, `LockPendingRequest`), the target header, the claims. 0 rows is 409 | implemented |
| `DecideCurrentStep` | decision service | one conditional `UPDATE ... WHERE status = 'WAITING' AND step_order = $submitted_step_order AND step_order = current_step_order` returning the row; 0 rows is 409 `STALE_STEP` or `CONFLICT` (BR6), so an old decision never hits the next step. The caller checks `resolved_approver_employee_id` (ATASAN) or the key holder (KEY) and the company access list now | implemented |
| `CloseWaitingSteps` | cancel, expire | sets `WAITING` steps to `CANCELLED` or `EXPIRED` | implemented |
| `ActivateStep` | submit, advance | sets `activated_at` and `due_at = activated_at + limit` of the new current step only | implemented |
| `InsertCommand`, `GetCommand` | decision, cancel, cancellation | After the access check, the service takes the advisory lock "permohonan command key" on `(account_id, scope, idempotency_key)` and **before** any status read and the header lock runs `GetCommand` by `(account_id, scope, idempotency_key)`. Two identical first attempts are serialized by that lock: the second finds the stored row after the first commits and replays with 200, never 409 (to3-s2-F1). Same hash (scope, target, body) returns the stored result with 200, also after the request left `PENDING` (a lost answer to the final approval replays). A different hash or a different target is 409 `IDEMPOTENCY_CONFLICT`. No row means a new command: take the header lock, run the transition, `InsertCommand` in the same transaction. A unique violation on insert (two parallel first attempts) re-reads the row and replays | implemented |
| `AdvanceRequest` | decision service | sets `current_step_order` or the final status in the same statement chain | implemented |
| `ListMyRequests` | `GET /me/requests` | keyset or offset by `submitted_at`; own employee only | implemented |
| `ListInbox` | `GET /inbox` | tab `waiting`: join steps on `resolved_approver_employee_id` or key holders; tab `team`: `employee_id = ANY (subordinates CTE)`, see flow.md | implemented |
| `ListRequests` | `GET /requests` | company scope filter, paged | implemented |
| `SubordinateTree` | inbox, `leave` and `overtime` readers | recursive CTE with **no depth limit**: the path check ends a cycle, and a chain of 101 levels is read in full (user decision Q12, to3-s2-F6). Lives in `platform/placement` (flow.md) | implemented |
| `ListOpenAttendancePunchIDs` | `OpenRequestReader` | `WHERE punch_id = ANY(@ids) AND open` | implemented |
| `ReleaseDayClaims` | cancel, reject, expire | `UPDATE ... SET released_at` by request id or by dates | implemented |
| `ListExpirable`, `ListEscalatable` | River jobs | `FOR UPDATE SKIP LOCKED`, small batches. `ListExpirable` selects `PENDING` requests of kind `TIME_OFF` or `DAY_CHANGE` only (never `ATTENDANCE` or `CANCELLATION`, even when their date has passed) whose expire moment has come: the end of the first date when the request was submitted on or before it, else the submit date plus `permohonan.expire_after_days` (BR18). `ListEscalatable` selects only the current `WAITING` step of a `PENDING` request | implemented |
| `ReadTimeOffForDates` | `TimeOffReader` port | batch `(employee_id, work_date)` pairs, one statement | implemented |

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/permohonan.yaml`) | Values | Status |
|---|---|---|---|
| `permohonan_kind` | `PermohonanKind` | `TIME_OFF`, `DAY_CHANGE`, `ATTENDANCE`, `CANCELLATION` | implemented |
| `permohonan_status` | `PermohonanStatus` | `PENDING`, `APPROVED`, `REJECTED`, `CANCELLED`, `EXPIRED` | implemented |
| `permohonan_step_status` | `PermohonanStepStatus` | `WAITING`, `APPROVED`, `REJECTED`, `SKIPPED`, `EXPIRED`, `CANCELLED` | implemented |
| `permohonan_approver_kind` | `PermohonanApproverKind` | `ATASAN`, `KEY` | implemented |
| `permohonan_day_part` | `PermohonanDayPart` | `FULL`, `MORNING`, `AFTERNOON` | implemented |
| `attendance_request_kind` | `AttendanceRequestKind` (also in `attendance`) | the six kinds of `attendanceports.RequestKind` | exists: migration `00039` creates it, `00046` reuses it and its Down keeps it; equal to `attendanceports.RequestKinds()` (a parity test) |

`bun run check:parity` fails when the two lists differ.

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `permohonan_requests` | `id`; `reference` | Every column depends on the request. Kind-specific columns moved to 1:1 detail tables, so no column is null by kind | BCNF |
| `permohonan_time_off` | `request_id` | `units` is derived from the days and stored because the balance port and the ledger need the exact number the approver saw (a snapshot, not a cache); the CHECK bounds it | BCNF |
| `permohonan_steps` | `(request_id, step_order)` | `resolved_approver_employee_id` is the Atasan at the submit date (a fact of that date, BR3), not derivable later | BCNF |
| `permohonan_day_claims` | `(request_id, employee_id, work_date, slot)` | A derived index of the request dates. It exists for the exclusion constraint and the batch reader. Rebuilt from the request in a repair job if lost | BCNF |

## Reference check

| Reference element | Decision | Reason |
|---|---|---|
| `calendar_change_steps` and `privacy_notice_steps` (ADR 0038) | kept as the pattern (own step table per owner module, definitions in Settings) | Decision (to-s7-F13): `permohonan` and `overtime` each keep their own step table (`permohonan_steps`, `overtime_order_steps`). ADR 0038 asks for one platform table when a third module needs steps. The step columns differ (`resolved_approver_employee_id`, per-module status sets), and the move is a refactor outside this job. The plan adds an addendum to ADR 0038 that records this exception and the trigger to revisit: a fifth consumer, or a step-engine change. No code reads steps across modules, so the split costs nothing now |
| `attendance_request_kind` enum in `attendanceports/ports.go:27` | kept | One enum; parity test |
| `employee_import_batches.reference` (`IMP-` plus hex) | kept as the pattern for `reference` | Same generator and retry on unique violation (D03) |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `permohonan_requests` and details, `permohonan_steps` | no delete; status only | kept for the life of the deployment (payroll evidence) | S13 |
| `permohonan_day_claims` | `released_at` set, never deleted | follows the request | the exclusion constraint |
| `permohonan_attachments` | no delete in this release | retention is an open question (README O4); the object stays in S3 | a sick letter is evidence |

## Data rules

- `permohonan_day_claims` carries `EXCLUDE ... WHERE (released_at IS NULL)`: two live requests never cover one employee, date, and slot (BR15, AB3). A half day morning plus afternoon passes; two mornings fail.
- The partial unique index on `previous_request_id` makes a second re-submit impossible in the database (BR9).
- `permohonan_attendance` has a boolean `open` (true while the request is `PENDING`) kept in the same statement as the status; a partial `UNIQUE (employee_id, work_date, attendance_kind) WHERE open` enforces BR10 without a check-then-act race. The status writers are the only code that sets it (one function).
- `CHECK (status <> 'APPROVED' OR current_step_order IS NULL)`: an approved request has no current step.
- A step with `approver_kind = 'ATASAN'` and a null `resolved_approver_employee_id` is `SKIPPED` at creation (BR4), never `WAITING`. When every step is `SKIPPED`, the service inserts one HR step (`KEY`, `permohonan:hr-step:approve`) as the current step.
- The header lock of `LockPendingRequest` comes before any step or claim write in decision, cancel, and expire. This closes the race where a cancel and a decision run together (BR24).
- A `CANCELLATION` request stores the claims it names in `permohonan_cancellation_days` at submit. The approval re-checks that each claim is still active and in the future, then releases them in one statement.
- Every FK column has an index (D02). No query runs in a loop over rows (the inbox and the tree read are single statements).
- A balance for a period: `permohonan` keeps none. The balance rows belong to `leave` and its period rule (lesson L238: see [`leave/data.md`](../leave/data.md), "Periods").
