# Overtime

Status: ready (discovery passed the Ready stop on 2026-12-24). Design written: [ui.md](ui.md), [data.md](data.md), [api.md](api.md), [flow.md](flow.md). Plan approved 2026-12-25: [plan](../../plans/2026-12-24-time-off.md). Status: every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). The order flow (Q9), the holiday work credit (Q10), and the Atasan read scope (Q12) are user decisions of round 3.
Owner modules (target): backend `apps/api/internal/modules/overtime/`, contract `packages/contract/openapi/paths/overtime.yaml`, form schemas `packages/shared/src/overtime/`, frontend `apps/web/src/features/overtime/`
Base path (target): `/api/app/overtime`. The self-service routes of an employee (see and accept an order) live under `/api/app/overtime/me/`: four routes. Rule S01 allows no `RequirePerm` only for the named attendance routes, so this design changes S01 and BSEC001 to add these four ([api.md](api.md)).
Plans: [2026-12-24-time-off](../../plans/2026-12-24-time-off.md) (`implemented`).
Branch: `feature/time-off` (from `staging`). Tier: Full. Design scope: `product` (with `permohonan` and `leave`).

Sibling files: [`permohonan`](../permohonan/README.md), [`leave`](../leave/README.md).

## Purpose

Overtime holds the overtime order (Surat Perintah Lembur): an Atasan orders work outside the planned hours, the employee accepts, and HR verifies the real time after the work. It also holds holiday work: an employee who worked on a calendar holiday or a weekly rest day gets compensatory leave by default. Overtime produces facts (verified minutes, day type, compensation kind). It computes no pay.

## Problem and impact

- **Problem.** `attendance` gives the worked time and refuses a Clock In on a day off unless an approved order exists, but no order exists: the port `OvertimeOrderReader` is wired to a fail-closed default (`apps/api/internal/platform/attendanceports/ports.go:107`). A Clock Out after the planned end is not overtime (legacy rule). Without orders and verification, nobody can prove overtime for payroll. PP 35/2021 requires an employer order and the worker's consent (Pasal 28) and caps workday overtime (Pasal 26).
- **Who has it.** The Atasan (orders work and needs a quick way). The employee (must consent and sees the order). HR (verifies the time). Payroll later (reads verified minutes). Store staff (work on holidays and expect a day off in return).
- **Outcome.** An order is approved and accepted before the work. After the window, HR verifies the minutes that attendance proves. A holiday worker gets compensatory leave through the ledger of `leave`.
- **Success signal.** (1) No overtime minute exists without an active order. (2) Verified minutes never exceed the intersection of the order window and the worked time. (3) The legal caps hold on workdays. (4) A holiday work day gives at most one credit. (5) No business value is in code.
- **Non-goals.**
  - Overtime pay, multipliers, and the 1/173 hourly wage (PP 35/2021 Pasal 31 and 32). Payroll rows (#59) own them. OD-008 of the legacy is open.
  - Money compensation for holiday work. It needs a policy by HR, Finance, and Direksi (legacy KH4).
  - An overtime claim by the employee after the work (legacy: no order, no overtime).
  - Meal and rest rules during overtime. [Guessing]: a ministerial rule may require a break after long overtime; it was not verified, so the module does not enforce one (ASSUMPTION A9).
  - Swapping holidays (legacy HL2): the calendar module owns the calendar.
- **Affected modules and data.** `attendance` (order reader port, a read of effective punches), `schedule` and `calendar` (day type, planned window), `leave` (credit port), `permohonan` (none directly; shares the approver kind `ATASAN`), `settings` (workflow, parameters), `employee`, `notification`, `activity-log`, `jobs`, `payroll` (future reader). New data: orders, order acceptances, realizations, holiday work records.

## Codebase findings

### Exists (on `staging`)

- Attendance BR18: on a day off, Clock In is closed unless an approved order exists. The approver holds a permission key (RBAC), and HR only reviews. Attendance reads the order and gives effective times only (`docs/modules/attendance/README.md:220`). The port: `OvertimeOrderReader.ApprovedOrder(employee, day)` returns a UTC window; the Clock In window opens before the start by the Settings minutes (`ports.go:97`, AC76 of attendance).
- Attendance BR15 and the anomaly set have no overtime concept: attendance "gives the worked time only" (README non-goal).
- Approval platform: workflow versions, key holders, pure step advance (`apps/api/internal/platform/approval/`). The approver kind `ATASAN` is added by the `permohonan` delta (O5 there).
- `plannedwork` answers the planned window, the day status (work, day off), and the calendar effect (OFF, WORK, HALF) of an employee on a date.
- No overtime code, table, or key exists.

### Legacy input

- Legacy PRD §10 (overtime orders by the Atasan; HR verifies the intersection of the order and the punches) and §9.3 (compensatory leave), legacy decision ATT-03 and decisions KH4, LT2. The PRD text is not in the repository; the facts come from the attendance README and the analysis file section VIII. [Likely]
- Legacy flows: overtime at office or production: Supervisor writes the order, Manager approves, employee receives, HR verifies. Overtime on a holiday: Manager asks, Direksi approves, HR verifies. A national holiday on Saturday stays a holiday (it is not moved). Store holiday work: Store head makes the shift, Manager approves, HR validates; default compensatory leave. A Clock Out late with no order is not overtime. The duration may not exceed the approved window.

### Practice (research, 2026-12-24)

- Practice: overtime is at most 4 hours a day and 18 hours a week. PP 35/2021 Pasal 26 ayat 1. Source: <https://pasal.id/peraturan/pp/pp-no-35-tahun-2021/pasal-26>. [Certain] for ayat 1 (the page text was read).
- Practice: the cap does not apply on a weekly rest day or an official holiday. PP 35/2021 Pasal 26 ayat 2. Same source; "official holiday" includes national holidays and holidays set by a regional government (Kemnaker note on the same page). [Likely]
- Practice: overtime needs an employer order and the worker's consent, in writing or through a digital medium. PP 35/2021 Pasal 28. Source: <https://ekonomi.bisnis.com/read/20260201/12/1949069/catat-begini-aturan-lembur-dan-cara-hitung-upah-lembur>. [Likely] (secondary source).
- Practice: overtime pay is excluded for some job levels (PP 35/2021 Pasal 27 ayat 2, as read in secondary sources). Source: <https://www.cnbcindonesia.com/news/20210304121203-4-227822/aturan-baru-kerja-lembur-ditambah-ada-yang-tak-dibayar>. [Guessing] on the exact scope; ASSUMPTION A6.
- Practice: pay multipliers (workday: 1.5 first hour then 2; rest day and holiday: 2 for the first 8 hours of a 5-day week, 3 for the 9th, 4 for the 10th and 11th), based on 1/173 of monthly wage (Pasal 31, 32). Secondary sources only; payroll verifies them. Source: <https://www.hukumonline.com/klinik/a/cara-menghitung-upah-lembur-saat-i-weekend-i--lt60627468ef095>. [Likely]
- Practice: the primary PDF of PP 35/2021 has no text layer; two fetch attempts returned no article text. Every article number above comes from `pasal.id` or a secondary source.
- Practice: attendance tools such as Gadjian link attendance to shift, late, and overtime and have digital overtime orders (attendance README "Practice"). [Likely]

### Not found / gaps

- The text of PP 35/2021 Pasal 27, 29, 30 could not be read. Pasal 29 content is unknown.
- No dev-database query applies. No account holds a future key.

## Weak points of the request

1. **[Certain]** The PRD row 113 sits in module `overtime`, but the credit is leave. The ledger belongs to `leave`; `overtime` writes through a port. The two modules must not import each other (A03).
2. **[Likely]** "Verified overtime" can silently create more than 4 hours a day if verification only reads punches. The order window is capped at order time, and HR can only lower the minutes (BR8).
3. **[Likely]** The weekly cap sums minutes of a week. The week boundary is not in the law text read. ASSUMPTION A8 uses Monday to Sunday of the local date.
4. **[Likely]** A holiday work day could be counted twice: as a roster work day on a calendar OFF day and as an order with compensation `COMP_LEAVE`. BR11 keeps one credit per employee and date.
5. **[Guessing]** An employee of a senior job level may be excluded from overtime pay by law (Pasal 27). The product must not offer an order for such a person when the company says so. `overtime.eligible` handles it by Settings scope (BR3). The legal reading is an ASSUMPTION.
6. No conflict with `docs/product-context.md`. No organization boundary is added (S09).

## Actors and permissions

Key names are proposals.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Atasan | Create and cancel the orders of direct reports; read the orders of the whole subordinate tree | `overtime:order:create` | create: direct reports; read: subordinate tree (user answer Q12); both inside the company access list | implemented |
| Approver | Open the Antrean Persetujuan and decide the step that resolves to them (kind `ATASAN`). `overtime:order:approve` opens the queue (for the overtime items) and decides an `ATASAN` step that names the caller | `overtime:order:approve` | company access list | implemented |
| Employee | See and accept or decline an own order; read own overtime | none (self-service under `/api/app/overtime/me/`) | own rows | implemented |
| HR | Read all; decide the HR step in the queue; verify the realization (only lower the minutes); validate holiday work | `overtime:read`, `overtime:hr-step:approve` (also opens the queue for the overtime items), `overtime:verify`, `overtime:holiday-work:validate` | company access list | implemented |
| Admin | Same as HR. May decide the own holiday work record (AC17). Does not verify the own realization | the keys of HR | company access list | implemented |
| System (River job) | Build the realization proposal after the window; propose holiday work from attendance | none | all | implemented |

The queue route accepts any of `permohonan:approve`, `overtime:order:approve`, or `overtime:hr-step:approve` ([`permohonan` api.md](../permohonan/api.md)). Each source filters the rows by its own keys, the company access list, and the step of the caller, so an approver who holds only an overtime key sees only overtime items. HR cannot verify or validate their own record. Admin is bound by the same verify rule; only the holiday work decision has an Admin exception. A system position passes every permission check; do not use it to show a 403 or a hidden control.

## Scope

In scope:
- The order: create, approve (Settings workflow), accept or decline by the employee, cancel, expire.
- The realization: proposal from attendance, HR verification, verified minutes with the day type and the compensation kind.
- Holiday work: proposal from attendance, HR validation, credit to compensatory leave through `leave`.
- The `OvertimeOrderReader` implementation for `attendance`.
- Legal caps on workdays and the eligibility by Settings scope.

Out of scope: see Non-goals.

## Business rules

Sources: `user Q9`, `user Q10`, `user Q12` are the round 3 answers of session 2026-12-24 (see Clarifications).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An order names one employee, one local date, a window (start and end in the zone of the work location), a reason of 10 to 1,000 characters, and a compensation kind `PAY` or `COMP_LEAVE`. The Atasan of the employee (on the order date) creates it. The system derives the `work_date` from the window start in the time zone of the work location (a client `work_date` that differs gives 422) and the day type: `WORKDAY`, `WEEKLY_REST`, or `PUBLIC_HOLIDAY` from `plannedwork`. A date in the past is refused. The window may not overlap any planned work interval of the employee, on every date that the window touches and on the day before its start (a planned shift can run past midnight): 422 `INSIDE_SCHEDULE`. The check runs at preview and at create, whatever the day type of the start date. Overtime is time outside the schedule. A window may end after midnight (the form picks an end date, up to 24 hours). | legacy §10; law Pasal 28; user Q9 | service | implemented |
| BR2 | An order uses the Settings workflow `overtime.order` (step 1 `ATASAN`, relative to the creator: the Atasan of the Atasan). A `WEEKLY_REST` or `PUBLIC_HOLIDAY` order uses `overtime.order_rest_day`, which adds a key step after step 1. A later workflow version does not change an order in flight. An `ATASAN` step with no Atasan is skipped. When no decidable step is left, the order goes to an HR step (key `overtime:hr-step:approve`), never to auto-approval and never to a refusal (user decision 2026-12-24). Orders are decided in the shared Antrean Persetujuan `/permohonan/persetujuan`, through the read port `platform/approvalinbox` (user decision 2026-12-24). | user Q3, Q9; legacy flow VIII (Direksi on holidays) | service + approval | implemented |
| BR3 | An employee is eligible for orders by the Settings parameter `overtime.eligible` (first value true; scope position or employee type). An order for a non-eligible employee answers 422 `NOT_ELIGIBLE`. | law Pasal 27 (as read); ASSUMPTION A6 | service | implemented |
| BR4 | An approved order becomes `ACTIVE` only after the employee accepts it in the app. A decline ends it as `DECLINED`. An order not accepted before its window start becomes `EXPIRED`. The accept time and the account are stored. | law Pasal 28; user Q9 | service + job | implemented |
| BR5 | On a `WORKDAY`, the sum of the minutes of all `PENDING`, `APPROVED`, and `ACTIVE` `WORKDAY` orders of the employee on one local date is at most `overtime.max_minutes_per_day` (catalog maximum and first value 240), and the sum of those `WORKDAY` order minutes of the local Monday-to-Sunday week is at most `overtime.max_minutes_per_week` (catalog maximum and first value 1,080). A breach answers 422 `OVERTIME_DAILY_LIMIT` or `OVERTIME_WEEKLY_LIMIT`. The catalog lets a company lower a value, never raise it above the law. | law Pasal 26 (1); user Q9 (ceiling of Settings values); ASSUMPTION A8 (week boundary) | service + catalog bound | implemented |
| BR6 | On a `WEEKLY_REST` or `PUBLIC_HOLIDAY` day the caps of BR5 do not apply, and the order window does not run past 24 hours. Rest-day and holiday minutes never count in the sums of BR5, in either order of creation. | law Pasal 26 (2) | service | implemented |
| BR7 | Two active or pending orders of one employee never overlap in time. | D03 | DB exclusion | implemented |
| BR8 | After the window end, a job writes the realization: proposed minutes = the sum of the overlap of the order window with each effective worked interval (each pair of effective Clock In and Clock Out that attendance gives, including a pair that started the day before the window), counted once, at least 0. Attendance returns intervals only; `overtime` computes the minutes. A break between two pairs, or a gap with no punch, adds nothing. HR verifies. HR may only lower the proposed minutes, never raise them above the proposal. A reason is required whenever the verified minutes differ from the proposal, and for every correction of an earlier row (also a correction back up to the proposal). Only the first row that equals the proposal may use the automatic text. Each verification row has a revision number, and a later row corrects an earlier one only when the caller names the revision they saw (409 for an old one). The verified minutes are stored with the day type and the compensation kind for payroll. | legacy §10; user "no overtime without order" | job + service | implemented |
| BR9 | A Clock Out after the planned end with no active order is not overtime. A day with no punches gives 0 minutes. | legacy analysis VIII | service | implemented |
| BR10 | `OvertimeOrderReader` answers the order windows (a list) of the `ACTIVE` orders of an employee for a day that is a day off. A Clock In is allowed when its time falls in the open range (window start minus the Settings minutes, to window end) of any listed window. Only an `ACTIVE` order opens Clock In. A `PENDING`, `APPROVED` (not accepted), `DECLINED`, `REJECTED`, `CANCELLED`, or `EXPIRED` order answers none. | attendance BR18, AC76 | port | implemented |
| BR11 | Holiday work gives compensatory leave once per employee and date. A candidate comes from either source: (a) the employee worked a roster work day whose calendar effect is OFF, or (b) the realization of an `ACTIVE` order of a rest-day type with compensation `COMP_LEAVE`. A daily job proposes the record, and it also picks up every candidate whose realization became available after an earlier run (not only yesterday). HR approves it or refuses it with a reason. There is one record per employee and date (unique key). When several `ACTIVE` rest-day `COMP_LEAVE` orders of one date qualify, the one record is computed from all of them: the reference minutes are the length of the union of their windows, and the worked minutes are the sum of the proposed minutes of their realizations (their windows never overlap, BR7). The record is created from the first realization that exists, and while it is `PROPOSED` each later realization of the same date recomputes its units. Only an `ORDER` record is recomputed; a `ROSTER` record never is. HR may approve or refuse the record only when it is **ready**: every `ACTIVE` rest-day `COMP_LEAVE` order of that employee and date has a realization, and every such order is linked to the record (counted in the proposal). The check runs under the record row lock, for `ORDER` records, on both decisions. It starts from all qualifying orders of the employee and date, not from the realizations that exist, so an order with no realization yet makes the record not ready: with only the 240-minute realization present and linked (2 units), the second order has none, and a decision still gives 409 `REALIZATION_PENDING`. Before that, a decision answers 409 `REALIZATION_PENDING`. The proposal has a revision number that rises with each recompute. A decision names the revision HR saw, and a different one answers 409 `STALE_PROPOSAL` with the current units. After `APPROVED` or `REFUSED` the record is final (HR corrects through a `leave` adjustment). The result does not depend on the order in which realizations arrive (AC30). | legacy ATT-03, KH4; issue #36; user Q10 | job + service + unique | implemented |
| BR12 | Credit = a share of the reference window (the planned window for source (a); the order window for source (b)): `100 × worked_minutes` at least `reference_minutes × overtime.holiday_work.full_day_min_percent` (first value 100) gives 2 units; at least `reference_minutes × overtime.holiday_work.half_day_min_percent` (first value 50) gives 1 unit; less gives 0. The test is integer math, with no division. Worked minutes are computed by `overtime` from the effective intervals that attendance returns, clipped to the reference window (for source (b), the proposed minutes of BR8). A gap between two pairs and an open pair add nothing. HR does not change the credit: HR approves it or refuses it with a reason (BR11). The expiry of the credit is the leave parameter `leave.comp.expiry_days` (90, accepted by the user). | user Q10 | service | implemented |
| BR13 | HR validation writes the credit by the `leave` port `CompCreditor` in the same transaction. A failure rolls the validation back. Money compensation is not built. | user Q1 (ports); legacy KH4 | port | implemented |
| BR14 | An order and a record are never deleted. An order may be cancelled by its creator, with the key `overtime:order:create`, while its status is `PENDING`, `APPROVED`, or `ACTIVE` and the window has not started (status `CANCELLED`). The caller names the order version they saw, so a cancel that races an accept does not act on an unseen status (409). Admin has no separate cancel. A decided realization never changes; a mistake is corrected by a new HR verification with a reason (append-only history). | S13; D11 | service | implemented |
| BR15 | The employee sees their own orders and may accept or decline only an `APPROVED` order. An Atasan reads the orders of the whole subordinate tree (the same reader as `permohonan`, open item O6). HR reads all inside the company access list. Every read path (the tree, the step of an approver, HR) is cut by the company access list of the caller, in the list, the count, the detail, and the mutation. A caller with several keys gets the union of their rights inside that cut. Other accounts get 404. | S05; ADR 0035; user Q12 | service | implemented |
| BR16 | The code holds no business value. Settings category "Lembur" holds `overtime.eligible`, `overtime.max_minutes_per_day`, `overtime.max_minutes_per_week`, `overtime.holiday_work.full_day_min_percent`, and `overtime.holiday_work.half_day_min_percent`. The workflow seeds are Settings data. Notifications use Settings templates. | user "no hardcode" | catalog + archtest | implemented |
| BR17 | Every mutating handler writes the activity log in the same transaction (S02). A notification goes to the employee when an order needs acceptance, to the Atasan on a decision, and to HR when a realization needs verification. | AGENTS.md; ASSUMPTION A11 of `permohonan` | service | implemented |

## Acceptance criteria

Fixture: employee Reffy (FIXED Monday to Friday, planned 09:00 to 17:00), Atasan Ragel, Ragel's Atasan Dimas, HR Sinta. Week of Monday 2027-03-08.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR5 | Given a workday order 18:00 to 22:00 (240 minutes), when Ragel creates it, then 201 with day type `WORKDAY`. An order 18:00 to 22:30 (270 minutes) gives 422 `OVERTIME_DAILY_LIMIT`. | `/lembur/perintah` (create panel) | service test |
| AC2 | BR5 | Given 1,000 active order minutes this week, when an order of 80 minutes is created, then 201 (total 1,080). An order of 90 minutes gives 422 `OVERTIME_WEEKLY_LIMIT` (total 1,090). | - | service test |
| AC3 | BR5 | Given the company lowers `max_minutes_per_day` to 180, then a 200-minute order gives 422. Given a try to set 300, then the catalog refuses the value. | `/pengaturan` | service test |
| AC4 | BR6 | Given Sunday 2027-03-14 (weekly rest) and an order of 9 hours, then 201 with day type `WEEKLY_REST`. The caps of BR5 are not checked. | - | service test |
| AC5 | BR2 | Given a workday order, when it is created by Ragel, then Dimas decides step 1 in the Antrean Persetujuan. Dimas holds only `overtime:order:approve`, so he opens the queue and sees only overtime items. Ragel cannot decide it (403). Given a `WEEKLY_REST` order, then a key step follows Dimas. Given Ragel has no Atasan, then step 1 is skipped and the order goes to the HR step. Dimas, who holds only the queue key, cannot decide the HR step (403). Sinta holds `overtime:hr-step:approve` only: she opens the queue (200), sees the HR item of her company access list, and decides it (200). An HR item of company Y gives 404. A decision after the expiry job gives 409 and the order stays `EXPIRED`. | `/permohonan/persetujuan` | service test |
| AC6 | BR4 | Given an approved order, when Reffy accepts, then the status is `ACTIVE`. When she declines, then `DECLINED`. An order not accepted before its start is `EXPIRED` by the job. | `/me/permohonan/lembur/$id` | service + job test |
| AC7 | BR4, BR15 | Given an order of Reffy, when another employee accepts it, then 404. Given a `PENDING` order, when Reffy accepts, then 409. | - | service test |
| AC8 | BR3 | Given `overtime.eligible` false for the position "Direktur", then an order for such an employee gives 422 `NOT_ELIGIBLE`. | - | service test |
| AC9 | BR7 | Given an active order 18:00 to 20:00, when another order 19:30 to 21:00 is created for the same employee, then 422 `OVERLAP`. An order 20:00 to 21:00 is accepted. | - | service + DB test |
| AC10 | BR8 | Given an order 18:00 to 20:00 and punches Clock In 08:30, Clock Out 19:30, then the proposed minutes are 90. With Clock Out 20:45, then 120. With no punch, then 0. Given two pairs 08:00 to 10:00 and 14:00 to 16:00 and an order 11:00 to 13:00, then 0. Given pairs 17:00 to 19:00 and 19:30 to 21:00 and an order 18:00 to 21:00, then 60 + 90 = 150 minutes (the gap 19:00 to 19:30 adds 0). Given an order 22:00 to 02:00 and a Clock In 22:00 on day D with a Clock Out 02:00 on day D+1 (one pair that crosses midnight), then 240. With a pair 22:00 to 01:00, then 180. With a Clock In 22:00 and no Clock Out, then 0. Given an order Tuesday 00:00 to 02:00 and a pair Monday 22:00 to Tuesday 02:00, then 120. Given an order Tuesday 00:30 to 02:00 and the same pair, then 90. In both cases the job also asks for Monday, the day before the order starts. | `/lembur/verifikasi` | job test (fake reader) |
| AC11 | BR8 | Given proposed minutes 90, when Sinta verifies 100, then 422. When she verifies 60 with a reason, then the verified minutes are 60 with day type and compensation stored. | `/lembur/verifikasi/$id` | service test |
| AC12 | BR9 | Given Reffy clocks out at 18:45 with no order, then no overtime row exists. | - | service test |
| AC13 | BR10 | Given a Saturday with an `ACTIVE` order 10:00 to 12:00, then the port answers that window. Given the order `APPROVED` but not accepted, `CANCELLED`, or `DECLINED`, then the port answers none and attendance refuses Clock In (422). | - | service test |
| AC14 | BR11, BR12 | Given Reffy worked a roster day on a calendar OFF date, planned 09:00 to 17:00 (480 minutes), and worked 480 minutes, then the job proposes 2 units. With 300 minutes (62.5%), then 1 unit. With 200 minutes (41.7%), then 0. | `/lembur/hari-libur` | job test |
| AC15 | BR11 | Given a record for 2027-03-17 is validated, when a second candidate for the same date arrives from an order, then the unique key refuses it. | - | DB test |
| AC16 | BR13 | Given HR validates 2 units, then one `COMP_CREDIT` of 2 units exists in `leave` in the same transaction. When the port fails, the record stays proposed. | - | service test (fake port) |
| AC17 | BR13 | Given HR validates the own record, then 403. Admin may validate the own holiday work record (an Admin exception, as the matrix of attendance). The same Admin verifying the own realization gets 403 `SELF_DECISION`. | - | service test |
| AC18 | BR14 | Given an `ACTIVE` order whose window has not started, when Ragel (the creator) cancels it with the version he saw, then `CANCELLED` and the port answers none. With an older version, or after the start, 409. Admin, who is not the creator, gets 403. | - | service test |
| AC19 | BR15 | Given Ragel with Reffy as a direct report and Dimas as a direct report of Reffy, then Ragel lists the orders of Reffy and of Dimas, but may create an order only for Reffy (an order for Dimas gives 403). A person outside the tree gives 404. An account of company Y reading a company X order answers 404. | `/lembur/perintah` | service test |
| AC20 | BR17 | Given an order is approved, then Reffy gets one notification. When the window ends, HR holders get one notification for the realization. | - | service test |
| AC21 | BR5 | Given two workday orders of 180 minutes each for Reffy on the same date, then the first gives 201 and the second gives 422 `OVERTIME_DAILY_LIMIT` (360 over 240). Two parallel creates give one 201. | `/lembur/perintah` (create panel) | service + concurrency test |
| AC22 | BR1 | Given Reffy's planned window 09:00 to 17:00, then an order 10:00 to 12:00 gives 422 `INSIDE_SCHEDULE`, and 16:00 to 19:00 (partial) also gives 422. An order 17:00 to 19:00 gives 201. A client `work_date` that differs from the local date of the window start gives 422. | `/lembur/perintah` (create panel) | service test |
| AC23 | BR5, BR6 | Given a `WEEKLY_REST` order of 9 hours created first, then a workday order of 240 minutes in the same week gives 201 (the rest-day minutes do not count). | - | service test |
| AC24 | BR10 | Given two `ACTIVE` orders 10:00 to 12:00 and 15:00 to 17:00 on a Saturday, then Clock In at 11:00 and at 15:00 opens, and Clock In at 13:30 gives 422. | - | service test |
| AC25 | BR11, BR12 | Given the realization of a Monday order is created on Tuesday 04:00 after the daily run, then the next run still proposes the Monday record. Given 480 worked of 480 reference with percent 100 and 50, then 2 units. Given 479 worked, then 1 unit. Given 239 of 480, then 0. | `/lembur/hari-libur` | job test |
| AC26 | BR8, BR14 | Given HR A and HR B both load revision 0, when A verifies 60 (revision 1), then B's verification with revision 0 gives 409. A correction from 60 back to 90 needs the reason that HR wrote (422 without it) and stores that reason, not the automatic text. The form sends the revision it loaded (0 for a first verification). Replaying A's key returns the first result. | `/lembur/verifikasi/$id` | service + concurrency test |
| AC27 | BR4, BR14 | Given a `PENDING` order whose window start has passed and the job set `EXPIRED`, then a decision gives 409 and the order stays `EXPIRED`, and its open steps are closed. | - | service + job test |
| AC28 | BR15 | Given Ragel reads the tree and also holds the approver key, and one order of a tree member lies outside Ragel's company access list, then the list answers 200 and holds the visible orders without that order, the count and the page numbers ignore it, and the detail and the decision of that order answer 404. The list never answers 404 because a hidden row exists. The three access paths (tree, step, company list) are each cut by the company list and merged without duplicates before the count and the paging. | `/lembur/perintah` | service test |
| AC29 | BR1 | Given Sunday is a weekly rest day and Monday is planned from 09:00, then an order from Sunday 23:00 to Monday 11:00 gives 422 `INSIDE_SCHEDULE` (it overlaps Monday 09:00 to 11:00). An order Sunday 23:00 to Monday 08:00 gives 201. | `/lembur/perintah` (create panel) | service test |
| AC30 | BR11, BR12 | Given two `ACTIVE` `COMP_LEAVE` orders of one Saturday, 08:00 to 12:00 (240 minutes, realization 240) and 13:00 to 17:00 (240 minutes, realization 100), then the one record has reference 480 and worked 340 (70.8%) and 1 unit, in either arrival order of the two realizations. Order of arrival 1 (240 first): the first run sees only the 240 realization, so the record is `PROPOSED` with 240 of 240 (2 units) at revision 1, and the proposal goes `2 → 1` unit when the 100 realization is counted (revision 2). Order of arrival 2 (100 first): the first run sees only the 100 realization, so the record is `PROPOSED` with 100 of 240 (41.7%, 0 units) at revision 1, and the proposal goes `0 → 1` unit when the 240 realization is counted (revision 2). In both orders, at revision 1 both `APPROVE` and `REFUSE` give 409 `REALIZATION_PENDING` and no credit exists, because a qualifying order has no counted realization. The same 409 holds when the second realization is already stored but the job has not yet linked it to the record and raised the revision: `ready` needs every qualifying order to have a realization **and** a link row in the record, checked under the record row lock, so a request that names revision 1 still gets 409 `REALIZATION_PENDING` (not a credit). After the job counts it, the record is ready at revision 2. An `APPROVE` that names revision 1 then gives 409 `STALE_PROPOSAL`. An `APPROVE` that names revision 2 credits 1 unit. After HR approves, a later realization changes nothing. A `ROSTER` record is never recomputed when an order realization arrives. | `/lembur/hari-libur` | job test |

401 and 403 rows follow the endpoint list at design time. A 429 case is a QA black-box case.

QA scope: black box AC1 to AC30 plus endpoint rows; white box BR1 to BR17; every abuse case. The module touches time evidence for payroll, permissions, and a balance write: `QA report: n/a` is not allowed.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Overtime without order | An employee clocks out late, or an Atasan back-dates an order after the work | No overtime row; an order for a past date gives 422 | BR1, BR9 | AC12 | implemented |
| AB2 | Self-approval | The Atasan approves their own order, or HR or Admin verifies their own overtime | 403 | BR2, BR13 | AC5, AC17 | implemented |
| AB3 | Inflated verification | HR verifies more than the proposal or the window | 422 | BR8 | AC11 | implemented |
| AB4 | Weekly cap evasion | Many small orders in the same week, or parallel creates | The sum check and a per-employee lock refuse the extra order | BR5 | AC2 | implemented |
| AB5 | Double credit | The same holiday work is credited twice (roster and order, or a replay) | One credit per employee and date | BR11 | AC15 | implemented |
| AB6 | Forged acceptance | An Atasan accepts for the employee, or another employee accepts | 404 or 403; only the employee accepts | BR4, BR15 | AC7 | implemented |
| AB7 | Cross-scope read | An actor outside the company access list or not the Atasan reads an order | 404 | BR15; S09 | AC19 | implemented |
| AB8 | Tampered body | The client sends `day_type`, `status`, `credit_units`, `proposed_minutes`, or a `work_date` that differs from the window start; `verified_minutes` is allowed only in the HR verification, where the server checks it against the proposal | 422; the server derives the rest. On create, `verified_minutes` is refused like the other derived fields and no order is stored | S10 | validator test; `TestOvertimeCreateRefusesForbiddenFieldsAndWorkDateMismatch_AB8` | implemented |
| AB9 | Approval race | Two approvers decide at the same time; an accept and a cancel race; a decision after the expiry job | Decisions: one winner, 409 for the other. Accept and cancel: both are valid in sequence, and each names the order version it saw. A stale version gives 409. A decision on an `EXPIRED` order gives 409 | D12–D14 | concurrency test | implemented |
| AB10 | Port abuse | A caller reads `OvertimeOrderReader` for any employee | The port is internal; the route has no such path. The GET operations of overtime are a closed list: a new read route fails `TestOvertimeReadRoutesAreAClosedList_OAB10` until a review accepts it | BR10 | route parity tests (`absent_routes_test.go`) | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | No delete. Cancel, expire, decline, reject are statuses. | An order is evidence for payroll. |
| D12–D14 | The overlap and the weekly sum run under a per-employee advisory lock; the overlap also has an exclusion constraint. | No check-then-act race. |
| S13 | A verified realization is not edited; a correction is a new verification row with a reason. | Audit. |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | attendance BR18; legacy §10; this file |
| C2 | Actors, permissions, scope | Clear | user Q12; key names are proposals |
| C3 | Scope and non-goals | Clear | this file |
| C4 | Rules and examples | Clear | BR1 to BR17, AC1 to AC20; open ASSUMPTIONs A6, A8, A9 only |
| C5 | Data, lifecycle, delete strategy | Clear | D11, S13 |
| C6 | States and transitions | Clear | BR4, BR8, BR14 |
| C7 | UX flow and list mode | Clear | `ui.md`; list mode is user decision Q1 of design batch 1 |
| C8 | Edge, failure, abuse | Clear | AB1 to AB10 |
| C9 | Integrations and background work | Clear | realization job, expiry job, holiday proposal job, ports |
| C10 | Non-functional, privacy, compliance | Partial | PP 35/2021 reading is secondary (A6, A8) |
| C11 | Impact on modules and contract | Clear | open items below |
| C12 | Terminology | Partial | new terms (Perintah Lembur, Realisasi, Kerja Hari Libur) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | each AC is a test or a QA case |

## Clarifications

### Session 2026-12-24

- Q1, Q3 (round 1) → A: `permohonan` owns the employee requests; the Atasan approver kind is added to the Settings workflow (`manager_id` on the date). (user)
- Q2 → A: no module `travel`. (user)
- Q9 (order flow) → A: the Atasan creates the overtime order. Approval goes through the Settings workflow; a holiday or weekly rest day adds a higher step. The employee accepts or refuses in the app (PP 35/2021 Pasal 28). The order is active only after approval and acceptance. HR verifies the actual hours and may only lower them, with a reason. The PP limits of 4 hours a day and 18 hours a week are the ceiling of the Settings values. (user, option 1)
- Q10 (holiday work credit) → A: a daily job proposes the compensatory credit for valid attendance on a roster OFF day or for a holiday overtime order of kind `COMP_LEAVE`. HR approves or refuses with a reason. The credit is 1 day or 0.5 day from effective minutes against the planned window; the threshold is in Settings. The credit expiry is a Settings parameter with the default 90 days, accepted by the user. No money compensation. For a day off the order window replaces the planned window (design reading of the agent: a day off has no planned window). (user, option 1)
- Q12 (Atasan scope) → A: the Atasan reads the whole subordinate tree and decides only for direct subordinates. An order is created by the direct Atasan of the employee. See `permohonan` open item O8. (user, option 2)
- ASSUMPTION A6: PP 35/2021 Pasal 27 ayat 2 excludes some job levels from overtime pay. The module models this as a Settings parameter `overtime.eligible` by position or employee type, not as a legal list in code. [Guessing]
- ASSUMPTION A8: the week for the 18-hour cap runs from Monday to Sunday of the local order date. The law text read does not define the week. [Guessing]
- ASSUMPTION A9: The module enforces no rest or meal rule during overtime. [Guessing]
- ASSUMPTION A12 (replaced): all new lists are paged. Replaced by user decision Q1 of design batch 1 below (backoffice paged, employee list infinite scroll).

## Ready

Ready: 2026-12-24, user (through the orchestrator) — the Definition of Ready holds (`feature-discovery` step 7). The remaining ASSUMPTION rows are accepted as written.

SA hand-off note: this module has screens (order form, employee acceptance, verification list, holiday work list), so `SA` still writes the `ui.md` requirements before `ARC` starts. Open items for `ARC`: O1 to O6 below. Confirm the Pasal 27 reading (A6) with HR or Legal before production.

### Session 2026-12-24, design batch 1

- Q1 (list loading mode) → A: backoffice lists are paged (page, take 25, URL state). The employee mobile list is infinite scroll, no virtualization, max 100 rows. (user, option 1)
- Q4 (entry) → A: a fifth bottom-nav item "Permohonan" with the tab "Lembur" at `/me/permohonan/lembur`. (user, option 1)
- Design choices of `ARC` and `SA` (for the DESIGN review): ~~the order approver decides in `/lembur/perintah/$id` and the tab "Menunggu Saya", not in the `permohonan` queue~~ (history, **superseded by user decision (4), 2026-12-24**: the order approver decides in the shared Antrean Persetujuan `/permohonan/persetujuan` through `platform/approvalinbox`; `/lembur/perintah/$id` has no decision and no tab "Menunggu Saya"); the order has its own step table `overtime_order_steps` (second consumer of the shape); the design adds the Settings parameter `overtime.realization.delay_minutes` (first value 120 [Guessing]); a holiday work record refused by HR keeps its row and blocks a second candidate for the date. See [flow.md](flow.md).

## Open items (deltas to other modules; written in the design)

The design writes the deltas to `settings`, `attendance`, and `schedule` in their folders as `delta-time-off.md`. Rows O1 to O6 below are answered in [flow.md](flow.md) §2 to §9.

## Open items (original list from discovery)

| ID | Item | Owner of the change |
|---|---|---|
| O1 | `attendance` delta: `EffectivePunchReader` (flow.md §7): effective intervals `{in, out, open}` per `(employee, date)` pair, with the open-pair marker, and no minutes (`overtime` computes them, BR8, BR12), for the realization and for holiday work; the clock-in rule for an `ACTIVE` order already exists (ports.go). | `ARC` |
| O2 | `leave` delta: the port `CompCreditor` (this module is its caller). | `ARC` |
| O3 | `settings` delta: processes `overtime.order` and `overtime.order_rest_day`, category "Lembur", the catalog bounds (max 240 and 1,080). The catalog must support an upper bound that a version cannot exceed; Settings has limits per parameter (README "Katalog") [Likely]. | `ARC` |
| O4 | PRD row 113 says "store holiday work"; the rule covers every employee whose roster day is a calendar OFF date. Confirm the wording at the records step. | `ARC` records task |
| O6 | The subordinate-tree read (user Q12) is the same reader as `permohonan` O8: recursive CTE with a depth limit or a closure table. | `ARC` design |
| O5 | Payroll rows (#57, #59) read verified minutes with the day type and compensation kind. A reader port belongs to the payroll design. | payroll design |

## Open questions

- Confirm the legal reading of Pasal 27 (ASSUMPTION A6) with HR or Legal before production.
