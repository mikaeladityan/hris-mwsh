# Attendance — Delta for Time Off

This delta belongs to the design of [`permohonan`](../permohonan/README.md), [`leave`](../leave/README.md), and [`overtime`](../overtime/README.md) (branch `feature/time-off`). It changes `attendance` and the shared package `platform/attendanceports`. The main files of `attendance` stay as they are until the plan task merges this delta into them.

Every item is `planned` (no plan file yet). Owner of this file: `ARC` (solo mode: this session). The sources are open item O6 of `permohonan`, O4 of `leave`, O1 of `overtime`, and the assumption A4 of `attendance` ("until `leave` exists, an approved leave does not change the daily status", `docs/modules/attendance/README.md:512`).

## 1. Wire the four existing ports

The four ports of `platform/attendanceports` already exist with defaults (`apps/api/internal/platform/attendanceports/ports.go`). `internal/app` wires the real implementation when the module ships.

| Port | Direction | Implementer | Wiring change |
|---|---|---|---|
| `AttendanceRequestApplier` | `permohonan` calls `attendance` | `attendance` (exists in the plan of attendance) | `permohonan` takes it at approval of an `ATTENDANCE` request, in the approval transaction (BR23 of attendance). No port change. The unwired default stays for tests |
| `OpenRequestReader` | `attendance` reads | `permohonan` (`ListOpenAttendancePunchIDs`, [data.md](../permohonan/data.md)) | Replace `NoOpenRequests` in `internal/app` |
| `RequestOpener` | `attendance` calls `permohonan` inside the punch transaction | `permohonan` | Replace `NoRequestOpener`. The opener creates a request of kind `ATTENDANCE` with `attendance_kind = OUT_OF_ZONE_REVIEW` and no employee action. The created-by account is the employee's own account. It starts the workflow process `permohonan.attendance` |
| `OvertimeOrderReader` | `attendance` reads | `overtime` (`ActiveOrderWindow`, [overtime flow.md](../overtime/flow.md) §7) | Replace `NoOvertimeOrders`. Only an `ACTIVE` order answers (BR10 of `overtime`). The fail-closed rule stays when `overtime` has no order. No port change |

The default rule of the file header holds: a default fails closed where a wrong answer lets a punch through, and a missing module never refuses a punch.

## 2. New port: effective punch reader

`overtime` needs the worked interval of an employee on a date (open item O1 of `overtime`). `attendance` owns the punch data and the correction rules, so it provides the answer. The port lives in `platform/attendanceports`.

| Item | Decision |
|---|---|
| Interface | `EffectivePunchReader.EffectivePunches(ctx, d DBTX, employeeIDs []string, day time.Time) (map[string]EffectivePunch, error)` |
| Answer | `EffectivePunch{ In, Out *time.Time (UTC), Minutes int, Open bool }` per employee that has any punch on that local date. An employee with none is absent from the map (the caller reads 0) |
| Meaning of "effective" | The same value that the daily judgment uses: the original punch time, or the corrected time when an approved correction exists (BR of attendance corrections). One definition, one place |
| Batch | One call per job run for many employees (`= ANY`). No call per row (N+1) |
| Default | `NoEffectivePunches` answers an empty map. The realization job then proposes 0 minutes. This is the safe side for overtime: no punch, no overtime (BR9 of `overtime`) |
| Consumers | `overtime_realization` job (orders) and `overtime_holiday_propose` job (roster source) |
| Not exposed | No HTTP route. The port is internal (AB10 of `overtime`) |

An occurrence number (several Clock In and Clock Out pairs per day, A9 of `attendance`) is merged by the reader: `In` is the earliest effective Clock In of the local date and `Out` is the latest effective Clock Out. An order window may cross midnight (BR6 of `overtime` allows up to 24 hours). The caller then reads both local dates and merges them: `In` is the earliest and `Out` is the latest of the two answers. The plan task tests a 22:00 to 02:00 order. [Guessing]: attendance may close the first date as `MISSING_CLOCK_OUT` before the second date has its punch (A9 of `attendance`); the test must show how the merge behaves in that case.

## 3. Time off reader: excused days and half days

User decision and `leave` O4: an approved leave, day change, or attendance request must change what the daily judgment says.

| Item | Decision |
|---|---|
| Port | `timeoffports.TimeOffReader.TimeOffForDates(ctx, d DBTX, pairs []EmployeeDate) (map[EmployeeDate]TimeOffDay, error)` in the new `platform/timeoffports` ([`permohonan` flow.md](../permohonan/flow.md) → ports). Implemented by `permohonan` over `permohonan_day_claims` |
| Answer | `TimeOffDay{ TypeCode, Part (FULL, MORNING, AFTERNOON), ExcusesAttendance bool }`. Only an `APPROVED` request answers. A `PENDING` request does not excuse a day |
| Used by | The daily judgment job and the monthly view of attendance (read only). The schedule roster board reads the same port for display |
| Effect: full day, `ExcusesAttendance` | The day status is `EXCUSED` (new daily status value, display "Cuti" or the type name). No `ABSENT`, `LATE`, or `MISSING_CLOCK_*` anomaly is raised for that day. A punch on an excused day is kept as a fact and raises the soft anomaly `PUNCH_ON_EXCUSED_DAY` for HR (informational) |
| Effect: half day | The planned window of the day is cut to the other half before the judgment. `MORNING` removes the first half of the planned hours, `AFTERNOON` removes the second half (the half is by planned duration, not by the clock noon). Late and early-leave rules use the cut window. A half day with no planned hours is ignored |
| Effect: `excuses_attendance` false (for example "Tugas luar") | The day is not excused. Attendance judges it as a normal work day. A business trip with no punch stays an anomaly that HR resolves with an attendance request. [Likely] |
| Effect: approved `DAY_CHANGE` | Not read through this port. The change is a day exception in `schedule`, so `plannedwork` already returns the changed window (§ schedule delta). Attendance reads nothing new |
| Approved `ATTENDANCE` request | Not read here. The applier writes a correction (§1) |

Rules for this change:

1. The reader call is one batch per job run for all employees of the run (`= ANY`). It is read only. No lock of `leave` or `permohonan` is taken by attendance (A03, A08).
2. A day that was already judged and later gets an approved leave (a retro leave inside the backdate window) is re-judged by the existing "revise a judged day" path. The approval of a time-off request enqueues no job. The daily judgment job re-reads the last N days (N is the Settings value that attendance already uses for the correction window). [Likely]
3. An approved cancellation (`CANCELLATION`) releases the claims, so the reader stops answering for those days. The next judgment run treats them as normal work days again. For a past day this cannot happen (cancel only for future days, BR17 of `permohonan`).
4. The assumption A4 of `attendance` is closed by this delta: the line in the README and the row "Leave" in its cross-module table change to "Done through `TimeOffReader`" in the plan task that merges this delta.

## 4. Contract and data

| Item | Change |
|---|---|
| Daily status enum | Add `EXCUSED`. The OpenAPI enum and the CHECK constraint on the daily status column change together (L261, L546). The migration adds the value to the CHECK. Old rows stay valid |
| Anomaly enum | Add `PUNCH_ON_EXCUSED_DAY` (soft). Same two places |
| Tables | No new table. `attendance` stores no copy of a request (A03). The correction keeps `RequestID` text with no FK (exists) |
| Screens | The attendance day list and the employee monthly view show the status "Cuti" with the type name for `EXCUSED`. Text and chip color follow the state map (DS-C08). A screen delta goes to the plan |
| Settings | No new key. The re-judge window uses the existing key |

## 5. Risks and open points for the DESIGN review

1. **[Likely]** A new daily status value touches every screen and export that switches on the status. The plan must grep the status in `apps/web`, the CSV export, and the print layout before the migration (L137).
2. **[Likely]** Half day by planned duration is a design choice. A company may want the noon clock. The rule has no Settings key now. Open question for the user.
3. **[Guessing]** An order that crosses midnight (§2) meets the rule that closes an open Clock In as `MISSING_CLOCK_OUT`. The merge of two dates may then miss the Clock Out. The plan test decides if the reader must read the open interval across the boundary.
