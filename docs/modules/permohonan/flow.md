# Permohonan — Flows

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

## Status lifecycle of a request

```mermaid
stateDiagram-v2
    [*] --> PENDING: submit (employee or HR on behalf)
    PENDING --> PENDING: a step approves and a later step waits
    PENDING --> APPROVED: the last waiting step approves, the applier succeeds
    PENDING --> REJECTED: any step rejects
    PENDING --> CANCELLED: the requester cancels
    PENDING --> EXPIRED: the first date passes (job)
    REJECTED --> [*]
    APPROVED --> [*]
    CANCELLED --> [*]
    EXPIRED --> [*]
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| submit → PENDING | Employee, or HR (`permohonan:create:onbehalf`) | BR4, BR10 to BR13, BR15, BR16, BR19; the employee is active | request, detail, steps (the first current step gets `due_at`), day claims, attachments, hold (`TIME_OFF` that deducts), activity log, notification to the first approver | implemented |
| PENDING → PENDING (next step) | the step approver: `resolved_approver_employee_id` (ATASAN) or a holder of the step key | BR3, BR5, BR6, BR24 | header lock, step row, `ActivateStep` for the next step (`due_at` set now), notification to the next approver, activity log | implemented |
| PENDING → APPROVED | the approver of the last waiting step | BR6, BR8, BR13 re-check | the applier of the kind (table below), which is the only ledger call: for `TIME_OFF` that deducts it is `leave.Use` (the hold becomes use) and for a type that deducts nothing there is no ledger call at all. Day claims stay, activity log, notification to the requester | implemented |
| PENDING → REJECTED | any approver of the current step | BR6 | day claims released, `leave` Release, notification, activity log | implemented |
| PENDING → CANCELLED | the requester | status `PENDING` under the header lock (BR24) | `WAITING` steps become `CANCELLED`, day claims released, `leave` Release, activity log | implemented |
| PENDING → EXPIRED | River job | kind `TIME_OFF` or `DAY_CHANGE` only, and the expire moment of BR18 has come (end of the first date, or for a back-dated request the submit date plus `permohonan.expire_after_days`), under the header lock. `ATTENDANCE` and `CANCELLATION` never expire by this job | `WAITING` steps become `EXPIRED`, claims released, Release, notification | implemented |

Balance effect per transition (BR16, BR24):

| Kind | Submit | Approve | Reject | Cancel | Expire | Cancellation approved |
|---|---|---|---|---|---|---|
| `TIME_OFF` that deducts ANNUAL or COMPENSATORY | hold | hold becomes use | release | release | release | reverse the units of the named days |
| `TIME_OFF` that deducts nothing | none | none | none | none | none | none |
| `DAY_CHANGE` | none | schedule exception written | none | none | none | schedule exception removed |
| `ATTENDANCE` | none | correction written | none | none | none | not allowed |

A `CANCELLATION` request follows the same lifecycle. It names claims stored in `permohonan_cancellation_days` at submit. At submit, a named day that is already past gives 422 `DAY_PASSED` (AC17); a day that becomes invalid after submit gives 409 at approval (AC28, to3-s2-F5). At approval the service takes the locks in this order: the cancellation header (`PENDING`), the target header (`LockApprovedTarget`, `APPROVED`), then the chosen claims ordered by id. It then checks that **every** named claim is still active and in the future. The whole choice must pass: one claim already released or already passed gives 409 and nothing changes, the balance and all claims stay as they were (AC28). When all claims pass the check, they are released together, `leave` runs Reverse for their units only when the type deducts a balance (a type that deducts nothing has no ledger entries, so no ledger call), or `schedule` removes the exception, and the target keeps `APPROVED` for the days that passed.

## Applier per kind

| Kind | Called at approval | Effect | Owner of the effect |
|---|---|---|---|
| `TIME_OFF` | `leave.Use` (convert the hold), only when the type deducts `ANNUAL` or `COMPENSATORY`. A type that deducts nothing has no applier call | ledger `USE` entries | `leave` |
| `DAY_CHANGE` | `schedule.DayChangeApplier` (new port, README O7) | a day exception row | `schedule` |
| `ATTENDANCE` | `attendanceports.AttendanceRequestApplier` (exists) | a correction with the source "request" | `attendance` |
| `CANCELLATION` | release of the claims; `leave.Reverse` only when the target type deducts; for a `DAY_CHANGE` the schedule port removes the future exception | reversal | `leave`, `schedule` |

All appliers run in the transaction of the approval and take `store.DBTX` (the same transaction). A failure rolls everything back and the request stays `PENDING` (BR8).

## Main flow: submit and decide

```mermaid
sequenceDiagram
    actor E as Employee
    participant W as apps/web (BFF)
    participant A as apps/api (permohonan)
    participant L as leave (port)
    participant D as database
    E->>W: fill form, Ajukan
    W->>A: POST /me/requests with the BFF credential
    A->>D: one db.InTx: idempotency row, request, steps (Atasan resolved), claims
    A->>L: Hold units (same tx, employee lock)
    A->>D: activity log, notification rows, commit
    A-->>W: 201
    actor M as Atasan
    M->>W: Setujui
    W->>A: POST /requests/{id}/decisions
    A->>D: lock the command key, GetCommand, header lock, DecideCurrentStep (conditional update)
    alt an intermediate step (a later step still waits)
        A->>D: ActivateStep of the next step only, no applier call
    else the final step
        A->>L: the applier of the kind once (leave.Use for a deducting TIME_OFF, see the applier table)
    end
    A->>D: activity log, notification, then InsertCommand (result), commit
    A-->>W: 200
```

Lock order (one rule for the module): 0) the command-key advisory lock on `(account, operation, idempotency key)`, taken first, before any status read, so two identical first attempts run one after the other and the second finds the stored command and replays it with 200 (S11, to3-s2-F1, AC29); then `GetCommand` (a hit replays and ends here); for a new command, then the header lock of the request (`LockPendingRequest`, and for a cancellation the target header and the claims, [data.md](data.md)); 0a) for a request whose type has the attachment rule (`FROM_NTH_DAY`), the advisory lock "permohonan employee attachment chain" of the employee, taken at submit and at each approval, so two sick requests of one employee are checked and approved one after the other (BR13); 1) idempotency row of the request key; 2) the employee lock of `leave` (hold, use, release); 3) the employee lock of `platform/plannedwork` when an applier calls `schedule` or `attendance` (shared or exclusive as those modules say). Each lock gets its own namespace in the registry (`backend-database/references/queries.md`) in the plan task; this design names them: "permohonan command key", "permohonan idempotency request", "leave employee ledger" (owned by `leave`). No lock waits for another module's lock after step 3. `InsertCommand` is the last write of the transaction: after the transition, the applier, the activity log, and the notification, it stores the result (`response_snapshot`) in the same transaction, then the transaction commits (to4-s1-F3, to5-s0-F4). Its unique key is only a second guard behind the command-key lock.

## Approver resolution (BR3, BR4)

1. Read the effective workflow version for the process of the kind, the company of the employee, and the submit date (`approval.EffectiveWorkflow`).
2. Copy its steps. For `ATASAN`, read the Atasan of the employee on the submit date with `placement.ManagerOf` (new, below) and store it on the step. With no Atasan, the step is `SKIPPED`. When the Atasan found is the requester or the creator of the request (for example HR who also is the Atasan of the employee creates on behalf), the step is also `SKIPPED` and keeps that Atasan in `resolved_approver_employee_id` (the database allows it, AC35), so the request is never stuck on a step that BR5 forbids that person to decide. The next step, or the HR fallback step of rule 3, then runs, and its holder list excludes the requester and the creator.
3. When every step is `SKIPPED`, add one HR step (`KEY`, `permohonan:hr-step:approve`) as the current step (user decision (5)). The submit never answers `NO_APPROVER` and never approves by itself. The same rule holds for `overtime`.
4. A re-submit (BR9) drops the steps of kind `ATASAN`. When no key step is left, step 3 adds the HR step. So AC8 works with the default `permohonan.day_change` and `permohonan.attendance` processes, which hold only an `ATASAN` step.
5. Holders of a key step are found when the step becomes current: `approval.Holders(permission, companies, excludeID = requester and creator)`. A step with no holder after the exclusion stays `WAITING` and escalates by its time limit. The submit does not fail for it.
6. A decision on an `ATASAN` step checks the stored `resolved_approver_employee_id`, that the caller is neither the requester nor the creator (BR5), and the company access list at decision time. It does not walk the tree of the decision date, so an Atasan change after submit does not move a waiting step. The approver reads the request through the step snapshot (README BR20).

## Subordinate tree read (ARC decision O8)

The Atasan reads the requests of the whole tree (direct and indirect reports) and decides only for direct reports (user decision Q12). The read must not run a query per employee.

| Option | Cost | Risk | Reversible |
|---|---|---|---|
| A. Recursive CTE over `employee_assignments` at read time, walk to the leaf, cycle guard, new partial index | One statement per list; no write path change; cost grows with tree size | A large tree (a director with thousands of indirect reports) makes the list slower. Mitigated by the page size 25 and a tree built once per request | yes |
| B. Closure table kept by the assignment writer | Fast reads | The write path of `organization` and `employee` import must keep it exact. A cross-module write. Every reorganization rewrites many rows. A stale row leaks data | hard |
| C. Materialized path column on assignments | Medium | Same write-path problem as B | hard |

**Recommendation: A.** Put the reader in `platform/placement` (platform never imports modules, A08):

- `ManagerOf(ctx, db, employeeID, date) (managerEmployeeID, found)`: the manager of the effective assignment on the date (the rule of `EffectivePlacement`: highest priority, `period @> date`, not cancelled).
- `SubordinateCTE` as a sqlc fragment used by the module queries: `WITH RECURSIVE tree(employee_id, depth, path) AS (direct reports of the manager on the date UNION ALL next level WHERE NOT employee_id = ANY(path))`. The walk goes to the leaf: there is no depth cap of any kind (user decision Q12, to-s9-F12, to2-s4-F11). The path check ends a cycle, and since each level adds a new employee to the path, the recursion always ends. A chain of 101 or more levels is read in full (AC26). The cycle guard handles bad data that `ManagerChainCycle` should have prevented; a cycle also logs an error.
- The list query joins `employee_id IN (SELECT employee_id FROM tree)` inside the same statement, so it needs no extra round trip and no loop.
- Index: partial `employee_assignments (manager_id, employee_id) WHERE cancelled_at IS NULL` (the existing index is `(manager_id)` only). One migration owned by `organization` (delta in [`organization` note](#cross-module-deltas)).
- Page size 25 and the company access list still bound the result. A date for the read is the business date of the call.
- Measure before release: at 5,000 employees with a chain of depth 6 the first page must answer in under 150 ms (a design target, [Guessing]; a QA task measures it). If it fails, revisit option B in a later ADR.

## Jobs and cross-module calls

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| `permohonan-expire` | new constant `permohonan_expire` | daily periodic job (cron at 00:30 business time) | River unique by period: one run per day | 3 times, backoff | implemented |
| `permohonan-escalate` | new constant `permohonan_escalate` | periodic every 15 minutes | River unique by period; each step escalates once (`escalated_at`); only the current `WAITING` step of a `PENDING` request has `due_at`, so a closed or later step never escalates | 3 times | implemented |

Both jobs take small batches with `FOR UPDATE SKIP LOCKED` (J01 to J03). Each item takes the header lock of `LockPendingRequest` first, re-reads the status, and skips a request that is no longer `PENDING`. They write notification rows in the same transaction as the status change. The overtime job `overtime_order_escalate` is in [`overtime/flow.md`](../overtime/flow.md).

| Call | Direction | Port (in `platform/`) | Status |
|---|---|---|---|
| Hold, Use, Release, Reverse, balance read, form options (types, limits) | permohonan → leave | `platform/timeoffports.Ledger` and `TypeReader` (new). `leave` implements them. Defaults in `internal/app`: none (a missing implementation fails the startup test) | implemented |
| Day exception write and remove | permohonan → schedule | `platform/timeoffports.DayChangeApplier` (new); `schedule` implements it | implemented |
| Correction from an approved request | permohonan → attendance | `attendanceports.AttendanceRequestApplier` (exists; `UnwiredApplier` is replaced by the wiring) | implemented |
| Open `OUT_OF_ZONE_REVIEW` request | attendance → permohonan | `attendanceports.RequestOpener` (exists; permohonan implements it, inside the punch transaction) | implemented |
| Which punches have an open request | attendance → permohonan | `attendanceports.OpenRequestReader` (exists) | implemented |
| Approved time off for a batch of employee and date pairs | attendance, schedule → permohonan | `platform/timeoffports.TimeOffReader` (new): answers a list of claims per pair (slot `MORNING`, `AFTERNOON`, or `FULL`, type, `excuses_attendance`), one statement | implemented |
| List and decide overtime order items in the queue | permohonan → overtime | `platform/approvalinbox.Source` (new, user decision (4)): `Kind()`, `ListWaiting`, `CountWaiting`, `Get`, `Decide`. The kind is `OVERTIME_ORDER`. `overtime` implements it. `internal/app` registers each source. `permohonan` calls only the interface, so no module imports another | implemented |

`TimeOffReader` answers only claims that belong to an `APPROVED` request. A `PENDING` request does not excuse a day. Two half-day claims on one date return two list entries.

The queue merges its own rows with `ListWaiting` of every registered source under one total order: `submitted_at` descending, then the source name, then the item id. The port takes `Limit` (not a page): for page `p` and take `n` each source returns its first `p × n` items in that order, the queue merges and returns the positions `(p−1)×n` to `p×n`. A jump to page 2 works, items with the same `submitted_at` never swap between pages, and a skewed distribution (25 recent permohonan items, older overtime items) pages correctly because the merge cuts after the merge, not before. `CountWaiting` of each source gives the total. A source error shows its items as unavailable and does not fail the permohonan rows, but the page is then **partial**: the response sets `partial = true` with the failed sources, issues **no** `next_cursor`, returns `waiting_count = null` (also when only `ListWaiting` failed and every `CountWaiting` succeeded, to7-s0-F1), and the screen offers `Coba lagi` that repeats the same request from the same start position. The cursor is issued only when every source the caller may read answered, so an overtime task at 10:00 is never skipped behind a 09:00 cursor (to5-s0-F3, AC36). The cost grows with `p × n`; the take is at most 100 and a worklist is short.

## Cross-module deltas

The deltas that this design needs in other modules are written in their own folders:

- `settings`: approver kind `ATASAN`, scope level `leave_type`, processes, category, parameters: [`settings/delta-time-off.md`](../settings/delta-time-off.md).
- `attendance`: the `TimeOffReader` use, the effective punch reader for `overtime`, the `RequestOpener` implementation: [`attendance/delta-time-off.md`](../attendance/delta-time-off.md).
- `schedule`: the day exception table and the applier port: [`schedule/delta-time-off.md`](../schedule/delta-time-off.md).
- `organization` (assignments): the new partial index and the `placement` readers: same folder note in [`settings/delta-time-off.md`](../settings/delta-time-off.md) section "Platform placement and approval".
