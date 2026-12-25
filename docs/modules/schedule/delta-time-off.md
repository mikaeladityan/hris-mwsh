# Schedule — Delta for Time Off

This delta belongs to the design of [`permohonan`](../permohonan/README.md) (open item O7 there) and [`leave`](../leave/README.md) (O3, O4). It changes `schedule` and `platform/plannedwork`. The main files of `schedule` stay as they are until the plan task merges this delta into them.

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Owner of this file: `ARC` (solo mode: this session). Inputs: the day exception of the schedule UX discovery (`docs/modules/schedule/discovery-ux.md`, UX-Q7 option 1 and UXBR8), the attendance port rule BR34 (`docs/modules/schedule/flow.md` → Attendance port), and the applier table of [`permohonan` flow.md](../permohonan/flow.md).

## 1. Day exception table and who owns it

`permohonan` has a request kind `DAY_CHANGE` ("Ubah Hari Kerja"): one day off, or custom hours for one day, for an employee on a FIXED or FLEXIBLE pattern. The UX discovery of `schedule` already proposes the same object as the day exception (UX-Q7). One table serves both, so the object has one owner.

| Item | Decision |
|---|---|
| Owner | `schedule`. `permohonan` never writes the table. It calls the applier port (§2) |
| Table | `schedule_day_exceptions` |
| Columns (names) | `id`, `employee_id`, `work_date`, `kind` (`DAY_OFF`, `CUSTOM_HOURS`), `custom_start`, `custom_end` (local times), `reason`, `source` (`HR`, `REQUEST`), `request_id` (text, no FK: `permohonan` owns requests), `created_by_account_id`, `created_at`, `cancelled_at`, `cancelled_by_account_id` |
| Constraints | FK `employee_id` RESTRICT; FK accounts RESTRICT. `CHECK (kind IN ('DAY_OFF','CUSTOM_HOURS'))`. Explicit CHECKs (to-s8-F7): `DAY_OFF` has `custom_start` and `custom_end` both null; `CUSTOM_HOURS` has both set and `custom_end <> custom_start` (an overnight span is allowed and ends on the next day). `CHECK ((source = 'REQUEST') = (request_id IS NOT NULL))`. `CHECK ((cancelled_at IS NULL) = (cancelled_by_account_id IS NULL))`. Partial `UNIQUE (employee_id, work_date) WHERE cancelled_at IS NULL` (one live exception per day, D03). `UNIQUE (request_id, work_date) WHERE request_id IS NOT NULL` **without** a `cancelled_at` condition (to-s8-F3): a replay of `Apply` after `Remove` finds the cancelled row and stays cancelled, so Apply, Remove, Apply never revives a removed exception. An HR exception (no `request_id`) is not covered by this key |
| Indexes | The partial unique key serves the reader (`employee_id, work_date`). `(created_by_account_id)` for the FK. `(request_id)` for the removal by request |
| Delete strategy (D11) | Never deleted. A removal sets `cancelled_at` |
| Read step | In the `plannedwork` reader: a live exception beats the pattern and loses to a roster entry (UXBR8). The answer carries the exception id and the source, as the UX discovery says |
| Status of UX-Q7 | If the schedule UX slice ships first, this delta reuses its table and adds only `source` and `request_id`. If this branch ships first, this delta creates the table and the UX slice adds its HR endpoints later. The plan decides by branch order. The `schedule` README keeps one definition (L224) |

An employee with a roster entry on the date (SHIFT work) cannot use a day change. `form-options` of `permohonan` says `day_change_allowed` false for them, and the applier refuses with 422 `ROSTER_ENTRY_EXISTS` as a second guard. This code is internal: the applier runs inside the `permohonan` approval, a refusal rolls the approval back, and no schedule operation returns the code to a client, so the spec does not list it (amendment A6). An employee whose effective pattern is `SHIFT` and who has no roster entry on the date (AC47, for example a change from `FIXED` to `SHIFT` after the request) gets 422 `PATTERN_NOT_ALLOWED` from the applier, and nothing is written (to-be-deltas-r1-s4-F1).

## 2. New port: day change applier

The port lives in `platform/timeoffports` (a new package that `permohonan` also uses for the ledger and reader ports). `schedule` implements it. `permohonan` calls it in the approval transaction.

| Item | Decision |
|---|---|
| Interface | `DayChangeApplier.Apply(ctx, tx DBTX, in DayChangeInput) (exceptionID string, err error)` and `Remove(ctx, tx DBTX, requestID string, dates []time.Time, actorAccountID string) error` |
| `DayChangeInput` | `EmployeeID`, `WorkDate`, `Kind`, `CustomStart`, `CustomEnd`, `Reason`, `RequestID`, `ActorAccountID` |
| Idempotency | `Apply` for the same `(request_id, work_date)` returns the first exception id (the unique key), also when that row is cancelled. `Remove` of an already cancelled row does nothing |
| Locks | Takes the exclusive employee lock of `platform/plannedwork` (namespace `7_311_001`) for the employee, as the save in BR34 does. A clock-in of the same employee waits. Lock order after the lock of `leave` (see `permohonan` flow.md → lock order) |
| Attendance check | Before the insert, the applier asks the attendance port (BR34) for the pair `(employee, work_date)`. An existing punch answers 422 `ATTENDANCE_EXISTS`. The approval rolls back and the request stays `PENDING`. `permohonan` also checks at submit (UI hint) and the check here is the authority |
| Past date | The applier refuses a date before the business date of the call (422 `DAY_PASSED`). `permohonan` limits the request date range by its own backdate rule, so this guard is a second line |
| Notification | One notice to the employee for the changed day, in the same transaction (`notify.Insert`, BR23 of `schedule`), named "Jadwal berubah" with a link to `/me/schedule` |
| Default | `UnwiredDayChangeApplier` returns `ErrNotWired`, so an approval never reports an exception that does not exist (the same fail-closed rule as `AttendanceRequestApplier`) |
| Activity log | `schedule` writes the activity line of the exception in the approval transaction (S02) |

A `CANCELLATION` of an approved `DAY_CHANGE` calls `Remove` for the future dates it names. A past date cannot be removed (BR17 of `permohonan`).

## 3. Reader: `CountWorkDays` and approved time off

| Change | Decision |
|---|---|
| `plannedwork.CountWorkDays` | Described in [`settings/delta-time-off.md`](../settings/delta-time-off.md) § `platform/plannedwork`. `schedule` data feeds it. The change is in the platform package, which `schedule` and `calendar` already feed through their reader inputs |
| Roster board display | The weekly grid of `schedule` shows approved time off in a cell (display only). It reads `timeoffports.TimeOffReader` for the visible employee-date pairs in one batch call. A time-off cell is never a roster entry and never blocks a save |
| Conflict rules | User decision (6), 2026-12-24: a roster save for a day with approved time off is **WARN, not BLOCK**. It shows the finding "Karyawan cuti pada tanggal ini" and needs a reason, like the other WARN rules. The rule code is `EMPLOYEE_ON_TIME_OFF` (amendment A4 of the plan; the thirteenth member of `ScheduleRuleCode`). The roster entry still wins over a day exception and over the time-off display. The attendance port rule BR34 and the integration statement in the `permohonan` README name this WARN (to-s8-F6, to2-s3-F12; the reviewer asked the save to follow the existing conflict rule, and the user decided WARN with a reason) |
| Contract | The grid response gets an optional `time_off` **list** per cell. Each item has the type name and the slot (`FULL`, `FIRST_HALF`, `SECOND_HALF`). The list holds up to two items, because a day can have two half-day claims of different types (to2-s4-F10). The type name comes from `TimeOffClaim.TypeName` of the batch reader, and the slots map `MORNING` to `FIRST_HALF` and `AFTERNOON` to `SECOND_HALF` ([`attendance` delta](../attendance/delta-time-off.md) §3, to3-s3-F3). Test: one cell with "Cuti Tahunan" in the first half and "Izin" in the second half shows both names in that order. Display: one claim shows "<type>" for a full day or "<type> (pagi)" or "<type> (siang)" for a half. Two claims show two lines in slot order, first half then second half, each with its type. The grid never merges two types into one label. Additive (H06) |

## 4. Contract and data summary

| Item | Change |
|---|---|
| New table | `schedule_day_exceptions` (§1) in a goose migration after `00040`. The plan assigns the number |
| New port | `DayChangeApplier` and its default in `platform/timeoffports` |
| OpenAPI | Additive: the planned-work answer gets `exception_id` and `source` when an exception applies. The HR endpoints of UX-Q7 are not part of this delta |
| Permission keys | None new in `schedule` |
| Screens | The roster grid shows the time-off cell and the WARN text. The employee schedule `/me/schedule` shows the changed day (it reads `plannedwork`, so no change). Screen text delta goes to the plan |

## 5. Risks and open points for the DESIGN review

1. **[Likely]** A day change on a day that already has a leave claim. `permohonan_day_claims` has an exclusion on `(employee_id, work_date, slot)`, so two requests cannot claim the same slot. A day change claims the full day. Test: a day change on an approved leave day is refused at submit with 422 `OVERLAP` (one code, as `permohonan` BR15 and its API; `DAY_CLAIMED` does not exist, to-s8-F5).
2. **[Likely]** The reader step order (roster entry, exception, pattern) must stay one rule in `plannedwork`. A second copy in `schedule` would drift (L224). The plan task keeps the step in the reader only.
3. Resolved: WARN, by user decision (6), 2026-12-24 (§3).
4. A day exception makes `schedule` a writer of data that another module requests. If the UX slice (UX-Q7) is dropped, `DAY_CHANGE` can still ship alone with this table.
