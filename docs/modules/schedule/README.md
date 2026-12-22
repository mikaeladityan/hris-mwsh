# Schedule

Status: discovery (no design yet)
Owner modules: backend `apps/api/internal/modules/schedule/`, contract `packages/contract/openapi/paths/schedule.yaml`, form schemas `packages/shared/src/schedule/`, frontend `apps/web/src/features/schedule/`
Base path: `/api/app/schedule`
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

Reuse: `platform/settings` reader and catalog, `platform/placement` effective read, company scope helper, `EXCLUDE USING gist` + `daterange`, Settings workflow definitions, `platform/notify`, River, `activity.Writer`.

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
| HR schedule maker | Define patterns and shifts, assign a pattern to a scope | `schedule:manage` (manage; depends on `schedule:read`) | Companies in the access list; others 404 | proposed (Q6) |
| Schedule viewer | Read patterns, assignments, rosters, planned work | `schedule:read` (view) | Same | proposed (Q6) |
| Store Head | Draft, edit, and submit a roster; copy last week | `schedule:roster:manage` (manage; depends on `schedule:read`) | Locations of the actor placement (Q6 option 1) | proposed (Q6) |
| Roster approver | Approve a submitted roster | `schedule:roster:approve` (full; depends on `schedule:read`); the submitter may approve (user, Q5) | Same company scope | proposed (Q6) |
| HR locker | Lock, revise, correct a locked roster | `schedule:roster:lock` (full; depends on `schedule:read`) | Same company scope | proposed (Q6, Q7) |
| Employee | Read own planned work | none (self-service) | Own rows only | proposed (Q8) |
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

Out of scope (see Non-goals): attendance, holidays, overtime, leave, geofences, payroll hours, rotation generator (Q4), a staged Settings approval workflow (Q5), cross-store lending of an employee (ASSUMPTION A1).

## Business rules

Source "R1" means the round 1 answers of 2026-12-23 (Clarifications). A row marked "pending Qn" waits for a user answer; its text is the recommended default.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A work pattern has a name, a type FIXED, FLEXIBLE, or SHIFT, and a company. FIXED: per weekday a start time, an end time, a break (minutes and paid flag), or a day off. FLEXIBLE: per weekday a start range (earliest, latest), core hours, and a minimum work duration. SHIFT: a set of shift definitions (code, name, start, end, break minutes, paid flag, "ends next day" flag); a SHIFT pattern holds no per-weekday hours and gets its days from rosters. Times are local times, not UTC. | Issue #21 (pattern types); analysis lines 41–43; user R1 | service + DB CHECK | proposed |
| BR2 | A pattern version that has begun at any location that uses it is never edited or deleted. A change adds a version that starts on a date that has not begun. | Settings BR9–BR11; Oracle date effectivity | service | pending Q10 |
| BR3 | A pattern assignment links one pattern to one target (company, location, division, position, employee type, or employee) for a period `[from, to)`. One target has at most one live assignment on a date. The target belongs to the company of the pattern. | Issue #21; PostgreSQL range types; user R1 (Q2) | DB exclusion + service | proposed |
| BR4 | For an employee and a date, the reader takes the effective placement of that date (`platform/placement`) and resolves the assignment by the order employee, employee type, position, division, location, company. It stops at the first level with a live assignment that covers the date. A division without its own assignment uses its nearest ancestor division. | Settings BR5, BR6; Oracle schedule resolution; user R1 (Q2) | reader | proposed |
| BR5 | A roster entry of the employee on the date, in a roster that is APPROVED or LOCKED, beats the pattern of BR4. A DRAFT or SUBMITTED roster never changes the answer. | User R1 (Q2) | reader | proposed |
| BR6 | The reader answers one status: PLANNED (with the planned window), DAY_OFF, NO_SCHEDULE_MATCH (no assignment and no roster entry), SCHEDULE_AMBIGUOUS (more than one live match at the winning level), or SUBSTITUTE_UNDEFINED (BR9). It never picks one match silently and never returns a value from code. | Issue #21 AC; user R1 (Q2, Q3) | reader | proposed |
| BR7 | The work date of an occurrence is the local date of its start in the time zone of the location. A shift that ends after midnight is one occurrence on its start date. The reader returns local start and end with the IANA zone, and the UTC instants. | Issues #21, #34; `locations.time_zone` | reader | proposed |
| BR8 | When the calendar entry of the date has the effect OFF, the reader answers DAY_OFF with the entry id, except when an APPROVED or LOCKED roster entry exists; that entry is returned and flagged `holiday_work`. | Calendar BR2, BR15; analysis line 213 | reader | proposed (needs calendar branch) |
| BR9 | When the calendar entry has the effect WORK and the pattern has a day off on that weekday, the planned window is the optional "substitute day hours" of the pattern. When that field is empty, the status is SUBSTITUTE_UNDEFINED and HR fills the day through a roster entry. | User R1 (Q3); [Guessing] for the field name | reader | proposed |
| BR10 | When the calendar entry has the effect HALF, the planned window is the intersection of the shift window and the work-from and work-until bounds. A break counts only when the window is longer than a Settings limit of continuous work (seed 4 hours). An empty intersection gives DAY_OFF with the reason HALF_DAY_NO_OVERLAP. | User R1 (Q3); calendar BR28; UU 13/2003 Pasal 79 (rest after 4 hours); break rule is ASSUMPTION A2 | reader | proposed |
| BR11 | A roster belongs to one location and one period. The period length is a Settings parameter (seed 7 days) and the start weekday is a Settings parameter. A location has at most one live roster per period (revisions replace each other, BR16). | User R1 (Q4) | DB unique + service | proposed |
| BR12 | A roster entry is an employee, a date, and a shift code or an explicit day off. One employee has at most one live entry per date across all rosters. The employee must belong to the company of the roster location (else 422). A placement at another location is the WARN rule PLACEMENT_MISMATCH of BR14, so a store may borrow an employee (ASSUMPTION A1). | Issue #32 ("double assignment refused"); ASSUMPTION A1 | DB unique + service | proposed |
| BR13 | A roster has the states DRAFT, SUBMITTED, APPROVED, and LOCKED. Transitions: DRAFT → SUBMITTED (submit), SUBMITTED → DRAFT (return), SUBMITTED → APPROVED, APPROVED → LOCKED. Each transition is one atomic update that checks the old state; a second concurrent decision gets 409. | User R1 (Q5); issue #32; CWE-841 | service (atomic UPDATE) | proposed |
| BR14 | Conflict rules: EMPTY_SHIFT (an active employee of the location has no entry), DOUBLE_ASSIGNMENT, OVERLAP (two windows overlap, also across midnight), INACTIVE_EMPLOYEE (employee state not ACTIVE or no live contract on the date), NO_WEEKLY_REST (no day off in any 7 consecutive days; the span is a Settings parameter), MIN_REST (less than the minimum hours between two shifts; Settings value), TIME_ZONE (the roster zone differs from the zone of the employee placement location), PLACEMENT_MISMATCH (the effective placement location of the employee on the date is not the roster location). Each rule has an on/off flag and a severity BLOCK or WARN in Settings. Seeds: DOUBLE_ASSIGNMENT, OVERLAP, EMPTY_SHIFT, INACTIVE_EMPLOYEE are BLOCK; NO_WEEKLY_REST, MIN_REST, TIME_ZONE, PLACEMENT_MISMATCH are WARN. | Issue #32; user R1 (Q5); Infor, Employment Hero; PP 35/2021 Pasal 22; seeds are [Guessing] | service + seed | proposed |
| BR15 | A BLOCK finding refuses submit with 422 and the list of findings. A WARN finding lets submit pass only with a reason text for each rule that fired; the reason is stored. The server computes the findings; the client never sends them. | User R1 (Q5) | service | proposed |
| BR16 | A LOCKED roster is never edited. A change creates a new revision (a DRAFT copy with revision number +1) that follows the same flow; the old revision stays and the new one applies from its APPROVED state. | Issue #32 BR; user R1 (Q5) | service | proposed |
| BR17 | The approver holds the approve key. The submitter may approve. Each step writes the activity log with the actor. | User R1 (Q5) | service + activity | proposed |
| BR18 | The correction of one entry in a LOCKED roster for a date that has begun is a separate path with a reason and a limit of N days. | Settings BR9–BR12; Organization BR9–BR10 | service | pending Q7 |
| BR19 | The reader returns, for each answer: status, local start and end, zone, break minutes and paid flag, the assignment id, the pattern version id, the roster entry id and revision, and the calendar entry ids. A consumer that stores these ids keeps the answer that it used. It also answers a date range. | Issue #21 ("each transaction stores the version it used"); calendar BR13 | reader | proposed |
| BR20 | The code holds no business value. Settings holds: roster period length and start weekday, attendance time window before and after the planned start, flexible start and end limits, rest limits (BR14), the break limit (BR10), and the rule switches and severities. The lists (shift definitions are pattern data, not a list). The only fixed values are invariants: the enums, the state machine, begun-date immutability, and no overlap. | Issues #21, #32 AC; user decision "no hardcode"; Settings BR35 | catalog seed + archtest | proposed |
| BR21 | An actor reads and writes patterns, assignments, and rosters only for companies in its company access list; others get 404. | ADR 0035; Settings BR26 | service | proposed |
| BR22 | An employee reads only its own planned work and only APPROVED or LOCKED rosters. | S05; analysis line 93 | service | pending Q8 |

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
| AC8 | BR4, BR6 | Given no assignment at any level and no roster entry, when the reader resolves E, then NO_SCHEDULE_MATCH and no hours. | - | service test |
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
| AC19 | BR14 | Given E works Monday to Sunday with no day off and NO_WEEKLY_REST is WARN, when the roster is submitted with a reason, then submit passes and the reason is stored. Without a reason, 422. | `/schedule/rosters/$id` | service test |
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

QA scope: black box AC1–AC31 (AC rows for Q6–Q10 are added after the answers), white box BR1–BR22. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Tampered plan | Client sends planned hours, findings, or a state in a roster entry body | 422; the server computes hours and findings and sets the state | S10 | service test | planned |
| AB2 | Double submit | The same submit or lock request twice, or in parallel | One effect; the second gets 409 | S11, BR13 | parallel test | planned |
| AB3 | Approval race | Two approvers decide one roster at once | One 200, one 409 | D12–D14 | parallel test | planned |
| AB4 | Cross-scope read | An actor outside the company access list asks for a pattern, assignment, or roster id | 404; not in lists | S09, BR21 | service test | planned |
| AB5 | Cross-store write | A Store Head writes the roster of another store | 404 (Q6 option 1) | S05 | service test | pending Q6 |
| AB6 | Edit of a locked roster | PATCH or DELETE of an entry of a LOCKED roster | No route; 404 or 405 | BR16 | contract test | planned |
| AB7 | Begun-date rewrite | A new pattern version or assignment that starts on a begun date | 422; the reader answer for that date is unchanged | BR2 | service test | pending Q10 |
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
| C2 | Actors, permissions, scope | Partial | Q6 (round 2) |
| C3 | Scope and non-goals | Clear | Scope; R1 answers |
| C4 | Rules and examples | Clear | BR1–BR22, AC1–AC31 |
| C5 | Data, lifecycle, delete strategy | Partial | Q10 (begun-date rule), D11 |
| C6 | States and transitions | Clear | BR13, BR16; user Q5 |
| C7 | UX flow and list mode | Partial | Q9 (list mode), Q8 (employee screen) |
| C8 | Edge, failure, and abuse cases | Partial | Abuse cases; Q7 (same-day correction) |
| C9 | Integrations and background work | Clear | No background job needed in v1 except notifications (Q8); calendar read is in-process |
| C10 | Non-functional, privacy, compliance | Partial | Q8 (visibility); schedule holds no sensitive data class beyond employee ids |
| C11 | Impact on modules and the contract | Clear | Problem and impact; findings |
| C12 | Terminology | Partial | New terms: Work pattern, Shift, Roster, Planned work, Substitute day; add to `docs/product-context.md` in design |
| C13 | Completion signal | Clear | AC1–AC31 |

## Clarifications

### Session 2026-12-23

- Q1 (data) → A: own tables for patterns, scope assignments, and rosters; Settings holds only policy numbers, rule switches, and lists (user, option 1).
- Q2 (resolution) → A: scopes company, location, division, position, employee type, employee; the most specific wins; an APPROVED or LOCKED roster entry beats the pattern; SCHEDULE_AMBIGUOUS only for more than one match at the winning level; NO_SCHEDULE_MATCH for none (user, option 1).
- Q3 (calendar) → A: OFF means no plan; WORK on a weekly day off uses an optional "substitute day hours" field of the pattern, empty gives SUBSTITUTE_UNDEFINED and HR fills it through the roster; HALF means the intersection (user, option 1).
- Q4 (roster) → A: per store (location) per week; period length is a Settings parameter (seed 7 days); manual entry; "copy last week"; no rotation generator in v1 (user, option 1).
- Q5 (flow) → A: follow RBAC. DRAFT → SUBMITTED → APPROVED by a holder of the approve key (the submitter may approve) → LOCKED. No staged Settings workflow. A change after LOCKED is a new revision. Conflict rules have a switch and a severity in Settings as proposed: BLOCK stops submit; WARN lets submit continue with a reason (user).
  - Risk recorded: the same person may submit and approve, so no separation of duties (NIST SP 800-53 AC-5). The user accepted it; the activity log keeps who did each step.

## Ready

(not yet)

## Open questions

Round 1 was sent through `ask` on 2026-12-23. The coordinator stopped without an answer, so the
discovery stops at a checkpoint. Recommended options (none is decided; each needs the user):

- Q1 (data): own tables for patterns, scope assignments, and rosters; Settings holds only policy numbers, rule switches, the approval workflow, and lists. Owner: user. Blocks: data model.
- Q2 (resolution): scopes company, location, division, position, employee type, employee; most specific wins; an APPROVED or LOCKED roster entry beats the pattern; SCHEDULE_AMBIGUOUS only for more than one match at the winning level; NO_SCHEDULE_MATCH for none. Owner: user. Blocks: reader contract.
- Q3 (calendar): OFF means no plan (a store roster may still work it and is flagged holiday work); WORK on a weekly day off uses an optional "substitute day hours" field of the pattern, else SUBSTITUTE_UNDEFINED; HALF means the intersection of shift and calendar bounds. Owner: user. Blocks: reader contract.
- Q4 (roster): per store (location) per week, the period length is a Settings parameter; manual entry from a shift list with "copy last week"; no rotation generator in v1. Owner: user. Blocks: roster data and UI.
- Q5 (flow and conflicts): DRAFT → SUBMITTED → APPROVED (Settings workflow `schedule.roster_approval`) → LOCKED (HR); a change after LOCKED is a revision. Conflict rules with a switch and severity in Settings: empty shift, double or overlapping shift, inactive contract or employee state (BLOCK); no weekly day off in 7 days, minimum rest between shifts, time zone mismatch (WARN). Owner: user. Blocks: state machine and rule catalog.
- Round 2 (Q6–Q10) was sent on 2026-12-23. The coordinator stopped without an answer again. Recommended options (not decided):
- Q6 (permissions): keys `schedule:read`, `schedule:manage`, `schedule:roster:manage`, `schedule:roster:approve`, `schedule:roster:lock`; `roster:manage` limited to the locations of the actor placement; others 404. Blocks: BR21, actors table, AB5.
- Q7 (locked correction): revision for dates not begun; HR correction of one entry with a reason up to N days back (Settings, seed 7 [Guessing]) for begun dates. Blocks: BR18.
- Q8 (employee view): read-only "Jadwal Saya", own rows, only APPROVED or LOCKED rosters, in-app notification on LOCK and on a revision that changes the shift. Blocks: BR22, screens.
- Q9 (list mode): paged for pattern, assignment, and roster lists; week grid for the roster board; unpaged 14-day list for "Jadwal Saya". Blocks: `ui.md`.
- Q10 (versions): begun pattern versions and assignments are never edited; a change starts on an unbegun date; no backdate. Blocks: BR2, AB7.

ASSUMPTION rows (the start bundle shows them):
- A1: a store may roster an employee whose placement is another location; the rule PLACEMENT_MISMATCH is a WARN (BR12, BR14) [Guessing].
- A2: a break counts only when the planned window is longer than a Settings limit of continuous work (seed 4 hours) [Likely: UU 13/2003 Pasal 79, rest after 4 hours].
- A3: the substitute-day field name and the seeds of the conflict severities are [Guessing].
- A4: the calendar reader contract comes from `feature/calendar-privacy` (not on staging); BR8–BR10 need it. A calendar change after the Ready stop changes these rows.

After the user answers Q6–Q10: apply each answer, add the AC rows for BR18, BR22 and the Q6 and Q10 abuse cases, set the coverage to Clear, then ask the Ready stop.
