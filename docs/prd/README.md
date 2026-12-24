# Product PRD

The feature list of HRIS at product level. Vocabulary and invariants:
`docs/product-context.md`. Each row links to the module docs that hold the detailed
PRD-lite, ERD, flows, API, and UI. New and changed modules write `docs/modules/<module>/`.
The modules that existed before this flow link to their legacy docs (`docs/modules/README.md`).

`feature-design` keeps this table current: a design session that covers a product area adds
or updates every row it touches, in the same commit as the module docs.

## Status values

One writer per hand-off: the session that talks to the user (the inline session, or the
orchestrator in a pipeline). In team mode, that is the session of the position that hands off,
except `BE` and `FE`: `ARC` writes their hand-offs on `<branch>`. Workers, track subagents, and
track branches never write this file; it is outside every track ownership row
(`docs/ai-development-flow.md` §6.3).

| Status | Meaning | Next | Set by |
|---|---|---|---|
| `idea` | Named, no module docs yet | `SA` | the user, or `feature-discovery` when it creates the module folder |
| `ready` | Discovery passed the Ready stop (BR and AC rows). With screens, `SA` still writes `ui.md` (`feature-design` step 6 part A). The SA hand-off note is in the module README `## Ready` | `SA` while `ui.md` is open; `ARC` after the SA hand-off | `SA`: `feature-discovery` at the Ready stop, then the SA hand-off |
| `designed` | Module docs written and committed (Full: DESIGN review closed); the plan is not ready yet | `ARC` (writes the plan); `USER` when the start bundle is asked | `ARC`: `feature-design` step 7, then `feature-plan` when it asks the start bundle |
| `planned` | Design and plan approved in the start bundle (`docs/plans/`), committed before any contract task | `ARC` with contract tasks; otherwise the track positions | `ARC`, `feature-plan` (start bundle approval commit), with the plan link |
| `contract-locked` | The hand-off SHA exists: the contract commit, or the approved plan commit without contract tasks | `BE`, `FE` (the tracks of the plan) | `ARC`, in the commit of the hand-off SHA (`feature-execute`, `orchestrator` O4) |
| `in progress` | Solo mode only: track tasks running | The track positions | `feature-execute` preflight step 0 (solo). In team mode the track branches never edit this file |
| `built` | Every track PR is merged into `<branch>`; the records step waits | `ARC` | `ARC` on `<branch>`, in the commit that records the last track hand-off |
| `qa` | Records done: module docs status, PRD row, Postman | `QA` | `ARC`, the records task |
| `qa-passed` | QA report with a final `Result: PASS` and a named, dated QA sign-off; the merge waits | `USER` | Nobody writes it. `team:queue` derives it from a `qa` row and its plan's QA report. A PRD edit after the CODE approval would break `POLICY.md` → Manual merge rule, item 3 |
| `implemented` | Team mode: merged to `main`, released. Solo mode: the records edits are done | `-` | Team mode: `team:queue` derives it when the QA report at `origin/main` has the final PASS and the sign-off. The next branch that touches the row may also write it. Solo mode: the records edits (`feature-plan` → Task rules, rule 5) |

`Next` names who acts on the row now: a position code, `USER` for an approval or a merge, or
`-` when nothing waits. Two positions are written `BE, FE`. `bun run team:queue` reads this
column (`docs/team.md` → Work queue). In solo mode the one developer holds every position.

One writer per row at a time. In team mode the track branches (`<branch>-be`, `<branch>-fe`)
never edit this file. From `contract-locked` to `qa`, only `ARC` edits the row, on `<branch>`.

A `qa` row is released when its QA report at `origin/main` has the final PASS and the sign-off. `team:queue` shows it as
`implemented` with no next position, so a merged module never waits in a queue.

## Features

The `implemented` rows below were built before this flow. Their plans and specs are in
`docs/superpowers/plans/` and `docs/superpowers/specs/` (history). The next change to such a
module creates `docs/modules/<module>/` and moves the row link there.

| Area | Feature | Module | Status | Next | Plan |
|---|---|---|---|---|---|
| Platform | Authentication and sessions (PASETO, refresh cookie) | `auth` | implemented | - | [`docs/modules/auth/`](../modules/auth/README.md) (legacy: `apps/api/docs/auth/`, `apps/api/docs/AUTH.md`) |
| Platform | Refresh token retention: daily cleanup of expired `refresh_tokens` rows | `auth` | implemented | - | [`2026-11-16-refresh-token-retention`](../plans/2026-11-16-refresh-token-retention.md) ([`docs/modules/auth/`](../modules/auth/README.md)) |
| Platform | Session persistence: sliding session with idle and absolute limits, refresh rotation with a grace time, "Perangkat aktif" list with remote logout, step-up password entry. Input: user request 2026-12-23 (installed PWA, daily attendance). | `auth`, `me`, `settings` | built | ARC | [`2026-12-23-session-persistence`](../plans/2026-12-23-session-persistence.md) ([`docs/modules/auth/`](../modules/auth/README.md)) |
| Platform | Data retention: rolling 365-day activity log | `activity-log` | implemented | - | — |
| Platform | Backend in Go (`net/http`) and the web app as a BFF with a Redis session | all | implemented | - | [`2026-12-21-be-golang-bff`](../plans/2026-12-21-be-golang-bff.md) |
| Platform | Roles, divisions, positions, accounts, permissions | `rbac` | implemented | - | [`docs/modules/rbac/`](../modules/rbac/README.md); [plan](../plans/2026-12-21-division-name-unique.md) approved 2026-12-21 (mode 1) (legacy: `apps/api/docs/application/rbac/`) |
| Platform | CSV import of Data Master lists: companies, locations, five reference lists (`settings`), contract types (`organization`), divisions and positions (`rbac`). Review before execute, valid rows only, always a River job with progress, template download. Uses the shared CSV import platform. Input: user requirement 2026-12-23. | `settings`, `organization`, `rbac` | qa | QA | [`2026-12-23-master-data-import`](../plans/2026-12-23-master-data-import.md) (start bundle approved 2026-12-23, mode 1; integrated at O7, QA deferred); [`docs/modules/settings/`](../modules/settings/README.md) → Delta: Data Master import |
| Platform | User management | `user` | implemented | - | — (legacy: `apps/api/docs/application/user/`) |
| Platform | Own profile, address, signature | `me` | implemented | - | — (legacy: `apps/api/docs/application/me/`) |
| Platform | Store the profile photo as lossy WebP and the signature as lossless WebP | `me` | implemented | - | [`2026-12-22-image-webp`](../plans/2026-12-22-image-webp.md) ([`docs/modules/me/`](../modules/me/README.md)) |
| Platform | Activity log | `activity-log` | implemented | - | — (legacy: `apps/api/docs/application/activity-log/`) |
| Platform | Activity log bounded list count and stable order (#441) | `activity-log` | implemented | - | [`docs/modules/activity-log/`](../modules/activity-log/README.md) (the plan file was not imported into this repo) |
| Platform | Act-as: a granted account works as a lower-ranked account in the chosen Divisions, with the target's permissions | `act-as` | implemented | - | [`2026-11-17-act-as`](../plans/2026-11-17-act-as.md) ([`docs/modules/act-as/`](../modules/act-as/README.md)) |
| Platform | Table reports: CSV and print for list screens | cross-module | implemented | - | — ([`docs/modules/table-reports.md`](../modules/table-reports.md)) |
| Platform | Mutation outcome states: uncertain write, safe replay, refresh failure after success | `web` | implemented | - | ADR 0015 |
| Platform | Settings module: versioned business parameters with scoped values (company, location, division, position, employee type, employee), master data, approval flows, templates, and maker–checker; no hardcoded business values. Input: issue #11 (closed draft). | `settings` | implemented | - | [`docs/modules/settings/`](../modules/settings/README.md); [plan](../plans/2026-12-22-settings.md) approved 2026-12-22 (mode 1) on `feature/settings`; contract lock `d6d69ec` |
| Platform | Settings category view: parameters grouped per category with readable names; each feature module declares the category of its parameters; the flat list stays as "Semua Parameter". Build with the first feature module that registers real parameters. Input: `docs/modules/settings/README.md` → Clarifications U1 | `settings` | idea | SA | — |
| Platform | Company access scope in `user`, `rbac`, and `activity-log`: filter accounts, Jabatan, and log rows by the company access list before employee or salary data arrives. Input: `docs/modules/settings/README.md` → Clarifications Q24 | `user`, `rbac`, `activity-log` | implemented | - | [`docs/modules/user/`](../modules/user/README.md) (deltas in `rbac` and `activity-log`); plan [`docs/plans/2026-12-22-company-access-scope.md`](../plans/2026-12-22-company-access-scope.md) on `feature/company-access-scope` |
| Platform | Settings revision per built module: review each current parameter, remove ambiguity, and move it to the Settings category of its module. New module parameters go in the module's own category. Input: user decision 2026-12-23 (many current parameters are ambiguous). | `settings` | idea | SA | — |
| Platform | Unique random initial password and the initial-password lock for accounts made by the form, not only by import: one-time encrypted download, and every API except change-password is refused while the initial password is held. Closes a residual risk of today's form accounts. Input: user decision 2026-12-23 (employee import design). | `auth`, `user` | idea | SA | — |
| Platform | Refactor of existing screen text to the UI copywriting rules DS-W06 to DS-W11. Input: branch `docs/ui-copywriting`; user decision 2026-12-23. | `web` | idea | SA | — |
| Platform | Chore: advisory word-list check for UI text, after the copywriting rules and the refactor. Input: user decision 2026-12-23. | `web` | idea | SA | — |
| Platform | Shared CSV import platform: safe CSV reader with limits, template writer, import run record with River progress, shared contract schemas, and web upload, template, progress, and row error parts. Input: user requirement 2026-12-23 (CSV import in every module that can use it, with a queue, a loader, and a template download). | `import-platform` | implemented | - | [`2026-12-23-csv-import-platform`](../plans/2026-12-23-csv-import-platform.md) ([`docs/modules/import-platform/`](../modules/import-platform/README.md)) |
| Platform | Employee import adopts the CSV import platform after the merge of `feature/employee-import` and `feature/csv-import-platform`: its parser and template writer become `csvimport`, its issue becomes `ImportRowIssue`, its screens use the shared web parts. It keeps its own batch tables and approval flow. Input: task decision 2026-12-23. | `employee` | implemented | - | Branch `refactor/employee-import-platform`; plan [`2026-12-24-employee-import-platform`](../plans/2026-12-24-employee-import-platform.md); [`docs/modules/employee/`](../modules/employee/README.md) → Import platform adoption delta (Ready 2026-12-24; DESIGN approved r2) |
| Platform | Data Master import screens show the English file error text of `csvimport` (`IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, `IMPORT_ROW_LIMIT`): `importUploadErrorMessage` shows the server message. Use the shared Indonesian code map that the employee import adoption adds. Input: user decision 2026-12-24 (employee import adoption, Q3). | `settings`, `organization`, `rbac` | idea | SA | — |
| Platform | Employee import limit boundaries proved at the edge: a test passes a file of exactly 100 columns (`csvimport` `MaxColumns`; today only 101 columns answering 413 is tested), and a run at the Settings maximum 2,000 of `employee.import.max_rows` stages 2,000 rows and answers 413 `IMPORT_ROW_LIMIT` for 2,001 rows (today the rule is proved at the value 3). Input: QA report `2026-12-24-employee-import-platform` Q1 and Q2 (low). | `employee`, `import-platform` | idea | SA | — |
| Platform | Employee import step 2 shows "Mode Kerja: Pola kerja tidak ditemukan": the column label says Mode Kerja, and the message of `WORK_ARRANGEMENT_NOT_FOUND` says Pola kerja. Use one term for the column and its message (`docs/modules/employee/ui.md` and `apps/web/src/features/employee/import/import.labels.ts`). Input: QA report `2026-12-24-employee-import-platform` Q4 (low, from before the adoption). | `employee` | implemented | - | [`2026-12-24-employee-import-term-mismatch`](../plans/2026-12-24-employee-import-term-mismatch.md) |
| Platform | Sensitive data protection: one data class per field, field encryption at rest, masking with an audited reveal, access audit, log redaction, export control, and private file access audit. Input: issue #63 (closed draft), file access audit from #10. | `data-protection` | idea | SA | — |
| Platform | Web Push as a supplement to in-app notifications. Input: issue #10 (closed draft). | `notification` | implemented | - | [`2026-12-22-web-push`](../plans/2026-12-22-web-push.md) ([`docs/modules/notification/`](../modules/notification/README.md)); approved 2026-12-22 (mode 1) |
| Platform | Quiet hours for Web Push: a deployment time zone and quiet-hour parameters in Settings, and the delivery rule (suppress or defer). Input: `docs/modules/notification/README.md` → Clarifications Q3. Legacy input: the legacy HRIS had no device push (legacy decision ID-12; PRD §15.2), so it gives no quiet-hour rule to combine. | `notification`, `settings` | idea | SA | — |
| HR core | Employee record separate from Account: employee number, employment states, minimum data before activation. Input: issue #12 (closed draft). | `employee` | implemented | - | [`docs/modules/employee/`](../modules/employee/README.md); [plan](../plans/2026-12-22-hr-core.md) approved 2026-12-22 (mode 1) on `feature/hr-core`; records done 2026-12-22 (solo mode, QA deferred by the user) |
| HR core | Employee exit date column (`employees.resign_date`), shared by employee import and schedule; it lies inside the employment period. Input: legacy HRIS PRD §3.3; user decision 2026-12-23. | `employee` | implemented | - | [`2026-12-22-employee-import`](../plans/2026-12-22-employee-import.md) (migration `00035_employee_import.sql`) |
| HR core | Work locations, contracts, employee types, and versioned assignments; divisions and positions already exist. Input: issue #13 (closed draft). | `organization` | implemented | - | [`docs/modules/organization/`](../modules/organization/README.md); [plan](../plans/2026-12-22-hr-core.md) approved 2026-12-22 (mode 1) on `feature/hr-core`; records done 2026-12-22 (solo mode, QA deferred by the user) |
| HR core | Simplified RBAC, remaining part: data scope, data classes, delegation; remove `master:user:read` (still on the `master` user selector) and the manage-key read of divisions and positions. Done: reference data through `/lookups/*` without a permission key for divisions, positions, contract types (`organization`), companies, and locations (`settings`). Input: issue #14 (closed draft). | `rbac` | idea | SA | — |
| HR core | Employee import from CSV with a template download: staging, validation, duplicate match, review, approval, and auto-disable of accounts that keep the default password. Input: issue #18 (closed draft). | `employee` | implemented | - | [`docs/modules/employee/`](../modules/employee/README.md) → Import delta; discovery Ready 2026-12-22; design APPROVED (`eca9894`); plan [`2026-12-22-employee-import`](../plans/2026-12-22-employee-import.md) |
| HR core | Account activation by invite link (valid 7 days, HR copies and sends it; email sent when the employee has one; the link stays valid when the email fails); login by employee number or email. Replaces the one-time code idea. Input: legacy HRIS PRD §4.1 first bullet (7-day link that HR copies and sends; email also sent when the employee has one) and §18.3 per employee (the invite email is sent when the employee has one; a failed email does not void the link); legacy decisions LIF-02, ID-05. | `auth` | idea | SA | — |
| HR core | One-time migration from Talenta: a script that reads a CSV export and creates the employee records; no import screen. Input: legacy HRIS PRD §16; legacy decision ID-03. | `employee` | idea | SA | — |
| HR core | Bulk account creation by invite link: select employees (up to 200 per run), skip the ones that cannot get a link, download the link list as XLSX. Input: legacy HRIS PRD §18.3. | `employee`, `user` | idea | SA | — |
| HR core | Server-side name tidy-up before save (spacing, capital letters, fixed exceptions) and a one-time dry-run script for stored data. Input: legacy HRIS PRD §17. | `employee`, `organization` | idea | SA | — |
| Attendance | Privacy notice versions and employee acknowledgement before normal attendance. Input: issue #19 (closed draft); legacy decision PRV-01 (the legacy used a plain mandatory-read announcement instead). | `privacy-notice` | implemented | - | [`docs/modules/privacy-notice/`](../modules/privacy-notice/README.md) (design APPROVED 2026-12-23; plan [`2026-12-22-calendar-privacy`](../plans/2026-12-22-calendar-privacy.md)). Follow-up branch `feature/calendar-import` builds the employee page in the employee shell (T40) |
| Attendance | Work locations with versioned geofences and GPS accuracy limits. Input: issue #20 (closed draft); the geofence stays per work location (user decision 2026-12-23). Legacy input to combine: HRIS PRD §6.1 (mode "Lokasi" with zones, or mode "Fleksibel" with no zone check; a used version is locked) and §6.2 (per-employee exception for a date range, with a reason, for example a temporary flexible mode). | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Work schedules per location, division, position, and employee: fixed, flexible, and shift patterns. Input: issue #21 (closed draft); legacy HRIS PRD §5.1–5.4. | `schedule` | implemented | - | [`docs/modules/schedule/`](../modules/schedule/README.md) (DESIGN approved); [plan](../plans/2026-12-22-schedule.md) on `feature/schedule`. Follow-up branch `feature/schedule-import` builds the assignment CSV import (T43 to T54) |
| Attendance | Online Clock In/Out with a live selfie, GPS, server time, idempotent submit, and an evidence checksum. Input: issue #23 (closed draft), checksum from #10; legacy HRIS PRD §7.1, §7.2, §7.5. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Break tracking: Start Break and End Break buttons, one general allowance (45 minutes), a flag above the allowance, no deduction. Input: legacy HRIS PRD §7.4; legacy decision ATT-02, ATT-12. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Daily attendance status: late, missing Clock In, missing Clock Out, rebuildable projection. Input: issue #24 (closed draft); legacy HRIS PRD §7.3. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Anomaly review queue for managers and HR. Input: issue #25 (closed draft); legacy HRIS PRD §7.6. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Attendance history per month with filters (employee, department, work type, city) for the employee, the manager in scope, HR, and Admin. Input: legacy HRIS PRD §7.7 (first paragraph: employee, manager in scope, HR, and Admin access; ▶ Keputusan 2026-11-03 and 2026-11-05: the filters employee, department, work type, city, and month). | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Attendance exceptions and corrections: the manager (Atasan) decides an employee request; HR corrects attendance directly with a mandatory reason, and the correction goes to the activity log (user decision 2026-12-23). Input: issue #26 (closed draft); legacy HRIS PRD §8.1–8.3 (reason of 10–1,000 characters; an HR cannot correct their own attendance); legacy decisions CAS-05, CAS-06, CAS-07. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Daily reconciliation with the legacy attendance system and pilot monitoring. Input: issue #30 (closed draft); legacy HRIS PRD §16, §11.5 (data pull for the parallel-run comparison). | `attendance` | idea | SA | deferred (assumption A3): [`attendance`](../modules/attendance/README.md) |
| Attendance | Schedule and attendance rules for production employees. Input: issue #31 (closed draft). | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Store shift schedules with conflict checks. Input: issue #32 (closed draft); legacy HRIS PRD §5.3. | `schedule` | implemented | - | [`docs/modules/schedule/`](../modules/schedule/README.md) (DESIGN approved); [plan](../plans/2026-12-22-schedule.md) on `feature/schedule`. Follow-up branch `feature/schedule-import` builds the assignment CSV import (T43 to T54) |
| Attendance | Holiday calendar, collective leave, substitute workdays, and mall calendar. Input: issue #33 (closed draft); legacy HRIS PRD §5.5. | `calendar` | implemented | - | [`docs/modules/calendar/`](../modules/calendar/README.md) (design APPROVED 2026-12-23; plan [`2026-12-22-calendar-privacy`](../plans/2026-12-22-calendar-privacy.md)). Follow-up branch `feature/calendar-import` builds the entry import and the source CSV rework (T48 to T66) |
| Attendance | Calendar CSV import: extra holidays, special work days, and half days per company or location through the same approval as a manual change, and the source CSV moved to template, preview, review, and a job. Input: user requirement 2026-12-23; decisions Q-IMP1 to Q-IMP9. | `calendar` | implemented | - | [`2026-12-22-calendar-privacy`](../plans/2026-12-22-calendar-privacy.md) follow-up T48 to T66 (branch `feature/calendar-import`; start bundle 2026-12-23, mode 1; integrated at O7, QA deferred) |
| Attendance | Schedule assignment CSV import: pattern assignments to many targets (company, location, division, position, employee type, employee) from one file, with a template, a review of every row, and a job with progress. Input: user requirement 2026-12-23; answers Q-I1 (name key), Q-I2 (valid rows only), Q-I3 (`schedule:manage`), Q-I4 (no roster CSV). | `schedule` | implemented | - | [`docs/modules/schedule/`](../modules/schedule/README.md); [`2026-12-22-schedule`](../plans/2026-12-22-schedule.md) follow-up T43 to T55 (branch `feature/schedule-import`; built 2026-12-23) |
| Attendance | WIB, WITA, and WIT time zones and cross-midnight shifts. Input: issue #34 (closed draft). | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Selfie and GPS retention: a daily job deletes them 6 months after the work date, unless an open request refers to them. Time, classification, and correction records stay. Input: legacy HRIS PRD §15.3; legacy decisions PRV-03, PRV-06. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Attendance | Attendance data pull for any date range (up to 366 days, optional department) as a CSV file and a print PDF (no XLSX, user answer Q12), for HR and Admin only; it never contains selfie, GPS, or original time. Input: legacy HRIS PRD §11.5. | `attendance` | implemented | - | [`attendance`](../modules/attendance/README.md) (design 2026-12-23; plan [`2026-12-23-attendance`](../plans/2026-12-23-attendance.md); built 2026-12-23 on `feature/attendance`; QA review pending) |
| Time off | Leave balance ledger for annual and compensatory leave. Input: issue #35 (closed draft); legacy HRIS PRD §9.2, §9.3. | `leave` | idea | SA | — |
| Time off | Leave balance adjustment upload: XLSX or CSV with employee number and days, one reason for all rows, a preview, and one adjustment per row. Annual leave only. Input: legacy HRIS PRD §18.4. | `leave` | idea | SA | — |
| Time off | Leave, permission, and sick leave requests with documents. Input: issue #37 (closed draft); legacy HRIS PRD §9.1, §9.4. | `leave` | idea | SA | — |
| Time off | Permohonan: one module for employee requests of many kinds (leave, day off, absence, a one-day change of hours for a fixed or flexible employee, and others), with one approval flow. A one-day change of hours is out of `schedule` (it only holds the weekly grid). Input: user decision 2026-12-23 (schedule UX-Q7). | `permohonan` | idea | SA | — |
| Time off | Late arrival and early leave permission requests. Input: issue #38 (closed draft); legacy HRIS PRD §8.1, §8.2. | `leave` | idea | SA | — |
| Time off | Overtime orders and verified overtime. Input: issue #39 (closed draft); legacy HRIS PRD §10. | `overtime` | idea | SA | — |
| Time off | Store holiday work and compensatory leave. Input: issue #36 (closed draft); legacy HRIS PRD §9.3, §10; legacy decision ATT-03. | `overtime` | idea | SA | — |
| Time off | Business travel orders and attendance during travel. Input: issue #40 (closed draft). Combine with the legacy simplification (legacy decision HR-10; PRD §6.2, §8.1, §9.1): HR sets a temporary location exception, and the employee uses the leave type "tugas luar". Letters and costs stay outside HRIS. | `travel` | idea | SA | — |
| Payroll | Payroll period, blocker reconciliation, and snapshot freeze. Input: issue #41 (closed draft); legacy HRIS PRD §11.1, §11.2 (attendance period and lock). | `payroll` | idea | SA | — |
| Payroll | Payroll export to XLSX and PDF. Input: issue #42 (closed draft); legacy HRIS PRD §11.3, §11.5 (attendance recap and data pull). | `payroll` | idea | SA | — |
| Payroll | Payroll adjustment after payment. Input: issue #43 (closed draft); legacy HRIS PRD §11.4 (correction shown in the next period recap). | `payroll` | idea | SA | — |
| Payroll | Versioned employee salary data in the highly restricted data class. Input: issue #55 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payroll components and formulas from Settings. Input: issue #56 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Work-hour and attendance summary for payroll. Input: issue #57 (closed draft); legacy HRIS PRD §11.3. | `payroll` | idea | SA | — |
| Payroll | Payroll calculation run per period. Input: issue #58 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Pay conditions for overtime, lateness, absence, and holiday work. Input: issue #59 (closed draft). | `payroll` | idea | SA | — |
| Payroll | PPh 21 income tax and BPJS social security. Input: issue #60 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Employee payslip. Input: issue #61 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payment export and payroll reports. Input: issue #62 (closed draft). | `payroll` | idea | SA | — |
| Employee lifecycle | Cross-functional onboarding. Input: issue #49 (closed draft). Combine with the legacy simplification (legacy decision LIF-01; PRD §3.3): HR creates the employee, then creates the account by invite link; the system tracks no staged task per role. | `lifecycle` | idea | SA | — |
| Employee lifecycle | Offboarding and immediate termination. Input: issue #51 (closed draft); legacy HRIS PRD §3.3; legacy decision LIF-03. | `lifecycle` | idea | SA | — |
| Employee lifecycle | Light asset register. Input: issue #50 (closed draft); legacy HRIS PRD §13. | `asset` | idea | SA | — |
| Employee lifecycle | Announcements with read acknowledgement. Input: issue #52 (closed draft); legacy HRIS PRD §14. | `announcement` | implemented | - | [`2026-12-22-announcement`](../plans/2026-12-22-announcement.md); [`docs/modules/announcement/`](../modules/announcement/README.md). HR screens, backend, and the three `me` endpoints are built. Follow-up branch `feature/announcement-employee`: the employee screens and the home card, after the employee shell is on `staging` |
| Employee lifecycle | Light disciplinary case management. Input: issue #53 (closed draft). Combine with the legacy position (legacy decisions DIS-01, DIS-02): no written sanction policy exists yet, so the legacy handled discipline outside HRIS. Discovery must decide the scope first. | `discipline` | idea | SA | — |

### Removed rows

A gap review against the legacy HRIS removed these idea rows (user decision 2026-12-23). Each line
names the legacy decision and the replacement rule. The closed draft issue number is the old row.

- #15 MFA, step-up, and MFA recovery: legacy decisions ID-08, ID-09, ID-10. Replacement: password login with a lockout after repeated failures; HR or Admin resets a password and the action goes to the audit log.
- #16 Activation without a company email by a one-time code: legacy decisions LIF-02, ID-05. Replacement: the new row "Account activation by invite link"; login by employee number or email.
- #17 Break-glass access: legacy decision ID-11. Replacement: HR and Admin see attendance evidence by role, and each selfie opening goes to the audit log.
- #22 One primary attendance device: legacy decision ATT-16. Replacement: selfie, GPS, and server time are enough. Fake-location detection stays an open decision (legacy OD-02).
- #27 Attendance appeal with an independent reviewer: legacy decisions CAS-08, CAS-09, CAS-10. Replacement: the employee may submit again once with more information, and HR decides finally.
- #28 Case-bound access to selfie and raw GPS: legacy decision CAS-11. Replacement: HR, Admin, and the manager who reviews a request see selfie and GPS directly; each opening goes to the audit log.
- #29 Data holds and retention dry-run: legacy decisions PRV-03, PRV-04, PRV-05. Replacement: the new row "Selfie and GPS retention" with one fixed rule.
- #54 Offline attendance packages: legacy decision ATT-17. Replacement: a network failure goes through a manual attendance request.

The decision record of the legacy alignment, one table per module, is
[`legacy-alignment.md`](legacy-alignment.md).

Add a row before the design session starts. Rename nothing after a module folder exists: the
module name is the key.

## Design session scope

A design session can take one of two scopes. Say which one in the `feature-design` batch.

| Scope | When | Output |
|---|---|---|
| `product` | A new product area with several modules, designed together so the contracts agree from the start | One row per module here; one `docs/modules/<module>/` folder per module; shared entities named once in `data.md` of the owning module |
| `module` | One module, for example a new report or a change to the leave request flow | One row here; one module folder |

Both scopes produce the same module docs. The plan that follows may cover one module or the
whole area (`docs/team.md` → Rules that change from `solo`).
