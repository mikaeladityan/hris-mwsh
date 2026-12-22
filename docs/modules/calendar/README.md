# Calendar

Status: planned (discovery only; no plan yet)
Owner modules: backend `apps/api/internal/modules/calendar/`, contract `packages/contract/openapi/paths/calendar.yaml`, form schemas `packages/shared/src/calendar/`, frontend `apps/web/src/features/calendar/`
Base path: `/api/app/calendar`
Plans: none yet

## Purpose

Calendar holds the days that change normal work for a company: national holidays, collective leave,
company and local holidays, mall closures, and substitute workdays. HR keeps one or more calendars
per company and links each location to one of them. Attendance, schedule, leave, and overtime read
the answer "what kind of day is this date for this location and employee type". A change to a
published calendar always needs an approved decision.

## Problem and impact

- Problem: HRIS has no calendar. Attendance (PRD rows `attendance`, `schedule`, `leave`, `overtime`)
  cannot tell a holiday from a workday. The old attendance system also has no record of who approved
  a move of a holiday (`/tmp/next/input-analisis.md` §XI, row "Tukar hari libur").
- Who has it: HR operations (keep the calendar), the board (approve a change), store managers and
  employees (need to know the days), and every module that needs a day type by date.
- Outcome: HR submits a Calendar change request (add, move, or remove days). The workflow approves it.
  After approval the days apply to the locations that use the calendar. Readers get the day entries
  of a date with their ids. A date that has already begun never changes (issue #33).
- Success signal: a holiday move without approval is refused; an old date returns the same answer
  after any later change; no business value is in code (issue #33 acceptance criteria).
- Non-goals (neighbors only):
  - Weekly work patterns, shift hours, and mall opening hours: `schedule` (#21, #32).
  - Overtime orders for work on a holiday, and compensatory leave: `overtime` (#36, #39).
  - Deduction of annual leave for collective leave, and the leave balance: `leave` (#35).
  - Pay for work on a holiday: `payroll` (#59).
  - Daily attendance status that reads the calendar: `attendance` (#24).
  - Companies, locations, location types, and time zones: they stay in `settings` (organization,
    `docs/modules/settings/README.md`). Calendar only references them.
  - Automatic import of the government decision (SKB 3 Menteri). HR types the days.
  - Copy of a calendar to another company, an employee-facing "my calendar" screen, and an iCal feed.
- Affected modules and data: new module `calendar`; `settings` (reference list kind `day_type`, one
  workflow process, template keys; no change to Settings code); `organization` and `settings` locations
  (read only: company, time zone); `platform/notify` and `platform/jobs` (approval messages and
  escalation); `apps/web` (new routes and sidebar entry). Future readers: attendance, schedule, leave,
  overtime.

## Codebase findings

Exists:
- Locations belong to one company and hold an IANA time zone and a location type
  (`apps/api/migrations/00003_settings.sql:81-106`). Items of `location_type` are not seeded; HR creates
  them (`00003_settings.sql:451` registers the kind only). A mall or store type is deployment data.
- `reference_list_items` give code, name, order, active (`00003_settings.sql:58-70`). A new kind is
  one row in the kind table plus seed items, as `work_arrangement` in
  `apps/api/migrations/00009_hr_core_seed.sql:25`.
- Workflow definitions are data: `workflow_processes`, `workflow_versions` (per company or all
  companies, effective dated), and `workflow_steps` (approver permission, time limit, escalation
  permission) (`docs/modules/settings/data.md:76-78`). A feature registers a process through the
  catalog (`apps/api/internal/platform/settings/catalog.go:109-133`, `AddProcess`). The first version
  of a seeded process is written once by the catalog sync (`docs/modules/settings/flow.md` → Catalog sync).
- The step-running engine is private to Settings: `settings_changes`, `settings_change_steps`, and
  `modules/settings/service_change.go`. It runs "pending changes" of Settings only
  (`docs/modules/settings/README.md` BR14, BR21–BR23). A module cannot import another module (A02).
  So a feature module cannot reuse the engine as it is.
- Precedent for the rules of a dated change: Settings BR9 (a start date must not have begun at any
  active location, by the time zone of each location), BR11 (a begun version never changes), BR15
  (maker cannot approve), BR17 (one final decision, atomic update), BR18 (approval of a begun start
  date expires the change), BR25 (notify the checkers and the maker) (`docs/modules/settings/README.md`).
- The reader of Settings takes the business date from the caller (`apps/api/internal/platform/settings/reader.go:23`,
  `subject.go:29`). `platform/placement` gives the effective placement of an employee on a date
  (`apps/api/internal/platform/placement/effective.go:25`): its location and employee type.
- Company scope helper `rbac.CompanyScope` (`apps/api/internal/platform/rbac/companyscope.go:30`) and
  ADR 0035: out-of-scope rows answer 404.
- Fallback time zone for jobs: `BUSINESS_TIME_ZONE`, default `Asia/Jakarta`
  (`apps/api/internal/platform/config/config.go:39`).
- Permission catalog: `packages/contract/permissions.yaml` (levels `view`, `manage`, `full`; `depends_on`).

Reuse: `platform/settings` (catalog registry, reader of lists), `platform/rbac` company scope,
`platform/notify`, `platform/jobs` (River `InsertTx`), `platform/activity`, `db.InTx`,
`EXCLUDE USING gist` with `daterange` (`00003_settings.sql:178-184`), `platform/placement`.

Affected: none of the implemented modules changes behavior. `settings` gets one reference list kind,
one workflow process, and notification template keys through the catalog (data only).

Not found:
- No calendar, holiday, or day-type table, endpoint, or screen. Search: `rg -i "holiday|calendar|libur"`
  in `apps/` found no feature code. No location group exists (organization non-goal).
- No shared approval-step engine for feature modules.
- Development data: not read (no calendar data exists; a worker does not run `psql`).

Practice (accessed 2026-12-22):
- Practice: The government sets national holidays and collective leave (cuti bersama) for each year by one joint decree of three ministers (SKB 3 Menteri), published in the previous year. Source: Setneg, "Inilah SKB 3 Menteri Libur Nasional dan Cuti Bersama 2026", <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2026>; the 2027 decree is also published, <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2027> [Certain that the decree exists each year; the text of each decree was not read in this session]
- Practice: An employee is not obliged to work on a national holiday. An employer that makes the employee work must pay overtime pay. Collective leave counts as annual leave, and work on it keeps the annual leave right. Replacing a holiday with another rest day does not remove the overtime right. Source: Kemnaker statement in Antara, <https://m.antaranews.com/amp/berita/4527325/kemnaker-ungkap-aturan-soal-libur-dan-cuti-bersama>; Hukumonline, <https://www.hukumonline.com/klinik/a/pengusaha-minta-karyawan-bekerja-di-hari-libur-lebaran--bolehkah-lt53bb9345be1fd>; Katadata, <https://katadata.co.id/berita/industri/6aaa599202c89/skb-libur-dan-cuti-bersama-2027-terbit-menaker-beberkan-hak-pekerja> [Likely: press reports of the ministry; the article of the law was not verified]. Consequence: the calendar states facts only; pay and leave rules belong to later modules (non-goals).
- Practice: A date-effective row is added, never overwritten; a correction differs from an update. Source: Oracle HCM, Date Effectivity, <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/date-effectivity.html> [Certain]
- Practice: Resolve a schedule or calendar by a fixed order from the most specific target to the least specific. Source: Oracle, "How an Individual's Schedule Is Identified", <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/how-an-individual-s-schedule-is-identified.html> [Certain]
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` on a `daterange`. Source: PostgreSQL Range Types, <https://www.postgresql.org/docs/14/rangetypes.html> [Certain]
- Practice: Define which changes need approval, and let the same person not propose and approve. Source: NIST SP 800-53 r5 CM-3, AC-5, <https://csf.tools/reference/nist-sp-800-53/r5/cm/cm-5/> [Certain]
- Practice: Make each approval state change atomic; an approval bypass and two approvers in a race are the main abuse cases. Source: CWE-841, <https://cwe.mitre.org/data/definitions/841.html>; PortSwigger, Race conditions, <https://portswigger.net/web-security/race-conditions> [Certain]

Overlap decisions (with `settings` and `organization`):

| Concept | Owner | Decision |
|---|---|---|
| Company, location, time zone, employee type | `settings` | Stay. Calendar references them. |
| List of day types | `settings` reference list `day_type` | New kind, seeded, managed by HR in master data. |
| Approval steps of a calendar change | `settings` workflow definition | New process `calendar.change_approval`. The step instances are in `calendar` (Q2). |
| Notification text of approvals | `settings` templates | Calendar registers its own template keys. |
| Calendar days, change requests, calendar assignment to a location | `calendar` | New. These are dated data, not parameters: Settings holds policy values only. |
| Weekly pattern, shift, "is this a workday for the employee" | `schedule` (later) | Not here. Calendar gives the day entries only. |
| Employee's effective location and employee type | `organization` through `platform/placement` | Read only. |

Recommendation: calendars, entries, and change requests in own tables; definitions of the approval
steps in Settings; a small shared platform package that runs the step instances for `calendar` and
`privacy-notice` (ARC decides the place; A08); no change to the code of `settings`.

## Actors and permissions

Keys follow `docs/modules/rbac/README.md` levels (L243). The key names are a proposal; `feature-design` confirms them.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Calendar viewer | Read calendars, entries, assignments, change requests | `calendar:read` (view) | Companies in the actor's access list; others 404 | planned |
| Calendar maker (HR) | Create and edit calendars, link locations, submit and cancel own change requests | `calendar:manage` (manage; depends on `calendar:read`) | Same | planned |
| Calendar approver (for example the board) | Decide a step of a change request | `calendar:approve` (full; depends on `calendar:read`). The workflow names the key of each step, so a deployment can set another key | Same | planned |
| Master data administrator | Manage the list `day_type` | `master-data:manage` (existing) | As Settings | planned |
| Settings maker, checker | Change the workflow version of `calendar.change_approval` | `settings:manage`, `settings:approve` (existing) | As Settings | planned |
| Feature module (code) | Read the day entries of a date for a location and employee type | none (in-process reader) | n/a | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope:
- Calendars per company, with one default calendar per company (BR1).
- Day entries with an effect (off or work), a day type, and optional employee-type targets (BR2, BR3).
- Calendar change requests with add, move, and remove items, approved by a workflow (BR4–BR10, BR17–BR19).
- Calendar assignment of a location, dated (BR11).
- The reader for other modules (BR12–BR14).
- Company scope, permission keys, activity log (BR16, BR20).
- A list screen of calendars and a month view, a change request form, an approval list (design decides the screens).

Out of scope: see Problem and impact → Non-goals.

## Business rules

Terms: a "day" is a local calendar date (no time of day). The date of a location is its local date by its
IANA time zone. A day "has begun" at a location when its local date has reached the day. "Effect" is OFF
(a day off) or WORK (a working day, for example a substitute workday).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A calendar belongs to one company, has a name that is unique in that company, and an active flag. A company has at most one default calendar. A calendar is deactivated, never deleted. A default calendar, or a calendar that a live or future assignment uses, cannot be deactivated (409). | Issue #33; Q1; D11 | DB + service | planned |
| BR2 | A day entry holds: calendar, date, effect (OFF or WORK), day type, name, optional employee-type targets, and a status "live" or "cancelled". An empty target list means every employee type. A live entry is never edited or deleted. | Issue #33; Q1; Oracle date effectivity | DB + service | planned |
| BR3 | The day type is an item of the reference list `day_type`, managed by HR in Settings master data. The seeds are national holiday, collective leave, local holiday, company holiday, mall closure, and substitute workday. An inactive item cannot be chosen for a new item; old entries keep it. | Issue #33 (master list of holiday types); Q3 | seed + service | planned |
| BR4 | No endpoint writes a day entry directly. Every add, move, and remove of an entry is an item of a Calendar change request with a reason. Nothing applies before the final approval. | Issue #33 BR ("a move happens only through an approved decision"); analisis §VIII | contract + service | planned |
| BR5 | The system never adds, moves, or removes an entry by itself. No rule shifts a holiday that falls on a weekly day off. | Issue #33; analisis §VIII ("Libur nasional di hari Sabtu tetap libur; tidak dipindah otomatis") | design (no such code) | planned |
| BR6 | A change request follows the workflow version of the process `calendar.change_approval` that is effective on its submit date for the company of the calendar. Without one it follows the all-companies version. The steps are copied at submit; a later workflow version does not change the request. A step has an approver key, a time limit, and an escalation target. | Issue #33 (approval flow from Settings); Settings BR21–BR22; Q2 | service | planned |
| BR7 | The maker of a request cannot decide any step of it. One request gets exactly one final decision; a second decision is refused. A reject at any step ends the request. | NIST AC-5; CWE-841; Settings BR15, BR17 | service + DB atomic update | planned |
| BR8 | The date of each item must not have begun at any active location of the company. A request whose item date begins before the final approval becomes expired and applies nothing. | Settings BR9, BR18; issue #33 ("the old calendar still applies to history") | service | planned |
| BR9 | At the final approval, all items apply in one transaction or none applies. A move cancels the old entry and adds a new entry that stores the id of the old one. A remove cancels the entry. A cancelled entry never applies and stays as history. | Q1; D11; Oracle correction | service (`db.InTx`) | planned |
| BR10 | Two live entries of one calendar on one date never apply to the same employee type. The final approval re-checks this; a conflict answers 409 and the request stays pending. | Q1 | service re-check + DB lock on the calendar | planned |
| BR11 | A calendar assignment links one location to one calendar for a period `[from, to)`. One location has at most one assignment on a date (no overlap). The company of the calendar is the company of the location. The start date must not have begun at that location. A change adds a new row and closes the previous row at the new start date. | Q1; organization BR8 pattern | DB exclusion + service | planned |
| BR12 | The reader resolves the calendar of a location on a date: the assignment effective on that date, else the default calendar of the company of the location. When neither exists it returns an error and never a value from code. | Q1; Settings BR7 | reader | planned |
| BR13 | The reader returns the live entries of that calendar on the date that match the employee type (empty target list matches all), with the entry ids and the calendar id. It also answers a date range. | Q1; Q3 | reader | planned |
| BR14 | A date that has begun at the locations of a calendar never changes (BR8). A consumer that stores the entry ids keeps the answer that it used. | Issue #33 AC ("the old calendar still applies to history") | design | planned |
| BR15 | The effect WORK is a fact about a date. Calendar does not check it against any weekly pattern. | Q3; schedule is a later module | design | planned |
| BR16 | A read or write of a calendar, an entry, an assignment, or a request outside the company access list of the actor answers 404, and a list leaves it out. Read needs `calendar:read`; write needs `calendar:manage`. | ADR 0035; S05 | service | planned |
| BR17 | A new request notifies the holders of its first step. A step decision notifies the holders of the next step. The final decision, and an expiry, notify the maker. The text comes from the effective notification template. A notification failure does not roll back the decision. | Settings BR25; Q2 | service + `platform/notify` | planned |
| BR18 | When a step passes its time limit, a River job notifies the escalation target once. | Settings BR23; J03 | River job | planned |
| BR19 | Submit takes an idempotency key. The same key and body make one request. | S11 | DB unique | planned |
| BR20 | Every mutation writes one activity log line in the same transaction, with calendar name, action, and counts; no personal data. | S02 | service | planned |
| BR21 | The day type list, the workflow process, and the template keys are in the Settings catalog or seed. The code holds no list of holidays and no approver. The only fixed values are the invariants: the effect enum, the status enum, and the rules above. | Issue #33 AC; user decision "no hardcode" | catalog seed + archtest | planned |
| BR22 | A change request holds at least one item and at most 100 items. | [Guessing] (a year of national holidays and collective leave is under 40 dates; the cap bounds one request) | service | planned |

## Acceptance criteria

QA runs each row as a black-box case; the automated test covers it as well.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given company A has no default calendar, when HR creates calendar "Kalender Kantor" as default, then it is saved; creating a second default answers 409. | `/calendar` | test |
| AC2 | BR1 | Given calendar "Kalender Kantor" is default, when HR deactivates it, then 409 and it stays active. | `/calendar` | test |
| AC3 | BR2, BR4 | Given a live calendar, when a client sends a direct write of an entry (create, edit, or delete), then the API has no such route (404 or 405). | - | contract test |
| AC4 | BR4, BR9 | Given an approved change request with one ADD item for 2027-03-11 (effect OFF, type national holiday), when the final step is approved, then the entry is live and the reader returns it for that date. | `/calendar/changes/[id]` | test |
| AC5 | BR4 | Given a MOVE item in a pending request, when the reader asks for the old date, then the old entry still applies and the new date has no entry. | - | test |
| AC6 | BR4 | Given a pending MOVE request, when the maker tries to apply it by any route without approval, then it is refused and nothing changes (issue #33: "a holiday swap without approval is refused"). | - | test |
| AC7 | BR5 | Given a national holiday on a Saturday, when the day passes, then the entry stays on Saturday and no job or rule creates a MOVE. | - | test |
| AC8 | BR6 | Given the all-companies workflow version has 2 steps and company A has its own version with 1 step, when HR of company A submits, then the request has 1 step; for company B it has 2. | `/calendar/changes/[id]` | test |
| AC9 | BR6 | Given a request submitted under version V1, when Settings approves version V2 later, then the pending request keeps the steps of V1. | - | test |
| AC10 | BR7 | Given the maker also holds the approver key, when the maker approves its own request, then 403 and the step stays waiting. | `/calendar/changes/[id]` | test |
| AC11 | BR7 | Given two approvers send approve and reject for the same last step in parallel, when both run, then one wins and the other answers 409. | - | concurrency test |
| AC12 | BR7 | Given step 1 of 2 is rejected, when the request is read, then its status is rejected and no entry changed. | - | test |
| AC13 | BR8 | Given a Bali location (WITA, UTC+8) and a Jakarta location (WIB, UTC+7) in company A, and the server time is 2026-12-24 23:30 WIB (2026-12-25 00:30 WITA), when HR submits an ADD item for 2026-12-25, then 422 because the day has begun in Bali. | `/calendar/changes/new` | test |
| AC14 | BR8 | Given a pending request with an item for 2026-12-30 submitted on 2026-12-20, and the final approval comes on 2026-12-30, when the approver decides, then 409 `CHANGE_EXPIRED` and nothing applies. | - | test |
| AC15 | BR9 | Given a request with 3 ADD items where the third item conflicts with a live entry (BR10), when the final step is approved, then 409 and none of the 3 items applies. | - | test |
| AC16 | BR9 | Given an approved MOVE from 2027-03-11 to 2027-03-12, when the entries are read, then the old entry is cancelled, the new entry holds the id of the old one, and the reader returns only the new date. | - | test |
| AC17 | BR10 | Given a live entry on 2027-03-11 for all employee types, when a request adds a second entry on that date for employee type "Kontrak", then the approval answers 409. | - | test |
| AC18 | BR10 | Given a live entry on 2027-03-11 for type "Tetap" only, when a request adds an entry on that date for type "Kontrak" only, then it applies; the reader returns the entry that matches each type. | - | test |
| AC19 | BR11 | Given location L has an assignment to calendar K1 from 2027-01-01, when HR links L to K2 from 2027-02-01, then K1 closes on 2027-02-01 and the reader returns K1 for 2027-01-31 and K2 for 2027-02-01. | `/calendar/locations` | test |
| AC20 | BR11 | Given location L of company A, when HR links L to a calendar of company B, then 422. | - | test |
| AC21 | BR11 | Given a link whose start date has begun at L, when HR submits it, then 422. | - | test |
| AC22 | BR12 | Given location L has no assignment and company A has a default calendar, when a feature asks for L on 2027-03-11, then it gets the default calendar. | - | test |
| AC23 | BR12 | Given no assignment and no default calendar, when a feature asks, then the reader returns the error no-calendar and no value. | - | test |
| AC24 | BR13 | Given a substitute workday entry (effect WORK) on Saturday 2027-04-03, when a feature asks for that date, then it gets the entry with effect WORK and its id. | - | test |
| AC25 | BR14 | Given a date that has begun and a later request that targets it, when HR submits, then 422 (BR8); the reader still returns the old answer. | - | test |
| AC26 | BR16 | Given an actor whose access list lacks company B, when it reads or writes a calendar of company B, then 404; a list leaves the calendar out. | - | test |
| AC27 | BR16 | Given an actor with `calendar:read` only, when it submits a request, then 403. | - | test |
| AC28 | BR17 | Given a new request, when it is submitted, then the holders of step 1 get one notification with a link to the request; the decision gives the maker one notification. | - | test |
| AC29 | BR18 | Given step 1 has a time limit of 24 hours, when 24 hours pass with no decision, then the escalation target gets one notification; a rerun sends no second. | - | job test |
| AC30 | BR19 | Given two submits with the same idempotency key and body, when both run, then one request exists. | - | test |
| AC31 | BR20 | Given any mutation, when it commits, then one activity log line exists in the same transaction. | - | test |
| AC32 | BR21 | Given an empty database after the catalog sync, when the code is searched for holiday dates, then none are found, and the day types and the workflow come from seed data. | - | archtest + test |
| AC33 | BR22 | Given a request with 101 items, when HR submits, then 422. | - | test |

QA scope: report needed: black box AC1–AC33, white box BR1–BR22. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

Required: the module touches scoped data and approvals (AB4 mandatory).

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Approval bypass | Maker calls approve on its own request, or sets the status in a body field | 403, or 422 for an unknown field; status unchanged | S01, BR7 | AC10 | planned |
| AB2 | Double decision | Two approvers decide the last step in parallel | One effect, the other 409 | D12–D14, BR7 | AC11 | planned |
| AB3 | Replay of submit | Same submit sent twice | One request | S11, BR19 | AC30 | planned |
| AB4 | Cross-scope read and write | An actor outside company B asks for a calendar or request id of company B | 404; not in the list | S09, BR16 | AC26 | planned |
| AB5 | Rewrite of history | A request that moves a day that has begun | 422 | BR8 | AC13, AC25 | planned |
| AB6 | Stale approval | Approval after the item date began | 409 `CHANGE_EXPIRED`, nothing applies | BR8 | AC14 | planned |
| AB7 | Partial apply | One item of a request fails at approval | None applies | BR9 | AC15 | planned |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `Problem and impact`; issue #33 |
| C2 | Actors, permissions, scope | Clear | `Actors and permissions`; ADR 0035. Key names are a proposal that `feature-design` confirms (Decision A5) |
| C3 | Scope and non-goals | Clear | `Scope`; Q3 default |
| C4 | Rules and examples | Clear | BR1–BR22, AC1–AC33 |
| C5 | Data, lifecycle, delete strategy | Clear | BR1, BR2, BR9 (nothing is deleted; D11); retention: Decision A4 |
| C6 | States and transitions | Clear | Request: pending → approved, rejected, expired, cancelled (BR7, BR8). Entry: live, cancelled |
| C7 | UX flow and list mode | Partial | Screens go to `ui.md` in `feature-design`. List mode per screen: ask in design (`AGENTS.md` → Open decisions) |
| C8 | Edge, failure, abuse cases | Clear | AB1–AB7; time zone edge AC13 |
| C9 | Integrations and background work | Clear | BR17, BR18 (River job, notify). No external system |
| C10 | Non-functional, privacy, compliance | Clear | No personal data in the module. Audit BR20. Volume: under 40 dates per company per year |
| C11 | Impact on modules and contract | Clear | `Codebase findings` → Affected; new OpenAPI paths and keys come in design |
| C12 | Terminology | Partial | New terms (Kalender, Entri hari, Perubahan kalender, Penunjukan kalender) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC33 |

## Clarifications

### Session 2026-12-22

Round 1 was answered by the user on 2026-12-22: option 1 for Q1, Q2, and Q3. Round 2 (Ready stop, the same day): the user answered "ya" and confirmed the other defaults as decisions. Rows A1–A7 are user decisions, no longer ASSUMPTION.

- Q1 (model: target per group and location) → A: named calendar per company; each location links to one calendar by a dated assignment; a location without a link uses the company default calendar; an entry may limit itself to employee types. A mall calendar is a calendar that the mall's stores link to. (user decision 2026-12-22; source: Oracle schedule resolution; `locations` and employee type exist)
- Q2 (approval engine) → A: the step definitions stay in Settings workflow (process `calendar.change_approval`); the step instances are in `calendar`, run by a small shared platform package; Settings code is not refactored. (user decision 2026-12-22; source: `docs/modules/settings/data.md:76-78`, A02, A08)
- Q3 (content of the mall calendar) → A: day status per date and a name only. Mall opening hours belong to `schedule` (#32). (user decision 2026-12-22; source: PRD rows `schedule`)
- Decision A1 (user decision 2026-12-22, round 2): the issue lists "handling of a holiday that falls on a specific workday" as a Settings parameter. The only handling that the issue and the analysis allow is "no automatic move" (BR5). It is an invariant, so no parameter exists for it. A different handling is a new decision. → BR5 applies; the start bundle shows it.
- Decision A2 (user decision 2026-12-22, round 2): a calendar of company A is not shared with company B; HR enters national holidays once per company. A copy tool is a non-goal. → the start bundle shows it.
- Decision A3 (user decision 2026-12-22, round 2): a step approver does not enter the password again (Settings BR16 does, for sensitive values). A calendar change is not a sensitive parameter. [Guessing]
- Decision A4 (user decision 2026-12-22, round 2): entries, requests, and assignments are kept with no deletion job, because they are history. Final retention is OD-011 (open decision of the business analysis). → no cleanup job.
- Decision A5 (user decision 2026-12-22, round 2): the permission keys `calendar:read`, `calendar:manage`, `calendar:approve` are a proposal; `feature-design` confirms them with the levels in `permissions.yaml`.
- Decision A6 (user decision 2026-12-22, round 2): the cap of 100 items per request (BR22) and the rule that a date "has begun" at any active location of the company are copied from the Settings pattern. [Guessing for 100]
- Decision A7 (user decision 2026-12-22, round 2): no employee-facing view of the calendar in this job; schedule and attendance screens will show holidays.

Dependencies on the parallel pipelines (not designed here):
- `feature/company-access-scope` (user, rbac, activity-log): the activity log lines of calendar hold no personal data, so no blocker. Company filtering of log rows lands there.
- `feature/employee-import` (employee): no dependency. Calendar reads the placement of an existing employee only.
- `feature/calendar-privacy`, module `privacy-notice`: shares the platform package for approval steps (Q2). ARC designs it once for both modules.

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7). 22 rules, 33 examples, 0 ASSUMPTION (A1–A7 are user decisions), 7 abuse cases.

SA hand-off (2026-12-22, solo mode):
- The module has screens: `SA` still writes the `ui.md` requirements (`feature-design` step 6 part A). PRD row: `ready`, Next `SA`.
- Self-review SA: every BR has an AC; each rejecting rule has a negative AC; the time zone edge has a number check (AC13: 2026-12-24 23:30 WIB is 2026-12-25 00:30 WITA); coverage C7 and C12 stay Partial by design (screens and terms are written in design).
- Open items for `ARC`: the place and shape of the shared approval-step package (one design for `calendar` and `privacy-notice`); the permission key names and levels (Decision A5); the exclusion that enforces BR10 for employee-type targets.
- SA executor: claude:sonnet (this session).

## Open questions

- Place and shape of the shared approval-step package — owner: ARC (feature-design), blocks: plan.
