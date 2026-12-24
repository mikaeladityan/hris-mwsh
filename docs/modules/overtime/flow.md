# Overtime — Flow

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Sibling flows: [`permohonan`](../permohonan/flow.md), [`leave`](../leave/flow.md).

Every item is `planned` (no plan file yet).

## 1. Order lifecycle

```mermaid
stateDiagram-v2
    [*] --> PENDING: create (workflow starts)
    PENDING --> APPROVED: last step approved
    PENDING --> REJECTED: a step rejected
    PENDING --> CANCELLED: creator cancels
    PENDING --> EXPIRED: window start passed
    APPROVED --> ACTIVE: employee accepts
    APPROVED --> DECLINED: employee declines
    APPROVED --> CANCELLED: creator cancels
    APPROVED --> EXPIRED: window start passed
    ACTIVE --> CANCELLED: creator cancels before start
    ACTIVE --> [*]: realization after the window
```

`REJECTED`, `DECLINED`, `CANCELLED`, and `EXPIRED` are final. `ACTIVE` stays the order status after the window. The realization has its own status (`PROPOSED`, `VERIFIED`). Only `ACTIVE` opens Clock In (BR10).

## 2. Create an order

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Go API (overtime)
    participant T as placement (tree, manager)
    participant P as plannedwork
    participant S as settings (reader, workflow)
    participant DB as Postgres

    B->>A: POST /orders (employee, window, reason, compensation)
    A->>T: is the employee a direct report of the caller on work_date?
    A->>P: day type and planned status of work_date
    A->>S: overtime.eligible, caps, workflow process by day type
    A->>DB: BEGIN
    A->>DB: advisory lock (overtime employee orders)
    A->>DB: WeekMinutes, check caps, INSERT order (exclusion checks overlap)
    A->>S: resolve steps (step 1 Atasan of the creator)
    A->>DB: INSERT steps, activity log, notification to the approver
    A->>DB: COMMIT
    A-->>B: 201
```

Rules:

1. **Order of checks.** Idempotency key, direct-report check (403 `NOT_DIRECT_REPORT`), past date, eligibility, day type, caps, then the insert. Cheap refusals come first, the lock comes after them.
2. **Approver (BR2).** Step 1 kind `ATASAN` resolves relative to the creator: `ManagerOf(created_by_employee_id, work_date)` from `platform/placement` (decision O8 in [`permohonan` flow.md](../permohonan/flow.md)). A creator with no Atasan on that date skips step 1 (step skipping in [`settings/delta-time-off.md`](../settings/delta-time-off.md)). If every step is skipped the order is `APPROVED` at once. [Likely]
3. **Rest day (BR2, BR6).** A `WEEKLY_REST` or `PUBLIC_HOLIDAY` order uses the process `overtime.order_rest_day`: step 1 as above, then a step with a permission key from Settings.
4. **Self-approval (AB2).** The decider cannot be `created_by_employee_id`. A step that resolves to the creator is skipped and the next step runs. The CHECK `created_by_employee_id <> employee_id` blocks an order for self.
5. **Locks.** One advisory lock "overtime employee orders" per employee covers the weekly sum and the insert. The exclusion constraint is the second guard (D03). No call to `leave` or `attendance` happens under this lock.
6. **Cap check.** `WeekMinutes` sums the minutes of `PENDING`, `APPROVED`, `ACTIVE` orders of the same local week. A rest-day order adds to no cap (BR6).

## 3. Decide, accept, cancel

1. **Decision.** `POST /orders/{id}/decisions` locks the order row (`FOR UPDATE`), checks that the caller is the resolved approver or holds the step key, and that the step is `PENDING` (409 `ALREADY_DECIDED` otherwise). It uses the pure step advance of `platform/approval`. The last approval sets `APPROVED`. A rejection sets `REJECTED`. Both write the activity line and a notification in the same transaction.
2. **Accept or decline.** Only the order employee. The row is locked, the status must be `APPROVED` (409 `ORDER_NOT_APPROVED`), and the window start must be in the future. `accept` sets `ACTIVE`, `accepted_at`, and `accepted_by_account_id`. `decline` sets `DECLINED`. A race with a cancel or the expiry job ends with one winner: the loser sees a changed status and answers 409 (AB9).
3. **Cancel.** The creator or Admin, before the window start. The status moves to `CANCELLED`, the step rows that wait become `SKIPPED`, and the reader answers none from that moment (AC18).

## 4. Expiry job

Kind `overtime_order_expire`. Every 15 minutes. It selects `PENDING` and `APPROVED` orders whose `window_start <= now` (`DueExpiry`, batch of 200, `FOR UPDATE SKIP LOCKED`) and sets `EXPIRED` with a notification to the creator and the employee, one transaction per batch (J01 to J03). An `ACTIVE` order never expires. It goes to realization.

## 5. Realization and verification

```mermaid
flowchart TD
  job["overtime_realization job, every 15 min"] --> due["DueRealization: ACTIVE, window_end + delay <= now, no realization"]
  due --> read["Read effective punches (attendance reader)"]
  read --> calc["proposed = intersection of order window and worked interval, at least 0"]
  calc --> ins["INSERT realization PROPOSED, notify HR key holders"]
  ins --> hr["HR opens /lembur/verifikasi/$id"]
  hr --> ver["POST verifications: verified_minutes at most proposed, reason"]
  ver --> done["INSERT verification row, realization VERIFIED"]
```

Rules:

1. **Intersection (BR8).** `worked interval` = effective Clock In to effective Clock Out of the order's local date, from the attendance reader (O1 below). Proposed minutes = overlap of that interval with the order window, rounded down to whole minutes. With no punch or one punch the proposal is 0 (AC10, BR9).
2. **Delay.** The job waits `overtime.realization.delay_minutes` after the window end (first value 120) so a late Clock Out or an attendance correction can land. A realization that exists is a snapshot: later attendance changes do not rewrite it (data rule 4). HR can verify lower with a reason.
3. **Verify.** One transaction: lock the realization row, check the caller is not the order's employee (403 `SELF_DECISION`), check `verified_minutes <= proposed_minutes` (422 `VERIFY_ABOVE_PROPOSAL`), insert the verification row, set `VERIFIED`, write the activity line. A second verification (a correction) inserts another row; the newest wins (S13, BR14). The replay of the same idempotency key returns the first result.
4. **Payroll reader.** Payroll later reads the newest verification with the day type and compensation. The reader port belongs to the payroll design (O5 in README).

## 6. Holiday work

```mermaid
flowchart TD
  job["overtime_holiday_propose job, daily 03:00, for yesterday"] --> a["Source ROSTER: roster work day on a calendar OFF date with effective minutes"]
  job --> b["Source ORDER: ACTIVE rest-day order, compensation COMP_LEAVE, realization VERIFIED or proposed"]
  a --> units["proposed_units from percent thresholds (BR12)"]
  b --> units
  units --> ins["INSERT ... ON CONFLICT (employee_id, work_date) DO NOTHING"]
  ins --> hr["HR: Setujui or Tolak"]
  hr -->|"Setujui"| credit["Same transaction: leave CompCreditor.Credit"]
  hr -->|"Tolak with note"| refused["REFUSED"]
```

Rules:

1. **Roster source (a).** The job asks `plannedwork` for the employees with a work status on a date whose calendar effect is OFF, then asks the attendance reader for their effective minutes in one batch call (`= ANY`). Reference minutes = the planned window length of the roster day. [Guessing]: a roster day on an OFF date still has a planned window; if the planned window is empty, the record is not proposed.
2. **Order source (b).** The reference window is the order window. Worked minutes are the proposed minutes of the realization (BR8, BR12). The job runs after the realization job. A day with a realization not yet created is retried the next day: the candidate query reads only dates whose realization exists.
3. **Units (BR12).** `worked/reference >= full_day_min_percent` gives 2 units. `>= half_day_min_percent` gives 1 unit. Else 0. A record with 0 units is still proposed, so HR sees it, and HR may refuse it. [Likely]
4. **One credit per date (BR11).** The unique key `(employee_id, work_date)` decides. When a roster candidate and an order candidate meet, the first insert wins, and the second `ON CONFLICT DO NOTHING` does nothing. The job runs roster source first, then order source, so a day that has both is recorded as `ROSTER`. [Guessing]: the reference window then comes from the planned window.
5. **Decision.** `APPROVE` locks the record row, checks the caller is not the employee (403 `SELF_DECISION`), calls `CompCreditor.Credit(employee, units, ref = record id)` in the same transaction (BR13), and sets `APPROVED`. A port failure rolls the transaction back and answers 409 `CREDIT_FAILED`; the record stays `PROPOSED`. A record with 0 units approves without a credit call. `REFUSE` needs a note.
6. **Lock order.** The record row lock first, then the `leave` employee lock inside the port. No other lock is held. `leave` never calls back (A03).

## 7. Ports

| Port | Direction | Owner of the contract | Notes |
|---|---|---|---|
| `attendanceports.OvertimeOrderReader` | `attendance` reads `overtime` | `platform/attendanceports` (exists) | Implemented by `overtime` through `ActiveOrderWindow`. Returns the UTC window of an `ACTIVE` order for a day off, else none. Replaces the fail-closed default |
| `attendanceports.EffectivePunchReader` (new) | `overtime` reads `attendance` | `platform/attendanceports` | `EffectivePunches(employeeIDs, date)` returns `in`, `out`, `minutes` per employee. One batch call per job run. Delta in [`attendance/delta-time-off.md`](../attendance/delta-time-off.md) |
| `timeoffports.CompCreditor` (new) | `overtime` calls `leave` | `platform/timeoffports` | `Credit(tx, employee, units, reference)`. Idempotent by the reference |
| `placement` readers (`ManagerOf`, `SubordinateCTE`, `IsDirectReport`) | `overtime` reads | `platform/placement` | Decision O8 in `permohonan` flow.md. `IsDirectReport` is `ManagerOf(employee, date) = caller` |

## 8. Jobs

| Job kind | Trigger | Unique by | Retry | Status |
|---|---|---|---|---|
| `overtime_order_expire` | Every 15 min | the minute bucket | 3 | planned |
| `overtime_realization` | Every 15 min | the minute bucket | 3 | planned |
| `overtime_holiday_propose` | Daily 03:00 | the target date | 3 | planned |

All three run in `cmd/worker` and take small batches with `FOR UPDATE SKIP LOCKED` (J01 to J03). Each job writes its notification rows in the same transaction as the change. The lock namespaces are named in the plan: "overtime employee orders" and "overtime holiday propose" (one cluster lock). They take the next free numbers from the registry.

## 9. Cross-module deltas

| Module | Delta | File |
|---|---|---|
| `settings` | Processes `overtime.order` and `overtime.order_rest_day`, category Lembur, parameters of [data.md](data.md) (data rule 7), catalog upper bounds 240 and 1,080 | [`settings/delta-time-off.md`](../settings/delta-time-off.md) |
| `attendance` | `EffectivePunchReader` (O1), the real `OvertimeOrderReader` wiring | [`attendance/delta-time-off.md`](../attendance/delta-time-off.md) |
| `leave` | `CompCreditor` (O2), see [`leave` flow.md](../leave/flow.md) §4 | [`leave/flow.md`](../leave/flow.md) |
| `schedule` | None for `overtime`. An order does not change the roster | – |

## 10. Failure handling

| Case | Result |
|---|---|
| Two approvers decide at once | The row lock gives one winner. The other gets 409 `ALREADY_DECIDED` (AB9) |
| Accept and cancel race | One winner by the row lock and the status check. The loser gets 409 |
| Realization job runs twice | The unique `order_id` of `overtime_realizations` makes the second insert a no-op (`ON CONFLICT DO NOTHING`) |
| Attendance reader fails | The job run fails and River retries. No partial realization exists, because each realization is its own insert |
| `leave` credit fails at approval | The transaction rolls back. The record stays `PROPOSED`. HR sees `CREDIT_FAILED` and tries again |
| Verified after a late attendance correction | The realization is a snapshot. HR verifies the value they trust. A later correction is a new verification row |
