# Permohonan

Status: ready (discovery passed the Ready stop on 2026-12-24). Design written 2026-12-24: [ui.md](ui.md), [api.md](api.md), [data.md](data.md), [flow.md](flow.md). Plan approved 2026-12-25: [plan](../../plans/2026-12-24-time-off.md). Status: every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)); each BR and AC row names its test in the plan coverage table.
Owner modules (target): backend `apps/api/internal/modules/permohonan/`, contract `packages/contract/openapi/paths/permohonan.yaml`, form schemas `packages/shared/src/permohonan/`, frontend `apps/web/src/features/permohonan/`
Base path (target): `/api/app/permohonan`. The self-service routes of an employee live in this module under `/api/app/permohonan/me/` (same exception as attendance A13, rule S01).
Plans: [2026-12-24-time-off](../../plans/2026-12-24-time-off.md) (`implemented`).
Branch: `feature/time-off` (from `staging`). Tier: Full. Design scope: `product` (three modules designed together: `permohonan`, `leave`, `overtime`).

Sibling discovery files: [`leave`](../leave/README.md) (balance ledger), [`overtime`](../overtime/README.md) (orders, verified overtime, holiday work). The module split is a user decision (Q1, Q2 of session 2026-12-24).

## Purpose

Permohonan is the one place where an employee asks for something that changes how a day is judged or scheduled: time off (cuti, izin, sakit, tugas luar), a one-day change of the work day, and the attendance requests of the `attendance` module (forgot Clock In or Clock Out, late or early-leave reason, out-of-zone review). Every request runs through one approval flow from Settings. Permohonan owns the request, its attachments, its status, and its decisions. It owns no balance and no schedule. It calls the module that owns the effect.

## Problem and impact

- **Problem.** HRIS has no request flow. `attendance` already declares four ports for it (`apps/api/internal/platform/attendanceports/ports.go`) and wires no-op defaults. `schedule` sends a one-day change of hours to "the future module `permohonan`" (schedule UX-Q7). A day off or sick day today has no record, so the attendance status of that day is wrong. A leave balance cannot exist without a request that consumes it.
- **Who has it.** The employee (needs one place to ask, with a clear status). The Atasan (needs a short queue of the direct reports). HR (needs a record, a way to act for an employee, and one rule set for every kind). Attendance, schedule, and leave (need an approved fact to read).
- **Outcome.** An employee sends one request on a phone, sees its status, and gets a decision. The right Atasan decides, then HR when the workflow says so. An approved request changes exactly one thing in the owner module, in the same transaction as the approval.
- **Success signal.** (1) No approved request exists without its effect, and no effect exists without an approved request. (2) A leave balance never goes below zero, also under 20 parallel requests. (3) Nobody approves their own request. (4) No business number is in code: every limit and every approver comes from Settings.
- **Non-goals.**
  - The leave balance, grant, expiry, and adjustment upload (`leave`).
  - Overtime orders, verified overtime, and holiday work (`overtime`). An order starts from the Atasan, not from the employee.
  - A module `travel`, travel letters, and travel costs (user answer Q2). A business trip is the leave type "tugas luar" plus an attendance location exception that HR sets (legacy decision HR-10).
  - Hourly leave (user answer Q7). Late arrival and early leave are attendance request kinds, not leave.
  - Payroll effect of any request (no deduction, no fine; legacy §7.6, attendance non-goal).
  - Leave encashment (uang cuti) and long leave (istirahat panjang, PP 35/2021 Pasal 35; no module needs it now).
  - A request on behalf by an Atasan. Only HR may act for an employee (BR11).
  - A new approval engine. The request uses `platform/approval` and the Settings workflow; the only change is a new approver kind (BR3).
- **Affected modules and data.** `settings` (workflow approver kind `ATASAN`, processes, parameters, a category), `platform/approval`, `leave` (balance port), `attendance` (applier port, request reader), `schedule` (day-exception port, time-off reader), `employee` and `organization` (Atasan = `manager_id` of the assignment), `notification`, `activity-log`, `storage` (attachments), `jobs` (River: expiry), `calendar`. New data: requests, request steps, attachments, decisions.

## Codebase findings

Method: CodeGraph CLI (`codegraph init` in this worktree), file reads of the module docs, and web research. Evidence is `path:line`.

### Exists (on `staging`)

- Four ports wait for Permohonan and overtime: `AttendanceRequestApplier`, `OpenRequestReader`, `RequestOpener`, and `OvertimeOrderReader`, with defaults `UnwiredApplier`, `NoOpenRequests`, `NoRequestOpener`, `NoOvertimeOrders`: `apps/api/internal/platform/attendanceports/ports.go:46`, `:62`, `:84`, `:107`. The kinds are `FORGOT_CLOCK_IN`, `FORGOT_CLOCK_OUT`, `DEVICE_OR_NETWORK_FAILURE`, `LATE_REASON`, `EARLY_LEAVE_REASON`, `OUT_OF_ZONE_REVIEW` (`ports.go:27`). `ApplyInput` carries the request id and the approver account (`ports.go:34`). The applier runs inside the approval transaction. Attendance already checks the deadline (`attendance.request.deadline_days`, attendance BR23, BR30).
- The approval platform holds the effective workflow version (`EffectiveWorkflow`), the holders of a key (`Holders`, excludes the maker), and the pure step advance. Steps have `ApproverPermission`, `EscalationPermission`, and `TimeLimitHours`: `apps/api/internal/platform/approval/approval.go:26`, `holders.go:23`, `advance.go`. **A step has no "Atasan of the requester" rule.** Calendar and privacy notice already use it (Settings workflow processes `calendar.change_approval`, `privacy_notice.publication`: `docs/modules/settings/README.md:503`).
- Atasan is a relation, not a key: `employee_assignments.manager_id`, `CHECK (manager_id IS DISTINCT FROM employee_id)`, with a manager-cycle check: `docs/modules/organization/data.md:32`, `:48`.
- Settings supports scopes (company, location, division, position, employee type, employee), versions, and sensitive-change approval: `docs/modules/settings/README.md:107`. A parameter has no scope "leave type".
- The CSV import platform (`csvimport`, `importrun`) is CSV only. XLSX is a stated non-goal: `docs/modules/import-platform/README.md:15`.
- The `schedule` design names a day exception for a FIXED or FLEXIBLE employee (UX-Q7, `UXBR8`: the exception beats the pattern and loses to a roster entry): `docs/modules/schedule/discovery-ux.md:386`. When the design was written, it was not built and had no port. This change builds it ([schedule delta](../schedule/delta-time-off.md)).
- Attendance BR23 (user decision 2026-12-23): the Atasan decides an employee request, a rejected request may be sent once more with more information, HR decides last: `docs/modules/attendance/README.md:225`. A day with approved leave is "not an anomaly" once `leave` exists (attendance A4, `:512`).
- Gender has the values `MALE` and `FEMALE` only (employee ASSUMPTION A7): `docs/modules/employee/data.md:246`. A type that only women hold (haid, melahirkan) can use it.
- No module `permohonan`, `leave`, `overtime`, or `travel` exists in `apps/api/internal/modules/`.

### Legacy input (legacy HRIS PRD and decisions)

- Legacy PRD §9.1, §9.4 (leave, permission, sick leave with documents) and §8.1, §8.2 (late and early leave). The legacy PRD text is not in the repository. The facts below come from `docs/prd/README.md` rows, the attendance README ("Legacy input"), and the analysis file `dokumen/Analisis-Fitur-dan-Flow-Keputusan-HRIS.md` (section VIII). [Likely] for section numbers.
- Legacy flow (analysis VIII): late or early leave goes employee → Supervisor → Manager → HR classification; a backdated request is allowed up to 1 working day (changeable per kind), past it needs a manager of HR; the original punch time stays. An approved leave is never edited; only unused days are cancelled.
- Legacy decisions IP2, BR3 (backdating default 1 working day, per kind), CAS-05 to CAS-07 (Atasan decides, HR corrects directly), CAS-08 to CAS-10 (appeal; replaced by one re-submit, see Removed rows #27), HR-10 (travel simplification).
- Legacy open decisions OD-009 (carry-over, expiry, half day and hour) and OD-010 (eligibility per employee type, document rules). The user answered both for this release (Q4 to Q8).

### Practice (research, 2026-12-24)

- Practice: sick pay needs a doctor's statement by law only where the contract or regulation asks for it; a doctor letter is not a general duty. UU 13/2003 Pasal 93 ayat 2 huruf a says "sakit" means sick according to a doctor. Sources: <https://pasal.id/peraturan/uu/uu-no-13-tahun-2003/pasal-93>, <https://www.hukumonline.com/klinik/a/apakah-cuti-haid-harus-dengan-surat-dokter--lt532bb6e88b46b/>. [Likely] (secondary sources).
- Practice: menstrual leave is day 1 and day 2 of the period for a worker who feels sick, with full pay, after notice to the employer. UU 13/2003 Pasal 81 ayat 1. The government and the DPR said UU 6/2023 does not change Pasal 81 and 82. Source: <https://finance.detik.com/berita-ekonomi-bisnis/d-5206224/aturan-cuti-hamil-dan-haid-dalam-omnibus-law-cipta-kerja>. [Likely]
- Practice: maternity rest is 1.5 months before and 1.5 months after birth (UU 13/2003 Pasal 82 ayat 1); a miscarriage gives 1.5 months (Pasal 82 ayat 2). [Likely]: the article text was not read in full; the Pasal 82 numbers come from secondary sources. ASSUMPTION A7.
- Practice: paid family events (Pasal 93 ayat 4, as read in secondary sources): own wedding 3 days; child's wedding, circumcision, baptism 2 days each; wife gives birth or miscarries 2 days; spouse, parent, in-law, child, or child-in-law dies 2 days; a household member dies 1 day. Sources: <https://www.hukumonline.com/klinik/a/jika-karyawan-tidak-masuk-bekerja-karena-pernikahan-kedua-anaknya-lt5996644dc4b2a>, <https://www.gadjian.com/blog/2021/11/18/hak-cuti-karyawan-uu-cipta-kerja/>. [Likely]. ASSUMPTION A7 (HR confirms before production).
- Practice: a mobile selfie flow in Talenta sends an out-of-zone punch with a reason and waits as pending for the Atasan or HR (attendance README "Practice"). The same pattern fits the attendance request kinds. [Likely]
- Practice: an approval race and an approval bypass are the main abuse cases of a workflow (CWE-841; Settings README `:99`). Each state change must be atomic. [Certain]

### Not found / gaps

- No Permohonan design, plan, or PRD discussion beyond schedule UX-Q7 and the attendance ports.
- When the design was written, no code resolved "Atasan at a date" for approval (this change adds it, see the `TestManagerOfEffectiveDate` row of the plan). `ManagerChainCycle` reads assignments on a start date (`organization/data.md:48`). The design needs a reader `ManagerOf(employee, date)`.
- Reference list "Jenis Cuti/Izin" does not exist. The Data Master list engine exists in `settings` (reference lists registered by modules). Per-item attributes are not part of that engine today ("item has code, name, active, order": `docs/product-context.md`, Daftar referensi). A list with attributes needs a design decision (open item for `ARC`).
- Value shapes of stored columns: no leave or request column exists. No dev-database query applies.
- Number of accounts that hold a future key: none exist. No count applies.

### Recommendation

Build in this order, one plan per module, contract tasks first:
1. `leave` ledger and types (no request flow yet; adjustment and grant job).
2. `permohonan` TIME_OFF with the Atasan approver kind (delta in `settings` and `platform/approval`).
3. `permohonan` ATTENDANCE kinds (wire the three attendance ports).
4. `permohonan` DAY_CHANGE (needs the schedule day-exception port).
5. `overtime` orders, verification, holiday work, compensatory credit.

## Weak points of the request

1. **[Certain]** The PRD names `leave` for three request rows (109, 111) and `permohonan` for the generic request. Two request flows would give two approval flows, two status models, and two attachment stores. User answer Q1 removed the overlap: `permohonan` owns every request flow; `leave` owns the ledger. Row 111 (late and early leave) and row 109 now belong to `permohonan`. The PRD `Module` cells of rows 109 and 111 and the row 114 module `travel` change at the records step (open item O1).
2. **[Certain]** The approval platform cannot express "the Atasan of the requester". Making each Atasan a holder of a key would let that Atasan decide for every employee in the company scope. User answer Q3 adds the approver kind `ATASAN`: a delta to `settings` and `platform/approval`.
3. **[Resolved]** "No carry-over" and "expiry 6 months after the period end" could mean different things. The user confirmed the reading (leave A5).
4. **[Resolved]** The PRD row for the adjustment upload said "XLSX or CSV" and the platform has no XLSX reader. The user chose CSV only (Q11); row 108 now says CSV.
5. **[Likely]** Per-type numbers (backdating days, day limit) must be Settings values, but Settings has no scope "leave type" and the catalog has static keys. How these values are stored is an open item for `ARC` (O2).
6. **[Likely]** "Tugas luar" is a leave type in the legacy simplification, but the employee still clocks in on a trip (selfie and GPS stay required). It must not excuse attendance. See BR14.
7. No conflict with `docs/product-context.md`. No organization boundary is added: the company access scope of ADR 0035 applies as it is (S09).

## Actors and permissions

Key names are proposals. `backend-auth` and the design fix the final names.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Employee | Create, read, cancel own request; send once more after a rejection | none (self-service under `/api/app/permohonan/me/`) | own rows | implemented |
| Atasan | Read the requests of the whole subordinate tree (direct and indirect), and the requests of steps that name them. Decide only when the current step is `ATASAN` and the step names them (the direct Atasan at submit). Overtime order items appear in the same queue through `platform/approvalinbox` | `permohonan:approve` | read: subordinate tree; decide: direct reports; both inside the company access list now (user answer Q12) | implemented |
| HR | Read every request; decide an HR step; create a request for an employee with a reason | `permohonan:read`, `permohonan:approve` (opens the queue), `permohonan:hr-step:approve` (decides an HR step), `permohonan:create:onbehalf` | company access list | implemented |
| Admin | Same as HR; decides the requests of HR | the keys of HR | company access list | implemented |
| System (River job) | Expire a pending request (BR18); escalate a step past its time limit | none | all | implemented |

A system position passes every permission check. Do not use it to show a 403 or a hidden control. A holder of `permohonan:approve` who is not the resolved approver of the current step gets 403, not 404, when the request is inside their read scope. Outside the read scope the answer is 404.

The key `permohonan:hr-step:approve` is distinct from `permohonan:approve` (to-s6-F1, to-s9-F1). A Settings step that names `permohonan:hr-step:approve` is an HR step. The key `permohonan:approve` never decides an HR step. Overtime has the same pair (`overtime:hr-step:approve`, `overtime:order:approve`).

**S01 exception list.** Permohonan names eight `/me/` routes without `RequirePerm`: `GET /me/form-options`, `POST /me/requests/preview`, `POST /me/requests`, `GET /me/requests`, `GET /me/requests/{id}`, `POST /me/requests/{id}/cancel`, `POST /me/requests/{id}/cancellations`, `GET /me/requests/{id}/attachments/{aid}`. The BSEC001 list names each one explicitly. No wildcard exists (to-s6-F7).

## Scope

In scope:
- Request kinds `TIME_OFF`, `DAY_CHANGE`, `ATTENDANCE` (with the six attendance sub-kinds), and the cancellation of an approved future request.
- One approval flow per kind from Settings, with the approver kinds `ATASAN` and permission key.
- Attachments (sick leave and others), the employee list of own requests, the Atasan queue, the HR list.
- Notifications on submit, decision, and escalation.
- The ports: leave balance, time-off reader, day-change applier, and the three attendance ports.

Out of scope: see Non-goals.

## Business rules

Sources: `user` = answer of session 2026-12-24 (rounds 1 to 3); `law` = Indonesian regulation (see Practice); `legacy` = legacy HRIS PRD or decision; `A<n>` = ASSUMPTION row below.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A request has one kind: `TIME_OFF` (cuti, izin, sakit, tugas luar, with a leave type from `leave`), `DAY_CHANGE` (one date: a day off, or custom start and end for a FIXED or FLEXIBLE employee), or `ATTENDANCE` (a sub-kind of the attendance enum). A fourth kind, `CANCELLATION`, exists only for a request that cancels days of an approved request (`cancels_request_id` is set; BR17 gives the flow). The kind list is code; each kind has its own applier. | user Q1; schedule UX-Q7; attendance ports | service | implemented |
| BR2 | Each kind runs one Settings workflow process (`permohonan.time_off`, `permohonan.day_change`, `permohonan.attendance`). A request follows the version effective on its submit date for the company of the employee, else the all-companies version. A later version never changes a request in flight. | user Q3; Settings BR22 | service | implemented |
| BR3 | A workflow step has an approver kind: `ATASAN` or a permission key. `ATASAN` resolves to `manager_id` of the requester's assignment on the submit date. The resolved employee is stored on the step and decides it, also when the Atasan changes later. Default steps (the seed of Settings, [`settings/delta-time-off.md`](../settings/delta-time-off.md) §4): `permohonan.time_off`: step 1 `ATASAN`, step 2 the HR step with the key `permohonan:hr-step:approve`. `permohonan.day_change` and `permohonan.attendance`: step 1 `ATASAN` only, so an Atasan approval completes them. The system adds the HR fallback step (same key) only when no step is left (BR4). The seeds are first versions of Settings data, not code. The key `permohonan:approve` only opens the queue (read the queue, decide a step that names the viewer). It never makes the holder a decider of an HR step. | user Q3; user decision (5) 2026-12-24; to-s6-F1, to-s9-F1 | `platform/approval` + settings | implemented |
| BR4 | An `ATASAN` step with no Atasan on the submit date is `SKIPPED`. A `SKIPPED` step keeps the Atasan that the service found (the requester or the creator, BR5) in `resolved_approver_employee_id`; the column is null only when no Atasan exists. When no step is left, the request goes to the HR queue: the system adds one HR step (key `permohonan:hr-step:approve`) as the current step. The submit never answers `NO_APPROVER` and never approves a request by itself. The rule is the same for `overtime` and for a resubmit (BR9). | user decision (5) 2026-12-24 | service | implemented |
| BR5 | The decider is never the requester, and never the account that created the request on behalf. This holds for an `ATASAN` step and for a key step: the holder list excludes them, and an `ATASAN` step whose stored Atasan is the requester or the creator is `SKIPPED` at submit (flow.md, Approver resolution), so the request goes on to the next step or to the HR fallback step. | Settings BR15; legacy §17 | service | implemented |
| BR6 | A decision is one conditional update of the current `WAITING` step (the `step_order` matches) of a `PENDING` request. Two parallel decisions give one winner. After the header lock the loser meets one of two states: the request is no longer `PENDING`, and the answer is 409 `CONFLICT`; or the request is still `PENDING` and the winner made the next step current, and the answer is 409 `STALE_STEP` (the command names a step that is no longer the current one). A later command for an old step gets `STALE_STEP` in the same way. | CWE-841; Settings BR17; D12–D14 | service + DB | implemented |
| BR7 | Status values: `PENDING`, `APPROVED`, `REJECTED`, `CANCELLED`, `EXPIRED`. Transitions: `PENDING` → `APPROVED`, `REJECTED`, `CANCELLED` (by the requester only), `EXPIRED` (job). No other transition. A decided request never changes. | user Q8; legacy §9 | service + CHECK | implemented |
| BR8 | The approval transaction calls the applier of the kind. When the applier fails, the approval rolls back and the request stays `PENDING`. An approved request always has its effect. | attendance AC30; ports.go:46 | service (one tx) | implemented |
| BR9 | After a rejection the employee may send one new request that links to the first (`previous_request_id`) with more information. The parent must be an own request with status `REJECTED`, must have no `previous_request_id` itself, and must have the same kind, type, and attendance sub-kind as the new request (else 422 `RESUBMIT_INVALID`). The new request drops the `ATASAN` steps and goes to the key steps only. When no key step is left, it goes to the HR step of BR4. The service first looks the parent up inside the requester's own rows: a parent of another employee and an unknown id give the same `RESUBMIT_INVALID`. Only for an own parent that already has a parent (the chain R1 → R2 → R3) the answer is 422 `RESUBMIT_LIMIT`; any other parent problem gives `RESUBMIT_INVALID` (api.md create row). | attendance BR23; Removed rows #27; to-s6-F3, to-s7-F3 | service | implemented |
| BR10 | An `ATTENDANCE` request names a work date and an attendance sub-kind. Only one open request exists per employee, work date, and sub-kind (422 `DUPLICATE_REQUEST`). Attendance checks its own deadline (`attendance.request.deadline_days`, 7) and returns the error `DEADLINE_PASSED`. | attendance BR23, BR30, ports.go:55 | service | implemented |
| BR11 | The employee creates a request only for themselves. HR (`permohonan:create:onbehalf`) may create one for an employee with a reason of 10 to 1,000 characters. A request past the backdating limit (BR12) can be created only by HR on behalf. HR cannot create or decide a request for their own account. The HR form reads its options and its preview by `employee_id` (`GET /form-options`, `POST /requests/preview`), with `permohonan:create:onbehalf` and the company access list. An employee outside the list answers 404 (to-s6-F11, to-s8-F1). | user Q6; attendance BR22 | service | implemented |
| BR12 | A `TIME_OFF` request may start in the past by at most the type's limit in work days (Settings, first values: 1 work day; annual leave 0; sick 3). Counting uses the employee's planned work days. | user Q6; legacy decision BR3 | service | implemented |
| BR13 | A sick request that makes the consecutive sick days reach the Settings number (`permohonan.attachment.from_day`, first value 3, a per leave type value, one key in every doc) needs an attachment. User decision Q1 (2026-12-25): sick leave with no doctor's note is at most 2 days, so the first value is 3 and the third consecutive sick work day needs the file. Consecutive means the requested days plus the approved sick days that touch them on **both** sides: those that end on the day before the start and those that start on the day after the end. A day that is not a work day does not break the chain. Example: an approved Friday and a requested Monday are 2 days and need no file; an approved Thursday and Friday and a requested Monday are 3 days and need a file. The read of the approved days goes on in ranges, on each side that is still open, until the chain reaches the number or a work day has no approved claim (tobp2-r1 s47-F2: an employee who works on Monday only has 10 Mondays in a row at 63 days apart). The check runs again at each approval, under a per-employee lock, because a neighbouring sick day can be approved while this request waits (to-s6-F13, to2-s3-F2). So if day 1 and day 2 are approved first, the approval of day 3 sees the chain of 3 and needs a file. Attachments are JPG, PNG, or PDF up to 5 MiB, private in S3, up to 3 files per request (the count is a code invariant against abuse). | user Q6; law Pasal 93 (2)(a) | service + storage | implemented |
| BR14 | A `TIME_OFF` day with a type that has `excuses_attendance` true is not an attendance anomaly (attendance A4 ends). The type "tugas luar" has it false: the employee still clocks in with selfie and GPS, and HR sets the location exception in `attendance` separately. | user Q2; legacy HR-10 | reader port | implemented |
| BR15 | Two `PENDING` or `APPROVED` `TIME_OFF` requests of one employee never cover the same date, except one morning half day and one afternoon half day. The same holds between `TIME_OFF` and `DAY_CHANGE` on one date. | D03; ASSUMPTION A9 | DB exclusion + service | implemented |
| BR16 | A `TIME_OFF` request whose type deducts the `ANNUAL` or `COMPENSATORY` balance needs its balance first: the service asks `leave` to hold the units at submit. A refusal gives 422 `INSUFFICIENT_BALANCE`. A type that deducts no balance (sakit, izin, tugas luar, tanpa upah) makes no hold and reads no balance. The hold is released on reject, cancel, or expiry, and becomes use on approval. | user Q8; to-s6-F5 | port to `leave` | implemented |
| BR17 | The employee may cancel a `PENDING` request at once. A cancel of an approved request is a new request of kind cancellation that names future days (local date after today). It stores the selected claims, follows the same workflow, and re-checks at approval that **every** named claim is still active and in the future. The whole choice must pass: if one claim is already released or already passed, the approval answers 409 and nothing changes. When all pass, the approval releases them in one transaction. A past day is corrected only by HR through `leave` with a reason. | user Q8; legacy analysis VIII; to-s7-F1, to-s7-F2 | service | implemented |
| BR18 | A `PENDING` `TIME_OFF` or `DAY_CHANGE` request becomes `EXPIRED` by a job. A request submitted on or before its first date expires at the end of that date. A back-dated request (submitted after its first date) is decided by the dates only, whoever creates it: the employee's own request inside the backdate limit of BR12 (for example sick leave two days back, AC12), or an HR request on behalf that goes beyond the limit (BR11). It expires at the submit date plus `permohonan.expire_after_days` (a Settings value, first value 7), a review window, so HR approvers are not forced to decide on the same day. The job never expires `ATTENDANCE` or `CANCELLATION` requests. Its hold is released, its `WAITING` steps close, and the requester gets a notification. The first value is a Settings default that HR must confirm before go-live. The review window does not cover a request that is not back-dated (user decision 2026-12-24, option 1, see Clarifications). | user decision 2026-12-24 (BR18 window scope); ASSUMPTION A10; to-s6-F4, to-s7-F9, to2-s3-F8 | River job | implemented |
| BR19 | A `DAY_CHANGE` request names a date that is today or later. A day off writes the schedule day exception "Libur". Custom hours write start and end in the zone of the work location. Only a FIXED or FLEXIBLE employee may send it; a SHIFT employee changes the roster instead. The roster entry wins over the exception. | schedule UX-Q7, UXBR8 | service + port | implemented |
| BR20 | An Atasan reads the requests of the whole subordinate tree: the direct reports and every indirect report below them (the chain of `manager_id` on the read date). An Atasan decides only a step that resolves to them as the direct Atasan (BR3), never a request of an indirect report. HR with `permohonan:read` reads every request inside the company access list. A request outside the read scope answers 404. The recursive read walks the tree to the leaf with a cycle guard. It has no depth limit of any kind, not even a safety cap (user decision Q12; O8, to-s9-F12, to3-s2-F6). A chain of 101 levels is read in full (AC26). A holder of `permohonan:hr-step:approve` alone reads a request, its detail, and its attachment only when the HR step of that request waits for them inside the company access list (404 otherwise), and has no `Tim Saya` tab: the server refuses `tab=team` with 403 and returns `team_count` as `null` (AC37). After the Atasan of an employee changes, the Atasan stored on a waiting step still decides it. An approver reads the request of a step that names them, even when the employee left their tree. Every decision and read also checks the company access list now, not only at submit (to-s6-F6, to-s9-F5). The approver is checked on `resolved_approver_employee_id` of the step, not on the tree of the decision date. | user Q12 (option 2); S05; ADR 0035 | service | implemented |
| BR21 | A step past its time limit notifies its escalation key holders (Settings BR23). A new notification goes to the approver on submit and to the requester on each decision. The delivery is implemented. The texts are code defaults: the clause that the texts are Settings templates is deferred by the approved decision of the plan (QA WB21; the same for overtime). | Settings BR23; ASSUMPTION A11 | job + notify | implemented |
| BR22 | Every mutating handler writes the activity log in the same transaction (S02). A request detail shows the decision trail: who, when, and the optional note. An attachment URL issued to a reader who is not the owner writes one activity line (who, request, attachment). The own read is not audited (to-s6-F12, to-s8-F9). | AGENTS.md; S02 | service | implemented |
| BR23 | The code holds no business value. Settings category "Permohonan" holds `permohonan.attachment.from_day`, `permohonan.expire_after_days`, and the per-type backdating limit (scope level `leave_type`, resolved in O2). The workflow seeds are Settings data. Guessed first values (72 h and 24 h step limits, 120 min realization delay, adjustment import cap 2,000, expire window 7 days) are Settings defaults that HR must confirm before go-live (user decision (7) 2026-12-24). | user "no hardcode"; Q6; user decision (7) | catalog + archtest | implemented |
| BR24 | A decision, a cancel, and an expire each take the header row lock of a `PENDING` request first (`SELECT ... FOR UPDATE` or a conditional update on the header). Then the step update runs. The balance effect per transition is fixed: submit holds, approval converts the hold to use, reject, cancel, and expire release the hold. A cancel or expire also closes every `WAITING` step. | to-s7-F6, to-s7-F11 | service + DB | implemented |
| BR25 | A decision, a cancel, and a cancellation take an `idempotency_key` stored in `permohonan_commands` with a `request_hash` that covers the scope, the target request id, and the body. The route checks access, then looks up the command **before** the header lock. A replay returns the stored result with 200, also after the request left `PENDING`. The same key with another body, or on another target, answers 409 `IDEMPOTENCY_CONFLICT`. A decision also carries `step_order`: after the header lock it must equal the current step, else 409 `STALE_STEP`, and the next step never takes an old decision (to2-s3-F4). | S11; to-s7-F7 | service + DB | implemented |

## Acceptance criteria

Fixture: company X; employee Reffy (FIXED pattern, Monday to Friday, no holiday in the examples); Atasan Ragel (`manager_id` of Reffy); HR holder Sinta; balance of Reffy 24 units (12 days).

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR16 | Given Reffy with 24 units, when she sends `TIME_OFF` annual leave for 3 work days, then the request is `PENDING`, 6 units are held, and the available balance is 18. | `/me/permohonan/baru` | service test |
| AC2 | BR3 | Given the process `permohonan.time_off` has step 1 `ATASAN` and step 2 the HR key, when Reffy submits, then Ragel gets one notification and Sinta gets none. After Ragel approves, Sinta gets one. | `/permohonan` | service test |
| AC3 | BR3, BR5 | Given step 1 `ATASAN`, when Sinta (not the Atasan of Reffy) tries to decide step 1, then 403 and the step stays `WAITING`. | `/permohonan/persetujuan/$id` | service test |
| AC4 | BR4 | Given Reffy has no Atasan on the submit date and the process has an HR step 2, when she submits, then step 1 is `SKIPPED` and Sinta decides. Given a process with only the `ATASAN` step, then the system adds the HR step, the request is `PENDING`, and Sinta decides. No `NO_APPROVER` error exists and nothing is approved by itself. | `/me/permohonan/baru` | service test |
| AC5 | BR5 | Given Ragel's own request, when Ragel approves it, then 403. Given HR creates a request on behalf of Reffy, when the same HR account decides it, then 403. | `/permohonan/persetujuan/$id` | service test |
| AC6 | BR6 | Given a `PENDING` request with a current step that two authorised approvers can decide (two holders of the HR key, Sinta and Tomi), when Sinta sends approve and Tomi sends reject at the same time, then exactly one succeeds and the other gets 409. The decision row stores the `step_order`. | `/permohonan/persetujuan/$id` | concurrency test |
| AC7 | BR7, BR8 | Given an approved decision, when the applier answers an error, then the decision transaction rolls back: the request stays `PENDING`, the step of the failed decision stays `WAITING` and stores no decision, and no ledger `USE` entry exists. An earlier approval in its own transaction (for example the Atasan step) stays `APPROVED`. | - | service test (fake applier); `TestApprovalFailureKeepsStepAndLedgerClean_BB7` (real ledger: steps `ATASAN:APPROVED`, `KEY:WAITING`, no `USE`) |
| AC8 | BR9 | Given a rejected request R1 of the process with step 1 `ATASAN` and step 2 the HR step, when Reffy sends R2 with `previous_request_id = R1`, then R2 drops the `ATASAN` step and waits for the HR step. Given a process with only an `ATASAN` step (the default `permohonan.attendance` and `permohonan.day_change`), then R2 goes to the HR step of BR4. When R2 is rejected and Reffy sends R3 linked to R2, then 422 `RESUBMIT_LIMIT`. A parent of another employee, a parent that is not `REJECTED`, or a parent of another kind gives 422 `RESUBMIT_INVALID`. A parent of another employee that is itself a resubmit gives the same `RESUBMIT_INVALID` as an unknown id (the lookup uses the requester's own rows first), never `RESUBMIT_LIMIT`. | `/me/permohonan/$id` | service test |
| AC9 | BR10 | Given an open `FORGOT_CLOCK_OUT` request for 2027-01-05, when Reffy sends another `FORGOT_CLOCK_OUT` for the same date, then 422 `DUPLICATE_REQUEST`. A `FORGOT_CLOCK_IN` for the same date is accepted. | `/me/permohonan/baru` | service test |
| AC10 | BR10 | Given the deadline 7 days and a work date 2027-01-05, when the request is sent on 2027-01-12, then 201. On 2027-01-13 then 422 `DEADLINE_PASSED` and HR may still correct in `attendance`. | `/me/permohonan/baru` | service test |
| AC11 | BR11 | Given a request past the backdating limit, when Reffy sends it herself, then 422 `BACKDATE_LIMIT`. When Sinta creates it on behalf with a 12-character reason, then 201. With a 5-character reason, then 422. | `/me/permohonan/baru` | service test |
| AC12 | BR12 | Given today is Wednesday 2027-01-13 and the sick limit is 3 work days, when Reffy sends sick leave for Monday 2027-01-11 (2 work days back), then 201. For Thursday 2027-01-07 (4 work days back), then 422 `BACKDATE_LIMIT`. For annual leave dated yesterday, then 422 (limit 0). | `/me/permohonan/baru` | service test |
| AC13 | BR13 | Given the attachment threshold 3, when Reffy sends sick leave for 1 day with no file, then 201. For 2 consecutive days with no file, then 201. For 3 consecutive days with no file, then 422 `ATTACHMENT_REQUIRED`. For 1 day that follows 2 approved sick days, then 422. Given an approved Friday, when Reffy sends sick leave for the next Monday with no file, then 201 (2 days; the weekend does not break the chain but does not add a day). Given an approved Thursday and Friday, then the Monday request needs a file. With a 6 MiB file, then 413; with an `.exe`, then 422. | `/me/permohonan/baru` | service test |
| AC14 | BR14 | Given an approved leave type with `excuses_attendance` true on 2027-01-12, then the reader answers that date as time off. Given "tugas luar", then the reader answers no excuse and attendance still expects punches. | - | service test (reader) |
| AC15 | BR15 | Given an approved annual leave on 2027-02-01, when Reffy sends sick leave that covers 2027-02-01, then 422 `OVERLAP`. A morning half day and an afternoon half day on one date are both accepted. Two morning half days: 422. | `/me/permohonan/baru` | service + DB test |
| AC16 | BR16 | Given 2 available units, when two requests of 1 day each for different dates run in parallel, then one is 201 and one is 422 `INSUFFICIENT_BALANCE`; the balance is never negative. | - | concurrency test |
| AC17 | BR17 | Given an approved leave 2027-02-01 to 2027-02-05 and today 2027-02-03, when Reffy cancels 2027-02-04 and 2027-02-05, then a cancellation request runs the same workflow. When it is approved, 4 units return. A cancel that names 2027-02-02 gives 422 `DAY_PASSED`. | `/me/permohonan/$id` | service test |
| AC18 | BR18 | Given a `PENDING` request for 2027-02-01 submitted on 2027-01-20 and the job runs on 2027-02-02, then the status is `EXPIRED`, the hold is released, `WAITING` steps are closed, and the requester has one notification. Given a request submitted on 2027-01-31 for 2027-02-01 (one day ahead), then the job leaves it `PENDING` through 2027-02-01 and expires it on 2027-02-02, whatever `permohonan.expire_after_days` says. Given Reffy's own sick request submitted on 2027-01-13 for 2027-01-11 (AC12, inside the limit, no HR on behalf) with `permohonan.expire_after_days` 7, then the job on 2027-01-14 leaves it `PENDING` and the job on 2027-01-21 expires it (the same dates rule as the HR case). Given a back-dated request submitted on 2027-02-03 for 2027-02-01 (by HR on behalf) with `permohonan.expire_after_days` 7, then the job on 2027-02-04 leaves it `PENDING` and the job on 2027-02-11 expires it. Given a `PENDING` `ATTENDANCE` request for a date long past, then the job leaves it alone. | - | job test (fixed clock) |
| AC19 | BR19 | Given Reffy (FIXED) sends `DAY_CHANGE` "Libur" for 2027-03-10, when it is approved, then the schedule reader answers `DAY_OFF` for that date. Given a SHIFT employee, then 422 `PATTERN_NOT_ALLOWED`. Given a date in the past, then 422. | `/me/permohonan/baru` | service test (fake port) |
| AC20 | BR20 | Given Ragel with Reffy as a direct report and Dimas as a direct report of Reffy (an indirect report of Ragel), when Ragel opens the tab `Tim Saya`, then the requests of Reffy and of Dimas both show, and the detail of Dimas answers 200 read only. A decision of Ragel on the request of Dimas answers 403. A person outside the tree (Tara) does not show, and her request id answers 404. A request id of company Y read by an account with company X only answers 404. After the Atasan of Reffy changes from Ragel to Rina, Ragel still decides a step that names Ragel, and Rina does not. Reffy has left the tree of Ragel, but the step still names Ragel and Ragel still holds the company access: the detail answers 200 (read through the step). After the company access of Ragel is revoked, the same detail answers 404. | `/permohonan/persetujuan` | service test |
| AC27 | BR16 | Given the type sakit (no deduction), when Reffy sends it with a balance of 0, then 201 and no hold exists. Given annual leave, then the hold of AC1 applies. Given sick leave, then approval and an approved cancellation make zero ledger calls. Given annual leave, then approval makes one `Use` and the cancellation one `Reverse`. | `/me/permohonan/baru` | service test |
| AC28 | BR17, BR24 | Given a cancellation request that names 2027-02-04 and 2027-02-05, when HR approves it after the claim of 2027-02-04 was already released by another path, then 409 and nothing changes. Given both claims active, then both release and 4 units return in one transaction. Given one chosen date already passed and one still future, then the whole approval answers 409, and the balance and both claims stay as they were. The cancellation header is locked before the target header and the claims. | `/me/permohonan/$id` | service test |
| AC29 | BR25 | Given a decision with key K, when the same key arrives again with the same body, then the stored result returns. With another body, then 409 `IDEMPOTENCY_CONFLICT`. Given the final approval committed and its answer was lost, when the same key and body arrive again, then 200 with the stored result (not 409 from the closed request). Given the same key and body sent to request B after request A, then 409 `IDEMPOTENCY_CONFLICT` and B is unchanged. The same holds for a cancel. Given a decision that names `step_order` 1 after step 1 is approved and step 2 is current, then 409 `STALE_STEP` and step 2 stays `WAITING`. The server reads `step_order` only as that precondition, and takes the step and the approver from the database. Given two identical final decisions (same key, same body) sent at the same time, then both answer 200 with the same result, one effect exists (one applier call), and neither answers 409. | - | service + concurrency test |
| AC30 | BR13 | Given Reffy sends sick leave for day 3 with a file while earlier sick requests for day 1 and day 2 wait, when the earlier requests are approved before the later one, then the later request still has its file and passes the re-check. Given the later request had no file (threshold 3 met only after the approval of day 1 and day 2), then the approval answers 422 `ATTACHMENT_REQUIRED` and the request stays `PENDING`. Given the reverse order (day 3 and day 2 are approved first, with no file, because the chain was 1 and 2), then the approval of day 1 sees the chain of 3 on the later side and needs a file: without one, 422 and day 1 stays `PENDING`. Given three such approvals at the same time, then the per-employee lock makes one go after the other, and at most two pass without a file. Given day 1 is still `PENDING` and the threshold is not met yet, then the form for day 2 shows an optional file field (`attachment_allowed`) and Reffy can send the file with day 2; `attachment_required` is `false` and the form does not demand it until the threshold is met (form part: `/me/permohonan/baru`, element `Lampiran`; the approval part: `/permohonan/persetujuan/$id`). | `/me/permohonan/baru`, `/permohonan/persetujuan/$id` | service test (concurrency and approval), UI test (optional file field on the form) |
| AC32 | BR3, BR4 | Given the default seeds, when Reffy submits `permohonan.day_change` or `permohonan.attendance` and Ragel approves, then the request is `APPROVED` at once (one `ATASAN` step). Given Reffy has no Atasan, then the HR fallback step runs and Sinta decides. Given `permohonan.time_off`, then Ragel's approval leaves the request `PENDING` for the HR step. | `/permohonan/persetujuan/$id` | service test |
| AC33 | BR23, BR12 | Given the backdating limit of the type sick has two Settings versions (3 work days until 2027-03-01, then 2 work days), when Reffy sends sick leave 3 work days back on 2027-02-26, then 201. On 2027-03-02 the same distance gives 422 `BACKDATE_LIMIT`. | `/me/permohonan/baru` | service test |
| AC34 | BR3 | Given Dimas holds only `overtime:order:approve`, when he opens `GET /inbox`, then 200 with the overtime items for him and no permohonan item, and `waiting_count` counts only those. A holder of `permohonan:approve` only sees no overtime item. | `/permohonan/persetujuan` | service test |
| AC35 | BR5, BR3 | Given Sinta (HR) is the Atasan of Reffy and creates a request for Reffy on behalf, then step 1 is `SKIPPED` and the request goes to the HR step, where Sinta is excluded and another HR holder decides. | `/permohonan/buat` | service test |
| AC36 | BR20 | Given the merged queue holds 25 recent permohonan items and 30 older overtime items with two items of the same `submitted_at`, then page 1 (take 25) holds exactly the 25 permohonan items, page 2 holds the first 25 overtime items, and page 3 holds the remaining 5, with no item shown twice and a total of 55. Two items with the same `submitted_at` sort by source name ascending (`OVERTIME_ORDER` before `PERMOHONAN`), then by id ascending, on every page. A request with `page × take` above 1,000 (page 41, take 25) answers 422 `PAGE_TOO_DEEP`, and page 10 with take 100 answers 200. Following `next_cursor` from page 10 returns the 1,001st task with 1,001 or more tasks waiting, and the approver reaches it without deciding another task. Given the overtime source fails while the page ends at a 09:00 permohonan task, and an overtime task of 10:00 exists, then the response is partial with no `next_cursor` and `waiting_count = null` (the tab shows no number, not 25); after `Coba lagi` succeeds, the 10:00 task appears and `waiting_count` is 55 (25 permohonan and 30 overtime tasks). Given only `ListWaiting` of the overtime source fails and every `CountWaiting` succeeds (the counts would sum to 55), then the response is still partial and `waiting_count` is `null`, so the tab shows no number until the retry succeeds. | `/permohonan/persetujuan` | service test |
| AC37 | BR3, BR20 | Given Sinta holds only `permohonan:hr-step:approve` and the HR step of request R (company X, in her access list) waits for her, then she opens the queue (200), sees R, opens its detail and its attachment (200), and decides (200). `GET /inbox?tab=team` answers 403 `FORBIDDEN`, and `team_count` is `null` in her queue response. A request of company Y, or one whose HR step does not wait for her, gives 404 on detail and attachment. | `/permohonan/persetujuan` | service test |
| AC31 | BR20, BR3 | Given a request whose step names Ragel and Ragel lost access to the company of the employee, when Ragel decides, then 404. | `/permohonan/persetujuan/$id` | service test |
| AC25 | BR20, BR3 | Given a `PENDING` request of Dimas whose step 1 is `ATASAN` (resolves to Reffy), when Ragel (Atasan of Reffy, indirect Atasan of Dimas) tries to decide it, then 403 and the step stays `WAITING`. Reffy decides it. | `/permohonan/persetujuan/$id` | service test |
| AC26 | BR20 | Given a chain of manager links 15 levels deep, and another chain of 101 levels, then the list returns every level to the leaf in both; a cycle in the data (not allowed by `ManagerChainCycle`, but present in a bad import) ends the walk without a loop. | - | service test |
| AC21 | BR21 | Given a step with a 72-hour limit and no decision after 72 hours, then the escalation key holders get one notification. | - | job test |
| AC22 | BR22 | Given any create, decide, or cancel, then one activity log row exists in the same transaction. A rollback leaves none. | - | service test |
| AC23 | BR2 | Given version W1 (2 steps) is effective on submit and W2 (1 step) starts later, then the request still needs 2 steps. | - | service test |
| AC24 | BR7 | Given an `APPROVED` request, when the requester sends "cancel" on the request itself (not a cancellation request), then 409. | - | service test |

401 and 403 rows for each endpoint follow the endpoint list at design time. A 429 case is a QA black-box case (`middleware.RateLimit` is off under NODE_ENV=test).

QA scope: black box AC1 to AC37 plus the rows of the endpoint list; white box BR1 to BR25; every abuse case. The module touches balances (through `leave`), scoped data, uploads, and permissions, so `QA report: n/a` is not allowed.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Self-approval | The requester, or the HR who created it on behalf, approves | 403; the step stays waiting | BR5 | AC5 | implemented |
| AB2 | Approval race | Two deciders act in parallel | One decision; the other gets 409 | BR6 | AC6 | implemented |
| AB3 | Overdraw race | 20 parallel requests for the last leave day | One success; others 422; balance never negative | BR16 | AC16 | implemented |
| AB4 | Double submit | The same create request sent twice (same idempotency key) | One request; the second returns the same record | S11 | idempotency test | implemented |
| AB5 | Cross-scope read | An Atasan reads a request of an employee outside the subordinate tree **and not named on a step of the request**, or an account of company X reads company Y. An Atasan who is named on a step but whose employee left the tree still reads (200) while the company access holds, and gets 404 once it is revoked (BR20, AC20, AC31). An Atasan reads an indirect report: detail 200 read only, decision 403 | 404 outside the tree or company; 403 on an indirect decision | BR20; S09 | AC20 | implemented |
| AB6 | Wrong approver | A holder of `permohonan:approve` decides a step that names another Atasan, or an HR step without `permohonan:hr-step:approve` | 403 | BR3 | AC3, AC25 | implemented |
| AB7 | Tampered body | The client sends `status`, `units`, `approver_id`, or a leave type attribute in the body | 422; the server computes units and approvers | S10 | validator test | implemented |
| AB8 | Upload abuse | A 6 MiB file, a wrong MIME type, a wrong magic byte, a path in the name, a 4th file | 413 or 422; nothing is stored | BR13 | AC13 | implemented |
| AB9 | Backdate bypass | The employee sends a past date to avoid the limit | 422; only HR on behalf, with a reason | BR11, BR12 | AC11, AC12 | implemented |
| AB10 | Resubmit loop | The employee re-sends after every rejection | The second re-submit gets 422 | BR9 | AC8 | implemented |
| AB11 | Attachment IDOR | Another employee opens the file of a request | 404; presigned URL only for an allowed reader | BR20; S05 | file test | implemented |
| AB12 | Applier bypass | A caller marks a request approved without the applier | No such route; the approval runs the applier in one transaction | BR8 | AC7 | implemented |
| AB13 | Act-as decision | A session in act-as decides a request | Refused as in Settings BR37 | act-as BR7 | service test | implemented |
| AB14 | Replay with another body | The same idempotency key sent with another body on a decision or cancel | 409 `IDEMPOTENCY_CONFLICT`; nothing changes | BR25 | AC29 | implemented |
| AB15 | Sick letter peek | An HR or Atasan opens an attachment of another person | One activity line per issued URL | BR22 | file test | implemented |
| AB16 | Forged resubmit | The employee links a parent of another person, a non-rejected parent, or a parent of another kind | 422 `RESUBMIT_INVALID` | BR9 | AC8 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | A request is never deleted. Cancel and expire are statuses. Attachments are deleted with the attendance-style retention job only when a later design adds one (open item O4). | A decided request is evidence (S13). |
| D12–D14 | A decision, a hold, and a cancel are conditional updates; an exclusion constraint guards overlap. | No check-then-act race. |
| S13 | A posted decision is never edited. A correction is a new request or a ledger entry. | Audit. |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | user Q1 to Q3; this file |
| C2 | Actors, permissions, scope | Clear | user Q12 (read tree, decide direct); key names are proposals |
| C3 | Scope and non-goals | Clear | user Q1, Q2, Q7 |
| C4 | Rules and examples | Clear | BR1 to BR23, AC1 to AC26 |
| C5 | Data, lifecycle, delete strategy | Partial | no deletes (D11); attachment retention open item O4 |
| C6 | States and transitions | Clear | BR7, BR9, BR17, BR18 |
| C7 | UX flow and list mode | Clear | `ui.md`; list modes decided by the user in design batch 1, Q1 (backoffice paged, employee list infinite scroll) |
| C8 | Edge, failure, abuse | Clear | AB1 to AB13 |
| C9 | Integrations and background work | Clear | ports in `flow` of design; jobs: expiry (BR18), escalation (BR21) |
| C10 | Non-functional, privacy, compliance | Partial | attachments may hold health data (sick letter): the data class and the log redaction go to `data-protection` (open item O3) |
| C11 | Impact on modules and contract | Clear | deltas listed under "Open items" |
| C12 | Terminology | Partial | new terms Permohonan, Pengajuan, Atasan langsung, Jenis Cuti/Izin go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | each AC is a test or a QA black-box case |

## Clarifications

### Session 2026-12-24 (design batch 1)

- Q1 (list modes) → A: every backoffice list is paged (page, take 25, state in the URL). The employee list in the mobile shell is infinite scroll with no virtualization, at most 100 rows. (user, option 1)
- Q2 (where the Atasan decides) → A: one `Antrean Persetujuan` in the backoffice at `/permohonan/persetujuan` for the Atasan and HR. The employee shell is for submit, status, accept or refuse overtime, and balance. (user, option 1)
- Q3 (per-type numbers) → A: a new Settings scope level "Jenis Cuti/Izin" that targets the `leave_type` reference item with a composite FK like `employee_type`. The numbers stay versioned with maker-checker. The non-number attributes live in the table `leave_types` of `leave`, 1:1 with the item. (user, option 1)
- Q4 (employee entry) → A: a fifth bottom-nav item `Permohonan` with the tabs Pengajuan, Saldo Cuti, Lembur. (user, option 1)
- ARC decision O8 (subordinate tree read): option A of flow.md (recursive CTE, a cycle guard, and a partial index). The first draft said "depth limit of 10"; that number is withdrawn (to2-s4-F11): the walk has no depth cap. (design, recommendation)

### Session 2026-12-24

- Q1 (module boundary) → A: `permohonan` owns every employee request flow with one approval flow. `leave` holds only the ledger, leave types, entitlement, and the adjustment upload. `permohonan` calls `leave` through a port. (user, option 1)
- Q2 (business travel) → A: no module `travel`. A business trip is the type "tugas luar" in `permohonan` plus the existing attendance location exception. No letters, no costs. (user, option 1)
- Q3 (approver) → A: add the approver kind "Atasan langsung" to the Settings workflow (`manager_id` on the request date). Default: step 1 Atasan, step 2 the HR key holders for leave. Delta to `settings` and `platform/approval`. (user, option 1)
- Q5 (types) → A: a Data Master reference list "Jenis Cuti/Izin" with per-type attributes: deducts annual balance, paid, document required, day limit per request, backdating allowed. Seed: tahunan, sakit, haid, melahirkan, menikah, keluarga meninggal, izin khusus lain, tanpa upah, cuti pengganti, tugas luar. The days per type are Settings values. (user, option 1)
- Q6 (backdating and documents) → A: per type, in Settings, a backdating limit in work days: default 1, annual leave 0, sick 3. Past the limit only HR creates the request for the employee, with a required reason. Sick leave needs an attachment from the 2nd consecutive sick day (Settings default 2). JPG, PNG, PDF up to 5 MiB, private in S3. (user, option 1; the user accepted these defaults)
- Q7 (unit) → A: full day and half day for types that allow it. No hours. The balance is stored as integer half-days. (user, option 1)
- Q8 (balance timing) → A: hold at submit, use at approval, release at reject or cancel. No negative balance (422). A cancel after approval covers only days not yet passed, through the same approval flow. Past days only by an HR correction with a reason. (user, option 1)
- Q12 (Atasan scope) → A: the Atasan may read the whole subordinate tree (direct and indirect) and decides only for direct subordinates (approver kind "Atasan langsung"). HR with a key reads all inside its company access list. The recursive read is a performance risk and an open item for `ARC` (O8). (user, option 2; different from the recommendation, which was direct reports only)
- ASSUMPTION A1 (replaced by user decision (5), 2026-12-24): an `ATASAN` step with no Atasan is skipped. When no step is left, the request goes to the HR queue. Never `NO_APPROVER`, never auto-approve. Same rule for `permohonan` and `overtime`. (user)
- User decision (4), 2026-12-24: overtime order approvers decide in this module's `Antrean Persetujuan` (`/permohonan/persetujuan`), not in `/lembur/perintah`. The queue reads and decides overtime items through the platform port `platform/approvalinbox` (modules cannot import each other). (user)
- User decision (6), 2026-12-24: a roster save on a day with approved time off is WARN, not BLOCK. (user, schedule delta)
- User decision (7), 2026-12-24: the guessed first values (72 h and 24 h step limits, 120 min realization delay, 2,000 adjustment import cap) stay as Settings defaults that HR must confirm before go-live. (user)
- User decision (8), 2026-12-24 (BR18 review window, user answer: option 1): the review window `permohonan.expire_after_days` applies **only to back-dated requests**. A request submitted on or before its first date expires at the end of that date. The first value 7 stays a Settings default that HR confirms before go-live. (user)
- ASSUMPTION A9: A half-day request carries a part (`MORNING` or `AFTERNOON`) and covers one date only. → default applies. [Guessing]
- ASSUMPTION A10: A `PENDING` request whose first date has passed expires (BR18). → default applies. [Guessing]
- ASSUMPTION A11: Notifications go to the approver on submit, the requester on each decision, and the escalation holders on a time-limit pass. Texts are Settings templates. → default applies. [Guessing]
- ASSUMPTION A12 (replaced by design batch 1, Q1, above): the backoffice lists are paged and the employee list is infinite scroll. The user decided it.

## Ready

Ready: 2026-12-24, user (through the orchestrator) — the Definition of Ready holds (`feature-discovery` step 7). The remaining ASSUMPTION rows are accepted as written.

SA hand-off note: this module has screens, so `SA` still writes the `ui.md` requirements (`feature-design` step 6 part A) before `ARC` starts. Self-review: every BR has an AC and a negative case; no organization boundary is assumed (S09); sources of legal points are secondary (see `leave` A7). Open items for `ARC` are O1 to O8 below. Roster of this launch (record it in the plan): transport orca; doc author claude:claude-sonnet-5-5; doc reviewer cli codex gpt-6.2-astra effort high; executors claude:claude-sonnet-5-5; code reviewer cli codex gpt-6.2-astra high; finish push + draft PR + CI; verification CI only (temporary deviation, user decision 2026-12-23).

## Open items (deltas to other modules; not edited here)

| ID | Item | Owner of the change |
|---|---|---|
| O1 | PRD rows: row 109 and row 111 module `permohonan` (not `leave`); row 114 has no `travel` module (a type and an attendance exception). Records step edits the `Module` cells. | `ARC` records task |
| O2 | Resolved (design batch 1 Q3): the Settings scope level `leave_type` carries the per-type numbers. | `ARC` design (`settings`, `leave`) |
| O3 | Data class of a sick letter and the log redaction of attachment names. | `data-protection` row; `ARC` |
| O4 | Retention of attachments of a decided request. Attendance keeps evidence for 6 months; leave attachments have no rule yet. | `ARC` design; user |
| O5 | `settings` delta: approver kind `ATASAN` in workflow steps, three processes, a category "Permohonan", the first seeds. `platform/approval` delta: `ManagerOf(employee, date)` reader and step skipping. | `ARC` |
| O6 | `attendance` delta: implement the time-off reader to stop judging an excused day (A4), judge a half day, and read an approved day change. `attendance` also gets a reader for punches used by `overtime`. | `ARC` |
| O7 | `schedule` delta: the day-exception table and the applier port (UX-Q7, UXBR8), and a read of approved time off for the roster board (display and a WARN, never a BLOCK, on a roster save for a time-off day: user decision (6)). | `ARC` |
| O8 | Resolved (design batch 1): a recursive CTE to the leaf with a cycle guard (no depth limit of any kind) and an index on `employee_assignments(manager_id)`. A query in a loop over rows (N+1) is not allowed (D02). The same reader serves `leave` and `overtime`. | `ARC` design |

## DESIGN review r1 dispositions

Reviewer: Codex, round 1 on commit `0c435176` (10 slices, 139 findings). Every finding is accepted unless a row says rejected with evidence. Paths are under `docs/modules/`. The fixes are in commits `88c6ff2c` (leave), `c1f07456` (overtime), `a47733e5` (permohonan), and the delta commit after it. Changed rows: `to-s9-F9` (kept with a new meaning). No r1 finding is rejected.

| Finding | Disposition |
|---|---|
| to-s0-F1 | fixed (leave/README.md, leave/data.md: carry as paired transfer entries) |
| to-s0-F2 | fixed (attendance/delta-time-off.md: interval list) |
| to-s0-F3 | fixed (attendance/delta-time-off.md: claim list per date, combining rule) |
| to-s0-F4 | fixed (attendance/delta-time-off.md: `RejudgeScheduler` in the approval transaction) |
| to-s0-F5 | fixed (leave/README.md) |
| to-s0-F6 | fixed (leave/README.md) |
| to-s0-F7 | fixed (leave/README.md) |
| to-s0-F8 | fixed (leave/README.md) |
| to-s0-F9 | fixed (leave/README.md) |
| to-s0-F10 | fixed (leave/README.md, settings/delta-time-off.md: `leave.annual.period_months`) |
| to-s0-F11 | fixed (leave/README.md) |
| to-s0-F12 | fixed (leave/README.md) |
| to-s0-F13 | fixed (leave/README.md) |
| to-s0-F14 | fixed (leave/README.md) |
| to-s0-F15 | fixed (leave/README.md) |
| to-s1-F1 | fixed (leave/data.md) |
| to-s1-F2 | fixed (leave/data.md) |
| to-s1-F3 | fixed (leave/data.md) |
| to-s1-F4 | fixed (leave/data.md) |
| to-s1-F5 | fixed (leave/api.md) |
| to-s1-F6 | fixed (leave/api.md) |
| to-s1-F7 | fixed (leave/api.md) |
| to-s1-F8 | fixed (leave/api.md) |
| to-s1-F9 | fixed (leave/api.md: explicit S01 list) |
| to-s1-F10 | fixed (leave/data.md) |
| to-s1-F11 | fixed (leave/data.md) |
| to-s1-F12 | fixed (leave/data.md) |
| to-s1-F13 | fixed (leave/data.md) |
| to-s2-F1 | fixed (leave/flow.md) |
| to-s2-F2 | fixed (leave/flow.md) |
| to-s2-F3 | fixed (leave/flow.md) |
| to-s2-F4 | fixed (leave/ui.md) |
| to-s2-F5 | fixed (leave/ui.md) |
| to-s2-F6 | fixed (leave/flow.md) |
| to-s2-F7 | fixed (leave/flow.md) |
| to-s2-F8 | fixed (leave/flow.md) |
| to-s2-F9 | fixed (leave/flow.md) |
| to-s2-F10 | fixed (leave/flow.md) |
| to-s2-F11 | fixed (leave/flow.md) |
| to-s2-F12 | fixed (leave/flow.md) |
| to-s2-F13 | fixed (leave/ui.md) |
| to-s2-F14 | fixed (leave/ui.md) |
| to-s2-F15 | fixed (leave/ui.md) |
| to-s2-F16 | fixed (leave/ui.md) |
| to-s3-F1 | fixed (overtime/README.md BR5: daily sum over all WORKDAY orders) |
| to-s3-F2 | fixed (overtime/README.md BR1: `INSIDE_SCHEDULE`) |
| to-s3-F3 | fixed (overtime/README.md BR8, attendance/delta-time-off.md: intervals) |
| to-s3-F4 | fixed (overtime/README.md BR1, overtime/data.md rule 1a: derived `work_date`) |
| to-s3-F5 | fixed (overtime/README.md BR5, overtime/data.md: `DayWeekMinutes` WORKDAY only) |
| to-s3-F6 | fixed (overtime/README.md BR10, attendance/delta-time-off.md: window list) |
| to-s3-F7 | fixed (overtime/api.md) |
| to-s3-F8 | fixed (overtime/api.md: explicit S01 list) |
| to-s3-F9 | fixed (overtime/api.md) |
| to-s3-F10 | fixed (overtime/api.md) |
| to-s3-F11 | fixed (overtime/README.md) |
| to-s3-F12 | fixed (overtime/README.md) |
| to-s3-F13 | fixed (overtime/README.md) |
| to-s3-F14 | fixed (overtime/api.md) |
| to-s3-F15 | fixed (overtime/api.md: 429) |
| to-s3-F16 | fixed (overtime/README.md) |
| to-s4-F1 | fixed (overtime/flow.md) |
| to-s4-F2 | fixed (overtime/data.md) |
| to-s4-F3 | fixed (overtime/data.md) |
| to-s4-F4 | fixed (overtime/flow.md, attendance/delta-time-off.md) |
| to-s4-F5 | fixed (overtime/flow.md) |
| to-s4-F6 | fixed (overtime/flow.md) |
| to-s4-F7 | fixed (overtime/flow.md) |
| to-s4-F8 | fixed (overtime/flow.md) |
| to-s4-F9 | fixed (overtime/data.md, attendance/delta-time-off.md) |
| to-s4-F10 | fixed (overtime/data.md) |
| to-s4-F11 | fixed (overtime/data.md) |
| to-s4-F12 | fixed (overtime/flow.md) |
| to-s4-F13 | fixed (overtime/data.md) |
| to-s4-F14 | fixed (overtime/data.md) |
| to-s4-F15 | fixed (overtime/flow.md) |
| to-s4-F16 | fixed (overtime/flow.md) |
| to-s5-F1 | fixed (overtime/ui.md) |
| to-s5-F2 | fixed (overtime/ui.md) |
| to-s5-F3 | fixed (overtime/ui.md) |
| to-s5-F4 | fixed (overtime/ui.md) |
| to-s5-F5 | fixed (overtime/ui.md) |
| to-s5-F6 | fixed (overtime/ui.md) |
| to-s5-F7 | fixed (overtime/ui.md) |
| to-s5-F8 | fixed (overtime/ui.md) |
| to-s5-F9 | fixed (overtime/ui.md) |
| to-s6-F1 | fixed (README.md BR3, Actors; settings/delta-time-off.md: distinct HR step keys) |
| to-s6-F2 | fixed (README.md BR4, BR9; flow.md Approver resolution: HR fallback) |
| to-s6-F3 | fixed (README.md BR9, AC8; api.md: `RESUBMIT_INVALID`) |
| to-s6-F4 | fixed (README.md BR18, AC18; flow.md; settings/delta-time-off.md) |
| to-s6-F5 | fixed (README.md BR16, AC27; flow.md: balance effect table) |
| to-s6-F6 | fixed (README.md BR20; flow.md Approver resolution step 6; AC20, AC31) |
| to-s6-F7 | fixed (README.md Actors; api.md: explicit eight-route S01 list) |
| to-s6-F8 | fixed (README.md AB5, AC20: read via `Tim Saya`, decision 403) |
| to-s6-F9 | fixed (README.md BR4, AC4: no `NO_APPROVER`) |
| to-s6-F10 | fixed (README.md AC6; api.md: `step_order`) |
| to-s6-F11 | fixed (README.md BR11; api.md: HR `form-options` and preview by `employee_id`) |
| to-s6-F12 | fixed (README.md BR22, AB15; api.md) |
| to-s6-F13 | fixed (README.md BR13, AC30) |
| to-s6-F14 | fixed (README.md: O2 and O8 marked resolved, BR23, user decisions) |
| to-s6-F15 | fixed (api.md: 429 on decision, cancel, preview, and the overtime inbox decision) |
| to-s7-F1 | fixed (README.md BR17; data.md `permohonan_cancellation_days`) |
| to-s7-F2 | fixed (README.md BR17, AC28; flow.md: re-check and atomic release) |
| to-s7-F3 | fixed (README.md BR9, AB16; data.md: parent rules) |
| to-s7-F4 | fixed (flow.md Approver resolution step 4: resubmit with only an `ATASAN` step) |
| to-s7-F5 | fixed (attendance/delta-time-off.md; flow.md: claim list) |
| to-s7-F6 | fixed (README.md BR24; data.md `LockPendingRequest`; flow.md) |
| to-s7-F7 | fixed (README.md BR25, AC29; data.md `permohonan_commands`) |
| to-s7-F8 | fixed (flow.md Approver resolution step 5 and 6: holders when the step becomes current, stored approver) |
| to-s7-F9 | fixed (README.md BR18; flow.md: close `WAITING` steps; data.md `CloseWaitingSteps`) |
| to-s7-F10 | fixed (data.md `ActivateStep`, step `due_at`; flow.md jobs; settings/delta-time-off.md) |
| to-s7-F11 | fixed (flow.md: balance effect per transition table) |
| to-s7-F12 | fixed (README.md BR20, AC26; flow.md: walk to the leaf) |
| to-s7-F13 | fixed (data.md Reference check: two module step tables, ADR 0038 addendum) |
| to-s8-F1 | fixed (api.md `GET /form-options`, `POST /requests/preview`; ui.md HR create) |
| to-s8-F2 | fixed (ui.md Decision: per-kind change details; api.md detail) |
| to-s8-F3 | fixed (schedule/delta-time-off.md: unique key without `cancelled_at`) |
| to-s8-F4 | fixed (README.md AB5, AC20; ui.md queue) |
| to-s8-F5 | fixed (schedule/delta-time-off.md: `422 OVERLAP`) |
| to-s8-F6 | fixed. The roster save on a time-off day follows WARN with a reason, per user decision (6), 2026-12-24 (this file, Clarifications). The reviewer asked the save to follow the existing conflict rule, not BLOCK (corrected in r2, to2-s3-F12). Written in schedule/delta-time-off.md §3 and README.md O7 |
| to-s8-F7 | fixed (schedule/delta-time-off.md §1 CHECKs; data.md `permohonan_day_change`) |
| to-s8-F8 | fixed (ui.md detail: `Ajukan Pembatalan` only for `TIME_OFF` and `DAY_CHANGE` with future active dates) |
| to-s8-F9 | fixed (api.md, README.md BR22: one activity line per non-owner URL) |
| to-s8-F10 | fixed (ui.md: cancel `Sheet` from the right) |
| to-s8-F11 | fixed (ui.md and api.md: `team_count` and `waiting_count` from one `/inbox` call) |
| to-s9-F1 | fixed (settings/delta-time-off.md §1 and §4: distinct HR step keys) |
| to-s9-F2 | fixed (settings/delta-time-off.md §4: process table and fallback HR step) |
| to-s9-F3 | fixed (settings/delta-time-off.md §3: post-sync seed step in `cmd/migrate`) |
| to-s9-F4 | fixed (settings/delta-time-off.md §3: generic write routes refuse `managed_by_module`) |
| to-s9-F5 | fixed (settings/delta-time-off.md §5: company access check on every decision; README.md BR20) |
| to-s9-F6 | fixed (settings/delta-time-off.md §1: breaking change and release order) |
| to-s9-F7 | fixed (settings/delta-time-off.md §4: `permohonan.attachment.from_day` is Sensitive) |
| to-s9-F8 | fixed (settings/delta-time-off.md §4; README.md BR13: one key name) |
| to-s9-F9 | changed, not deleted. The reviewer asked to delete `permohonan.expire_after_days`. Findings to-s6-F4 and to-s7-F9 need an expire rule for a back-dated request, and the parameter carries it. New meaning in README.md BR18 and settings/delta-time-off.md §4. This changes BR18, so the user must confirm it |
| to-s9-F10 | fixed (settings/delta-time-off.md §4: `leave.annual.period_months`) |
| to-s9-F11 | fixed (settings/delta-time-off.md §4: shared lock for the percent pair) |
| to-s9-F12 | fixed (settings/delta-time-off.md §5; flow.md: no business depth cap, code safety cap only) |
| to-s9-F13 | fixed (settings/delta-time-off.md §4: `overtime_order_escalate`) |
| to-s9-F14 | fixed (settings/delta-time-off.md §1: version form route and `allows_atasan` in the response) |
| to-s9-F15 | fixed (prd/README.md rows 109, 111, 114: Module cell `permohonan`) |

## DESIGN review r2 dispositions

Reviewer: Codex, round 2 on delta `0c435176..dc74abef` (6 slices, 65 findings: 23 high, 38 medium, 4 low). All 65 are fixed; none is rejected. Paths are under `docs/modules/`. The fixes are in commits `87e5399a` (leave), `c3dfcdb2` (overtime), `8c907569` (permohonan), `65f97059` (settings), `c0708af1` (attendance), `7a5f61c0` (schedule), and `31afb9f8` (overtime port paging). One finding opens a product question: BR18 review window (Open questions).

| Finding | Disposition |
|---|---|
| to2-s0-F1 | fixed (leave/data.md per-lot HOLD entries, flow.md hold check, README.md AC7) |
| to2-s0-F2 | fixed (leave/data.md rule 3, flow.md, README.md AC30) |
| to2-s0-F3 | fixed (leave/data.md `period_start` identity, flow.md, README.md AC31) |
| to2-s0-F4 | fixed (attendance/delta-time-off.md §2 pairing across dates and risk 3) |
| to2-s0-F5 | fixed (leave/data.md 5a, flow.md, README.md AC28) |
| to2-s0-F6 | fixed (leave/data.md 5a, flow.md, README.md AC32) |
| to2-s0-F7 | fixed (leave/data.md `DueAnniversaries`, flow.md, README.md AC29) |
| to2-s0-F8 | fixed (attendance/delta-time-off.md §3 item 2, line 56: `UnwiredRejudgeScheduler` fails closed with `ErrNotWired`, real scheduler in production wiring, `InsertTx` failure rolls back the approval). Corrected in r3 (to3-s2-F12): the r2 row pointed at the reader batch |
| to2-s0-F9 | fixed (leave/README.md AC23) |
| to2-s0-F10 | fixed (leave/data.md, flow.md, README.md AC27) |
| to2-s0-F11 | fixed (leave/api.md execute consumer) |
| to2-s1-F1 | fixed (overtime/README.md AC28, data.md `ListOrders`, api.md) |
| to2-s1-F2 | fixed (overtime/README.md BR1 and AC29, flow.md) |
| to2-s1-F3 | fixed (overtime/README.md BR8 and AC26, ui.md, api.md) |
| to2-s1-F4 | fixed (overtime/data.md and ui.md: `worked_intervals`) |
| to2-s1-F5 | fixed (overtime/data.md rule 1a) |
| to2-s1-F6 | fixed (overtime/README.md clarification marked superseded by decision (4)) |
| to2-s1-F7 | fixed (overtime/README.md BR11 and AC30, data.md link table, flow.md) |
| to2-s1-F8 | fixed (leave/api.md and ui.md) |
| to2-s1-F9 | fixed (leave/ui.md) |
| to2-s2-F1 | fixed (overtime/README.md actors and AC5, ui.md matrix) |
| to2-s2-F2 | fixed (overtime/README.md, ui.md, api.md) |
| to2-s2-F3 | fixed (overtime/ui.md, api.md, flow.md) |
| to2-s2-F4 | fixed (overtime/api.md and ui.md: `row_version`) |
| to2-s2-F5 | fixed (attendance/delta-time-off.md §2: batch by `(employee, date)` pairs, intervals only, no minutes; overtime/flow.md rule 1 and §6 rule 1: `overtime` owns the minute math). Corrected in r3 (to3-s2-F12) |
| to2-s2-F6 | fixed (overtime/ui.md, data.md) |
| to2-s2-F7 | fixed (overtime/ui.md create panel wireframe) |
| to2-s2-F8 | fixed (overtime/ui.md chip definition and `chip` param) |
| to2-s2-F9 | fixed (overtime/README.md clarifications) |
| to2-s2-F10 | fixed (overtime/ui.md empty states) |
| to2-s3-F1 | fixed (README.md BR3 and AC32: default seeds per process) |
| to2-s3-F2 | fixed (README.md BR13 and AC30, flow.md per-employee lock) |
| to2-s3-F3 | fixed (api.md, ui.md, README.md: any-of queue keys) |
| to2-s3-F4 | fixed in r3 (to3-s2-F7, to3-s2-F12): api.md Decision key rules: the server reads `step_order` only as a precondition and takes the step and approver from the database; data.md `DecideCurrentStep`; README.md AC29. The r2 row pointed at the hash fix by mistake |
| to2-s3-F5 | fixed (api.md, data.md `permohonan_commands` hash covers target, README.md BR25 and AC29) |
| to2-s3-F6 | fixed (api.md, README.md BR9: `RESUBMIT_LIMIT` and `RESUBMIT_INVALID`) |
| to2-s3-F7 | fixed (README.md BR17 and AC28: all-or-nothing) |
| to2-s3-F8 | fixed (README.md BR18, AC18, Open questions: user question on the review window scope) |
| to2-s3-F9 | fixed (README.md AB5 and AC20) |
| to2-s3-F10 | fixed (api.md: 429 on preview, cancel, and HR preview routes) |
| to2-s3-F11 | fixed (README.md C7, A12, AC33) |
| to2-s3-F12 | fixed (this file: row `to-s8-F6` corrected, schedule/delta-time-off.md §3 wording) |
| to2-s4-F1 | fixed (data.md `GetCommand` order, README.md) |
| to2-s4-F2 | fixed (data.md `GetCommand` order before the header lock, README.md BR25) |
| to2-s4-F3 | fixed (flow.md, README.md BR5 and AC35: skip when the Atasan is the requester or HR) |
| to2-s4-F4 | fixed (flow.md, README.md AC27) |
| to2-s4-F5 | fixed (data.md `LockApprovedTarget`, flow.md cancellation lock order) |
| to2-s4-F6 | fixed (ui.md and api.md: queue guard keys) |
| to2-s4-F7 | fixed (README.md BR3) |
| to2-s4-F8 | fixed (settings/delta-time-off.md §5: `IsDirectReport` is for overtime create only) |
| to2-s4-F9 | fixed (data.md, flow.md, README.md BR18: `ListExpirable` kind filter) |
| to2-s4-F10 | fixed (schedule/delta-time-off.md: `time_off` list per cell) |
| to2-s4-F11 | fixed (flow.md, README.md, settings/delta-time-off.md: no depth cap) |
| to2-s4-F12 | fixed (flow.md and api.md merged queue paging, settings/delta-time-off.md, overtime/flow.md `Limit`) |
| to2-s4-F13 | fixed (data.md: composite FK on cancellation days) |
| to2-s5-F1 | fixed (settings/delta-time-off.md §5: any-of queue keys, per-source cut) |
| to2-s5-F2 | fixed (settings/delta-time-off.md §4: process table aligned with BR3) |
| to2-s5-F3 | fixed (settings/delta-time-off.md §3: post-sync step is the only writer) |
| to2-s5-F4 | fixed (settings/delta-time-off.md §5: `IsDirectReport` consumers) |
| to2-s5-F5 | fixed (settings/delta-time-off.md §4: percent pair validated at every boundary) |
| to2-s5-F6 | fixed (settings/delta-time-off.md §5: no depth cap) |
| to2-s5-F7 | fixed (settings/delta-time-off.md §6: `approver_permission` nullability is breaking) |
| to2-s5-F8 | fixed (settings/delta-time-off.md §6: version form route, `allows_atasan` selector) |
| to2-s5-F9 | fixed (settings/delta-time-off.md §4: window for back-dated requests only, HR confirms) |
| to2-s5-F10 | fixed (settings/delta-time-off.md §5: `ListWaiting` takes `Limit`) |

## DESIGN review r3 dispositions

Reviewer: Codex, round 3 on delta `dc74abef..ec55ad62` (35 findings: 13 high, 19 medium, 3 low). All 35 are fixed; none is rejected. Paths are under `docs/modules/`. Commits: `19cc687f` (leave), `8fe3d53b` (overtime), `900b8a03` and `e5102b9d` (attendance), `5b62c018` (permohonan), `c86298b3` (settings), `50310f6c` (schedule). The BR18 question is closed by user decision (8), option 1. No finding needs a new product decision. Rows `to2-s0-F8`, `to2-s2-F5`, and `to2-s3-F4` above are corrected (to3-s2-F12).

| Finding | Disposition |
|---|---|
| to3-s0-F1 | fixed (leave/data.md rule 4, flow.md adjustments, README.md AC34: a negative adjustment takes at most `units left − held_in_lot` per lot) |
| to3-s0-F2 | fixed (leave/data.md rule 5a, flow.md §3 step 3, README.md AC33: carry base is the free eligible units only) |
| to3-s0-F3 | fixed (attendance/delta-time-off.md §2 caller rule, overtime/flow.md rule 1, overtime/README.md AC10: the job also reads the day before) |
| to3-s0-F4 | fixed (overtime/README.md BR11 and AC30, flow.md §6 rule 5, api.md: decision only when `ready`, else 409 `REALIZATION_PENDING`) |
| to3-s0-F5 | fixed (overtime/data.md `proposal_revision`, flow.md, api.md `STALE_PROPOSAL`, ui.md, README.md AC30) |
| to3-s0-F6 | fixed (leave/flow.md §2 item 3 skip rule, data.md, README.md BR3 and AC35; the `ActiveSince` source is marked verify) |
| to3-s0-F7 | fixed (leave/data.md `leave_grant_marks` index `(employee_id, period_start DESC)` and `DueAnniversaries` with `DISTINCT ON`) |
| to3-s0-F8 | fixed (leave/README.md AC32: effective date and lot stated, rerun for an old lot kept apart from later lots) |
| to3-s0-F9 | fixed (overtime/README.md BR8 and BR12, flow.md §6 rule 1: intervals from attendance, minutes in `overtime`, tests in AC10 and AC14) |
| to3-s1-F1 | fixed (overtime/flow.md rule 1, README.md AC10: 90-minute case, day before in the same batch) |
| to3-s1-F2 | fixed (overtime/flow.md §6 rule 5, data.md, api.md: proposal revision checked under the row lock, 409 `STALE_PROPOSAL`) |
| to3-s1-F3 | fixed (overtime/README.md BR11 and AC30, flow.md: decision only after every qualifying order has a realization, tested in both arrival orders) |
| to3-s1-F4 | fixed (overtime/data.md `OrderHolidayCandidates`, flow.md diagram and rule 2: recompute only `ORDER` and `PROPOSED`; `ROSTER` never) |
| to3-s1-F5 | fixed (overtime/flow.md §5 rule 3: key, target, and hash match returns the stored result before the revision check) |
| to3-s1-F6 | fixed (overtime/ui.md guard and link, api.md: the two overtime keys for detail and decision; the queue list opens for any of four keys) |
| to3-s1-F7 | fixed (overtime/flow.md diagram of create, api.md `INSIDE_SCHEDULE`: range check on every touched date and the day before, same call for preview and create) |
| to3-s1-F8 | fixed (overtime/ui.md create panel: the form sends UTC for both calls, the server validates `work_date`) |
| to3-s1-F9 | fixed (overtime/data.md ERD shows `overtime_holiday_work_orders`: `ROSTER` has zero links, `ORDER` one or more) |
| to3-s2-F1 | fixed (permohonan/flow.md lock order step 0, data.md `GetCommand`, README.md AC29: command-key lock before the status read, concurrent test) |
| to3-s2-F2 | fixed (permohonan/flow.md sequence diagram: intermediate step activates the next step only, the final step calls the applier once) |
| to3-s2-F3 | fixed (permohonan/api.md detail and attachment rows, ui.md guards, README.md AC37: HR-step holder reads the request of the active HR step) |
| to3-s2-F4 | fixed (permohonan/api.md `/inbox`, ui.md, README.md BR20 and AC37: `tab=team` needs `permohonan:approve`, `team_count` is `null` otherwise) |
| to3-s2-F5 | fixed (permohonan/api.md cancellations, flow.md: 422 `DAY_PASSED` at submit, 409 at approval) |
| to3-s2-F6 | fixed (permohonan/data.md `SubordinateTree` and README.md BR20, O8: no depth limit of any kind) |
| to3-s2-F7 | fixed (permohonan/api.md Decision key rules: `step_order` is a precondition) |
| to3-s2-F8 | fixed (permohonan/api.md create row, README.md AC8: own-scope lookup first, same `RESUBMIT_INVALID` for foreign and unknown ids) |
| to3-s2-F9 | fixed (permohonan/api.md `/inbox`, list query: `page × take ≤ 1000`, else 422 `PAGE_TOO_DEEP`; README.md AC36) |
| to3-s2-F10 | fixed (permohonan/api.md preview `attachment_allowed`, ui.md attachment field, README.md AC30) |
| to3-s2-F11 | fixed (permohonan/README.md AC36: page 1 has 25 permohonan items, page 2 the first 25 overtime items, page 3 the last 5, tie order by source name then id) |
| to3-s2-F12 | fixed (this file: rows `to2-s0-F8`, `to2-s2-F5`, and `to2-s3-F4` corrected) |
| to3-s3-F1 | fixed (permohonan/ui.md, api.md, README.md AC37: HR-step-only account reads rows, detail, and attachment; 404 out of scope) |
| to3-s3-F2 | fixed (permohonan/api.md, ui.md, README.md BR20 and AC37: server refuses `tab=team`, `team_count` is `null`) |
| to3-s3-F3 | fixed (attendance/delta-time-off.md §3 `TypeName` and slot mapping, schedule/delta-time-off.md §3 and the two-type cell test) |
| to3-s3-F4 | fixed (settings/delta-time-off.md §4: start and exclusive end of every version are boundaries, example with `half = 20` ending 2027-03-01) |
| to3-s3-F5 | fixed (settings/delta-time-off.md §5 `ListWaiting`, permohonan/api.md: merge window of 1,000 rows, `PAGE_TOO_DEEP`, tests) |

## DESIGN review r4 dispositions

Reviewer: Codex, round 4 on delta `ec55ad62..b8b00f79` (15 findings: 5 high, 8 medium, 2 low). All 15 are fixed; none is rejected. Paths are under `docs/modules/`. Commits: `cf2eafd5` (leave), `ff7ae108` and `d63f8590` (overtime), `95fa7df8` (permohonan), `9d37906f` (settings). Eight findings reopen a round 3 finding; each row says how the new text closes both. No finding needs a product decision.

| Finding | Disposition |
|---|---|
| to4-s0-F1 | fixed, closes also to3-s0-F4 and to3-s1-F3 (overtime/data.md `OrderHolidayCandidates`, flow.md §6 rule 5, README.md BR11 and AC30): `ready` now needs a realization **and** a link row for every qualifying order, checked under the record row lock for both `APPROVE` and `REFUSE`. The r3 text checked only that a realization existed, so a stored but unlinked realization passed. It now gives 409 `REALIZATION_PENDING` and no credit, also at a matching revision |
| to4-s0-F2 | fixed, closes also to3-s0-F2 (leave/data.md rule 5a, flow.md §3, README.md AC28 and AC33): `R` counts `REVERSAL` entries with `occurred_on >= expires_on`, so a cancellation on the `expires_on` date before the job counts. Same-day case added: 2 units lapse, 0 carry |
| to4-s0-F3 | fixed, closes also to3-s0-F2 (leave/data.md rule 5a, flow.md §3, AC33): `R` and `E` are stated by column and sign (`E = −Σ balance_units of EXPIRE`, a positive magnitude), with the signed ledger sequence tested up to the hold release |
| to4-s0-F4 | fixed, closes also to3-s0-F6 (leave/flow.md §2 item 3, README.md BR3 and AC35): each due grant date is judged by `IsActiveOn(employee, date)` from the effective status history. The `ActiveSince` rule is withdrawn. Two separate tests: active on the due date (granted, also when the job is late) and inactive (skip mark). The status source stays marked verify |
| to4-s0-F5 | fixed, closes also to3-s0-F4 (overtime/README.md AC30): both arrival orders are written out, `2 → 1` for 240 first and `0 → 1` for 100 first, and both reject a decision at revision 1 |
| to4-s0-F6 | fixed, closes also to3-s0-F8 (leave/README.md AC32): two lots L1 and L2 for one target period. L1 carries 4 under limit 8, L2 expires after the limit drops to 2 and carries 0. A second run for L1 still reads limit 8 |
| to4-s0-F7 | fixed, closes also to3-s0-F9 (overtime/README.md O1): O1 now names `EffectivePunchReader` with intervals `{in, out, open}` per pair and no minutes, as in flow.md §7 |
| to4-s0-F8 | fixed (overtime/api.md, ui.md): `proposal_revision` and `ready` are on the rows of `GET /holiday-work`, the detail reference is removed, and the row reloads after `STALE_PROPOSAL` or `REALIZATION_PENDING` |
| to4-s1-F1 | fixed, closes also to3-s2-F3 and to3-s3-F1 (permohonan/ui.md decision elements): the detail load accepts `permohonan:hr-step:approve` in its scope as api.md does, and the element `Lampiran` (open attachment) is added. Both map to AC37 |
| to4-s1-F2 | fixed (permohonan/api.md Decision key rules): order is identity, permission, company scope, then the stored command (replay returns 200 and stops), and only a new command checks `PENDING`, the active step, and the approver. The replay test uses an HR-step-only holder (AC29) |
| to4-s1-F3 | fixed (permohonan/flow.md lock order and sequence): `InsertCommand` is the last write before commit and stores the result. The key lock and `GetCommand` come first, then the header lock |
| to4-s1-F4 | fixed, closes also to3-s2-F8 (permohonan/api.md error catalog and BR9): `RESUBMIT_LIMIT` only for an own parent that has a parent; a foreign or unknown parent gives `RESUBMIT_INVALID` first |
| to4-s1-F5 | fixed (permohonan/README.md BR18 and AC18): the window follows the dates under decision (8), whoever creates the request. An own sick request two days back (AC12) is added to AC18. HR on behalf stays for requests beyond the BR12 limit |
| to4-s1-F6 | fixed, closes also to3-s2-F9 and to3-s3-F5 (permohonan/api.md, ui.md, README.md AC36, settings and overtime port rows): the cost per request stays bounded (`page × take ≤ 1000`), and `next_cursor` with `cursor` continues past row 1,000 with `take` rows per source. A test reaches the 1,001st task |
| to4-s1-F7 | fixed, closes also to3-s2-F10 (permohonan/README.md AC30, ui.md create form): the form part maps to `/me/permohonan/baru` and the element `Lampiran` (with `attachment_allowed`); the concurrency part stays a service test |

## DESIGN review r5 dispositions

Reviewer: Codex, round 5 on delta `b8b00f79..d7b49d03` (4 findings: 2 high, 1 medium, 1 low). All 4 are fixed; none is rejected. Paths are under `docs/modules/`. Commits: `b6ace511` (leave), `bf718790` (overtime), `512b01fe` (permohonan). No product decision is needed.

| Finding | Disposition |
|---|---|
| to5-s0-F1 | fixed, closes also to4-s0-F4 (leave/flow.md §2 item 1, data.md `leave_cursors`, README.md AC35 case C): `grant_from` is the fixed go-live date and never moves. Progress is the `next_due_on` of each employee, so a run that skips an inactive employee changes nothing. The run on 12 March writes exactly one grant for 10 March |
| to5-s0-F2 | fixed, closes also to4-s0-F1 (overtime/data.md `HolidayWorkReady`, flow.md §6 rule 5, README.md BR11): `ready` has its own query that starts from all `ACTIVE` qualifying orders of the employee and date and checks each for a realization and a link row. The list and the decision under the record row lock use the same query. `OrderHolidayCandidates` no longer computes it |
| to5-s0-F3 | fixed, closes also to4-s1-F6 (permohonan/flow.md queue merge, api.md, ui.md, README.md AC36): a failed source gives a partial page with `partial = true` and no `next_cursor`; the screen offers `Coba lagi`. The test shows the 10:00 overtime task after the retry |
| to5-s0-F4 | fixed, closes also to4-s1-F3 (permohonan/flow.md sequence diagram and the lock-order paragraph): the order is activity log and notification, then `InsertCommand`, then commit, in both |

## DESIGN review r6 dispositions

Reviewer: Codex, round 6 on delta `d7b49d03..46b3fa52` (2 findings: 1 high, 1 medium). Both are fixed; none is rejected. Commits: `5b81c89b` (leave) and the permohonan fix commit before this table. No product decision is needed.

| Finding | Disposition |
|---|---|
| to6-s0-F1 | fixed, closes also to5-s0-F1 (leave/flow.md diagram, §2 items 1 and 3, failure table; README.md BR3, O1, ARC decision line; data.md `leave_cursors`): every mention agrees. `grant_from` is the fixed go-live date. Progress is the per-employee `next_due_on`. The diagram ends after the last batch and moves no global marker |
| to6-s0-F2 | fixed, closes also to5-s0-F3 (permohonan/api.md `/inbox`, ui.md tab counts, README.md AC36): `waiting_count` is `null` when any source count fails, and the tab shows no number until `Coba lagi` succeeds. AC36 expects 55 after the source recovers |

## DESIGN review r7 dispositions

Reviewer: Codex, round 7 on delta `46b3fa52..bd6cdea0` (1 medium finding). Fixed; not rejected. No product decision is needed.

| Finding | Disposition |
|---|---|
| to7-s0-F1 | fixed, closes also to6-s0-F2 (permohonan/api.md `/inbox`, flow.md queue merge, ui.md tab counts, README.md AC36): `waiting_count` is `null` whenever `partial = true`, whichever operation failed. AC36 adds the case where only `ListWaiting` fails and every count succeeds: still partial, still `null` |

## Open questions

None. The scope of the BR18 review window is closed: user decision (8), 2026-12-24, option 1 (only back-dated requests). See Clarifications.

The list modes were decided in design batch 1 (Q1). The first values of BR18 and BR23 need HR confirmation before go-live.
