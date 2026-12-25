# Leave — Flow

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Request flow: [`permohonan` flow.md](../permohonan/flow.md).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

## 1. Ledger lifecycle of one request (port calls)

`permohonan` calls `leave` through the port `timeoffports.Ledger`. `leave` implements it and never decides a request (BR8). Every call runs in the transaction of the caller (`store.DBTX`).

```mermaid
sequenceDiagram
    participant P as permohonan service
    participant L as leave (Ledger port)
    participant R as plannedwork reader
    participant DB as Postgres

    P->>L: CountDays(employee, type, range, part)
    L->>R: planned work of the range (batch)
    R-->>L: work days
    L-->>P: units, or NO_WORK_DAY
    P->>L: Hold(request, employee, bucket, units)
    L->>DB: advisory lock (leave employee ledger)
    L->>DB: head check, available >= units
    L->>DB: INSERT HOLD, UPDATE head
    L-->>P: ok, or INSUFFICIENT_BALANCE
    Note over P,L: approval (same transaction as the decision)
    P->>L: Use(request, days)
    L->>DB: lock, take open lots first-expiring-first
    L->>DB: INSERT USE per lot and day, UPDATE head (balance and held)
    Note over P,L: reject, cancel, expiry
    P->>L: Release(request)
    L->>DB: lock, INSERT RELEASE, UPDATE head
    Note over P,L: approved cancellation
    P->>L: Reverse(request, days)
    L->>DB: lock, INSERT REVERSAL per original USE (same lot)
```

Rules of the port:

1. A call is idempotent by its `leave_operations` row `(reference_type, reference_id, operation_kind)`. Under the employee lock the service reads that row first. A replay returns the stored entries and never selects lots again, so a replay after lot A is used up does not move to lot B (BR7, AC9, [data.md](data.md) rule 5).
2. The lock is the advisory lock "leave employee ledger", taken first in every function that writes entries of one employee (D12). It comes after the idempotency row of `permohonan` and before any `plannedwork` lock (lock order in `permohonan` flow.md).
3. `Hold` checks `UsableBalance(asOf) >= units` after the lock (`asOf` is the business date of the work location, [data.md](data.md) rule 3a). `UsableBalance` is already net of held units, so the check never subtracts them again: with 24 units and a hold of 6, a second hold of 14 is accepted and one of 19 is refused (AC7). The call allocates the units to lots first-expiring-first and writes one `HOLD` entry per lot, so the protected units of each lot are stored (rule 3 of data.md). A lot past its `expires_on` is not usable even before the expiry job runs. The CHECKs on the head are the second guard (D03). A `Hold` is only for a type with `deducts` of `ANNUAL` or `COMPENSATORY`. `permohonan` does not call it for `NONE` (BR16 there).
4. `Use` converts the hold of the request lot by lot, with the same allocation as the `Hold`. It writes one `USE` per lot and per day: `balance_units` negative, `held_units` negative with the same amount. The sum of `held_units` of all `USE` of a request equals its hold, per lot. `Release` frees the held units of the same lots. A partial approval does not exist: the unit count is fixed at submit (BR9). Order test (AC30): lot A with 4 units, hold 4 (lot A), grant lot B with 4, expiry run for A, approval. A is not expired (all 4 are protected), the approval uses A, and B stays whole.
5. `Release` after a `Use` gives 409 `LEDGER_CONFLICT` (AC10). A cancellation of an approved request calls `Reverse`, not `Release`.
6. `Reverse` writes one `REVERSAL` per original `USE` row of the cancelled days, in the same lot, with the lot `expires_on` unchanged. If the lot is already past its `expires_on`, the reversed units are balance but not usable (data rule 3a) and the next expiry run expires them. So no new hold can take them in the gap, and no lapsed day comes back to the employee (AC28). The carry-over does not take these units either: only units that were left at `expires_on` are carry-eligible ([data.md](data.md) rule 5a). Test: a cancellation after the lapse, with carry quota left, ends with all the reversed units expired and none carried.
7. Days are counted by the type `count_basis`. `WORK_DAYS` reads `plannedwork` for the range once (open item O3 below). `CALENDAR_DAYS` counts dates.

## 2. Grant job (annual leave)

Kind `leave_annual_grant`. Daily at 01:00 in the deployment time zone, River periodic job. Idempotent per employee and period (J01 to J03).

```mermaid
flowchart TD
  start["Job starts"] --> cur["Read the fixed go-live date grant_from"]
  cur --> due["DueAnniversaries: active employees whose latest mark has next_due_on up to today"]
  due --> loop{"Batch of 200"}
  loop -->|"each employee"| tx["One transaction: lock, check eligibility, INSERT mark, and lot with GRANT when granted"]
  tx -->|"unique key hit"| skip["Skip, already granted"]
  tx --> next["Next employee"]
  loop -->|"batch done"| more{"More?"}
  more -->|"yes"| due
  more -->|"no"| fin["End. No global marker moves: progress is the next_due_on in each employee mark"]
```

Decisions:

1. **Cursor (open item O1, ARC decision).** `leave_cursors.grant_from` is the **fixed go-live date**, set by the seed step to the deploy date. It never moves. The job never grants an anniversary before `grant_from`. The opening balance comes from the adjustment upload. Job progress is **not** a global marker: it is the `next_due_on` of the latest mark of each employee ([data.md](data.md) `leave_grant_marks`). A run that skips an employee (inactive that day) or misses a day changes nothing about the due periods: the next run catches up each employee from their own `next_due_on` (to5-s0-F1). Each employee grant is its own transaction, so a crash restarts from the marks and the unique key skips the done rows. Recommendation: this design. Rejected: a per-employee "first grant done" flag (one more column, same effect).
2. **Catch-up for a missed day.** The job selects every period whose `next_due_on` is up to today, not only today, and settles them in order. A day with the job down is caught up the next day. The identity of a period is its `period_start` date, so the unique key `(employee_id, period_start)` decides, and a change of the period length never makes two periods look the same.
3. **Eligibility.** `DueAnniversaries` does not filter by eligibility. The settle step reads `leave.annual.eligible` per employee (scope employee type) on the period start date. `DueAnniversaries` selects only active employees, so an employee who is not active on the day of the job gets no mark and no grant that day. **Skip rule (to3-s0-F6, to4-s0-F4):** the settle step decides each due grant date on its own, from the effective status history of the employee: `IsActiveOn(employee, date)` (employee status port, source TBD <!-- verify: employee module status history -->; one batch read of the history for the pending dates, no call per date). A due date on which the employee was active is granted by the normal rule, also when the job runs late after a later inactive spell. A due date on which the employee was inactive is settled as a skipped period: a mark with `granted_units = 0`, no lot, no entry, and `next_due_on` moved by the period length. The loop goes date by date until the next due date is after today. Example: active on the grant date 10 March, inactive on 11 March, active again on 12 March, job delayed to 12 March: the 10 March period is granted. A grant lost by inactivity is an HR adjustment (BR20). Tests (two separate cases): an employee active on the due date before reactivation gets the grant. An employee inactive on the due date gets a skip mark and no lot. A second run on the same day writes nothing. A period that is not granted (not eligible, or zero days) still gets a `leave_grant_marks` row with `next_due_on`, so the next pass moves on from the new `next_due_on` of that employee (AC3, AC29). No global cursor advances. A job rerun after a crash finds the mark and skips the period.
4. **Lot dates and the chain.** The first period start is `join_date` plus `leave.annual.period_months` read at `join_date` (first value 12, user decision Q4). An employee with no mark gets an opening mark (`period_no` 0, no grant) that holds the chain start. Each settled period stores `period_months` read on its `period_start` and `next_due_on = period_start + period_months`. `period_end` is the day before `next_due_on`. `expires_on` is `next_due_on` plus `leave.annual.expiry_months` (AC1). The days come from `leave.annual.days` read at `period_start`, so a later Settings change does not rewrite an old grant or move a past period. A change of the period length applies to periods that start after its effective date; a running period keeps its length (AC31). Example (AC31): join 2026-01-01, length 6 months until the change to 12 months takes effect on 2026-09-01. Grants fall on 2026-07-01 (length 6, next due 2027-01-01), 2027-01-01 (length 12, next due 2028-01-01), and 2028-01-01. That is three grants, none skipped and none doubled, and a second job run on the same dates writes nothing.
5. **Two workers.** `FOR UPDATE SKIP LOCKED` on the due rows plus the unique key make a second worker safe (AB9).

## 3. Expiry and carry-over job

Kind `leave_lot_expiry`. Daily at 01:30, after the grant job.

1. Select lots with `expires_on <= today` and units left, by keyset `(expires_on, id)` in pages of 200 (`DueExpiryLots`). The run keeps its last key and moves on, so 200 lots that are all held do not block a later lot in the same run (J03). The operation of a lot is `(SYSTEM, <lot id>:<run date>, EXPIRE)`, so a retry of the run is idempotent.
2. Per employee, one transaction: take the lock, then for each lot compute `expirable = left − held_in_lot` ([data.md](data.md) rule 3).
3. Apply the carry-over (BR5) to the annual bucket only. `limitLeft = max(0, carry_over_max_days × 2 − Σ CARRY-in units already stored for the employee and the target period)`, with `carry_over_max_days` read on the `expires_on` date of the lot ([data.md](data.md) rule 5a). The carry base is the free, eligible units only: `returned_left = max(0, R − E)` with `R = Σ balance_units of REVERSAL entries with occurred_on >= the lot's expires_on` (positive) and `E = −Σ balance_units of EXPIRE entries of the lot` (positive magnitude; the ledger stores `EXPIRE` negative) ([data.md](data.md) rule 5a, to4-s0-F2, to4-s0-F3), `eligible_free = max(0, expirable − returned_left)`, `carry = min(limitLeft, eligible_free)`, never negative ([data.md](data.md) rule 5a, to3-s0-F2). Units that a cancellation returned after `expires_on` lapse first and never carry. With 4 held units and 2 returned units, the job expires 2, carries 0, and the 4 held units stay. After the release, the 4 free units may carry (AC33). The carry is a **transfer** of `carry` units. In one statement write a `CARRY` entry of `−carry` on the source lot and a `CARRY` entry of `+carry` on a new lot with `source = 'CARRY'`, sharing one `transfer_id`. The pair changes the balance by zero. Then write `EXPIRE` for `expirable − carry` units on the source lot. The source lot ends at zero: with the example of AC5 (10 units, carry 4) the source lot is `−4` carry `−6` expire `= −10` and the carry lot is `+4`, so the balance is 4. The carry lot's `expires_on` is the `expires_on` that the next period's grant lot has or would have, computed from `join_date`, `leave.annual.period_months`, and `leave.annual.expiry_months`. The job does not read the next grant lot. A grant that was never issued, or one that is used up, does not change this date. With carry-over 0 no `CARRY` is written (AC4, AC5).
4. Units under a hold stay in the lot. The job tries again the next day (**ARC decision O-L1**, recommendation: this design). Rejected: expiring held units, which breaks `held <= balance`. Risk: a request that waits longer than the lot life holds the lot open; a request lasts at most `permohonan` expiry days, so the delay is bounded.
5. The compensatory bucket expires by the same job and has no carry-over (BR14).

The job writes one notification row per employee for a lapse of 1 or more days, in the same transaction (J02).

## 4. Compensatory credit

`overtime` calls the port `timeoffports.CompCreditor.Credit(employee, units, source reference)` in its own transaction. `leave` takes the lock, inserts a lot (`source = 'COMP_CREDIT'`, `expires_on` = date plus `leave.comp.expiry_days`), the `COMP_CREDIT` entry, and updates the head (AC17). The operation `(OVERTIME, <holiday work record id>, CREDIT)` is unique, so a second call with the same record returns the first lot and entry and creates no second lot (AC17). The lookup runs under the lock before the lot is created. `leave` does not read `overtime` tables (A03). [`overtime` flow.md](../overtime/flow.md) names the caller.

## 5. Single adjustment

`POST /balances/{employee_id}/adjustments` runs in one transaction: scope check (404 out of scope), self check (403), lock, operation lookup `(ADJUST_KEY, <actor>:<key>, ADJUST)` (same key and same hash replays with 200, same key and another hash gives 409), head check, entries, counter bump (`BumpAdjustCounter`, atomic, alert only, BR21), activity line (S02). A positive adjustment makes a lot with `source = 'ADJUST'`. A negative one takes from open lots first-expiring-first and writes one `ADJUST` entry per lot. Each lot gives at most `units left − held_in_lot`, so a held unit is never taken ([data.md](data.md) rule 4, AC34). If the free units are fewer than the amount the answer is 422 `INSUFFICIENT_BALANCE`.

## 6. Adjustment upload

Follows the import platform flow ([`import-platform` flow.md](../import-platform/flow.md) §1) with these module parts:

| Step | Module part |
|---|---|
| Preview | The module looks each number up **inside the company access list of the actor**. A number that does not exist and a number of an employee outside the list give the same issue `UNKNOWN_NUMBER` with the same public text (S05, AB4). The module checks the other rules of BR17 in batch: one query for the numbers (`= ANY`), one for the balances. Duplicate numbers in the file are found in memory. A negative row is checked against the usable balance after the earlier valid rows of the same employee |
| Store | `Store.Create` with the valid rows and the `reason` in the payload |
| Execute | One transaction: `Enqueue`, `InsertTx` (unique by `import_id`), activity line "adjustment run queued" with the count and reason, insert `leave_adjustment_runs` with `state = 'QUEUED'` and the counts at zero |
| Job | `RunChunks` writes 100 rows per chunk. Before a chunk writes, it collects the distinct employee ids of the chunk and takes their locks in ascending id order, in one statement, so two uploads A-B and B-A never wait for each other (D14). The CSV row number stays on each result for the report. Each row runs the same function as a single adjustment, in the chunk transaction. The operation identity of a row is `(ADJUST_KEY, <import_id>:<csv row number>, ADJUST)` with a `request_hash` of employee, days, and reason (to2-s0-F10). The row number is the number in the stored file, so a retry of a chunk replays each row with the same result, and two valid rows of different employees never conflict. The balance and the counter are the same after a retry (AC27). A row that fails the balance check at write time is counted as skipped with the issue `WOULD_GO_NEGATIVE`, not as a failed run |
| End | The job sets `COMPLETED` (or `FAILED` with `error_code`) and the final counts on the summary row, and writes the activity summary (count, reason, run id) (BR18) |

**Alert (BR21).** The unit is one adjustment operation: a single call, or one valid upload row. A negative adjustment over several lots counts once. The counter is a single atomic upsert (`BumpAdjustCounter`), so two parallel adjustments at count 19 cannot both read 19. The first operation that makes the count pass 20 sets `alerted_at` and writes one alert line, and nothing is refused. A file with 21 valid rows writes 21 operations, applies all of them, and raises one alert (AC27). The row cap of the upload is a preview refusal (BR17), not part of the alert.

## 7. Leave types

The list `leave_type` is a Data Master list. Two writes belong to one action: the item row (`reference_list_items`) and the attribute row (`leave_types`).

| Option | Cost | Risk | Reversible |
|---|---|---|---|
| A. `leave` writes the item through a new `platform/referencelist` writer (item insert and update SQL moved from `settings` into the platform; both modules use it) | Moves existing code, one more platform package | Touches settings code | Yes |
| B. `settings` calls a registered "attribute provider" hook for each kind | Hook framework for one use | Over-built (rule 5, simplicity) | Yes |
| C. `leave` owns its own item rows in `leave_types` with `code`, `name`, `active`, and the Settings scope FK points to `leave_types` | No change to settings lists | The Data Master list engine does not show the list; the FK shape differs from `employee_type` (user decision Q3 asked for the same shape) | Hard |

**ARC recommendation: A.** `platform` never imports `modules` (A08), and a module never imports another module (A04). A writer in the platform keeps the single composite FK of user decision Q3. This is an open question for the DESIGN review: it moves code of `settings` ([`settings/delta-time-off.md`](../settings/delta-time-off.md) names the change).

Authority: a type has no company, so a write needs `master-data:manage` and the all-company access (`company:access:all`, [data.md](data.md) rule 9). Writes take an idempotency key stored in `leave_commands`. A deactivation is a global effect, which is why a one-company manager cannot do it.

Type edits and the request snapshot: `permohonan` reads the type through `TypeReader.Get(typeId, asOf)` at submit, builds the snapshot (attributes plus the three numbers in force), and stores it (BR12). `leave` never stores a snapshot.

## 8. Cross-module deltas

| Module | Delta | File |
|---|---|---|
| `settings` | Scope level `leave_type`, composite FK, the reference list kind `leave_type`, the category Cuti, the parameters of [data.md](data.md), the shared item writer (§7) | [`settings/delta-time-off.md`](../settings/delta-time-off.md) |
| `attendance` | Read approved leave through `TimeOffReader` to excuse a day, and half days (O4) | [`attendance/delta-time-off.md`](../attendance/delta-time-off.md) |
| `schedule` | `DayChangeApplier` (permohonan), and the read of approved time off in the roster | [`schedule/delta-time-off.md`](../schedule/delta-time-off.md) |
| `plannedwork` | A batch work-day count of a range (O3). ARC recommendation: add `CountWorkDays(employeeID, from, to)` to the reader that loads the range once (one query per employee, no per-day query) | decided here, in [`settings/delta-time-off.md`](../settings/delta-time-off.md) § 5 Platform placement and approval |

## 9. Jobs

| Job kind | Trigger | Unique by | Retry | Status |
|---|---|---|---|---|
| `leave_annual_grant` | Daily 01:00 | the day | 3 | implemented |
| `leave_lot_expiry` | Daily 01:30 | the day | 3 | implemented |
| `leave_adjustment_import` | Execute of an upload | `import_id` | 3 (`chunks_done` resumes) | implemented |

All three run in `cmd/worker`. The lock namespaces are named in the plan: "leave employee ledger", "leave annual grant" (one cluster lock so two periodic runs never overlap), "leave lot expiry". Each takes the next free number from the registry (after `7_311_001`).

## 10. Failure handling

| Case | Result |
|---|---|
| Grant job crashes mid pass | Each employee has their own transaction, so done employees have their mark and `next_due_on` moved. The next run selects the rest by their `next_due_on`, and the unique key skips done periods. `grant_from` is unchanged |
| A lot expires while a hold waits | The job skips the held units and retries the next day (§3) |
| `Use` finds fewer open units than the hold | Cannot happen if `held <= balance` holds. A violation is a 500 and the transaction rolls back. The approval fails and stays `PENDING` |
| An upload row fails at write time | Counted as skipped, with its issue code. The run still completes |
| Head and ledger differ | A replay test fails in CI. The code has no repair job in this design |
