# Modules

One folder per module, for the backend and the frontend together. Rules and templates:
`.agents/skills/module-documentation/`. Product vocabulary: `docs/product-context.md`.

The modules below existed before this flow. Their docs are legacy and stay where they are:
`apps/api/docs/application/<module>/` (API and frontend integration). A new module, or the next change to an existing module, writes
`docs/modules/<module>/` with `module-documentation`. Use the legacy docs as input; do not copy
them in full.

| Module | Status | Purpose | Docs |
|---|---|---|---|
| `auth` | implemented | Login, token refresh, logout (PASETO) | legacy: `apps/api/docs/auth/`, `apps/api/docs/AUTH.md`; new features: [`auth/`](auth/README.md) (refresh token retention and session persistence, implemented; QA open) |
| `rbac` | implemented | Roles, divisions, positions, accounts, permission keys | legacy: `apps/api/docs/application/rbac/`; new features: [`rbac/`](rbac/README.md) (editor UX and hidden Divisions, implemented; company access scope delta, implemented) |
| `settings` | implemented | Business parameters with scoped, effective-dated versions; maker–checker; approval workflows; templates; master data (companies, locations, reference lists); company access (ADR 0035, ADR 0036) | [`settings/`](settings/README.md) |
| `user` | implemented | User management | legacy: `apps/api/docs/application/user/`; new: [`user/`](user/README.md) (company access scope of `user`, `rbac`, `activity-log`, implemented) |
| `me` | implemented | Own profile, address, signature | legacy: `apps/api/docs/application/me/`; new features: [`me/`](me/README.md) (WebP image storage, implemented) |
| `me/notification` | implemented (with Web Push) | Topbar bell: own notifications, unread count, mark read; modules write through `platform/notify`. Web Push adds a device notification: subscriptions, River send jobs, Settings parameters. Quiet hours defer or drop a push inside a daily window (Settings tab "Jam Tenang") | [`notification/`](notification/README.md) |
| `activity-log` | implemented | Activity log of mutations | legacy: `apps/api/docs/application/activity-log/`; new: [`activity-log/`](activity-log/README.md) (365-day retention, manual clean limit: implemented; company access scope delta, implemented) |
| `act-as` | implemented | A granted account works as a lower-ranked account in the chosen Divisions | [`act-as/`](act-as/README.md) (company scope of the targets, BR15, implemented) |
| `employee` | implemented (with CSV import and the password deadline, `employee-import`) | Employee record, number, state machine, account creation (`hr-core`; backoffice shell, [ADR 0037](../architecture/0037-two-shells-one-web-app.md)); CSV import with approval, auto-disable of default-password accounts | [`employee/`](employee/README.md) |
| `organization` | implemented | Assignments, contracts, contract types, reporting line, division and position lookups (`hr-core`) | [`organization/`](organization/README.md) |
| `schedule` | implemented (the assignment CSV import is a follow-up on `feature/schedule-import`) | Work patterns by scope, store rosters with conflict checks, planned-work reader, minimal employee shell ([ADR 0039](../architecture/0039-employee-shell-minimal.md)) | [`schedule/`](schedule/README.md) |
| `announcement` | ready (design written, plan not yet) | Announcements with a recipient snapshot, immutable versions, limited Markdown text, and acknowledgement of the exact version; HR screens (backoffice shell) and `/me/announcements` plus a home card (mobile-only employee shell, route group `(employee)` of ADR 0039 from the schedule pipeline) | [`announcement/`](announcement/README.md) |
| `import-platform` | planned | Shared CSV import parts: Go reader and run record (`platform/csvimport`, `platform/importrun`), shared contract schemas, web upload, template, progress, and row error parts. No route of its own | [`import-platform/`](import-platform/README.md) |
| `calendar` | planned (design written 2026-12-22) | Work calendars per company, holiday source sync, location links, approved change requests; reader `platform/calendar` | [`calendar/`](calendar/README.md) |
| `privacy-notice` | planned (design written 2026-12-22) | Versioned privacy notice, review chain, employee acknowledgement, compliance reader for attendance | [`privacy-notice/`](privacy-notice/README.md) |
| `attendance` | implemented | Clock In and Clock Out with GPS, a live selfie, and server time; breaks; daily status and anomalies; corrections; versioned zones per work location; evidence retention; data pull. Employee pages are mobile only | [`attendance/`](attendance/README.md) (plan [2026-12-23-attendance](../plans/2026-12-23-attendance.md)) |
| `master` | implemented | Read-only user lookup for pickers (`GET /api/app/master/users`) | legacy: `apps/api/docs/application/master/` |
| `permohonan` | implemented (plan [2026-12-24-time-off](../plans/2026-12-24-time-off.md)) | Employee requests: time off, day change, attendance fix, cancellation; Atasan and HR approval queue; HR on behalf | [`permohonan/`](permohonan/README.md) |
| `leave` | implemented (plan [2026-12-24-time-off](../plans/2026-12-24-time-off.md)) | Leave balance ledger (annual and compensatory), grant and expiry jobs, leave types list, adjustment and CSV upload | [`leave/`](leave/README.md) |
| `overtime` | implemented (plan [2026-12-24-time-off](../plans/2026-12-24-time-off.md)) | Overtime orders with employee acceptance, HR verification of the real time, holiday work credit | [`overtime/`](overtime/README.md) |

Cross-module docs in this folder:

| File | Status | Purpose |
|---|---|---|
| [`table-reports.md`](table-reports.md) | pattern | CSV and print contract for list datasets; no HRIS dataset yet |
| [`navigation.md`](navigation.md) | implemented | Shared shell menu search; review outcomes and readiness are recorded in its plan ledger |
| [`settings/delta-time-off.md`](settings/delta-time-off.md) | implemented | Time off area: approver kind `ATASAN`, scope level `leave_type`, catalog keys, processes, placement and approval platform notes |
| [`attendance/delta-time-off.md`](attendance/delta-time-off.md) | implemented | Time off area: port wiring, effective punch reader, time off reader, `EXCUSED` status |
| [`schedule/delta-time-off.md`](schedule/delta-time-off.md) | implemented | Time off area: day exception table and the day change applier port |
