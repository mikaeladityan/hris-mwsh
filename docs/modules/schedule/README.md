# Schedule

Status: designed (2026-12-23, solo mode); no plan yet. Items are `planned` until a plan lands.
Owner modules: backend `apps/api/internal/modules/schedule/`, contract `packages/contract/openapi/paths/schedule.yaml`, form schemas `packages/shared/src/schedule/`, frontend `apps/web/src/features/schedule/` (routes in `apps/web/src/app/(application)/schedule/` and, for "Jadwal Saya", in the new employee shell group `apps/web/src/app/(employee)/`)
Shared code: reader `apps/api/internal/platform/plannedwork/`. The self-service route is in module `me` (`GET /api/app/me/schedule`).
Base path: `/api/app/schedule`
Design files: [ui.md](ui.md), [api.md](api.md), [data.md](data.md), [flow.md](flow.md); [ADR 0039](../../architecture/0039-employee-shell-minimal.md)
Plans: none yet
Design scope: `product` (`docs/prd/README.md` → Design session scope). Tier Full. One module, two PRD rows.

## Purpose

Schedule says when each employee is planned to work. It holds work schedules (fixed, flexible, and
shift patterns) assigned by scope, and store shift schedules (rosters) that a Store Head prepares, a
Manager approves, and HR locks. Attendance, leave, overtime, and payroll read one answer: the planned
work of an employee on a date.

## Problem and impact

- Problem: HRIS has no planned work time. Attendance (PRD rows `attendance`) cannot tell late from on time,
  and a store cannot plan its rotating shifts. The old system keeps the three groups (office, production,
  store) in separate rules (`/tmp/next/input-analisis.md` §I rows 35–43).
- Who has it: HR operations (set the work schedules), Store Heads (prepare shifts), Managers (approve),
  employees (need to know when they work), and every module that needs "planned work by date".
- Outcome: HR defines work schedule patterns and assigns them to a scope. A Store Head drafts a roster, a
  Manager approves it, and HR locks it. A reader returns the planned work of an employee on a date, with
  the ids of the records that it used. A change never rewrites a date that has begun.
- Success signal: a double shift for one employee on one date is refused; an employee without a weekly
  day off is flagged; two matching schedules never pick one silently; an old date returns the same answer
  after any later change; no business value is in code (issues #21 and #32 acceptance criteria).
- Non-goals (neighbors only; Q-rows below confirm):
  - Clock In/Out, daily status, late rules, anomalies, corrections (`attendance`, #23–#27).
  - Holiday and mall day entries, collective leave, the half-day entry (`calendar`; this module reads them).
  - Overtime orders and holiday-work compensation (`overtime`, #36, #39). Leave balances and requests (`leave`).
  - Geofences and location groups (#20). Production attendance rules and late tolerance (#31).
  - Time zone masters: `locations.time_zone` stays in `settings`.
  - Payroll work-hour summary (#57). Schedule only supplies the planned hours.
- Affected modules and data: new module `schedule`; reads `organization` (effective placement, location,
  employee type), `employee` (state), `settings` (parameters, workflow, reference lists, company access
  list), `calendar` (day entries; depends on `feature/calendar-privacy`); River worker (lock, reminders);
  `apps/web` (new screens, sidebar entry). Pipelines that run now: `company-access-scope` (scope helper),
  `employee-import` (employee rows), `calendar-privacy` (calendar reader and the shared step runner). Name them in the design; do not design their scope.

## Codebase findings

Exists:
- Location with an IANA time zone and a company: `apps/api/migrations/00003_settings.sql:81-106` (`time_zone` at line 89, format CHECK at line 102).
- Settings reader resolves a value from employee → employee type → position → division → location → company → global, returns the version id, and never returns a value from code: `docs/modules/settings/README.md` BR5–BR7; `apps/api/internal/platform/settings/reader.go:17-34` (`Subject`, `Resolved`, `ErrNoValue`).
- The reader subject comes from the effective assignment on a business date: `apps/api/internal/platform/settings/subject.go:33`, `apps/api/internal/platform/placement/effective.go:25`.
- Parameter value types: integer, decimal, boolean, text, enum, object: `apps/api/internal/platform/settings/catalog.go:60-73`.
- Assignment rows hold division, position, location, employee type, work arrangement (`Full WFO`, `Hybrid`), and manager, with a period and priority; no overlap per priority by `EXCLUDE USING gist`: `docs/modules/organization/README.md` BR1–BR4, BR15; `docs/modules/organization/data.md:32`. The arrangement is data only; attendance uses it later (BR15).
- Employee states DRAFT, PRE_ONBOARDING, ACTIVE, SUSPENDED, OFFBOARDING, INACTIVE, CANCELLED: `apps/api/migrations/00006_employee.sql:10`. Contracts have a period and a status: `apps/api/migrations/00007_organization.sql:107`.
- Settings workflow: ordered steps, approver by permission key, time limit, escalation, versioned per company; a request copies the steps at submit: `docs/modules/settings/README.md` BR21–BR23.
- Permission levels (view, manage, full) and `depends_on`: `packages/contract/permissions.yaml:1-45`; `docs/modules/rbac/README.md` BR1 (L243).
- Maker–checker and "begun date is immutable" patterns: Settings BR9–BR12, BR15; Organization BR8–BR10.
- Calendar design (branch `feature/calendar-privacy`, not on staging yet): entries with effect OFF, WORK, or HALF and a day type; HALF holds a work-from and/or work-until local time; the reader returns entry ids; weekly patterns, shifts, breaks, and deductions belong to `schedule` which intersects the HALF bounds with the shift (`docs/modules/calendar/README.md` BR2, BR13, BR15, BR28, AC44).

Reuse: `platform/settings` reader and catalog, `platform/placement` effective read, company scope helper, `EXCLUDE USING gist` + `daterange`, `platform/notify`, River, `activity.Writer`.

Affected: `settings` (new parameters, new reference lists, new workflow process; no code change in the Settings module), `organization` and `employee` (read only), `calendar` (read only), sidebar config.

Not found:
- No work schedule, shift, roster, rest-day, or planned-work code, table, endpoint, or doc on staging (`rg -i "shift|roster|work_schedule" apps packages` finds only the unrelated `shift` verbs in UI code; checked with the CodeGraph and `rg` in this worktree).
- No attendance module. No leave module. `calendar` exists only as a design on another branch.
- No store entity: a store is a `location` of the type that a deployment names (`location_type` list). The "List of stores, addresses, coordinates, and time zones" decision (issue #32) is deployment data, not code.
- Development data: not read. No employee or schedule data exists for this module; a worker does not run `psql`.

Practice (accessed 2026-12-23):
- Practice: Normal working time is 7 hours a day and 40 hours a week for 6 workdays; the weekly rest is 1 day for 6 workdays and 2 days for 5 workdays; a worker rests at least 30 minutes after 4 hours of continuous work, and that rest is not working time. Source: UU 13/2003 Pasal 77 and 79 as changed by UU Cipta Kerja; PP 35/2021 Pasal 22, via Hukumonline, <https://www.hukumonline.com/klinik/a/begini-aturan-jam-istirahat-kerja-lt50f816c60eee1/>, and WageIndicator, <https://wageindicator.org/id-id/bekerja-di-indonesia/hukum-tenaga-kerja/jam-kerja/istirahat-kerja> [Likely: the primary text was not read; the sources differ on the amending law]. Consequence: the weekly-rest check is a conflict rule whose threshold is a Settings parameter, not a constant.
- Practice: The weekly rest need not fall on Saturday or Sunday; the employer picks the day. Source: Kemnaker, <https://jdih.kemnaker.go.id/berita/detail/waktu-istirahat-dan-cuti> [Likely]. Consequence: the rotating day off of a store is lawful; the check is "one day off in any 7 days", not "Sunday".
- Practice: Shift schedule software enforces a minimum rest between two shifts, and lets the administrator choose to warn or to block on a breach. Source: Infor WFM, "Rule: Minimum Consecutive Rest Between Shifts", <https://docs.infor.com/wfm/7.1.0/en-us/wfmolh/wfmscag/jvw1475662138205.html>; Employment Hero, "Manage schedule rules and warnings", <https://help.employmenthero.com/hc/en-ca/articles/17426696073103-Manage-schedule-rules-and-warnings> [Certain]. Consequence: each conflict rule has an on/off flag and a severity (BLOCK or WARN) in Settings (issue #32 "Active conflict check rules").
- Practice: Resolve a schedule by a fixed order from the most specific target to the least specific. Source: Oracle, "How an Individual's Schedule Is Identified", <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/how-an-individual-s-schedule-is-identified.html> [Certain]. Consequence: same order as the Settings reader (Q2).
- Practice: A date-effective row is added, never overwritten; a correction differs from an update. Source: Oracle HCM, Date Effectivity, <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/date-effectivity.html> [Certain]. Consequence: a locked roster is changed by a revision.
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` on a `daterange`. Source: PostgreSQL Range Types, <https://www.postgresql.org/docs/14/rangetypes.html> [Certain].
- Practice: The old deployment has three groups with different plans: office Mon–Fri 09:00–17:30 and Sat 09:00–15:30 with a 45-minute paid break; production Mon–Fri 08:00–16:30, Sat 08:00–14:30, no late tolerance; stores with Shift I 10:00–19:00, II 11:00–20:00, III 13:00–22:00 in local time, 6 workdays and 1 rotating day off, and one Bali exception (Shift III Sat–Sun 13:30–22:30 WITA). Source: `/tmp/next/input-analisis.md` lines 41–43. These are seed data of one deployment, not code (names are deployment data).

Recommendation: own tables for pattern definitions, scope assignments, and rosters (they are dated
records, like calendar entries); Settings holds the policy numbers, the conflict rule switches, the
roster approval workflow, and the lists. A reader returns the planned work of an employee on a date.

## Weak points of the request

1. **[Certain]** Issues #21 and #32 say "every parameter is read from Settings", but a shift pattern, a scope assignment, and a roster are dated records with many rows. Settings holds policy values, not dated business data (calendar made the same split: `docs/modules/calendar/README.md` overlap table). Q1 asks.
2. **[Certain]** Issue #21 lists the scope order company → location → division → position → employee. The Settings reader also has "employee type", and an assignment has an effective placement per date with priorities. Two orders in one product would confuse. Q2 asks.
3. **[Certain]** Issue #21 expects the status SCHEDULE_AMBIGUOUS "when two occurrences match". If assignments cannot overlap per target and the roster beats the pattern, ambiguity needs a real source, or it is dead code. Q2 states where it can occur.
4. **[Likely]** The roster (#32) and the work schedule (#21) both answer "what is planned on date D". Without a precedence rule, attendance gets two answers. Q2 asks.
5. **[Likely]** The calendar gives OFF, WORK, or HALF, but not the hours of a substitute workday. Schedule must say which hours apply. Q3 asks.
6. **[Likely]** "Store Head drafts, Manager approves, HR locks" is a 3-step flow on a whole roster. A single-employee correction on the day itself (sick, swap) cannot wait for it. Round 2 asks.
7. **[Guessing]** Cross-midnight rules (OD-025 in the analysis) are an open business decision; issue #34 already fixes that a cross-midnight shift is one occurrence on its start date. Schedule stores that. Attendance rules after midnight stay in `attendance`.
8. Not a weak point: the "no business value in code" rule matches the product; the document keeps invariants in code (status enums, begun-date immutability, no overlap).

No organization boundary or deployment isolation is assumed (S09). Company scope follows ADR 0035.

## Actors and permissions

Key names are a proposal; `feature-design` confirms them (L243). Levels follow `docs/modules/rbac/README.md`.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| HR schedule maker | Define patterns and shifts, assign a pattern to a scope | `schedule:manage` (manage; depends on `schedule:read`) | Companies in the access list; others 404 | planned (user Q6) |
| Schedule viewer | Read patterns, assignments, rosters, planned work | `schedule:read` (view) | Same | planned (user Q6) |
| Store Head | Draft, edit, and submit a roster; copy last week | `schedule:roster:manage` (manage; depends on `schedule:read`) | Company access list, and only the location of the effective placement (today) of the employee that owns the actor account; another location 404 | planned (user Q6) |
| Roster approver | Approve a submitted roster | `schedule:roster:approve` (full; depends on `schedule:read`); the submitter may approve (user, Q5) | Company access list | planned (user Q6) |
| HR locker | Lock a roster; start a revision; correct one entry of a started date | `schedule:roster:lock` (full; depends on `schedule:read`) | Company access list | planned (user Q6, Q7) |
| Employee | Read own planned work ("Jadwal Saya") | none (self-service) | Own rows only (S01, S05) | planned (user Q8) |
| Feature module (code) | Read the planned work of an employee on a date | none (in-process reader) | n/a | planned |
| Settings maker, checker | Change the parameters of this module | `settings:manage`, `settings:approve` (existing) | As Settings | planned |
| Master data administrator | Manage the lists of this module | `master-data:manage` (existing) | As Settings | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope:
- Work patterns of three types: FIXED, FLEXIBLE, SHIFT (BR1), versioned (BR2).
- Assignment of a pattern to a scope with a period (BR3) and the resolution order (BR4).
- Store rosters per location per week with the states DRAFT, SUBMITTED, APPROVED, LOCKED, revisions, and conflict rules (BR11–BR18).
- The reader of planned work per employee per date, with calendar intersection (BR5–BR10, BR19).
- Settings parameters, reference lists, and seeds of this module (BR20).
- Correction of one entry of a LOCKED roster on a started date (BR18).
- Read-only self-service screen "Jadwal Saya" and in-app notifications to the employee (BR22, BR23).
- Screens and list modes (user Q9): lists of patterns, assignments, and rosters are paged; the roster board is a week × employee grid; "Jadwal Saya" is a 14-day list without paging. `ui.md` records this per screen.

Out of scope (see Non-goals): attendance, holidays, overtime, leave, geofences, payroll hours, rotation generator (Q4), a staged Settings approval workflow (Q5), cross-store lending of an employee (ASSUMPTION A1).

## Business rules

Source "R1" means the round 1 answers of 2026-12-23, and "Qn" the round 2 answers (Clarifications). Status `planned` and `proposed` both mean "not built yet"; `proposed` rows are the agent's refinement of a user answer and the Ready stop confirms them. No row waits for an answer.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A work pattern has a name, a type FIXED, FLEXIBLE, or SHIFT, and a company. FIXED: per weekday a start time, an end time, a break (minutes and paid flag), or a day off. FLEXIBLE: per weekday a start range (earliest, latest), core hours, and a minimum work duration. SHIFT: a set of shift definitions (code, name, start, end, break minutes, paid flag, "ends next day" flag); a SHIFT pattern holds no per-weekday hours and gets its days from rosters. Times are local times, not UTC. | Issue #21 (pattern types); analysis lines 41–43; user R1 | service + DB CHECK | proposed |
| BR2 | CHANGED (user answer a, legacy §5.2): a pattern version that has begun at any location that uses it is locked: never edited, never cancelled. A change to it adds a version that starts on a date that has not begun. A version that has not begun may be edited in place (days or shifts, start date, substitute hours) or cancelled with a reason. Each edit writes one activity-log line with the values before and after. A new start date must be after today, after the start of the previous live version, and before the start of the next live version; the end of the previous version moves with it. The start date of a begun version never changes. "Begun" means the local date has been reached at any active location of the company, by the time zone of each location. | Settings BR9–BR11; Oracle date effectivity; user Q10 | service | planned |
| BR3 | A pattern assignment links one pattern to one target (company, location, division, position, employee type, or employee) for a period `[from, to)`. One target has at most one live assignment on a date. The target belongs to the company of the pattern. The start date must not have begun (BR2 meaning); there is no backdate. A change adds a new row and closes the previous row at the new start date. | Issue #21; PostgreSQL range types; user R1 (Q2), Q10 | DB exclusion + service | proposed |
| BR4 | For an employee and a date, the reader takes the effective placement of that date (`platform/placement`) and resolves the assignment by the order employee, employee type, position, division, location, company. It stops at the first level with a live assignment that covers the date. A division without its own assignment uses its nearest ancestor division. | Settings BR5, BR6; Oracle schedule resolution; user R1 (Q2) | reader | proposed |
| BR5 | A roster entry of the employee on the date, in a roster that is APPROVED or LOCKED, beats the pattern of BR4. A DRAFT or SUBMITTED roster never changes the answer. Within a roster chain the reader uses the current LOCKED revision, or the APPROVED revision when the chain has no LOCKED one (BR33, review r2-F2). | User R1 (Q2) | reader | proposed |
| BR6 | The reader answers one status: PLANNED (with the planned window), DAY_OFF, NO_SCHEDULE_MATCH, SCHEDULE_AMBIGUOUS (more than one live match at the winning level), or SUBSTITUTE_UNDEFINED (BR9). NO_SCHEDULE_MATCH carries a `reason`: NO_ASSIGNMENT (no assignment at any level and no roster entry), NO_ROSTER_ENTRY (the resolved pattern is of type SHIFT and no APPROVED or LOCKED roster entry exists for the date), NO_PATTERN_VERSION (the assignment exists but no live version of its pattern covers the date), or OUTSIDE_EMPLOYMENT (NEW, legacy §5.4: the date is outside the employment period, BR39). It never picks one match silently and never returns a value from code. | Issue #21 AC; user R1 (Q2, Q3); user D3 (reason NO_ROSTER_ENTRY); NO_PATTERN_VERSION is an agent addition for the edge where the version period has a gap | reader | planned |
| BR7 | The work date of an occurrence is the local date of its start in the time zone of the location. A shift that ends after midnight is one occurrence on its start date. The reader returns local start and end with the IANA zone, and the UTC instants. | Issues #21, #34; `locations.time_zone` | reader | proposed |
| BR8 | When the calendar entry of the date has the effect OFF, the reader answers DAY_OFF with the entry id, except when an APPROVED or LOCKED roster entry exists; that entry is returned and flagged `holiday_work`. | Calendar BR2, BR15; analysis line 213 | reader | proposed (needs calendar branch) |
| BR9 | When the calendar entry has the effect WORK and the pattern has a day off on that weekday, the planned window is the optional "substitute day hours" of the pattern. When that field is empty, the status is SUBSTITUTE_UNDEFINED and HR fills the day through a roster entry. | User R1 (Q3); [Guessing] for the field name | reader | proposed |
| BR10 | When the calendar entry has the effect HALF, the planned window is the intersection of the shift window and the work-from and work-until bounds. A break counts only when the window is longer than a Settings limit of continuous work (seed 4 hours). An empty intersection gives DAY_OFF with the reason HALF_DAY_NO_OVERLAP. | User R1 (Q3); calendar BR28; UU 13/2003 Pasal 79 (rest after 4 hours); break rule is ASSUMPTION A2 | reader | proposed |
| BR11 | A roster belongs to one location and one period. The period length is a Settings parameter (seed 7 days) and the start weekday is a Settings parameter. A location has at most one live roster per period (revisions replace each other, BR16). | User R1 (Q4) | DB unique + service | proposed |
| BR12 | A roster entry is an employee, a date, and a shift code or an explicit day off. One employee has at most one live entry per date across all rosters. The employee must belong to the company of the roster location (else 422). A placement at another location is the WARN rule PLACEMENT_MISMATCH of BR14, so a store may borrow an employee (ASSUMPTION A1). Two entries of one employee on one date in the same roster are forbidden by the unique key `(roster_id, employee_id, work_date)`. This is a fixed rule, not a Settings rule, and has no severity switch. A save body with such a pair answers 422 `DUPLICATE_ENTRY` and saves nothing (AC62, AC63). | Issue #32 ("double assignment refused"); ASSUMPTION A1; review s1-F1 | DB unique + service | proposed |
| BR13 | A roster has the states DRAFT, SUBMITTED, APPROVED, and LOCKED. Transitions: DRAFT → SUBMITTED (submit), SUBMITTED → DRAFT (return), SUBMITTED → APPROVED, APPROVED → LOCKED. Each transition is one atomic update that checks the old state; a second concurrent decision gets 409. | User R1 (Q5); issue #32; CWE-841 | service (atomic UPDATE) | proposed |
| BR14 | Conflict rules: EMPTY_SHIFT (CHANGED, answers c and d1: an employee whose resolved pattern on the date is of type SHIFT has no roster entry; an employee with a FIXED or FLEXIBLE pattern and no entry follows the pattern and gives no finding), DOUBLE_ASSIGNMENT, OVERLAP (two windows overlap, also across midnight), INACTIVE_EMPLOYEE (employee state not ACTIVE or no live contract on the date), WEEKLY_OFF_COUNT (CHANGED, user decision 3, was NO_WEEKLY_REST: the number of explicit days off of one employee in one week of the roster differs from the Settings value, seed exactly 1; the week length is a Settings parameter, seed 7, counted from the period start; one finding per employee per week), MIN_REST (less than the minimum hours between two shifts; Settings value), TIME_ZONE (the roster zone differs from the zone of the employee placement location), PLACEMENT_MISMATCH (the effective placement location of the employee on the date is not the roster location). CHANGED (user decision 3, legacy reference): the hard data conflicts DOUBLE_ASSIGNMENT, OVERLAP, and INACTIVE_EMPLOYEE are fixed BLOCK with no switch. The roster quality rules EMPTY_SHIFT (CHANGED, answer d1: was BLOCK), WEEKLY_OFF_COUNT, MIN_REST, TIME_ZONE, and PLACEMENT_MISMATCH are fixed WARN: Settings holds an on/off flag for each and the numbers, but no severity. A WARN never refuses a save or a submit. | Issue #32; user R1 (Q5); Infor, Employment Hero; PP 35/2021 Pasal 22; seeds are [Guessing] | service + seed | proposed |
| BR15 | A BLOCK finding refuses submit with 422 and the list of findings. A WARN finding never blocks `Simpan Draft`: the save goes through and the findings panel shows one warning per employee per week (CHANGED, user decision 3). A WARN finding lets submit pass only with a reason text for each rule that fired; the reason is stored (unchanged, user R1 Q5). The server computes the findings; the client never sends them. | User R1 (Q5) | service | proposed |
| BR16 | A LOCKED roster is never edited. A change creates a new revision: a DRAFT copy of the current LOCKED revision with revision number +1, allowed only when the chain has no open revision. It follows the same flow. The old revision stays current until the new one is LOCKED (CHANGED, review r2-F2: before, "the new one applies from its APPROVED state"; a chain with a current LOCKED revision now ignores an APPROVED revision until it locks, BR33). | Issue #32 BR; user R1 (Q5) | service | proposed |
| BR17 | The approver holds the approve key. The submitter may approve. Each step writes the activity log with the actor. | User R1 (Q5) | service + activity | proposed |
| BR18 | For a date that has not begun, a change to a LOCKED roster is a full revision (BR16). For a date that has begun, a holder of `schedule:roster:lock` corrects one entry of the LOCKED roster with a required reason, at most N days back from today in the zone of the roster location. N is a Settings parameter (seed 7). An older date answers 422. The new value is a shift code, a day off, or "Ikut pola" (BR37). The correction creates a new revision marked `correction` with the changed entry and the reason; the old revision stays. The correction revision is LOCKED at once by that actor (ASSUMPTION A5). Per roster chain (location and period start) the correction copies the latest LOCKED revision and replaces the one entry in one transaction under the roster chain lock. Readers use only the latest LOCKED revision of a chain, so a date has one effective entry (BR33, AC65). | User Q7; Settings BR9–BR12; Organization BR9–BR10; Oracle date-effective correction | service | planned |
| BR19 | The reader returns, for each answer: status, local start and end, zone, break minutes and paid flag, the assignment id, the pattern version id, the roster entry id and revision, and the calendar entry ids. A consumer that stores these ids keeps the answer that it used. It also answers a date range. | Issue #21 ("each transaction stores the version it used"); calendar BR13 | reader | proposed |
| BR20 | The code holds no business value. Settings holds: roster period length and start weekday, attendance time window before and after the planned start, flexible start and end limits, rest limits (BR14), the break limit (BR10), the rule switches, and the bulk fill limit in periods (BR36). The lists (shift definitions are pattern data, not a list). The only fixed values are invariants: the enums, the state machine, begun-date immutability, and no overlap. | Issues #21, #32 AC; user decision "no hardcode"; Settings BR35 | catalog seed + archtest | proposed |
| BR21 | An actor reads and writes patterns, assignments, and rosters only for companies in its company access list; others get 404. | ADR 0035; Settings BR26 | service | planned |
| BR22 | An employee reads only its own planned work ("Jadwal Saya") with no permission key: the next 14 days from today, each with the answer of the reader (BR19) and the calendar day entries. Only APPROVED or LOCKED rosters count. An account without an employee gets an empty answer, not an error. | User Q8; S05; analysis line 93 | service | planned |
| BR26 | Shell choice (ADR 0039, user design Q5). `GET /api/auth/me` returns an additive, nullable `employee_id` (the employee that owns the account). After login the web server picks the landing shell: an account that has at least one backoffice sidebar destination goes to `/` (backoffice); another account with an `employee_id` goes to `/me/schedule` (employee shell); an account with neither goes to `/` as today. No permission key selects a shell. The rule is UX; the API `RequirePerm` stays the authority (FS01). The forced password change (`must_change_password`) keeps working for every account: the guard sends an account with an `employee_id` to `/me/change-password` (employee shell) and an account without one to `/account/change-password` (backoffice). | User design Q5, Q8; ADR 0037 §3 | `apps/web` guard + auth contract | planned |
| BR27 | The employee shell is a second route group `(employee)` of the same web app, with the same session, CSRF, and CSP. It is mobile-only: one column, no desktop layout; on a wide screen the same column is centered. It has a top bar and a bottom navigation with three items: "Jadwal" (`/me/schedule`), "Pengumuman" (`/me/announcements`, owned by `announcement`), and "Akun" (opens `/me`, the page that lists Profil Saya, Alamat, Ubah Password, Pemberitahuan Privasi, Buka Backoffice, and Keluar). Its guard is the guard of the backoffice shell (a session, an active account, a forced password change). Pages in it: "Jadwal Saya" (this module), "Pengumuman Saya" (`announcement`), "Pemberitahuan Privasi" (`privacy-notice`, `/me/privacy-notice`), and "Profil Saya" (`/me`, `/me/address`, `/me/change-password`, photo, signature). An account that has no `employee_id` and opens the shell sees empty states for employee data, not an error. | User design Q6, Q8; D2; mobile-only decision 2026-12-23; ADR 0039 | `apps/web` route group | planned |
| BR28 | Each shell links to the other only when the account may use it: the backoffice account menu shows "Buka Aplikasi Karyawan" and "Jadwal Saya" when `employee_id` is set; the "Akun" page of the employee shell shows "Buka Backoffice" when the account has a backoffice destination. The backoffice account menu item "Profil Saya" opens `/account` for an account without `employee_id` and `/me` for one with it. | User design Q5, Q6, Q8 | `apps/web` | planned |
| BR29 | A web app manifest exists now (name, short name, icons, `start_url`, `display` standalone, theme and background colors from the tokens of `styles.css`), so the employee shell is installable. There is no service worker and no offline cache now; they come with `attendance` (issue #54) and its per-session cache rules. Employee shell pages keep the no-shared-cache headers of `userDataHeaders`. | User decision 2026-12-23 (PWA manifest now); ADR 0037 Consequences | `apps/web` + archtest | planned |
| BR30 | Profile pages move to the employee shell for an account with an `employee_id`: `/me`, `/me/address`, `/me/change-password` (mobile-only). An account without an `employee_id` uses the same pages and components as backoffice routes `/account`, `/account/address`, `/account/change-password`. One component set serves both route sets. The URL `/me` is the same path for both kinds of account (route groups add no path segment). The guard of `/me` and `/me/*` sends an account without `employee_id` to the matching `/account` path. An account with an `employee_id` that opens `/account/*` is redirected to the matching `/me` path. The old backoffice `/me` route is removed: it redirects by `employee_id` (with: the shell `/me`, without: `/account`). | User design Q8; mobile-only decision 2026-12-23 | `apps/web` routes + guard | planned |
| BR31 | A shell banner (an `Alert` at the top of the content area) tells an employee that must acknowledge the privacy notice, with a link to `/me/privacy-notice`; the banner and the page belong to `privacy-notice`. The item "Pemberitahuan Privasi" sits under "Akun". This module only provides the slot (BR27). | User decision 2026-12-23; `privacy-notice/ui.md` | `apps/web` shell layout | planned |
| BR23 | The system sends an in-app notification (`platform/notify`) to an employee when a roster with an entry of that employee becomes LOCKED, and when a LOCKED revision changes the shift or day off of that employee against the previous revision. It sends one notification per employee, roster, and revision. A re-run sends no second one. CHANGED (user decision 4, legacy had none): a correction revision notifies the employee whose entry changed, and the text names the changed dates and links to `/me/schedule`. The employee reads it in the employee shell (BR35). A change of a pattern version or an assignment does not notify (answer d2, final): only a roster lock, a revision lock, and a correction notify. | User Q8 | service + `platform/notify` | planned |
| BR24 | A holder of `schedule:roster:manage` writes the roster of a location only when that location is the location of the effective placement (today) of the employee that owns the actor account. An actor without an employee has no location and gets 404. A holder of `schedule:roster:lock` or `schedule:manage` is limited by the company access list only. | User Q6 | service | planned |
| BR25 | The key set is `schedule:read`, `schedule:manage`, `schedule:roster:manage`, `schedule:roster:approve`, `schedule:roster:lock` with the levels and dependencies of the actors table. | User Q6; rbac BR1 | `permissions.yaml` | planned |
| BR32 | `PUT /rosters/{id}/entries` is safe to retry. It takes an idempotency key. The first result is stored with the hash of the body. A retry with the same key and the same body returns the stored result, not `STALE_VERSION`. The same key with another body answers 409 `IDEMPOTENCY_KEY_REUSED`. | Review s3-F1; rule S11 | `schedule_requests` + service | planned |
| BR33 | Per roster chain (location and period start) at most one revision is LOCKED and current: the one with the highest revision number. Readers and conflict checks use only that revision. The first lock of revision 1 sets it current. A later lock flips the old row to not current and the new row to current in one transaction. A chain with no current revision reads its APPROVED revision (BR5). A correction is refused while an open revision exists (409 `REVISION_OPEN`). A correction or revision locks under the roster chain lock, so two effective entries for one employee and date never exist. The DB holds this as a partial unique index on `is_current` of LOCKED rows. | Review s3-F2; BR16, BR18 | DB partial unique + service | planned |
| BR34 | NEW (user decision 4, legacy rule): a roster entry for a date that already has attendance cannot change. `platform/plannedwork` declares a port that answers, for a batch of employee-and-date pairs, which pairs have attendance. The future `attendance` module implements it, and `internal/app` wires it (A08: `platform/` never imports `modules/`). No attendance table exists yet, so the default implementation answers "none" and nothing is blocked until `attendance` registers. `PUT .../entries`, the lock of a revision, and a correction call the port once per request (no query per row), inside the transaction after the roster locks. An entry that differs from the saved one on a date with attendance answers 422 `ATTENDANCE_EXISTS` with the cells and saves nothing. Unchanged entries pass. The correction of a date with attendance is refused the same way: the attendance correction belongs to `attendance`. How a concurrent clock-in waits for a roster save is the `attendance` design (ASSUMPTION A10). | User decision 4 (2026-12-23); legacy PRD §5.3 | service + port | planned |
| BR35 | NEW (user decision 4): the employee sees a schedule notification in the employee shell. The top bar shows a bell with the unread count, and the shell page `/me/notifications` lists the own notifications. Both use the existing `me/notifications` endpoints (no new endpoint). A schedule notice opens `/me/schedule`. | User decision 4 | `apps/web` shell + existing `me/notifications` | planned |
| BR36 | NEW (answer b, legacy §5.3): bulk fill. A holder of `schedule:roster:manage` fills many cells at once: employees (checkbox per row, select all), weekdays (one or more), and one value (a shift code, a day off, or "Ikut pola"). Range "Minggu ini saja" only fills cells on screen and saves with `Simpan Draft`. Range "Sampai tanggal" applies the value to every roster period from the shown period to that date. The range is at most N periods, including the shown one; N is a Settings parameter (seed 13). Here "week" means a roster period (BR11). For each period of the range the service creates a DRAFT roster (revision 1) when none exists, or fills the existing DRAFT. Each created roster keeps its own submit and approval. A period whose chain has a SUBMITTED, APPROVED, or LOCKED revision, or an open revision, is skipped and listed. A cell is skipped and counted when the date has attendance (BR34), or when the shift code does not exist in the SHIFT version of that period. Before the save, a preview returns the counts (cells that change, rosters to create, skipped cells by reason). Every employee of the request must be on the board list of the shown period (the employees that `candidates` and the board return for the location). One employee outside that list refuses the whole request with 422 `EMPLOYEE_NOT_ON_BOARD` and nothing is saved (answer d4, legacy rule). The screen disables "Sampai tanggal" while unsaved edits exist (legacy rule; the API has no code for it). The save writes the activity log once per roster. | User answers b and d4; legacy PRD §5.3 | service + `schedule_requests` | planned |
| BR37 | NEW (answer c, legacy §5.3): the cell value "Ikut pola" removes the roster entry of that date, so the pattern of BR4 applies. A roster holds no row for it; a cell without an entry is the same state. A day off stays an explicit entry. | User answer c | service | planned |
| BR38 | NEW (answer d3, legacy §5.1): shift hours are not versioned. A shift belongs to a SHIFT pattern version (BR1). A shift is used when its pattern version has begun (BR2), or when any roster entry in any roster state (DRAFT, SUBMITTED, APPROVED, LOCKED) references it. A shift that is not used may be changed or removed by editing its unbegun version (BR2). A used shift never changes its code, hours, or break, and is never removed: HR adds a new shift in a new version. A change that touches a used shift answers 422 `SHIFT_IN_USE`. The check runs under the roster entries lock of the company, taken before any chain lock (CHANGED, review d3-F1; data.md → Locks). A version edit takes only that company lock, so a save cannot slip in between the check and the change and no lock wait cycle exists. | User answer d3; legacy PRD §5.1 | service + FK RESTRICT | planned |
| BR39 | NEW (legacy §5.4, user policy "legacy is the reference"): the reader answers NO_SCHEDULE_MATCH with the reason OUTSIDE_EMPLOYMENT for a date before the join date or after the end of employment of the employee. The start is `employees.join_date`. CHANGED (review d3-F5, verified in `apps/api/migrations/00006_employee.sql`): the table `employee_status_history` has no effective-date column, only `created_at` (timestamp with time zone, the moment of the change). The last day of employment is the local date of `created_at` of the row with `to_status = 'INACTIVE'`, in the time zone of the effective placement location of the employee at that moment (BR7 zone rule). The reader returns OUTSIDE_EMPLOYMENT for every date after that last day. An employee without such a row has no end. A SUSPENDED employee stays inside the period (the roster rule INACTIVE_EMPLOYEE covers the state). | Orchestrator decision under the user policy; legacy PRD §5.4 | reader | planned |

## Acceptance criteria

Week of the examples: Monday 2027-03-08 to Sunday 2027-03-14. Location L is store "Toko A" (zone `Asia/Jakarta`) unless said.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given a FIXED pattern with Monday 09:00–17:30, break 45 minutes paid, when HR saves it, then the pattern holds those local times. | `/schedule/patterns` | service test |
| AC2 | BR1 | Given a FLEXIBLE day with start range 07:00–09:00, core 10:00–15:00, minimum 8 hours, when HR saves a start range whose latest start is before its earliest, then 422. | `/schedule/patterns` | service test |
| AC3 | BR1 | Given a SHIFT pattern, when HR adds the shift "III" 13:00–22:00 with break 60 and a shift "N" 22:00–06:00 with "ends next day", then both save; a shift whose end is not after its start without the flag gets 422. | `/schedule/patterns` | service test |
| AC4 | BR3 | Given pattern P1 assigned to location L from 2027-01-01 with no end, when HR assigns P2 to L from 2027-02-01, then P1 ends on 2027-02-01 and a reader call for 2027-01-31 returns P1 and for 2027-02-01 returns P2. | `/schedule/assignments` | service test |
| AC5 | BR3 | Given a live assignment for target L on 2027-03-08, when a second live assignment for L overlaps that date, then 409. | `/schedule/assignments` | service test |
| AC6 | BR4 | Given company C has pattern PC, location L has PL, and employee E has PE, when the reader resolves E on 2027-03-08, then it returns PE. After PE ends it returns PL; after PL ends it returns PC. | - | service test |
| AC7 | BR4 | Given an assignment on the position of E and another on the division of E, when the reader resolves E, then the position assignment wins (the more specific level). | - | service test |
| AC8 | BR4, BR6 | Given no assignment at any level and no roster entry, when the reader resolves E, then NO_SCHEDULE_MATCH with reason NO_ASSIGNMENT and no hours. | - | service test |
| AC9 | BR6 | Given test data that holds two live assignments at the winning level for one target (inserted below the service through a fixture), when the reader resolves E, then SCHEDULE_AMBIGUOUS and no pattern is picked. | - | service test |
| AC10 | BR5 | Given E has the FIXED pattern (Monday 09:00–17:30) and an APPROVED roster entry for Monday 2027-03-08 with shift "III" 13:00–22:00, when the reader resolves E, then it returns 13:00–22:00 and the roster entry id. A SUBMITTED entry for the same date does not change the answer. | - | service test |
| AC11 | BR7 | Given location L2 in zone `Asia/Makassar` (WITA, UTC+8) and an entry with shift "N" 22:00–06:00 (ends next day) on 2027-03-08, when the reader resolves E, then the work date is 2027-03-08, the end is 2027-03-09 06:00 WITA, and the UTC instants are 2027-03-08T14:00Z and 2027-03-08T22:00Z. | - | service test |
| AC12 | BR8 | Given a calendar entry OFF on 2027-03-11 and no roster entry, when the reader resolves E, then DAY_OFF with the calendar entry id. With an APPROVED roster entry on that date, it returns the entry flagged `holiday_work`. | - | service test |
| AC13 | BR9 | Given a calendar entry WORK on Sunday 2027-03-14 and a pattern with Sunday off and substitute hours 09:00–15:00, when the reader resolves E, then PLANNED 09:00–15:00. With the field empty, SUBSTITUTE_UNDEFINED. | - | service test |
| AC14 | BR10 | Given shift "I" 10:00–19:00 (break 60) and a calendar entry HALF with work-until 12:00, when the reader resolves E, then PLANNED 10:00–12:00 with break 0 (the window is 2 hours, below the 4-hour limit). | - | service test |
| AC15 | BR10 | Given shift "III" 13:00–22:00 and HALF with work-until 12:00, when the reader resolves E, then DAY_OFF with reason HALF_DAY_NO_OVERLAP. | - | service test |
| AC16 | BR11 | Given a live roster for L and the week of 2027-03-08, when a Store Head creates a second roster for the same L and week, then 409. | `/schedule/rosters` | service test |
| AC17 | BR12, BR14 | Given E has a live entry on 2027-03-09 in the roster of L, when a roster of another location adds E on 2027-03-09, then 409 DOUBLE_ASSIGNMENT. | `/schedule/rosters/$id` | service test |
| AC18 | BR14 | Given entries for E: Monday shift "III" 13:00–22:00 and Monday shift "I" 10:00–19:00, when the roster is submitted, then OVERLAP (BLOCK) and 422. | `/schedule/rosters/$id` | service test |
| AC19 | BR14 | Given E works Monday to Sunday with no day off and the Settings value is exactly 1 day off per week, when `Simpan Draft` runs, then the save passes and the panel shows one WEEKLY_OFF_COUNT warning for E and that week (CHANGED, user decision 3). When the roster is submitted with a reason, then submit passes and the reason is stored. Without a reason, 422. | `/schedule/rosters/$id` | service test |
| AC20 | BR14 | Given Monday shift "III" ends 22:00 and Tuesday shift starts 07:00 and the minimum rest is 11 hours, then MIN_REST (9 hours of rest; WARN). With Tuesday 10:00 (12 hours) there is no finding. | `/schedule/rosters/$id` | service test |
| AC21 | BR14 | Given E has the state SUSPENDED on 2027-03-10 and an entry on that date, when the roster is submitted, then INACTIVE_EMPLOYEE (BLOCK) and 422. | `/schedule/rosters/$id` | service test |
| AC22 | BR14 | Given the switch of MIN_REST is off in Settings, when the roster has a 9-hour rest, then no MIN_REST finding. | - | service test |
| AC23 | BR13 | Given a SUBMITTED roster, when two approvers approve in parallel, then one gets 200 and the other 409. | `/schedule/rosters/$id` | service test (parallel) |
| AC24 | BR13 | Given a DRAFT roster, when an actor calls approve or lock, then 409 and the state stays DRAFT. | - | service test |
| AC25 | BR16 | Given a LOCKED roster revision 1, when HR starts a revision, then revision 2 is a DRAFT, the entries are copied, revision 1 stays and still answers the reader until revision 2 is APPROVED. | `/schedule/rosters/$id` | service test |
| AC26 | BR16 | Given a client that sends an edit of an entry of a LOCKED roster in place, then the API has no such route (404 or 405) and the entry is unchanged. | - | contract test |
| AC27 | BR17 | Given the same account submits and approves, then both succeed and the activity log holds two rows with that actor. | `/schedule/rosters/$id` | service test |
| AC28 | BR19 | Given a resolved answer, then it holds the assignment id, the pattern version id, the roster entry id (or none), and the calendar entry ids; after a later pattern version starts, the stored ids still point to the version used. | - | service test |
| AC29 | BR20 | Given an empty catalog seed, when the code is searched for shift times, break values, and rule severities, then none are found; they come from the seed. | - | archtest + test |
| AC30 | BR21 | Given an actor whose access list lacks company B, when it requests a roster of a location of B, then 404 and the list leaves it out. | - | service test |
| AC31 | BR11 | Given a roster period parameter of 7 days starting Monday, when HR changes it to 14 days from 2027-04-05, then rosters of earlier dates keep 7 days. | - | service test |
| AC32 | BR2 | Given pattern P has version V1 in effect since 2027-01-01 at store L (today 2027-03-10), when HR adds version V2 that starts 2027-03-10, then 422; V2 that starts 2027-03-11 is accepted and V1 ends on 2027-03-11. The answer for 2027-03-10 is unchanged. | `/schedule/patterns/$id` | service test (fixed clock) |
| AC33 | BR2 | Given V1 is in effect (begun), when a client sends an edit of V1 in place, then 422 `VERSION_BEGUN` and V1 is unchanged; the API has no delete route for a version (CHANGED, answer a). | - | service test || AC34 | BR3 | Given today is 2027-03-10, when HR assigns a pattern to location L from 2027-03-10 or from 2027-03-01, then 422; from 2027-03-11 is accepted. | `/schedule/assignments` | service test (fixed clock) |
| AC34 | BR3 | Given today is 2027-03-10, when HR assigns a pattern to location L from 2027-03-10 or from 2027-03-01, then 422; from 2027-03-11 is accepted. | `/schedule/assignments` | service test (fixed clock) |
| AC35 | BR18 | Given a LOCKED roster, today 2027-03-10, and N = 7, when an `schedule:roster:lock` holder corrects the entry of 2027-03-03 with a reason, then a new revision marked `correction` is LOCKED, holds the changed entry and the reason, and the old revision is unchanged. | `/schedule/rosters/$id` | service test (fixed clock) |
| AC36 | BR18 | Given the same state, when the holder corrects the entry of 2027-03-02 (8 days back), or sends no reason, then 422. | `/schedule/rosters/$id` | service test |
| AC37 | BR18 | Given a LOCKED roster and a date 2027-03-12 that has not begun, when the holder corrects one entry through the correction path, then 422; the revision path (BR16) applies. | `/schedule/rosters/$id` | service test |
| AC38 | BR18, BR25 | Given an actor with `schedule:roster:manage` but not `schedule:roster:lock`, when it corrects an entry of a LOCKED roster, then 403. | - | service test |
| AC39 | BR22 | Given employee E has an APPROVED roster entry for 2027-03-11 and a SUBMITTED entry for 2027-03-12, when E opens "Jadwal Saya" on 2027-03-10, then 2027-03-11 shows the shift and 2027-03-12 shows the pattern answer, not the SUBMITTED entry. The list has 14 days (2027-03-10 to 2027-03-23). | `/me/schedule` | service test + UI test |
| AC40 | BR22 | Given account A owns employee E, when A asks "Jadwal Saya" for the id of another employee, then the API has no such parameter; the answer is always for the own employee. An account without an employee gets an empty list and 200. | `/me/schedule` | service test |
| AC41 | BR23 | Given a roster with entries of E1 and E2, when HR locks it, then E1 and E2 each get one notification. A second lock request (409) sends none. | - | service test |
| AC42 | BR23 | Given revision 1 is LOCKED with shift "I" for E1 and shift "III" for E2 on 2027-03-15, and revision 2 changes only E1 to shift "II", when revision 2 is LOCKED, then E1 gets a notification and E2 gets none. | - | service test |
| AC43 | BR24 | Given Store Head H is placed at location L1 today, when H edits the roster of L2 (same company), then 404; the roster of L1 is accepted. | `/schedule/rosters/$id` | service test |
| AC44 | BR24 | Given an account that owns no employee and holds `schedule:roster:manage`, when it lists or writes a roster, then 404 for each roster. | - | service test |
| AC45 | BR25 | Given the permission catalog, then the five keys exist with the levels view, manage, manage, full, full and the dependencies on `schedule:read`; a shared test checks each key once. | - | contract test |
| AC46 | BR12 | Given employee E of company B, when a Store Head of company A adds E to a roster of a location of A, then 422. E of company A whose placement is another location of A is accepted; the roster shows the finding PLACEMENT_MISMATCH (WARN). | `/schedule/rosters/$id` | service test |
| AC47 | BR6 | Given a SHIFT pattern assigned to location L and no APPROVED or LOCKED roster entry for E on 2027-03-09 (a DRAFT entry exists), when the reader resolves E, then NO_SCHEDULE_MATCH with reason NO_ROSTER_ENTRY. | - | service test |
| AC48 | BR6 | Given an assignment of pattern P whose only version starts 2027-04-01, when the reader resolves E on 2027-03-09, then NO_SCHEDULE_MATCH with reason NO_PATTERN_VERSION. | - | service test |
| AC49 | BR26 | Given an account with `employee:read` (a backoffice destination) and an `employee_id`, when it logs in, then the landing is `/`. | `/login` | UI test |
| AC50 | BR26 | Given an account with no backoffice destination and an `employee_id`, when it logs in, then the landing is `/me/schedule`. | `/login` | UI test |
| AC51 | BR26 | Given an account with no backoffice destination and no `employee_id`, when it logs in, then the landing is `/` as today; `/auth/me` returns `employee_id` as null (never an empty string). | `/login` | UI test + contract test |
| AC52 | BR28 | Given an account with `employee_id` and a backoffice destination, then the backoffice account menu shows "Buka Aplikasi Karyawan" and the "Akun" page of the employee shell shows "Buka Backoffice". An employee-only account sees no "Buka Backoffice". | `/me`, backoffice menu | UI test |
| AC53 | BR29 | Given the web app, then a manifest exists with name, icons, `start_url`, `display` standalone, and colors from the tokens of `styles.css`; no service worker file and no `serviceWorker.register` call exists. | - | archtest + UI test |
| AC54 | BR2 | Given a pattern version V2 that starts 2027-04-01 (not begun), when HR cancels it with a reason, then V2 never applies, V1 is open-ended again, and no overlap error appears. | `/schedule/patterns/$id` | service test |
| AC55 | BR2 | Given a version that has begun, when HR cancels it, then 422 and the version is unchanged. A cancel without a reason is 422. | `/schedule/patterns/$id` | service test |
| AC56 | BR3 | Given an assignment that has begun, when HR cancels it, then 422; when HR ends it on a date that has not begun, then its period ends there; an end date that has begun gives 422. A not-begun assignment can be cancelled with a reason. | `/schedule/assignments` | service test (fixed clock) |
| AC57 | BR11 | Given the roster of L for the week of 2027-03-01 holds E on shift "I" on Monday, and the SHIFT version of the new week has the code "I" but no code "III", when a Store Head copies the previous period into the week of 2027-03-08, then the entry of E on 2027-03-08 is "I", an entry with the code "III" is skipped and listed in the answer, and an employee with a state other than ACTIVE is skipped. | `/schedule/rosters/$id` | service test |
| AC58 | BR30 | Given an account with an `employee_id`, when it opens `/account/address`, then it is redirected to `/me/address`; given an account without one that opens `/me/address`, then it is redirected to `/account/address`; given an account without one that opens `/me`, then it is redirected to `/account`; given an account with one that opens `/me`, then the shell Akun page shows. | `/me`, `/account` | UI test |
| AC59 | BR26 | Given an account with `must_change_password` and an `employee_id`, when it opens any page, then it lands on `/me/change-password`; given such an account without an `employee_id`, then on `/account/change-password`; after the change the flag clears and the landing rule of BR26 applies. | `/me/change-password`, `/account/change-password` | UI test |
| AC60 | BR27 | Given a viewport wider than a phone, when an employee opens `/me/schedule`, then the page shows the same single column centered, with the bottom navigation items "Jadwal", "Pengumuman", "Akun". | `/me/schedule` | UI test |
| AC61 | BR31 | Given the shell has a banner slot, when `privacy-notice` reports that the employee must acknowledge, then the banner shows above the content of every shell page with a link to `/me/privacy-notice`; this module renders no banner text itself. | `/me/schedule` | UI test |
| AC62 | BR12 | Given a save body with two entries for E on 2027-03-09, when `Simpan Draft` runs, then 422 `DUPLICATE_ENTRY` and no entry is saved. | `/schedule/rosters/$id` | service test |
| AC63 | BR12 | Given a DRAFT that holds an entry for E on 2027-03-09, when a second row for the same roster, employee, and date is inserted, then the unique key refuses it (23505), so a submit never sees two entries of one employee and date. | - | DB test |
| AC64 | BR32 | Given a save with key K succeeded, when the same body is sent again with K, then the stored result returns and `row_version` is unchanged; with another body and K, then 409 `IDEMPOTENCY_KEY_REUSED`. | `/schedule/rosters/$id` | service test |
| AC65 | BR33, BR18 | Given a LOCKED roster with revision 1, when a correction changes one entry, then revision 2 is the only current LOCKED revision, the reader returns the entry of revision 2, and a second current LOCKED row for the chain is refused by the DB. | `/schedule/rosters/$id` | service and DB test |
| AC66 | BR33 | Given two corrections of one chain run at the same time, then they run one after the other under the chain lock, and revision numbers are consecutive without a gap or duplicate. | - | integration test |
| AC67 | BR33 (r2-F2) | Given a chain with revision 1 APPROVED and no current LOCKED row, then the reader returns its entries. When revision 1 is locked, then it is current. Given a LOCKED current revision 1 and a revision 2 in APPROVED, then the reader still returns revision 1 until revision 2 locks, and then returns revision 2 with revision 1 not current. | `/schedule/rosters/$id` | service and DB test |
| AC68 | BR33 | Given an open revision in the chain, when a correction is sent, then 409 `REVISION_OPEN`. Given a chain with no current LOCKED revision, when a full revision starts, then 409 `INVALID_STATE`. | `/schedule/rosters/$id` | service test |
| AC69 | BR34 | Given the port answers that E has attendance on 2027-03-09, when `Simpan Draft` changes E on that date, then 422 `ATTENDANCE_EXISTS` names the cell and nothing is saved. When the entry of E is unchanged, then the save passes. | `/schedule/rosters/$id` | service test (fake port) |
| AC70 | BR34 | Given the port answers attendance for a date, when a correction or the lock of a revision changes that date, then 422 `ATTENDANCE_EXISTS`. Given the default port (no `attendance` module), then no save is refused. Each request calls the port once for all pairs. | - | service test |
| AC71 | BR23 | Given a correction changes the shift of E on 2027-03-15, when it is LOCKED, then E gets one notification that names 2027-03-15 and links to `/me/schedule`. A repeat gives none. | - | service test |
| AC72 | BR35 | Given E has an unread schedule notification, when E opens the employee shell, then the bell shows the unread count. When E opens `/me/notifications` and selects the item, then it is marked read and `/me/schedule` opens. | `/me/notifications` | UI test |
| AC73 | BR14 (decision 3) | Given the roster has two overlapping shifts for E, when `Simpan Draft` runs, then it passes and the panel shows OVERLAP (BLOCK); submit answers 422. Given a WARN rule fires, then neither save nor submit is refused by the rule (submit needs the reason of BR15). | `/schedule/rosters/$id` | service test |
| AC74 | BR2 | Given V2 starts 2027-04-01 (not begun, today 2027-03-10), when HR edits its days and moves its start to 2027-03-20, then the edit is accepted, V1 ends on 2027-03-20, and the activity log holds one line with the values before and after. A start of 2027-03-10, or a date before the start of V1, answers 422. | `/schedule/patterns/$id` | service test (fixed clock) |
| AC75 | BR36 | Given a Store Head fills Monday to Friday of 3 employees with shift "I" until a date 4 periods ahead, when the preview runs, then it returns the counts and saves nothing. When the save runs, then 4 DRAFT rosters exist (or the existing DRAFTs are filled) and each has its own state. | `/schedule/rosters/$id` | service test |
| AC76 | BR36 | Given a range of 14 periods and the limit 13, then 422. A period with a SUBMITTED roster is skipped and listed. A date with attendance (fake port) is skipped and counted. A shift code that the SHIFT version of a period lacks is skipped and counted. | `/schedule/rosters/$id` | service test |
| AC77 | BR36 (d4) | Given the request holds one employee that is not on the board list, then 422 `EMPLOYEE_NOT_ON_BOARD`, no roster is created, and no cell changes. | `/schedule/rosters/$id` | service test |
| AC78 | BR37, BR14 | Given E has a FIXED pattern and the cell of E is set to "Ikut pola", then the entry is removed, the reader answers the pattern window, and no EMPTY_SHIFT finding exists. Given E has a SHIFT pattern and no entry, then EMPTY_SHIFT (WARN) shows and the save and the submit are not refused by it. | `/schedule/rosters/$id` | service test |
| AC79 | BR38 | Given shift "I" of an unbegun SHIFT version V2 and no roster entry references it, when HR edits its code, hours, or break, or removes it, then each edit is accepted. Given an entry references "I" in a roster in state DRAFT, SUBMITTED, APPROVED, or LOCKED (one case per state), when HR edits its code, its hours, or its break, or removes it, then 422 `SHIFT_IN_USE` in every case and nothing changes. Given V1 has begun, when HR edits a shift of V1, then 422 `VERSION_BEGUN` (CHANGED, review d3-F4). | `/schedule/patterns/$id` | service test |
| AC80 | BR39 | Given E has the join date 2027-04-01, when the reader is asked for 2027-03-31, then NO_SCHEDULE_MATCH with the reason OUTSIDE_EMPLOYMENT. For 2027-04-01 the normal answer returns. Given the INACTIVE row of E has `created_at` 2027-06-30 10:00 +07:00 and the placement location is in WIB, then 2027-06-30 returns the normal answer and 2027-07-01 returns OUTSIDE_EMPLOYMENT (CHANGED, review d3-F5). | - | service test |
| AC81 | BR23 | Given HR edits an unbegun pattern version or changes an assignment, then no notification is created. | - | service test |
| AC82 | BR38 (d3-F1) | Given a version edit that changes the hours of an unused shift and an entry save that adds an entry for that shift run at the same time, then they run one after the other under the company lock and no deadlock happens. Either the edit finishes first and the save sees the new hours, or the save finishes first and the edit answers 422 `SHIFT_IN_USE`. | - | integration test |
| AC83 | BR36 (d3-F2) | Given a bulk fill over 4 periods where the third period fails (a fake failure after periods 1 and 2 were filled), then no roster is created, no cell changes in any period, and the answer is an error. | `/schedule/rosters/$id` | service test |
| AC84 | BR36 (d3-F2) | Given a bulk fill over 4 periods where period 2 has an APPROVED chain and period 3 has a LOCKED chain with no open revision, then both periods are skipped and listed with their state, and periods 1 and 4 are filled. | `/schedule/rosters/$id` | service test |
| AC85 | BR14, BR15 (d3-F3) | Given each of MIN_REST, TIME_ZONE, PLACEMENT_MISMATCH, and EMPTY_SHIFT fires for E, when `Simpan Draft` runs, then the save passes and the panel shows one WARN for each. When the roster is submitted without a reason for one fired rule, then 422. With a reason for every fired rule, then submit passes and each reason is stored with its rule code. | `/schedule/rosters/$id` | service test |

QA scope: black box AC1–AC85, white box BR1–BR39. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Tampered plan | Client sends planned hours, findings, or a state in a roster entry body | 422; the server computes hours and findings and sets the state | S10 | service test | planned |
| AB2 | Double submit | The same submit or lock request twice, or in parallel | One effect; the second gets 409 | S11, BR13 | parallel test | planned |
| AB3 | Approval race | Two approvers decide one roster at once | One 200, one 409 | D12–D14 | parallel test | planned |
| AB4 | Cross-scope read | An actor outside the company access list asks for a pattern, assignment, or roster id | 404; not in lists | S09, BR21 | service test | planned |
| AB5 | Cross-store write | A Store Head writes the roster of another store | 404 (BR24, AC43) | S05 | service test | planned |
| AB6 | Edit of a locked roster | PATCH or DELETE of an entry of a LOCKED roster | No route; 404 or 405 | BR16 | contract test | planned |
| AB7 | Begun-date rewrite | A new pattern version or assignment that starts on a begun date | 422; the reader answer for that date is unchanged | BR2, BR3 | service test (AC32, AC34) | planned |
| AB9 | Late correction abuse | A holder corrects an entry older than N days, or without a reason, or sends a correction for a date that has not begun | 422 (AC36, AC37) | BR18 | service test | planned |
| AB10 | Self-service IDOR | An account asks "Jadwal Saya" for another employee id | No parameter; own employee only (AC40) | S05 | service test | planned |
| AB11 | Notification spam | Repeated lock or revision requests | One notification per employee, roster, and revision (AC41) | BR23 | service test | planned |
| AB8 | Reason bypass | Submit with a WARN finding and an empty or blank reason | 422 | BR15 | service test | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Patterns, shifts, and rosters are deactivated or revised, never hard-deleted once used | Reader answers must stay stable |
| S11 | Roster transitions take an atomic `UPDATE ... WHERE state = old` | Approval race |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issues #21, #32 |
| C2 | Actors, permissions, scope | Clear | Actors table; BR21, BR24, BR25; user Q6 |
| C3 | Scope and non-goals | Clear | Scope; R1 answers |
| C4 | Rules and examples | Clear | BR1–BR25, AC1–AC45 |
| C5 | Data, lifecycle, delete strategy | Clear | BR2, BR3, BR16, BR18; user Q10; D11 |
| C6 | States and transitions | Clear | BR13, BR16; user Q5 |
| C7 | UX flow and list mode | Clear | Scope (list modes, user Q9); BR22; `ui.md` follows in design |
| C8 | Edge, failure, and abuse cases | Clear | AB1–AB11; BR18 (user Q7) |
| C9 | Integrations and background work | Clear | No background job needed in v1 except notifications (Q8); calendar read is in-process |
| C10 | Non-functional, privacy, compliance | Clear | BR22, BR23 (user Q8); schedule holds no sensitive data class beyond employee ids |
| C11 | Impact on modules and the contract | Clear | Problem and impact; findings |
| C12 | Terminology | Clear | New terms (Work pattern, Shift, Roster, Planned work, Substitute day) appear in the user answers; the user confirms them at the Ready stop; `feature-design` adds them to `docs/product-context.md` |
| C13 | Completion signal | Clear | AC1–AC45 |

## Clarifications

### Session 2026-12-23

- Q1 (data) → A: own tables for patterns, scope assignments, and rosters; Settings holds only policy numbers, rule switches, and lists (user, option 1).
- Q2 (resolution) → A: scopes company, location, division, position, employee type, employee; the most specific wins; an APPROVED or LOCKED roster entry beats the pattern; SCHEDULE_AMBIGUOUS only for more than one match at the winning level; NO_SCHEDULE_MATCH for none (user, option 1).
- Q3 (calendar) → A: OFF means no plan; WORK on a weekly day off uses an optional "substitute day hours" field of the pattern, empty gives SUBSTITUTE_UNDEFINED and HR fills it through the roster; HALF means the intersection (user, option 1).
- Q4 (roster) → A: per store (location) per week; period length is a Settings parameter (seed 7 days); manual entry; "copy last week"; no rotation generator in v1 (user, option 1).
- Q5 (flow) → A: follow RBAC. DRAFT → SUBMITTED → APPROVED by a holder of the approve key (the submitter may approve) → LOCKED. No staged Settings workflow. A change after LOCKED is a new revision. Conflict rules have a switch and a severity in Settings as proposed: BLOCK stops submit; WARN lets submit continue with a reason (user).
  - Accepted risk (user decision, round 1 Q5, 2026-12-23): follow RBAC only. The same person may submit and approve. The user gave the same rule for `employee-import` ("toh ada log juga"). The risk is no separation of duties (NIST SP 800-53 AC-5, backend rule S14). The activity log records the actor of each step (BR17, AC27). Closes A9.

### Session 2026-12-23 (legacy review, user decisions)
The legacy HRIS is the reference for business rules (its docs are read-only input). User decisions:
- 1. Cross-midnight shifts stay supported, against the legacy ban. The work date is the start date (BR7, unchanged, confirmed).
- 2. The approval flow stays: submit, then approve by RBAC, against the legacy direct publish (BR13, BR17, unchanged, confirmed).
- 3. Roster quality rules are warnings only, as in legacy. The save goes through with one warning per employee per week. Two overlapping shifts and other hard data conflicts stay refused (BR14, BR15, AC19, AC73, CHANGED).
- 4. The employee gets an in-app notification in the employee shell when the effective schedule changes. A roster date with attendance cannot change: a reader port that the future `attendance` module answers (no attendance table exists yet) (BR23 CHANGED, BR34 and BR35 NEW).
- Review round 2 (r2-F1, r2-F2): idempotent retry text in `api.md`; first lock, revision source, and open-revision rule per chain (BR16 CHANGED, BR33, AC67, AC68).

### Session 2026-12-23 (legacy review, user answers a to d)
- a) Follow legacy: an unbegun version is edited in place, a begun one is locked, one audit line per edit (BR2 CHANGED, AC33 CHANGED, AC74).
- b) Follow legacy: bulk fill up to 13 periods, one DRAFT roster per period, each with its own submit and approval (BR36 NEW, AC75–AC77). The limit is a Settings parameter.
- c) Add the cell value "Ikut pola" (BR37 NEW). EMPTY_SHIFT only for a SHIFT pattern (BR14 CHANGED, AC78).
- d1) EMPTY_SHIFT is a fixed WARN (BR14 CHANGED). Settings holds no severity at all.
- d2) Notify only on roster lock, revision lock, and correction (BR23 final, AC81).
- d3) Follow legacy for shift hours: editable until used (BR38 NEW, AC79).
- d4) Orchestrator decision: refuse the whole bulk save when it holds an employee outside the board list (BR36, AC77).
- Employment period (orchestrator decision): the reader returns no schedule outside it (BR39 NEW, AC80).

### Session 2026-12-23 (design batch 2, all option 1)

- Q5 (shell choice) → A: no new permission key; additive nullable `employee_id` on `/auth/me`; an account with a backoffice sidebar destination goes to `/`, another account with `employee_id` goes to `/me/schedule`, otherwise `/` as today; the account menu links to the other shell when allowed; written as BR26, BR28 and AC49–AC52 here and in ADR 0039 (user, option 1).
- Q6 (employee shell layout) → A: mobile-first top bar plus a bottom navigation with "Jadwal" and "Akun" (user, option 1). BR27.
- Q7 (PWA) → A: no manifest and no service worker now (user, option 1). Superseded the same day by the user decision "PWA manifest now" (below). BR29, AC53.
- Q8 (profile of an account without `employee_id`) → A: option 1. The employee shell `/me/*` (mobile-only) serves accounts with `employee_id`; the backoffice `/account/*` with the same components serves accounts without it; the must-change-password guard routes by `employee_id` (user). BR26, BR30, AC58, AC59.
- Agent decisions accepted by the user: the Jadwal Saya URL is `/me/schedule`; the bottom navigation is Jadwal, Pengumuman, Akun; the privacy notice shows as a shell banner plus an item under Akun; the manifest is added now without a service worker (user).

### Session 2026-12-23 (mobile-only shell decision)

- Decision (user, 2026-12-23): every employee-facing page lives in the employee shell and is mobile-only (one column, phone design, centered on a wide screen): Jadwal Saya, Pengumuman Saya, Pemberitahuan Privasi, Profil Saya. PWA: a web app manifest now (installable), no service worker and no offline cache until `attendance` (#54). The schedule pipeline owns the shell (ADR 0039). Other pipelines put their employee screens in it; their frontend tasks depend on the shell being on staging, and the plan states that.

### Session 2026-12-23 (design batch 1)

- D1 (menu) → A: new sidebar group "Jadwal Kerja" with Pola Kerja, Penetapan Pola, Roster Toko; "Jadwal Saya" under the account group Akun Saya (user, option 1).
- D2 (Jadwal Saya shell) → A: build a minimal employee shell skeleton now and put Jadwal Saya in it (user, option 3). This goes beyond ADR 0037: the design writes an ADR amendment (route group, layout, navigation, auth guard, content now: Jadwal Saya only, coexistence with the backoffice shell, reusable components) and lists `privacy-notice` (`/me/privacy-notice`) and `announcement` (`/me/announcements`) as later candidates without moving them. Supersedes the "backoffice `/schedule/me`" wording of BR22's screen. The URL is `/me/schedule` (Q8 session).
- D3 (SHIFT pattern without entry) → A: `NO_SCHEDULE_MATCH` with `reason = NO_ROSTER_ENTRY`, different from `NO_ASSIGNMENT` (user, option 1). BR6 gets the reason field; its status list is unchanged.
- D4 (roster save) → A: one "Simpan Draft" sends the whole week atomically with a row version check (D12) and an unsaved-changes guard (user, option 1).

### Session 2026-12-23 (round 2, all option 1)

- Q6 (permissions) → A: keys `schedule:read`, `schedule:manage`, `schedule:roster:manage`, `schedule:roster:approve`, `schedule:roster:lock`; company scope from the access list; `roster:manage` limited to the location of the effective placement of the account holder; out of scope = 404 (user, option 1). Applied: actors table, BR21, BR24, BR25, AC43–AC45, AB5.
- Q7 (locked correction) → A: dates not begun: full roster revision (new DRAFT, same flow). Dates begun: a `schedule:roster:lock` holder corrects one entry with a required reason, at most N days back (Settings, seed 7); older = 422. The correction is a revision marked `correction`; the old version stays (user, option 1). Applied: BR18, AC35–AC38, AB9.
- Q8 (employee view) → A: read-only "Jadwal Saya", no permission key, own rows only (S01, S05); 14 days of plan plus calendar day entries; only APPROVED or LOCKED rosters; in-app notification on LOCKED and on a revision that changes the shift (`platform/notify`) (user, option 1). Applied: BR22, BR23, AC39–AC42, AB10, AB11.
- Q9 (list mode) → A: lists of patterns, assignments, and rosters are paged; the roster board is a week × employee grid; "Jadwal Saya" is a 14-day list without paging (user, option 1). Applied: Scope; `ui.md` records it per screen.
- Q10 (versions; refined by legacy answer a: an unbegun version may be edited in place, BR2) → A: a pattern version in effect is never edited, a change is a new version on a date that has not begun; assignments have a period `[from, until)`, no overlap per target (DB exclusion), start on a date that has not begun; the reader returns the assignment id, the pattern version id, and the calendar entry ids; the attendance window and the flexible limit are Settings parameters (user, option 1). Applied: BR2, BR3, BR19, BR20, AC32–AC34, AB7.

## Ready

Ready: 2026-12-23, user — the Definition of Ready holds (`feature-discovery` step 7). The user answered `ya` to "Ready untuk masuk design? schedule, 25 rules, 46 examples, 5 ASSUMPTION". A1–A5 are now decisions, including A5 (a correction revision is LOCKED at once). The new terms of C12 are confirmed.
Summary: work schedules (fixed, flexible, shift) and store rosters in one module `schedule`. Screens exist, so `Next: SA` (`ui.md` first, `feature-design` step 6 part A).
The weak points of the request are answered by rounds 1 and 2.

## Open questions

No legacy question is open. The user answered a, b, c, d1, d2, d3 (2026-12-23). The orchestrator decided d4 and the employment period (BR39) under the user policy "legacy is the reference". Items to confirm in the DESIGN review: the definition of "used" for a shift (BR38, A11), the source of the employment end date (BR39, A13), the bulk limits on employees (A12).

Design decisions for the DESIGN review (accepted by the user): the Jadwal Saya URL `/me/schedule` (matches `/me/announcements` and `/me/privacy-notice` of the other pipelines); the bottom nav items Jadwal, Pengumuman, Akun, with the privacy notice as a shell banner and an item in Akun; a web app manifest now, no service worker. Agent additions to confirm: reason `NO_PATTERN_VERSION` (BR6) and assumptions A6–A8.

Decisions of the design (ARC), not business rules; the DESIGN review checks them:
- The planned-work reader lives in `platform/plannedwork` so that `attendance` and the self-service route of `me` call it without a module import (A02, A08). See [data.md](data.md) and [flow.md](flow.md).
- The self-service route `GET /api/app/me/schedule` belongs to module `me` (S01 exception covers only `modules/me`). Delta for `me` and `auth` contracts: [api.md](api.md) → Contract changes.
- The shape of the calendar reader comes from `feature/calendar-privacy` (A4); the plan orders the tasks after that branch merges.
- The Settings category view (PRD row "Settings category view") groups the new parameters of this module.
- Pipelines in parallel that touch the same files: `image-webp` (`me` module), `calendar-privacy` (calendar reader, shared step code), `company-access-scope` (scope helper).

ASSUMPTION rows (the start bundle shows them):
- A1: a store may roster an employee whose placement is another location; the rule PLACEMENT_MISMATCH is a WARN (BR12, BR14) [Guessing].
- A2: a break counts only when the planned window is longer than a Settings limit of continuous work (seed 4 hours) [Likely: UU 13/2003 Pasal 79, rest after 4 hours].
- A3: the substitute-day field name and the seeds of the conflict severities are [Guessing].
- A4: the calendar reader contract comes from `feature/calendar-privacy` (not on staging); BR8–BR10 need it. A calendar change after the Ready stop changes these rows.
- A5: the correction revision of BR18 is LOCKED at once by the actor that holds `schedule:roster:lock`; it does not pass SUBMITTED and APPROVED again (decision, user at Ready).
- A6 (design, agent): a revision of a LOCKED roster is started by a holder of `schedule:roster:lock` (the "revise" action of the actors table); the Store Head then edits and submits the new DRAFT [Guessing].
- A7 (design, agent): HR may cancel a pattern version that has not begun (and, since answer a, edit it in place, BR2), and end or cancel an assignment that has not begun, each with a reason for a cancel (AC54–AC56). BR2 and BR3 imply it; without it a wrong future row blocks the exclusion constraint [Likely].
- A11 (design, agent): "used" for a shift (BR38) counts a roster entry in any state, DRAFT included, and a begun version. The user said "referenced by a begun pattern version or roster date". Counting DRAFT is the stricter reading [Guessing].
- A12 (design, agent): a bulk request holds at most 500 employee ids and the cells of one roster stay under 4000 (the limit of `PUT .../entries`) [Guessing].
- A13 (design, agent): the end of employment (BR39) comes from `employee_status_history.created_at` of the INACTIVE change (verified: the table has no effective-date column). Risk: an employee that HR marks INACTIVE late, for a past leaving date, keeps a schedule until the record date. A later change may add an effective end date to `employee`; this module would then read it [Likely].
- A10 (design, agent): the future `attendance` design defines how a clock-in and a roster save wait for each other (legacy §5.3: one waits for the other). This module only calls the port inside its transaction after the roster locks [Guessing].
- A9 (closed, user decision, round 1 Q5, 2026-12-23): BR17 lets the submitter approve the same roster, a deviation from backend rule S14. The user chose "follow RBAC only" and accepted the risk of no separation of duties (NIST AC-5). The activity log records each actor. AC27 stays. See the Q5 clarification.
- A8 (design, agent): the seeds of the Settings parameters (attendance window, flexible limits, break limit 240 minutes, minimum rest 11 hours, weekly window 7 days, correction limit 7 days) are first values that HR changes in Settings [Guessing for each number except 7 days and 4 hours].
