# Permohonan — Flows

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `planned` (no plan file yet).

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
| submit → PENDING | Employee, or HR (`permohonan:create:onbehalf`) | BR4, BR10 to BR13, BR15, BR16, BR19; the employee is active | request, detail, steps, day claims, attachments, hold (`TIME_OFF`), activity log, notification to the first approver | planned |
| PENDING → PENDING (next step) | the resolved approver or a key holder of the step | BR3, BR5, BR6 | step row, notification to the next approver, activity log | planned |
| PENDING → APPROVED | the approver of the last waiting step | BR6, BR8 | the applier of the kind (below), `leave` Use, day claims stay, activity log, notification to the requester | planned |
| PENDING → REJECTED | any approver of the current step | BR6 | day claims released, `leave` Release, notification, activity log | planned |
| PENDING → CANCELLED | the requester | status `PENDING` | day claims released, `leave` Release, activity log | planned |
| PENDING → EXPIRED | River job | first date passed (BR18) | claims released, Release, notification | planned |

A `CANCELLATION` request follows the same lifecycle. When it is approved, the days that it names are released from the target request (claims `released_at`), `leave` runs Reverse for the units of those days, and the target keeps `APPROVED` for the days that passed. A cancellation of every future day of a request whose other days passed leaves the target `APPROVED`.

## Applier per kind

| Kind | Called at approval | Effect | Owner of the effect |
|---|---|---|---|
| `TIME_OFF` | `leave.Use` (convert the hold) | ledger `USE` entries | `leave` |
| `DAY_CHANGE` | `schedule.DayChangeApplier` (new port, README O7) | a day exception row | `schedule` |
| `ATTENDANCE` | `attendanceports.AttendanceRequestApplier` (exists) | a correction with the source "request" | `attendance` |
| `CANCELLATION` | `leave.Reverse` and release of the claims; for a `DAY_CHANGE` the schedule port removes the future exception | reversal | `leave`, `schedule` |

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
    A->>D: DecideCurrentStep (conditional update)
    A->>L: Use (same tx) and the applier of the kind
    A->>D: activity log, notification, commit
    A-->>W: 200
```

Lock order (one rule for the module): 1) idempotency row of the request key; 2) the employee lock of `leave` (hold, use, release); 3) the employee lock of `platform/plannedwork` when an applier calls `schedule` or `attendance` (shared or exclusive as those modules say). Each lock gets its own namespace in the registry (`backend-database/references/queries.md`) in the plan task; this design names them: "permohonan idempotency request", "leave employee ledger" (owned by `leave`). No lock waits for another module's lock after step 3.

## Approver resolution (BR3, BR4)

1. Read the effective workflow version for the process of the kind, the company of the employee, and the submit date (`approval.EffectiveWorkflow`).
2. Copy its steps. For `ATASAN`, read the Atasan of the employee on the submit date with `placement.ManagerOf` (new, below). With no Atasan, the step is `SKIPPED`.
3. When every step is `SKIPPED`, answer 422 `NO_APPROVER`.
4. A re-submit (BR9) drops the steps of kind `ATASAN`.
5. Holders of a key step are found when the step becomes current: `approval.Holders(permission, companies, excludeID = requester and creator)`. A step with no holder after the exclusion stays `WAITING` and escalates by its time limit. The submit does not fail for it.

## Subordinate tree read (ARC decision O8)

The Atasan reads the requests of the whole tree (direct and indirect reports) and decides only for direct reports (user decision Q12). The read must not run a query per employee.

| Option | Cost | Risk | Reversible |
|---|---|---|---|
| A. Recursive CTE over `employee_assignments` at read time, depth limit, cycle guard, new partial index | One statement per list; no write path change; cost grows with tree size | A large tree (a director with thousands of indirect reports) makes the list slower. Mitigated by the page size 25 and a tree built once per request | yes |
| B. Closure table kept by the assignment writer | Fast reads | The write path of `organization` and `employee` import must keep it exact. A cross-module write. Every reorganization rewrites many rows. A stale row leaks data | hard |
| C. Materialized path column on assignments | Medium | Same write-path problem as B | hard |

**Recommendation: A.** Put the reader in `platform/placement` (platform never imports modules, A08):

- `ManagerOf(ctx, db, employeeID, date) (managerEmployeeID, found)`: the manager of the effective assignment on the date (the rule of `EffectivePlacement`: highest priority, `period @> date`, not cancelled).
- `SubordinateCTE` as a sqlc fragment used by the module queries: `WITH RECURSIVE tree(employee_id, depth, path) AS (direct reports of the manager on the date UNION ALL next level WHERE depth < 10 AND NOT employee_id = ANY(path))`. The depth limit 10 is a code invariant: a safety bound far above any organization chart, not a business value. The cycle guard handles bad data that `ManagerChainCycle` should have prevented.
- The list query joins `employee_id IN (SELECT employee_id FROM tree)` inside the same statement, so it needs no extra round trip and no loop.
- Index: partial `employee_assignments (manager_id, employee_id) WHERE cancelled_at IS NULL` (the existing index is `(manager_id)` only). One migration owned by `organization` (delta in [`organization` note](#cross-module-deltas)).
- Page size 25 and the company access list still bound the result. A date for the read is the business date of the call.
- Measure before release: at 5,000 employees with a chain of depth 6 the first page must answer in under 150 ms (a design target, [Guessing]; a QA task measures it). If it fails, revisit option B in a later ADR.

## Jobs and cross-module calls

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| `permohonan-expire` | new constant `permohonan_expire` | daily periodic job (cron at 00:30 business time) | River unique by period: one run per day | 3 times, backoff | planned |
| `permohonan-escalate` | new constant `permohonan_escalate` | periodic every 15 minutes | River unique by period; each step escalates once (`escalated_at`) | 3 times | planned |

Both jobs take small batches with `FOR UPDATE SKIP LOCKED` (J01 to J03) and write notification rows in the same transaction as the status change.

| Call | Direction | Port (in `platform/`) | Status |
|---|---|---|---|
| Hold, Use, Release, Reverse, balance read, form options (types, limits) | permohonan → leave | `platform/timeoffports.Ledger` and `TypeReader` (new). `leave` implements them. Defaults in `internal/app`: none (a missing implementation fails the startup test) | planned |
| Day exception write and remove | permohonan → schedule | `platform/timeoffports.DayChangeApplier` (new); `schedule` implements it | planned |
| Correction from an approved request | permohonan → attendance | `attendanceports.AttendanceRequestApplier` (exists; `UnwiredApplier` is replaced by the wiring) | planned |
| Open `OUT_OF_ZONE_REVIEW` request | attendance → permohonan | `attendanceports.RequestOpener` (exists; permohonan implements it, inside the punch transaction) | planned |
| Which punches have an open request | attendance → permohonan | `attendanceports.OpenRequestReader` (exists) | planned |
| Approved time off for a batch of employee and date pairs | attendance, schedule, overtime → permohonan | `platform/timeoffports.TimeOffReader` (new): answers type, part, `excuses_attendance`, per pair, one statement | planned |

`TimeOffReader` answers only claims that belong to an `APPROVED` request. A `PENDING` request does not excuse a day.

## Cross-module deltas

The deltas that this design needs in other modules are written in their own folders:

- `settings`: approver kind `ATASAN`, scope level `leave_type`, processes, category, parameters: [`settings/delta-time-off.md`](../settings/delta-time-off.md).
- `attendance`: the `TimeOffReader` use, the effective punch reader for `overtime`, the `RequestOpener` implementation: [`attendance/delta-time-off.md`](../attendance/delta-time-off.md).
- `schedule`: the day exception table and the applier port: [`schedule/delta-time-off.md`](../schedule/delta-time-off.md).
- `organization` (assignments): the new partial index and the `placement` readers: same folder note in [`settings/delta-time-off.md`](../settings/delta-time-off.md) section "Platform placement and approval".
