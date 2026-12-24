# Overtime

Status: ready (discovery passed the Ready stop on 2026-12-24). Design written: [ui.md](ui.md), [data.md](data.md), [api.md](api.md), [flow.md](flow.md). No plan, no code. The order flow (Q9), the holiday work credit (Q10), and the Atasan read scope (Q12) are user decisions of round 3.
Owner modules (target): backend `apps/api/internal/modules/overtime/`, contract `packages/contract/openapi/paths/overtime.yaml`, form schemas `packages/shared/src/overtime/`, frontend `apps/web/src/features/overtime/`
Base path (target): `/api/app/overtime`. The self-service routes of an employee (see and accept an order) live under `/api/app/overtime/me/` (same exception as attendance A13, rule S01).
Plans: none yet.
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
| Atasan | Create and cancel the orders of direct reports; read the orders of the whole subordinate tree | `overtime:order:create` | create: direct reports; read: subordinate tree (user answer Q12); both inside the company access list | planned |
| Approver | Decide an order step that names a key | `overtime:order:approve` | company access list | planned |
| Employee | See and accept or decline an own order; read own overtime | none (self-service under `/api/app/overtime/me/`) | own rows | planned |
| HR | Read all; verify the realization (only lower the minutes); validate holiday work | `overtime:read`, `overtime:verify`, `overtime:holiday-work:validate` | company access list | planned |
| Admin | Same as HR; verifies the own overtime of HR | the keys of HR | company access list | planned |
| System (River job) | Build the realization proposal after the window; propose holiday work from attendance | none | all | planned |

HR cannot verify or validate their own record. A system position passes every permission check; do not use it to show a 403 or a hidden control.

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
| BR1 | An order names one employee, one local date, a window (start and end in the zone of the work location), a reason of 10 to 1,000 characters, and a compensation kind `PAY` or `COMP_LEAVE`. The Atasan of the employee (on the order date) creates it. The system derives the day type: `WORKDAY`, `WEEKLY_REST`, or `PUBLIC_HOLIDAY` from `plannedwork`. A date in the past is refused. | legacy §10; law Pasal 28; user Q9 | service | planned |
| BR2 | An order uses the Settings workflow `overtime.order` (step 1 `ATASAN`, relative to the creator: the Atasan of the Atasan). A `WEEKLY_REST` or `PUBLIC_HOLIDAY` order uses `overtime.order_rest_day`, which adds a key step after step 1. A later workflow version does not change an order in flight. | user Q3, Q9; legacy flow VIII (Direksi on holidays) | service + approval | planned |
| BR3 | An employee is eligible for orders by the Settings parameter `overtime.eligible` (first value true; scope position or employee type). An order for a non-eligible employee answers 422 `NOT_ELIGIBLE`. | law Pasal 27 (as read); ASSUMPTION A6 | service | planned |
| BR4 | An approved order becomes `ACTIVE` only after the employee accepts it in the app. A decline ends it as `DECLINED`. An order not accepted before its window start becomes `EXPIRED`. The accept time and the account are stored. | law Pasal 28; user Q9 | service + job | planned |
| BR5 | On a `WORKDAY`, one order window is at most `overtime.max_minutes_per_day` (catalog maximum and first value 240) and the sum of the active and pending order minutes of the local Monday-to-Sunday week is at most `overtime.max_minutes_per_week` (catalog maximum and first value 1,080). A breach answers 422 `OVERTIME_DAILY_LIMIT` or `OVERTIME_WEEKLY_LIMIT`. The catalog lets a company lower a value, never raise it above the law. | law Pasal 26 (1); user Q9 (ceiling of Settings values); ASSUMPTION A8 (week boundary) | service + catalog bound | planned |
| BR6 | On a `WEEKLY_REST` or `PUBLIC_HOLIDAY` day the caps of BR5 do not apply, and the order window does not run past 24 hours. | law Pasal 26 (2) | service | planned |
| BR7 | Two active or pending orders of one employee never overlap in time. | D03 | DB exclusion | planned |
| BR8 | After the window end, a job writes the realization: proposed minutes = the intersection of the order window and the worked interval from attendance (effective Clock In to effective Clock Out, as attendance gives it), at least 0. HR verifies. HR may only lower the proposed minutes, with a reason. The verified minutes are stored with the day type and the compensation kind for payroll. | legacy §10; user "no overtime without order" | job + service | planned |
| BR9 | A Clock Out after the planned end with no active order is not overtime. A day with no punches gives 0 minutes. | legacy analysis VIII | service | planned |
| BR10 | `OvertimeOrderReader` answers the order window of an `ACTIVE` order for a day that is a day off. Only an `ACTIVE` order opens Clock In. A `PENDING`, `APPROVED` (not accepted), `DECLINED`, `REJECTED`, `CANCELLED`, or `EXPIRED` order answers none. | attendance BR18, AC76 | port | planned |
| BR11 | Holiday work gives compensatory leave once per employee and date. A candidate comes from either source: (a) the employee worked a roster work day whose calendar effect is OFF, or (b) the realization of an `ACTIVE` order of a rest-day type with compensation `COMP_LEAVE`. A daily job proposes the record. HR approves it or refuses it with a reason. A second candidate for the same date is refused by the unique key. | legacy ATT-03, KH4; issue #36; user Q10 | job + service + unique | planned |
| BR12 | Credit = a share of the reference window (the planned window for source (a); the order window for source (b)): worked minutes at least `overtime.holiday_work.full_day_min_percent` (first value 100) give 2 units; at least `overtime.holiday_work.half_day_min_percent` (first value 50) give 1 unit; less gives 0. Worked minutes are the effective minutes that attendance gives (for source (b), the proposed minutes of BR8). HR does not change the credit: HR approves it or refuses it with a reason (BR11). The expiry of the credit is the leave parameter `leave.comp.expiry_days` (90, accepted by the user). | user Q10 | service | planned |
| BR13 | HR validation writes the credit by the `leave` port `CompCreditor` in the same transaction. A failure rolls the validation back. Money compensation is not built. | user Q1 (ports); legacy KH4 | port | planned |
| BR14 | An order and a record are never deleted. An active order may be cancelled by the Atasan before its start (status `CANCELLED`). A decided realization never changes; a mistake is corrected by a new HR verification with a reason (append-only history). | S13; D11 | service | planned |
| BR15 | The employee sees their own orders and may accept or decline only an `APPROVED` order. An Atasan reads the orders of the whole subordinate tree (the same reader as `permohonan`, open item O6). HR reads all inside the company access list. Other accounts get 404. | S05; ADR 0035; user Q12 | service | planned |
| BR16 | The code holds no business value. Settings category "Lembur" holds `overtime.eligible`, `overtime.max_minutes_per_day`, `overtime.max_minutes_per_week`, `overtime.holiday_work.full_day_min_percent`, and `overtime.holiday_work.half_day_min_percent`. The workflow seeds are Settings data. Notifications use Settings templates. | user "no hardcode" | catalog + archtest | planned |
| BR17 | Every mutating handler writes the activity log in the same transaction (S02). A notification goes to the employee when an order needs acceptance, to the Atasan on a decision, and to HR when a realization needs verification. | AGENTS.md; ASSUMPTION A11 of `permohonan` | service | planned |

## Acceptance criteria

Fixture: employee Reffy (FIXED Monday to Friday, planned 09:00 to 17:00), Atasan Ragel, Ragel's Atasan Dimas, HR Sinta. Week of Monday 2027-03-08.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR5 | Given a workday order 18:00 to 22:00 (240 minutes), when Ragel creates it, then 201 with day type `WORKDAY`. An order 18:00 to 22:30 (270 minutes) gives 422 `OVERTIME_DAILY_LIMIT`. | `/lembur/perintah` (create panel) | service test |
| AC2 | BR5 | Given 1,000 active order minutes this week, when an order of 80 minutes is created, then 201 (total 1,080). An order of 90 minutes gives 422 `OVERTIME_WEEKLY_LIMIT` (total 1,090). | - | service test |
| AC3 | BR5 | Given the company lowers `max_minutes_per_day` to 180, then a 200-minute order gives 422. Given a try to set 300, then the catalog refuses the value. | `/pengaturan` | service test |
| AC4 | BR6 | Given Sunday 2027-03-14 (weekly rest) and an order of 9 hours, then 201 with day type `WEEKLY_REST`. The caps of BR5 are not checked. | - | service test |
| AC5 | BR2 | Given a workday order, when it is created by Ragel, then Dimas decides step 1. Ragel cannot decide it (403). Given a `WEEKLY_REST` order, then a key step follows Dimas. | `/lembur/perintah/$id` | service test |
| AC6 | BR4 | Given an approved order, when Reffy accepts, then the status is `ACTIVE`. When she declines, then `DECLINED`. An order not accepted before its start is `EXPIRED` by the job. | `/me/permohonan/lembur/$id` | service + job test |
| AC7 | BR4, BR15 | Given an order of Reffy, when another employee accepts it, then 404. Given a `PENDING` order, when Reffy accepts, then 409. | - | service test |
| AC8 | BR3 | Given `overtime.eligible` false for the position "Direktur", then an order for such an employee gives 422 `NOT_ELIGIBLE`. | - | service test |
| AC9 | BR7 | Given an active order 18:00 to 20:00, when another order 19:30 to 21:00 is created for the same employee, then 422 `OVERLAP`. An order 20:00 to 21:00 is accepted. | - | service + DB test |
| AC10 | BR8 | Given an order 18:00 to 20:00 and punches Clock In 08:30, Clock Out 19:30, then the proposed minutes are 90. With Clock Out 20:45, then 120. With no punch, then 0. | `/lembur/verifikasi` | job test (fake reader) |
| AC11 | BR8 | Given proposed minutes 90, when Sinta verifies 100, then 422. When she verifies 60 with a reason, then the verified minutes are 60 with day type and compensation stored. | `/lembur/verifikasi/$id` | service test |
| AC12 | BR9 | Given Reffy clocks out at 18:45 with no order, then no overtime row exists. | - | service test |
| AC13 | BR10 | Given a Saturday with an `ACTIVE` order 10:00 to 12:00, then the port answers that window. Given the order `APPROVED` but not accepted, `CANCELLED`, or `DECLINED`, then the port answers none and attendance refuses Clock In (422). | - | service test |
| AC14 | BR11, BR12 | Given Reffy worked a roster day on a calendar OFF date, planned 09:00 to 17:00 (480 minutes), and worked 480 minutes, then the job proposes 2 units. With 300 minutes (62.5%), then 1 unit. With 200 minutes (41.7%), then 0. | `/lembur/hari-libur` | job test |
| AC15 | BR11 | Given a record for 2027-03-17 is validated, when a second candidate for the same date arrives from an order, then the unique key refuses it. | - | DB test |
| AC16 | BR13 | Given HR validates 2 units, then one `COMP_CREDIT` of 2 units exists in `leave` in the same transaction. When the port fails, the record stays proposed. | - | service test (fake port) |
| AC17 | BR13 | Given HR validates the own record, then 403. Admin may. | - | service test |
| AC18 | BR14 | Given an `ACTIVE` order whose window has not started, when Ragel cancels it, then `CANCELLED` and the port answers none. After the start, 409. | - | service test |
| AC19 | BR15 | Given Ragel with Reffy as a direct report and Dimas as a direct report of Reffy, then Ragel lists the orders of Reffy and of Dimas, but may create an order only for Reffy (an order for Dimas gives 403). A person outside the tree gives 404. An account of company Y reading a company X order answers 404. | `/lembur/perintah` | service test |
| AC20 | BR17 | Given an order is approved, then Reffy gets one notification. When the window ends, HR holders get one notification for the realization. | - | service test |

401 and 403 rows follow the endpoint list at design time. A 429 case is a QA black-box case.

QA scope: black box AC1 to AC20 plus endpoint rows; white box BR1 to BR17; every abuse case. The module touches time evidence for payroll, permissions, and a balance write: `QA report: n/a` is not allowed.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Overtime without order | An employee clocks out late, or an Atasan back-dates an order after the work | No overtime row; an order for a past date gives 422 | BR1, BR9 | AC12 | planned |
| AB2 | Self-approval | The Atasan approves their own order, or HR verifies their own overtime | 403 | BR2, BR13 | AC5, AC17 | planned |
| AB3 | Inflated verification | HR verifies more than the proposal or the window | 422 | BR8 | AC11 | planned |
| AB4 | Weekly cap evasion | Many small orders in the same week, or parallel creates | The sum check and a per-employee lock refuse the extra order | BR5 | AC2 | planned |
| AB5 | Double credit | The same holiday work is credited twice (roster and order, or a replay) | One credit per employee and date | BR11 | AC15 | planned |
| AB6 | Forged acceptance | An Atasan accepts for the employee, or another employee accepts | 404 or 403; only the employee accepts | BR4, BR15 | AC7 | planned |
| AB7 | Cross-scope read | An actor outside the company access list or not the Atasan reads an order | 404 | BR15; S09 | AC19 | planned |
| AB8 | Tampered body | The client sends `day_type`, `verified_minutes`, `status`, or `credit_units` | 422; the server derives them | S10 | validator test | planned |
| AB9 | Approval race | Two approvers decide at the same time, or accept and cancel race | One winner; 409 for the other | D12–D14 | concurrency test | planned |
| AB10 | Port abuse | A caller reads `OvertimeOrderReader` for any employee | The port is internal; the route has no such path | BR10 | route parity test | planned |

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
| C7 | UX flow and list mode | Partial | screens go to `ui.md`; list mode ASSUMPTION A12 of `permohonan` |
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
- ASSUMPTION A12: all new lists are paged (see `permohonan`).

## Ready

Ready: 2026-12-24, user (through the orchestrator) — the Definition of Ready holds (`feature-discovery` step 7). The remaining ASSUMPTION rows are accepted as written.

SA hand-off note: this module has screens (order form, employee acceptance, verification list, holiday work list), so `SA` still writes the `ui.md` requirements before `ARC` starts. Open items for `ARC`: O1 to O6 below. Confirm the Pasal 27 reading (A6) with HR or Legal before production.

### Session 2026-12-24, design batch 1

- Q1 (list loading mode) → A: backoffice lists are paged (page, take 25, URL state). The employee mobile list is infinite scroll, no virtualization, max 100 rows. (user, option 1)
- Q4 (entry) → A: a fifth bottom-nav item "Permohonan" with the tab "Lembur" at `/me/permohonan/lembur`. (user, option 1)
- Design choices of `ARC` and `SA` (for the DESIGN review): the order approver decides in `/lembur/perintah/$id` and the tab "Menunggu Saya", not in the `permohonan` queue (Q2 covers `permohonan` only; recommendation: keep it so); the order has its own step table `overtime_order_steps` (second consumer of the shape); the design adds the Settings parameter `overtime.realization.delay_minutes` (first value 120 [Guessing]); a holiday work record refused by HR keeps its row and blocks a second candidate for the date. See [flow.md](flow.md).

## Open items (deltas to other modules; written in the design)

The design writes the deltas to `settings`, `attendance`, and `schedule` in their folders as `delta-time-off.md`. Rows O1 to O6 below are answered in [flow.md](flow.md) §2 to §9.

## Open items (original list from discovery)

| ID | Item | Owner of the change |
|---|---|---|
| O1 | `attendance` delta: a reader of effective punches (in, out, minutes) per employee and date for the realization and for holiday work; the clock-in rule for an `ACTIVE` order already exists (ports.go). | `ARC` |
| O2 | `leave` delta: the port `CompCreditor` (this module is its caller). | `ARC` |
| O3 | `settings` delta: processes `overtime.order` and `overtime.order_rest_day`, category "Lembur", the catalog bounds (max 240 and 1,080). The catalog must support an upper bound that a version cannot exceed; Settings has limits per parameter (README "Katalog") [Likely]. | `ARC` |
| O4 | PRD row 113 says "store holiday work"; the rule covers every employee whose roster day is a calendar OFF date. Confirm the wording at the records step. | `ARC` records task |
| O6 | The subordinate-tree read (user Q12) is the same reader as `permohonan` O8: recursive CTE with a depth limit or a closure table. | `ARC` design |
| O5 | Payroll rows (#57, #59) read verified minutes with the day type and compensation kind. A reader port belongs to the payroll design. | payroll design |

## Open questions

- Confirm the legal reading of Pasal 27 (ASSUMPTION A6) with HR or Legal before production.
