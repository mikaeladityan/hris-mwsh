# Overtime — Flow

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Sibling flows: [`permohonan`](../permohonan/flow.md), [`leave`](../leave/flow.md).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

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
    participant F as BFF (server function)
    participant A as Go API (overtime)
    participant T as placement (tree, manager)
    participant P as plannedwork
    participant S as settings (reader, workflow)
    participant DB as Postgres

    B->>F: create order (server function, POST)
    F->>A: POST /orders (employee, window, reason, compensation)
    A->>A: derive work_date from window_start and the work location zone
    A->>T: is the employee a direct report of the caller on work_date?
    A->>P: day type of work_date, and the planned windows of every date the window touches plus the day before its start (one range call, the same call for preview and create)
    A->>S: overtime.eligible, caps, workflow process by day type
    A->>DB: BEGIN
    A->>DB: advisory lock (overtime employee orders)
    A->>DB: DayWeekMinutes (WORKDAY only), check caps, INSERT order (exclusion checks overlap)
    A->>S: resolve steps (step 1 Atasan of the creator)
    A->>DB: INSERT steps, activity log, notification to the approver
    A->>DB: COMMIT
    A-->>F: 201
    F-->>B: result
```

Rules:

1. **Order of checks.** Idempotency key, `work_date` derived from the window start and the zone of the work location (422 `WORK_DATE_MISMATCH` if the body differs), direct-report check on `work_date` (403 `NOT_DIRECT_REPORT`), past date, eligibility, day type, the schedule overlap on every date the window touches and on the day before its start, for any day type (422 `INSIDE_SCHEDULE`, AC29), then, under the lock, the daily and weekly sums over `WORKDAY` orders only, then the insert. Cheap refusals come first, the lock comes after them. The `lookups/employees` call takes the same `work_date`, so the picker shows the direct reports of that date.
2. **Approver (BR2).** Step 1 kind `ATASAN` resolves relative to the creator: `ManagerOf(created_by_employee_id, work_date)` from `platform/placement` (decision O8 in [`permohonan` flow.md](../permohonan/flow.md)). A creator with no Atasan on that date skips step 1 (step skipping in [`settings/delta-time-off.md`](../settings/delta-time-off.md)). When no decidable step is left, the service appends the HR fallback step (key `overtime:hr-step:approve`): the order goes to the HR holders in the Antrean Persetujuan. It is never auto-approved and never refused for this reason (user decision 2026-12-24). The step is `PENDING` with its `due_at` set when it becomes current.
3. **Rest day (BR2, BR6).** A `WEEKLY_REST` or `PUBLIC_HOLIDAY` order uses the process `overtime.order_rest_day`: step 1 as above, then a step with a permission key from Settings.
4. **Self-approval (AB2).** The decider cannot be `created_by_employee_id`. A step that resolves to the creator is skipped and the next step runs. The CHECK `created_by_employee_id <> employee_id` blocks an order for self.
5. **Locks.** One advisory lock "overtime employee orders" per employee covers the daily sum, the weekly sum, and the insert (two parallel creates cannot both pass the check, AC21). The exclusion constraint is the second guard (D03). No call to `leave` or `attendance` happens under this lock.
6. **Cap check.** `DayWeekMinutes` sums the minutes of `PENDING`, `APPROVED`, `ACTIVE` orders with day type `WORKDAY` for the same local date and for the same local week. A rest-day or holiday order adds to no cap and is not counted, in either creation order (BR6, AC23).
7. **Overnight window.** The panel picks an end date as well as an end time. The preview shows both dates and the duration. A window may cross midnight up to 24 hours, and `work_date` stays the date of the start.

## 3. Decide, accept, cancel

1. **Decision, through the queue.** The Antrean Persetujuan (`/permohonan/persetujuan`) lists and decides overtime orders through the platform port `approvalinbox.Source` (see §7). `Decide` runs in the transaction of the queue handler. It locks the order row (`FOR UPDATE`) and requires, after the lock, that the order is `PENDING` and the window start is still in the future (409 otherwise, so an `EXPIRED` order never returns to `APPROVED`, AC27). Then it checks that the current step is `PENDING` and that the caller is the stored `approver_employee_id` of that step, or holds its step key (never an `IsDirectReport` check at the decision date, so a mutation of the Atasan after the submit does not strand the step). The decision carries the step it saw (`step_order`) and an `idempotency_key` stored in `overtime_commands`. It uses the pure step advance of `platform/approval`. The last approval sets `APPROVED`. A rejection sets `REJECTED`. Both write the activity line and a notification in the same transaction.
2. **Accept or decline.** Only the order employee. The body carries `expected_version`. The row is locked, the version must match (409 `STALE_VERSION`), the status must be `APPROVED` (409 `ORDER_NOT_APPROVED`), and the window start must be in the future (409 after it). `accept` sets `ACTIVE`, `accepted_at`, and `accepted_by_account_id`. `decline` sets `DECLINED`. Each success adds 1 to `row_version`.
3. **Cancel.** The creator only, with `expected_version`, before the window start, from `PENDING`, `APPROVED`, or `ACTIVE`. The status moves to `CANCELLED`, the step rows that wait are closed as `SKIPPED`, and the reader answers none from that moment (AC18). An accept followed by a cancel is valid in that order. A cancel that raced an accept and carries the old version gets 409, and the creator sees `ACTIVE` before they confirm (AB9).

## 4. Expiry job

Kind `overtime_order_expire`. Every 15 minutes. It selects `PENDING` and `APPROVED` orders whose `window_start <= now` (`DueExpiry`, batch of 200, `FOR UPDATE SKIP LOCKED`) and sets `EXPIRED`, closes the steps that wait as `SKIPPED`, and notifies the creator and the employee, in one transaction per batch (J01 to J03).

A second job, `overtime_order_escalate` (every 15 minutes), scans `PENDING` steps whose `due_at` has passed (`DueEscalation`). It escalates the step to the holders of its escalation key (first seed `company:access:all`), writes one notification row per step, and marks the step escalated, so a repeat run adds no second notification. Without this job the 24-hour limit of the order processes would never act ([`settings/delta-time-off.md`](../settings/delta-time-off.md) §4). An `ACTIVE` order never expires. It goes to realization.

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

1. **Intersection (BR8).** The attendance reader (O1 below) returns the effective **intervals**: every pair of effective Clock In and Clock Out, not one merged span. Proposed minutes = the sum of the overlap of the order window with each interval, in whole minutes, no minute counted twice. A break between pairs adds nothing. An open pair (a Clock In without a Clock Out) adds nothing. The job asks, in one batch call, for every local date the order window touches **and the day before its start**, because a pair that starts the day before and ends inside the window (Monday 22:00 to Tuesday 02:00 for an order Tuesday 00:30 to 02:00) is returned only under its Clock In date. The job clips each interval to the window, so the answer for that order is 90 minutes (to3-s0-F3, to3-s1-F1, AC10). The reader returns a pair once, under the date of its Clock In, so the job never has to join a Clock In of one date with a Clock Out of another. The minute math (overlap, clip, sum) belongs to `overtime`; the reader returns no minutes (`attendance/delta-time-off.md` §2). With no punch the proposal is 0 (AC10, BR9). The snapshot stores the pairs in `worked_intervals`.
2. **Delay.** The job waits `overtime.realization.delay_minutes` after the window end (first value 120) so a late Clock Out or an attendance correction can land. A realization that exists is a snapshot: later attendance changes do not rewrite it (data rule 4). HR can verify lower with a reason.
3. **Verify.** One transaction: check access, lock the realization row, then match the idempotency key, the target, and the request hash. A match returns the stored first result (200) and stops here, even though the revision has moved on since (S11, T08, AC26). Only a new command goes on: check the caller is not the order's employee (403 `SELF_DECISION`, for HR and for Admin alike), check that `expected_revision` equals the current largest `revision_no` (0 if none, else 409 `STALE_VERSION`), check `verified_minutes <= proposed_minutes` (422 `VERIFY_ABOVE_PROPOSAL`), check the reason rule (required when the value differs from the proposal or when `expected_revision` is above 0; 422 otherwise), insert the row with `revision_no + 1`, set `VERIFIED`, write the activity line. The detail response returns the current revision and the `worked_intervals`, and the form sends the revision it loaded. A correction is a later revision that names the revision it saw and needs the reason that HR wrote. Two HR users with the same old view cannot both succeed. The replay of the same idempotency key returns the first result, and the same key with another hash gives 409 (S11). The largest `revision_no` is the current value (S13, BR14).
4. **Payroll reader.** Payroll later reads the newest verification with the day type and compensation. The reader port belongs to the payroll design (O5 in README).

## 6. Holiday work

```mermaid
flowchart TD
  job["overtime_holiday_propose job, daily 03:00"] --> a["Source ROSTER: roster work day on a calendar OFF date, for yesterday"]
  job --> b["Source ORDER: a realization of an ACTIVE rest-day COMP_LEAVE order that has no link to a holiday work row, or whose record is ORDER-sourced and PROPOSED and does not yet count that realization"]
  a --> units["proposed_units from percent thresholds (BR12)"]
  b --> units
  units --> ins["INSERT ... ON CONFLICT (employee_id, work_date) DO NOTHING"]
  ins --> hr["HR: Setujui or Tolak"]
  hr -->|"Setujui"| credit["Same transaction: leave CompCreditor.Credit"]
  hr -->|"Tolak with note"| refused["REFUSED"]
```

Rules:

1. **Roster source (a).** The job asks `plannedwork` for the employees with a work status on a date whose calendar effect is OFF, then asks the attendance reader for their effective intervals in one batch call by `(employee, date)` pairs. `overtime` sums the interval minutes itself, clipped to the planned window; the reader returns no minutes. Tests: two complete pairs with a break (the break adds 0) and one open pair (adds 0), AC14. Reference minutes = the planned window length of the roster day. [Guessing]: a roster day on an OFF date still has a planned window; if the planned window is empty, the record is not proposed.
2. **Order source (b).** The reference window is the order window. Worked minutes are the proposed minutes of the realization (BR8, BR12). The query `OrderHolidayCandidates` does not filter by date. It reads every realization of a qualifying order that is not yet counted in a record: either no record exists for the employee and date, or the record has `source = 'ORDER'`, `status = 'PROPOSED'`, and no link row for the order of that realization. A `ROSTER` record is never recomputed (its basis stays the planned window, to3-s1-F4). A realization that appears on Tuesday 04:00 for a Monday order is picked up by the next run, and a late one by a later run (AC25).
3. **Units (BR12).** Integer math, no division: `100 × worked_minutes >= reference_minutes × full_day_min_percent` gives 2 units. `100 × worked_minutes >= reference_minutes × half_day_min_percent` gives 1 unit. Else 0. A record with 0 units is still proposed, so HR sees it, and HR may refuse it. [Likely]
4. **One credit per date (BR11).** The unique key `(employee_id, work_date)` decides. When a roster candidate and an order candidate meet, the first insert wins, and the second `ON CONFLICT DO NOTHING` does nothing. The job runs roster source first, then order source, so a day that has both is recorded as `ROSTER`. [Guessing]: the reference window then comes from the planned window. When several `COMP_LEAVE` orders of one date qualify, the order source groups them: the record links every order in `overtime_holiday_work_orders`, the reference minutes are the union length of the windows, and the worked minutes are the sum of their proposed minutes. While the record is `PROPOSED` a later realization of the same date recomputes the units under the record row lock, only for `source = 'ORDER'`, and raises `proposal_revision` by 1. After a decision the record is final. The result is the same in either arrival order (AC30).
5. **Decision.** The record is **ready** (query `HolidayWorkReady`, which starts from all qualifying orders of the employee and date, not from existing realizations; the list and the decision use the same query, the decision under the record row lock, to5-s0-F2) when every `ACTIVE` rest-day `COMP_LEAVE` order of that employee and date has a realization **and** a link row in `overtime_holiday_work_orders` for this record (an order whose window has not ended, whose realization the job has not made yet, or whose realization is stored but not yet linked, makes the record not ready). Under the record row lock, before the revision check, an `ORDER` record that is not ready answers 409 `REALIZATION_PENDING` for both `APPROVE` and `REFUSE`, and writes no credit, even when the revision matches (to3-s0-F4, to3-s1-F3, to4-s0-F1, AC30). A not-ready record shows "Menunggu realisasi perintah lain". A `ROSTER` record is always ready. The decision body carries `expected_proposal_revision`, the revision of the proposal the HR user saw. `APPROVE` locks the record row, then checks the revision: a different value answers 409 `STALE_PROPOSAL` with the current units, so the HR user never confirms 2 units that the job lowered to 1 (to3-s0-F5, to3-s1-F2). It requires `PROPOSED` after the lock (409 otherwise, so a late refusal never leaves a credit on a `REFUSED` record, and the reverse). It checks the caller is not the employee (403 `SELF_DECISION`; an Admin may decide their own record, AC17), calls `CompCreditor.Credit(employee, units, ref = record id)` in the same transaction (BR13), and sets `APPROVED`. A port failure rolls the transaction back and answers 409 `CREDIT_FAILED`; the record stays `PROPOSED`. A record with 0 units approves without a credit call. `REFUSE` needs a note.
6. **Lock order.** The record row lock first, then the `leave` employee lock inside the port. No other lock is held. `leave` never calls back (A03).

## 7. Ports

| Port | Direction | Owner of the contract | Notes |
|---|---|---|---|
| `attendanceports.OvertimeOrderReader` | `attendance` reads `overtime` | `platform/attendanceports` (exists) | Implemented by `overtime` through `ActiveOrderWindows`. The result type changes from one window to a **list** of UTC windows of `ACTIVE` orders for a day off (empty = none). Attendance allows a Clock In inside the open range of any window (AC24). The signature change is in [`attendance/delta-time-off.md`](../attendance/delta-time-off.md). Replaces the fail-closed default |
| `attendanceports.EffectivePunchReader` (new) | `overtime` reads `attendance` | `platform/attendanceports` | `EffectivePunches(pairs []EmployeeDate)` returns the effective `{in, out, open}` intervals per pair, assigned to the local date of the Clock In. A pair that crosses midnight is one interval under the date of its Clock In. No `minutes` field exists: `overtime` owns every minute calculation (the overlap with an order window, and the worked minutes of a roster day as the sum of the interval lengths). One batch call per job run takes every pair of the run, so an order that crosses midnight adds its two dates to the same call. Delta in [`attendance/delta-time-off.md`](../attendance/delta-time-off.md) |
| `approvalinbox.Source` (new) | `permohonan` queue calls `overtime` | `platform/approvalinbox` | `Kind() = OVERTIME_ORDER`; `ListWaiting(ctx, d, caller, after, limit)` (`after` is nil or a cursor position; first `limit` items strictly after it in the total order of the queue, see `permohonan` flow.md), `CountWaiting`, `Get(ctx, d, caller, id)`, `Decide(ctx, tx, caller, id, DecideInput)`. `overtime` implements it, `internal/app` registers it, and the queue handler of `permohonan` depends on the interface only (A04, A08). Every method applies the company access list and the step snapshot rules of §3 |
| `timeoffports.CompCreditor` (new) | `overtime` calls `leave` | `platform/timeoffports` | `Credit(tx, employee, units, reference)`. Idempotent by the reference |
| `placement` readers (`ManagerOf`, `SubordinateCTE`, `IsDirectReport`) | `overtime` reads | `platform/placement` | Decision O8 in `permohonan` flow.md. `IsDirectReport` is `ManagerOf(employee, date) = caller` |

## 8. Jobs

| Job kind | Trigger | Unique by | Retry | Status |
|---|---|---|---|---|
| `overtime_order_expire` | Every 15 min | the minute bucket | 3 | implemented |
| `overtime_order_escalate` | Every 15 min | the minute bucket | 3 | implemented |
| `overtime_realization` | Every 15 min | the minute bucket | 3 | implemented |
| `overtime_holiday_propose` | Daily 03:00 | the target date | 3 | implemented |

All four run in `cmd/worker` and take small batches with `FOR UPDATE SKIP LOCKED` (J01 to J03). Each job writes its notification rows in the same transaction as the change. The lock namespaces are named in the plan: "overtime employee orders" and "overtime holiday propose" (one cluster lock). They take the next free numbers from the registry.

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
| Accept and cancel race | Both are valid in sequence. Each names `expected_version`. The one that carries a stale version gets 409 and the user sees the new status first |
| Realization job runs twice | The unique `order_id` of `overtime_realizations` makes the second insert a no-op (`ON CONFLICT DO NOTHING`) |
| Attendance reader fails | The job run fails and River retries. No partial realization exists, because each realization is its own insert |
| `leave` credit fails at approval | The transaction rolls back. The record stays `PROPOSED`. HR sees `CREDIT_FAILED` and tries again |
| Verified after a late attendance correction | The realization is a snapshot. HR verifies the value they trust. A later correction is a new verification row |
