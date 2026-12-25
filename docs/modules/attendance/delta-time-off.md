# Attendance — Delta for Time Off

This delta belongs to the design of [`permohonan`](../permohonan/README.md), [`leave`](../leave/README.md), and [`overtime`](../overtime/README.md) (branch `feature/time-off`). It changes `attendance` and the shared package `platform/attendanceports`. The main files of `attendance` stay as they are until the plan task merges this delta into them.

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Owner of this file: `ARC` (solo mode: this session). The sources are open item O6 of `permohonan`, O4 of `leave`, O1 of `overtime`, and the assumption A4 of `attendance` ("until `leave` exists, an approved leave does not change the daily status", `docs/modules/attendance/README.md:512`).

## 1. Wire the four existing ports

The four ports of `platform/attendanceports` already exist with defaults (`apps/api/internal/platform/attendanceports/ports.go`). `internal/app` wires the real implementation when the module ships.

| Port | Direction | Implementer | Wiring change |
|---|---|---|---|
| `AttendanceRequestApplier` | `permohonan` calls `attendance` | `attendance` (exists in the plan of attendance) | `permohonan` takes it at approval of an `ATTENDANCE` request, in the approval transaction (BR23 of attendance). No port change. The unwired default stays for tests |
| `OpenRequestReader` | `attendance` reads | `permohonan` (`ListOpenAttendancePunchIDs`, [data.md](../permohonan/data.md)) | Replace `NoOpenRequests` in `internal/app` |
| `RequestOpener` | `attendance` calls `permohonan` inside the punch transaction | `permohonan` | Replace `NoRequestOpener`. The opener creates a request of kind `ATTENDANCE` with `attendance_kind = OUT_OF_ZONE_REVIEW` and no employee action. The created-by account is the employee's own account. It starts the workflow process `permohonan.attendance` |
| `OvertimeOrderReader` | `attendance` reads | `overtime` (`ActiveOrderWindows`, [overtime flow.md](../overtime/flow.md) §7) | Replace `NoOvertimeOrders`. Only an `ACTIVE` order answers (BR10 of `overtime`). The answer is a **list of windows** per employee and date, because BR7 of `overtime` allows several orders on one date (to-s3-F6, to-s4-F9). The fail-closed rule stays when `overtime` has no order. The port signature changes from one window to a list (a plan task changes `ports.go` and its default `NoOvertimeOrders`) |

The default rule of the file header holds: a default fails closed where a wrong answer lets a punch through, and a missing module never refuses a punch.

## 2. New port: effective punch reader

`overtime` needs the worked interval of an employee on a date (open item O1 of `overtime`). `attendance` owns the punch data and the correction rules, so it provides the answer. The port lives in `platform/attendanceports`.

| Item | Decision |
|---|---|
| Interface | `EffectivePunchReader.EffectivePunches(ctx, d DBTX, pairs []EmployeeDate) (map[EmployeeDate][]WorkedInterval, error)`. `EmployeeDate` is an employee id and a local date. The port returns **intervals only, no minutes**: `overtime` owns the minute math (to2-s0-F8, to2-s2-F5) |
| Pairing across dates | A Clock In on date D that pairs with a Clock Out on D+1 is **one interval**. The reader returns it once, under the date of the Clock In. It never returns the same interval under D+1. A job that asks for D+1 gets the interval only if its own Clock In is on D+1. **Caller rule (to3-s0-F3, to3-s1-F1):** a consumer that needs every interval that can overlap a window asks for each date the window touches **and the day before its start**, in the same batch, then clips the intervals itself. `overtime` does this for an order and for a roster day. AC: an order Tuesday 00:30 to 02:00 with a pair Monday 22:00 to Tuesday 02:00 gives 90 minutes, and 00:00 to 02:00 gives 120. A Clock In without a Clock Out gives `Open = true` and counts 0 minutes (to2-s0-F4). AC: an interval 22:00 on D to 02:00 on D+1 gives 240 minutes under D and nothing under D+1. An open Clock In gives 0 |
| Answer | A list of `WorkedInterval{ In, Out *time.Time (UTC), Open bool }` per employee, one per effective Clock In and Clock Out pair of that local date, in time order. An employee with none is absent from the map (the caller reads 0). The list replaces a single earliest-in and latest-out pair, so a gap between two pairs (a break, a split shift) is never counted as worked time (to-s0-F2, to-s3-F3, to-s4-F4) |
| Meaning of "effective" | The same value that the daily judgment uses: the original punch time, or the corrected time when an approved correction exists (BR of attendance corrections). One definition, one place |
| Batch | One call per job run for many employees (`= ANY`). No call per row (N+1) |
| Default | `NoEffectivePunches` answers an empty map. The realization job then proposes 0 minutes. This is the safe side for overtime: no punch, no overtime (BR9 of `overtime`) |
| Consumers | `overtime_realization` job (orders) and `overtime_holiday_propose` job (roster source) |
| Not exposed | No HTTP route. The port is internal (AB10 of `overtime`) |

An occurrence number (several Clock In and Clock Out pairs per day, A9 of `attendance`) gives one interval per pair. The reader does not merge pairs. The caller sums the overlap of each order window with each interval (overtime BR8). An order window may cross midnight (BR1 of `overtime` allows up to 24 hours). The caller then reads both local dates and concatenates the interval lists. The plan task tests a 22:00 to 02:00 order. [Guessing]: attendance may close the first date as `MISSING_CLOCK_OUT` before the second date has its punch (A9 of `attendance`); the test must show how the merge behaves in that case.

## 3. Time off reader: excused days and half days

User decision and `leave` O4: an approved leave, day change, or attendance request must change what the daily judgment says.

| Item | Decision |
|---|---|
| Port | `timeoffports.TimeOffReader.TimeOffForDates(ctx, d DBTX, pairs []EmployeeDate) (map[EmployeeDate][]TimeOffClaim, error)` in the new `platform/timeoffports` ([`permohonan` flow.md](../permohonan/flow.md) → ports). Implemented by `permohonan` over `permohonan_day_claims` |
| Answer | A **list** of `TimeOffClaim{ TypeCode, TypeName, Slot (FULL, MORNING, AFTERNOON), ExcusesAttendance bool }`. `TypeName` is the display name of the leave type, read in the same batch statement as the claims (a join on the type code, no call per row), so the roster board needs no second read (to3-s3-F3). The roster board maps `MORNING` to `FIRST_HALF` and `AFTERNOON` to `SECOND_HALF` per pair. Two half-day claims on one date (a morning and an afternoon, possibly of different types) give two entries (to-s0-F3, to-s7-F5). Only an `APPROVED` request answers. A `PENDING` request does not excuse a day |
| Combining claims | The day is `EXCUSED` for the whole day when one `FULL` claim has `ExcusesAttendance`, or when a `MORNING` and an `AFTERNOON` claim both have it. One excusing half and one non-excusing half cut only the excused half from the planned window. A `FULL` claim with `ExcusesAttendance` false cuts nothing |
| Used by | The daily judgment job and the monthly view of attendance (read only). The schedule roster board reads the same port for display |
| Effect: full day, `ExcusesAttendance` | The day status is `EXCUSED` (new daily status value, display "Cuti" or the type name). No `ABSENT`, `LATE`, `MISSING_CLOCK_*`, `BREAK_OVER`, or `BREAK_OPEN` anomaly is raised for that day. A punch on an excused day is kept as a fact and raises the soft anomaly `PUNCH_ON_EXCUSED_DAY` for HR (informational) |
| Effect: half day | The planned window of the day is cut to the other half before the judgment. `MORNING` removes the first half of the planned hours, `AFTERNOON` removes the second half (the half is by planned duration, not by the clock noon). Late and early-leave rules use the cut window. A half day with no planned hours is ignored |
| Effect: `excuses_attendance` false (for example "Tugas luar") | The day is not excused. Attendance judges it as a normal work day. A business trip with no punch stays an anomaly that HR resolves with an attendance request. [Likely] |
| Effect: approved `DAY_CHANGE` | Not read through this port. The change is a day exception in `schedule`, so `plannedwork` already returns the changed window (§ schedule delta). Attendance reads nothing new |
| Approved `ATTENDANCE` request | Not read here. The applier writes a correction (§1) |

Rules for this change:

1. The reader call is one batch for each chunk of records of a job run (`= ANY`, chunk of `jobBatchSize`). It is read only. No lock of `leave` or `permohonan` is taken by attendance (A03, A08). **Lock order (D03, to-be-deltas-r1-s1-F2):** the job locks the records of the chunk first (`FOR UPDATE SKIP LOCKED`, id order). It then reads the claims of the locked pairs, in the same transaction. It writes the status in that transaction. A job never writes a result from claims that it read before the lock.
2. A day that was already judged and later gets an approved leave (a retro leave inside the backdate window) or loses it (an approved cancellation) must be judged again. The approval and the cancellation do not rely on a re-read window. They call a new port `attendanceports.RejudgeScheduler.Schedule(ctx, tx DBTX, pairs []EmployeeDate) error`, implemented by `attendance` and called **inside the approval or cancel transaction**. The implementation inserts a River job for the pairs with `InsertTx`, so the job exists exactly when the approval commits (to-s0-F4, ADR 0034). The default fails closed (to2-s2-F5): `UnwiredRejudgeScheduler` returns `ErrNotWired`, so an approval without a real scheduler rolls back and never leaves a judged day stale. Production wiring in `internal/app` must set the real scheduler. A test through the app wiring proves a retro approval enqueues the job, and a test proves that an `InsertTx` failure rolls back the approval. A request dated older than the re-judge window (a Settings value of attendance) is accepted, and the same job judges the date. AC: a leave approved for a date 30 days old is judged `EXCUSED` after the job runs, with no dependence on a periodic re-read. A record that a punch or a correction holds at that moment is not judged. The job then ends with `ErrRejudgeLocked`, so River runs it again (to-be-deltas-r1-s1-F1). Each record runs in its own savepoint inside the chunk transaction: a record that fails is rolled back alone and counted, and the job ends with an error so River runs it again (to-be-deltas-r2-s0-F3). A half day is half of the total planned duration of the date, taken from the stored windows of the records (the snapshot of BR5) and, for a period with no record yet, from the planned work read once for each employee and date (to-be-deltas-r2-s0-F1, F2), so each period of a split shift loses only the part inside the excused half (to-be-deltas-r1-s0-F2).
3. An approved cancellation (`CANCELLATION`) releases the claims, so the reader stops answering for those days. The next judgment run treats them as normal work days again. For a past day this cannot happen (cancel only for future days, BR17 of `permohonan`).
4. The assumption A4 of `attendance` is closed by this delta: the line in the README and the row "Leave" in its cross-module table change to "Done through `TimeOffReader`" in the plan task that merges this delta.

## 4. Contract and data

| Item | Change |
|---|---|
| Daily status enum | Add `EXCUSED`. The OpenAPI enum `AttendanceDailyStatus` and the Postgres enum `attendance_daily_status` (column `attendance_records.daily_status`, `00038`) change together (L261, L546). There is no CHECK on the column. The migration rebuilds the type with all old members and the new one, as `00024` did, because the parity check reads one `CREATE TYPE` statement. Old rows stay valid. The Down step refuses while an `EXCUSED` row exists |
| Anomaly enum | Add `PUNCH_ON_EXCUSED_DAY` (soft). Same two places: `AttendanceAnomalyKind` and the Postgres enum `attendance_anomaly_kind` (column `attendance_anomalies.kind`, `00039`), same rebuild and same Down rule |
| Tables | No new table. `attendance` stores no copy of a request (A03). The correction keeps `RequestID` text with no FK (exists) |
| Screens | The attendance day list and the employee monthly view show the status "Cuti" with the type name for `EXCUSED`. Text and chip color follow the state map (DS-C08). A screen delta goes to the plan |
| Settings | No new key. The re-judge window uses the existing key |

## 5. Risks and open points for the DESIGN review

1. **[Likely]** A new daily status value touches every screen and export that switches on the status. The plan must grep the status in `apps/web`, the CSV export, and the print layout before the migration (L137).
2. **[Likely]** Half day by planned duration is a design choice. A company may want the noon clock. The rule has no Settings key now. Open question for the user.
3. **[Guessing]** An order that crosses midnight (§2) meets the rule that closes an open Clock In as `MISSING_CLOCK_OUT`. The reader pairs a Clock In with the next Clock Out across the date boundary (§2, Pairing across dates), so the interval is not missed. The close rule for `MISSING_CLOCK_OUT` runs only when no Clock Out follows within the pairing window (to2-s0-F4).
