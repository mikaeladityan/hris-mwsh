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
| (filled after round 1 and 2) | | | | planned |

## Scope

(filled after round 1)

## Business rules

(filled after round 1)

## Acceptance criteria

(filled after round 1)

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issues #21, #32 |
| C2 | Actors, permissions, scope | Partial | Q2, Q7 |
| C3 | Scope and non-goals | Partial | Q1, Q3 |
| C4 | Rules and examples | Missing | after round 1 |
| C5 | Data, lifecycle, delete strategy | Partial | Q1, Q4 |
| C6 | States and transitions | Partial | Q5 |
| C7 | UX flow and list mode | Missing | round 2 |
| C8 | Edge, failure, and abuse cases | Missing | round 2 |
| C9 | Integrations and background work | Partial | Q5 |
| C10 | Non-functional, privacy, compliance | Partial | round 2 |
| C11 | Impact on modules and the contract | Clear | Problem and impact; findings |
| C12 | Terminology | Partial | new terms in round 2 |
| C13 | Completion signal | Missing | after BR and AC |

## Clarifications

### Session 2026-12-23

(round 1 pending)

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
- Round 2 (not yet asked): permission keys and scopes, same-day correction of a locked roster, employee view of own schedule, list mode per screen, begun-date rule, reader output, abuse cases.
