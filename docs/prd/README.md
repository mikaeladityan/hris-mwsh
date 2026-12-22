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
| Platform | Data retention: rolling 365-day activity log | `activity-log` | implemented | - | — |
| Platform | Backend in Go (`net/http`) and the web app as a BFF with a Redis session | all | implemented | - | [`2026-12-21-be-golang-bff`](../plans/2026-12-21-be-golang-bff.md) |
| Platform | Roles, divisions, positions, accounts, permissions | `rbac` | implemented | - | [`docs/modules/rbac/`](../modules/rbac/README.md); [plan](../plans/2026-12-21-division-name-unique.md) approved 2026-12-21 (mode 1) (legacy: `apps/api/docs/application/rbac/`) |
| Platform | User management | `user` | implemented | - | — (legacy: `apps/api/docs/application/user/`) |
| Platform | Own profile, address, signature | `me` | implemented | - | — (legacy: `apps/api/docs/application/me/`) |
| Platform | Activity log | `activity-log` | implemented | - | — (legacy: `apps/api/docs/application/activity-log/`) |
| Platform | Activity log bounded list count and stable order (#441) | `activity-log` | qa | QA | [`2026-11-25-activity-log-bounded-count`](../plans/2026-11-25-activity-log-bounded-count.md) |
| Platform | Act-as: a granted account works as a lower-ranked account in the chosen Divisions, with the target's permissions | `act-as` | implemented | - | [`2026-11-17-act-as`](../plans/2026-11-17-act-as.md) ([`docs/modules/act-as/`](../modules/act-as/README.md)) |
| Platform | Table reports: CSV and print for list screens | cross-module | implemented | - | — ([`docs/modules/table-reports.md`](../modules/table-reports.md)) |
| Platform | Mutation outcome states: uncertain write, safe replay, refresh failure after success | `web` | implemented | - | ADR 0015 |
| Platform | Settings module: versioned business parameters with scoped values (company, location, division, position, employee type, employee), master data, approval flows, templates, and maker–checker; no hardcoded business values. Input: issue #11 (closed draft). | `settings` | implemented | - | [`docs/modules/settings/`](../modules/settings/README.md); [plan](../plans/2026-12-22-settings.md) approved 2026-12-22 (mode 1) on `feature/settings`; contract lock `d6d69ec` |
| Platform | Settings category view: parameters grouped per category with readable names; each feature module declares the category of its parameters; the flat list stays as "Semua Parameter". Build with the first feature module that registers real parameters. Input: `docs/modules/settings/README.md` → Clarifications U1 | `settings` | idea | SA | — |
| Platform | Company access scope in `user`, `rbac`, and `activity-log`: filter accounts, Jabatan, and log rows by the company access list before employee or salary data arrives. Input: `docs/modules/settings/README.md` → Clarifications Q24 | `user`, `rbac`, `activity-log` | idea | SA | — |
| Platform | Sensitive data protection: one data class per field, field encryption at rest, masking with an audited reveal, access audit, log redaction, export control, and private file access audit. Input: issue #63 (closed draft), file access audit from #10. | `data-protection` | idea | SA | — |
| Platform | Web Push as a supplement to in-app notifications. Input: issue #10 (closed draft). | `notification` | implemented | - | [`2026-12-22-web-push`](../plans/2026-12-22-web-push.md) ([`docs/modules/notification/`](../modules/notification/README.md)); approved 2026-12-22 (mode 1) |
| Platform | Quiet hours for Web Push: a deployment time zone and quiet-hour parameters in Settings, and the delivery rule (suppress or defer). Input: `docs/modules/notification/README.md` → Clarifications Q3 | `notification`, `settings` | idea | SA | — |
| HR core | Employee record separate from Account: employee number, employment states, minimum data before activation. Input: issue #12 (closed draft). | `employee` | implemented | - | [`docs/modules/employee/`](../modules/employee/README.md); [plan](../plans/2026-12-22-hr-core.md) approved 2026-12-22 (mode 1) on `feature/hr-core`; records done 2026-12-22 (solo mode, QA deferred by the user) |
| HR core | Work locations, contracts, employee types, and versioned assignments; divisions and positions already exist. Input: issue #13 (closed draft). | `organization` | implemented | - | [`docs/modules/organization/`](../modules/organization/README.md); [plan](../plans/2026-12-22-hr-core.md) approved 2026-12-22 (mode 1) on `feature/hr-core`; records done 2026-12-22 (solo mode, QA deferred by the user) |
| HR core | Simplified RBAC: reference data through `/lookups/*` without a permission key, data scope, data classes, delegation; remove `master:user:read` and the manage-key read of divisions and positions. Input: issue #14 (closed draft). | `rbac` | idea | SA | — |
| HR core | MFA, step-up authentication, and MFA recovery approved by two people. Input: issue #15 (closed draft). | `auth` | idea | SA | — |
| HR core | Account activation without a company email: in-person verification and a one-time code. Input: issue #16 (closed draft). | `auth` | idea | SA | — |
| HR core | Break-glass access: time-bound grant with a reason, notification, and a review by another person. Input: issue #17 (closed draft). | `rbac` | idea | SA | — |
| HR core | Employee import from Excel: staging, validation, duplicate match, HR review, approval. Input: issue #18 (closed draft). | `employee` | idea | SA | — |
| Attendance | Privacy notice versions and employee acknowledgement before normal attendance. Input: issue #19 (closed draft). | `privacy-notice` | idea | SA | — |
| Attendance | Work locations with versioned geofences and GPS accuracy limits. Input: issue #20 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Work schedules per location, division, position, and employee: fixed, flexible, and shift patterns. Input: issue #21 (closed draft). | `schedule` | idea | SA | — |
| Attendance | One primary attendance device per employee. Input: issue #22 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Online Clock In/Out with a live selfie, GPS, server time, idempotent submit, and an evidence checksum. Input: issue #23 (closed draft), checksum from #10. | `attendance` | idea | SA | — |
| Attendance | Daily attendance status: late, missing Clock In, missing Clock Out, rebuildable projection. Input: issue #24 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Anomaly review queue for managers and HR. Input: issue #25 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Attendance exceptions and corrections with maker–checker. Input: issue #26 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Attendance appeal with an independent reviewer. Input: issue #27 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Case-bound access to selfie and raw GPS evidence. Input: issue #28 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Data holds and a retention dry-run for selfie and GPS. Input: issue #29 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Daily reconciliation with the legacy attendance system and pilot monitoring. Input: issue #30 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Schedule and attendance rules for production employees. Input: issue #31 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Store shift schedules with conflict checks. Input: issue #32 (closed draft). | `schedule` | idea | SA | — |
| Attendance | Holiday calendar, collective leave, substitute workdays, and mall calendar. Input: issue #33 (closed draft). | `calendar` | idea | SA | — |
| Attendance | WIB, WITA, and WIT time zones and cross-midnight shifts. Input: issue #34 (closed draft). | `attendance` | idea | SA | — |
| Attendance | Offline attendance packages with mandatory review. Input: issue #54 (closed draft). | `attendance` | idea | SA | — |
| Time off | Leave balance ledger for annual and compensatory leave. Input: issue #35 (closed draft). | `leave` | idea | SA | — |
| Time off | Leave, permission, and sick leave requests with documents. Input: issue #37 (closed draft). | `leave` | idea | SA | — |
| Time off | Late arrival and early leave permission requests. Input: issue #38 (closed draft). | `leave` | idea | SA | — |
| Time off | Overtime orders and verified overtime. Input: issue #39 (closed draft). | `overtime` | idea | SA | — |
| Time off | Store holiday work and compensatory leave. Input: issue #36 (closed draft). | `overtime` | idea | SA | — |
| Time off | Business travel orders and attendance during travel. Input: issue #40 (closed draft). | `travel` | idea | SA | — |
| Payroll | Payroll period, blocker reconciliation, and snapshot freeze. Input: issue #41 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payroll export to XLSX and PDF. Input: issue #42 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payroll adjustment after payment. Input: issue #43 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Versioned employee salary data in the highly restricted data class. Input: issue #55 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payroll components and formulas from Settings. Input: issue #56 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Work-hour and attendance summary for payroll. Input: issue #57 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payroll calculation run per period. Input: issue #58 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Pay conditions for overtime, lateness, absence, and holiday work. Input: issue #59 (closed draft). | `payroll` | idea | SA | — |
| Payroll | PPh 21 income tax and BPJS social security. Input: issue #60 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Employee payslip. Input: issue #61 (closed draft). | `payroll` | idea | SA | — |
| Payroll | Payment export and payroll reports. Input: issue #62 (closed draft). | `payroll` | idea | SA | — |
| Service desk | IT ticket core: submission, approval, and workflow. Input: issue #44 (closed draft). | `ticket` | idea | SA | — |
| Service desk | Ticket priority and first-response SLA. Input: issue #45 (closed draft). | `ticket` | idea | SA | — |
| Service desk | Ticket ETA, milestones, and internal workload dashboard. Input: issue #46 (closed draft). | `ticket` | idea | SA | — |
| Service desk | Ticket comments and attachments. Input: issue #47 (closed draft). | `ticket` | idea | SA | — |
| Service desk | Anonymous ticket queue dashboard. Input: issue #48 (closed draft). | `ticket` | idea | SA | — |
| Employee lifecycle | Cross-functional onboarding. Input: issue #49 (closed draft). | `lifecycle` | idea | SA | — |
| Employee lifecycle | Offboarding and immediate termination. Input: issue #51 (closed draft). | `lifecycle` | idea | SA | — |
| Employee lifecycle | Light asset register. Input: issue #50 (closed draft). | `asset` | idea | SA | — |
| Employee lifecycle | Announcements with read acknowledgement. Input: issue #52 (closed draft). | `announcement` | idea | SA | — |
| Employee lifecycle | Light disciplinary case management. Input: issue #53 (closed draft). | `discipline` | idea | SA | — |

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
