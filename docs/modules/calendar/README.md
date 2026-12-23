# Calendar

Status: planned (docs/plans/2026-12-22-calendar-privacy.md)
Owner modules: backend `apps/api/internal/modules/calendar/`, contract `packages/contract/openapi/paths/calendar.yaml`, form schemas `packages/shared/src/calendar/`, frontend `apps/web/src/features/calendar/`
Base path: `/api/app/calendar`
Plans: [`2026-12-22-calendar-privacy`](../../plans/2026-12-22-calendar-privacy.md)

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
  - ~~Automatic import of the government decision (SKB 3 Menteri). HR types the days.~~ Replaced on 2026-12-22 by the user requirement of `Delta 2026-12-22` (BR23–BR33): the calendar imports the days from an external source.
  - An outbound call from a request path. Only the sync job calls the source (BR24).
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

- The push sender has an SSRF-safe outbound client: it dials only public addresses, refuses every redirect, and sets request and dial
  timeouts, with no proxy (`apps/api/internal/platform/push/client.go:77-119`, `ControlPublicOnly`, `RefuseRedirect`, `NewHTTPClient`).
  It is the precedent for the holiday source client (S21, S23).
- River periodic jobs are registered in `cmd/worker` with a fixed `ID` (`apps/api/cmd/worker/jobs.go:25-48`; J09). The API process only
  inserts jobs (J01).
- Process configuration is read by `caarlos0/env` in `platform/config` (`apps/api/internal/platform/config/config.go:39`); infrastructure
  values stay there (Settings non-goals). A source host is such a value.

Reuse: `platform/settings` (catalog registry, reader of lists), `platform/rbac` company scope,
`platform/notify`, `platform/jobs` (River `InsertTx`), `platform/activity`, `db.InTx`,
`EXCLUDE USING gist` with `daterange` (`00003_settings.sql:178-184`), `platform/placement`.

Affected: none of the implemented modules changes behavior. `settings` gets one reference list kind,
one workflow process, and notification template keys through the catalog (data only).

Not found:
- No calendar, holiday, or day-type table, endpoint, or screen. Search: `rg -i "holiday|calendar|libur"`
  in `apps/` found no feature code. No location group exists (organization non-goal).
- No shared approval-step engine for feature modules (ADR 0038 adds the small platform package).
- No holiday source client, snapshot table, or sync job. No outbound HTTP code other than the push sender.
- Development data: not read (no calendar data exists; a worker does not run `psql`).

Practice (accessed 2026-12-22):
- Practice: The government sets national holidays and collective leave (cuti bersama) for each year by one joint decree of three ministers (SKB 3 Menteri), published in the previous year. Source: Setneg, "Inilah SKB 3 Menteri Libur Nasional dan Cuti Bersama 2026", <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2026>; the 2027 decree is also published, <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2027> [Certain that the decree exists each year; the text of each decree was not read in this session]
- Practice: An employee is not obliged to work on a national holiday. An employer that makes the employee work must pay overtime pay. Collective leave counts as annual leave, and work on it keeps the annual leave right. Replacing a holiday with another rest day does not remove the overtime right. Source: Kemnaker statement in Antara, <https://m.antaranews.com/amp/berita/4527325/kemnaker-ungkap-aturan-soal-libur-dan-cuti-bersama>; Hukumonline, <https://www.hukumonline.com/klinik/a/pengusaha-minta-karyawan-bekerja-di-hari-libur-lebaran--bolehkah-lt53bb9345be1fd>; Katadata, <https://katadata.co.id/berita/industri/6aaa599202c89/skb-libur-dan-cuti-bersama-2027-terbit-menaker-beberkan-hak-pekerja> [Likely: press reports of the ministry; the article of the law was not verified]. Consequence: the calendar states facts only; pay and leave rules belong to later modules (non-goals).
- Practice: A date-effective row is added, never overwritten; a correction differs from an update. Source: Oracle HCM, Date Effectivity, <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/date-effectivity.html> [Certain]
- Practice: Resolve a schedule or calendar by a fixed order from the most specific target to the least specific. Source: Oracle, "How an Individual's Schedule Is Identified", <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/how-an-individual-s-schedule-is-identified.html> [Certain]
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` on a `daterange`. Source: PostgreSQL Range Types, <https://www.postgresql.org/docs/14/rangetypes.html> [Certain]
- Practice: Define which changes need approval, and let the same person not propose and approve. Source: NIST SP 800-53 r5 CM-3, AC-5, <https://csf.tools/reference/nist-sp-800-53/r5/cm/cm-5/> [Certain]
- Practice: Make each approval state change atomic; an approval bypass and two approvers in a race are the main abuse cases. Source: CWE-841, <https://cwe.mitre.org/data/definitions/841.html>; PortSwigger, Race conditions, <https://portswigger.net/web-security/race-conditions> [Certain]

Practice for the holiday source (accessed 2026-12-22; web search only, no source was downloaded or called):
- Practice: The official source is the SKB 3 Menteri (Menaker, Menag, MenPANRB). It is signed in the year before. The 2026 SKB (number 1497/2025, 2/2025, 5/2025) has 17 national holidays and 8 collective leave days. The 2027 SKB is out (September 2026). It is published as news pages and documents, not as an API. Source: Setneg, <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2026>, <https://setneg.go.id/baca/index/inilah_skb_3_menteri_libur_nasional_dan_cuti_bersama_2027>; MenPANRB, <https://www.menpan.go.id/site/berita-terkini/penetapan-libur-nasional-dan-cuti-bersama-2026-menteri-panrb-permudah-perencanaan-kegiatan-dan-layanan-masyarakat> [Certain that the decree exists and when; the two press sources of 2027 differ on the count of national holidays (17 or 18), so a count is never a hard check]
- Practice: The decree marks cuti bersama apart from national holidays. A national holiday is a day off by decree. Cuti bersama counts as annual leave for the private sector. Source: Katadata, <https://katadata.co.id/berita/industri/6aaa599202c89/skb-libur-dan-cuti-bersama-2027-terbit-menaker-beberkan-hak-pekerja>; Antara, <https://m.antaranews.com/amp/berita/4527325/kemnaker-ungkap-aturan-soal-libur-dan-cuti-bersama> [Likely]. Consequence: the adapter maps the two kinds to two day types (BR23).
- Practice: Community JSON APIs exist: `radyakaze/api-hari-libur` (libur.deno.dev; MIT by the ecosyste.ms index; last push November 2023, so it can be stale), `gerinsp/dayoff-API` (last push January 2025), `ilramdhan/holidayapi` (Go, reads the SKB). They have no SLA. The licence must be read from each LICENSE file. Source: <https://awesome.ecosyste.ms/projects/github.com%2Fradyakaze%2Fapi-hari-libur>, <https://repos.ecosyste.ms/hosts/GitHub/repositories/gerinsp%2Fdayoff-API>, <https://awesome.ecosyste.ms/projects/github.com%2Filramdhan%2Fholidayapi> [Likely: index pages; live status not checked]. Consequence: a snapshot in the database and a CSV fallback (BR24, BR31); a plan task probes the real API response before the adapter is built (L578).
- Practice: The Google Calendar Indonesia public holiday feed takes its data from timeanddate.com. The terms of that feed were not found. Source: Google Blog, <https://blog.google/products-and-platforms/products/workspace/google-calendar-changes-cultural-moments/> [Likely]. Consequence: not used.
- Practice: A mid-year change of the SKB was not found for 2026. The history of other years is not verified [Guessing]. A weekly sync plus a manual action covers a revision (user, Q2).
- Practice: Treat third-party responses as untrusted: validate the shape, set a timeout and a size cap, and re-check any value that changes money or status. Source: this repo, S23 (`.agents/skills/backend-dev-flow/references/rules.md`); OWASP API Security Top 10:2023 API10 Unsafe Consumption of APIs, <https://owasp.org/API-Security/editions/2023/en/0xaa-unsafe-consumption-of-apis/> [Certain]. Consequence: the sync only proposes a change request; a human approves it (BR25, user Q4 = 1).
- Practice: An outbound fetch of a URL that comes from configuration or a user needs a host allowlist and a block of private addresses. Source: OWASP SSRF Prevention Cheat Sheet, <https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html>; this repo, S21 [Certain]. Consequence: BR30.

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
| Calendar maker (HR) | Also press "Sinkronkan" and upload the SKB CSV (BR24, BR31) | `calendar:manage` | The run is global; the requests it creates go to the calendars of the actor's companies only (BR25) | planned |
| Calendar maker (HR) | Also download the CSV templates, preview a CSV of entries, and submit it as change requests (BR40–BR54) | `calendar:manage` (no new key: the import is a bulk form of the submit of BR4) | Only rows of companies in the actor's access list (BR41) | planned |
| Worker (River) | Run the weekly sync and the manual sync, expire requests, escalate steps | n/a | n/a | planned |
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

- Holiday source (user 2026-12-22): the snapshot, the weekly sync, the manual "Sinkronkan", the CSV fallback, the override beside the source value, the half day, the kill switch, and the failure state (BR23–BR33).
- CSV import of entries (user 2026-12-23): extra holidays, special work days, and half days per company, calendar, or location. The import creates change requests, never entries (BR40–BR54). The source CSV (BR31) moves to the same pattern: template, preview, review, job (BR51, BR54).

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
| BR17 | A new request notifies the holders of its first step. A step decision notifies the holders of the next step. The final decision, a cancel, and an expiry notify the maker; a cancel by the maker also notifies the holders of the current step. A request with the origin SYNC has no maker: its recipients are in BR36. The text comes from the effective notification template. A notification failure does not roll back the decision. | Settings BR25; Q2 | service + `platform/notify` | planned |
| BR18 | When a step passes its time limit, a River job notifies the escalation target once. | Settings BR23; J03 | River job | planned |
| BR19 | Submit takes an idempotency key. The same key and body make one request. | S11 | DB unique | planned |
| BR20 | Every mutation writes one activity log line in the same transaction, with calendar name, action, and counts; no personal data. | S02 | service | planned |
| BR21 | The day type list, the workflow process, and the template keys are in the Settings catalog or seed. The code holds no list of holidays and no approver. The only fixed values are the invariants: the effect enum, the status enum, and the rules above. | Issue #33 AC; user decision "no hardcode" | catalog seed + archtest | planned |
| BR22 | A change request holds at least one item and at most 100 items. | [Guessing] (a year of national holidays and collective leave is under 40 dates; the cap bounds one request) | service | planned |

Delta 2026-12-22 (user requirement "Indonesian holiday API with overrides", with design round 2). BR23–BR33 are new (BR34–BR39 and AC54–AC66 follow from design review 1). They extend, and do not replace, BR1–BR22: BR4 (every entry change is an item of an approved request) holds for the sync and for every override (Q4 = 1). The effect HALF (BR28) extends the enum of BR2 and the reader of BR13. "Item action CHANGE" (BR26) is a fourth action next to add, move, and remove (BR4, BR9).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR23 | The calendar takes national holidays and cuti bersama of a year from an external source, so HR does not type them each year. The adapter reads only the source kind: a "national holiday" is the kind `NATIONAL_HOLIDAY` and a "cuti bersama" is `COLLECTIVE_LEAVE`. The Settings parameter `calendar.source_day_types` maps each kind to a day type code (first value: `HOLIDAY_NATIONAL` and `COLLECTIVE_LEAVE`), and the code holds no day type code (BR21). Both have the effect OFF. A kind with no code, or a code that is no active day type, ends the run FAILED with `DAY_TYPE_MISSING`. The approval of a SYNC request reads the same parameter to set the source kind of an entry. A source day with another kind, or a date outside the synced year, is refused (BR30). | User 2026-12-22 (requirement 1); SKB 3 Menteri | adapter + service | planned |
| BR24 | The result of each successful run is stored in the database as a source snapshot: one row per date and kind, with the source name and the run id and time. The calendar and every other module read the database only and never call the source in a request. When the source is down or the sync is off, the last snapshot stays in use. A run promotes its snapshot for all its years in one transaction, or for none (BR37). Only the weekly sync job and the manual "Sinkronkan" action call the source, and both run in the worker. | User 2026-12-22 (answer to Q1) | DB + job | planned |
| BR25 | After a successful run, the sync compares the snapshot with the live source-origin entries of each calendar that follows the source (BR32). For each such calendar with a difference, the sync creates one change request, and it first supersedes the pending SYNC request of that calendar (BR34), so a calendar never has two pending SYNC requests. The request has the origin SYNC, no maker account (BR36), and items: ADD (a source day without an entry), REMOVE (a source-origin entry that the source no longer lists), and CHANGE (the source name or kind changed). It follows BR6 to BR10 like a manual request: it applies only after the approval of its workflow. The sync never writes an entry itself. | User 2026-12-22 (answer to Q4 = 1); S23; BR4 | job + service | planned |
| BR26 | Every date stays adjustable after the import. HR adds a holiday (ADD), cancels an imported holiday so that the day is a workday (REMOVE), moves a day (MOVE), and changes a day (CHANGE: effect, day type, name, employee types, or half-day hours), all as items of a request with an approval (BR4). An entry keeps its source value (source date, source name, source kind) next to the effective value; a replacement entry copies the source value of the entry that it replaces. The change request names who proposed and who decided, and when; the request detail shows it, the day list links to it (AC41). A MOVE keeps every attribute of the entry except the date (BR38). The origin of a replacement entry is in BR35. | User 2026-12-22 (requirement 2); BR4 | service + DB | planned |
| BR27 | A sync never overwrites an override. For a date where a calendar has a live entry with the origin MANUAL, or has a cancelled source-origin entry that a manual request cancelled, the sync creates no item and counts the date as skipped (`skipped_overrides` of the run). A later source change on such a date is shown to HR beside the override and is not applied. The exact set of protected dates is in BR35. | User 2026-12-22 (requirement 2: "an adjustment must survive the next sync") | job + service | planned |
| BR28 | An entry has the effect OFF, WORK, or HALF. HALF is a working day with limited hours. It needs a work-from time, a work-until time, or both, in the local time of the location. When both exist, from is before until. OFF and WORK have no time. The calendar states only these bounds. The shift, the break, and any pay rule belong to `schedule` (#32), which intersects the bounds with the shift of the employee. | User 2026-12-22 (answer to Q3 = 1) | DB CHECK + service | planned |
| BR29 | The sync has a kill switch: the Settings parameter `calendar.sync.enabled` (global, boolean). When it is false, the periodic job exits with the run status SKIPPED and makes no call, and the manual action answers 409 `SYNC_DISABLED`. The weekly job runs on Monday at 03:00 in `BUSINESS_TIME_ZONE`. The years that a run fetches are the current year and the next years up to the Settings parameter `calendar.sync.years_ahead` (seed 1). | User 2026-12-22 (answer to Q2 = 1; kill switch); no hardcode | job + Settings | planned |
| BR30 | The source client is limited. The host comes only from the process configuration, never from a user or a request. The scheme is https and the host must be a public address. The client refuses a redirect, sets a timeout, and caps the response size. The adapter checks the shape of the response: every date is in a requested year and the number of days is at most 100 per year. A response that fails any check makes the run FAILED and writes no snapshot row. | User 2026-12-22 (allowlisted host, timeout); S21; S23 | platform client + adapter | planned |
| BR31 | HR can upload the SKB as a CSV file when the API is down or stale. The upload follows the pattern of BR44 and BR49: a preview in the request (the platform reader, the checks of BR30, the mapping of BR23, the counts of days and years, the issues), a review, and an explicit execute that runs in the River job `calendar_source_csv_import`. The job is one chunk in one transaction (BR37): it stores a successful run of the kind CSV and the trigger UPLOAD, the days and the covered years, and goes on as in BR25 and BR34. The result gives the run id and the number of requests created. If the job fails, nothing is stored: the old snapshot and the old pending SYNC requests stay as they were (BR37). The execute needs a preview with 0 error rows (BR54). | User 2026-12-22 (answer to Q1: CSV fallback); user 2026-12-23 (Q-IMP8) | service + job | planned |
| BR32 | A calendar has the flag "follows the source" (default false). Only a calendar with the flag receives the requests of BR25. HR sets the flag with `calendar:manage`. | User 2026-12-22 (the sync must not touch a calendar that does not want it; one source serves many companies) | service | planned |
| BR33 | Each run (SCHEDULE or MANUAL, kind API or CSV) stores its status (QUEUED, RUNNING, SUCCEEDED, FAILED, SKIPPED), start and end time, a short error code, the counts (days read, requests created, dates skipped for an override, dates skipped for a begun date), and who started it. The screen shows the last success and the last failure. At most one run is QUEUED or RUNNING at a time; a second manual action answers 409 `SYNC_RUNNING`. | User 2026-12-22 (failure state); S15 | DB partial unique + job | planned |
| BR34 | Reconcile on each successful run (API or CSV). For each calendar that follows the source, in one transaction under the calendar lock: (1) the pending request with the origin SYNC of that calendar, if any, gets the status SUPERSEDED (its open steps become SKIPPED, and the holders of its current step are notified); (2) the sync computes the difference between the new snapshot and the live entries (never from pending requests), and creates one new request if the difference has an item. A calendar never has two pending SYNC requests, and a date is in at most one pending SYNC request. A pending MANUAL request is not touched; if it and a later SYNC request name the same date, the approval re-check of BR8 and BR10 decides (409 `CONFLICT`). Approval of a superseded request answers 409 `CHANGE_SUPERSEDED`. Because the supersede and the new snapshot commit together (BR37) and approval takes the same lock, an approved SYNC request always matches the snapshot that is current at that moment. | Design review c1-F1 | job + service | planned |
| BR35 | Origin and protected dates. A request item MOVE, CHANGE, or REMOVE by a MANUAL request on an entry with the origin SOURCE cancels it and (MOVE, CHANGE) creates a replacement with the origin MANUAL that copies the source date, name, and kind of the old entry. A CHANGE from a SYNC request creates a replacement with the origin SOURCE and the new source values, because the source drives it. For a calendar, a source date D is protected when any of these exists: a live MANUAL entry on D; any MANUAL entry whose source date is D (live or cancelled, so a moved entry still protects its old source date); or a SOURCE entry on D that a MANUAL request cancelled. For a protected date the sync creates no item and counts it in `skipped_overrides`. An unprotected SOURCE entry follows the source. | Design review c1-F2; BR27 | service + DB | planned |
| BR36 | System proposer. A request with the origin SYNC has no maker (`maker_account_id` is null) and the run id (`source_run_id`). The screens show "Sistem (sinkronisasi)". The activity log line of its creation names the run and no account. BR7 has no maker to exclude, so any holder of a step key may decide a SYNC request. A SYNC request cannot be cancelled by a person (409 `NOT_CANCELLABLE`); an approver rejects it. The recipients that BR17 gives to the maker go, for a SYNC request, to the holders of the approver key of its first step inside the company scope, at the time of the event (approve, reject, expiry, supersede). | Design review c1-F3; BR7, BR17 | service + job | planned |
| BR37 | Atomic promotion. A run fetches all its years first and checks all of them (BR30). Only then, in one transaction, it stores the days and the covered years, sets SUCCEEDED, and reconciles (BR34). The current snapshot of a year is the one of the latest SUCCEEDED run that covers the year. A run that fails at any year, any check, or any step of the transaction stores no day and changes nothing that a reader or a screen sees; the earlier snapshot stays active. The CSV import runs the same transaction in its job, as one chunk, for the years of the file. A retry of the CSV job after the commit finds `chunks_done` = 1 and only completes the run record, so no second run or request exists. The promotion of the snapshot, the supersede of the old pending SYNC request of each calendar (BR34), and the creation of the replacement request commit together or roll back together, for the worker run and for the CSV job. If any part fails, the old snapshot and the old pending request stay unchanged and no new request exists. | Design review c1-F4, c2-F2; BR24 | job + service (`db.InTx`) | planned |
| BR38 | Item fields per action. ADD needs `entry_date`, `effect`, `day_type_id`, `name` (times by BR28, employee types optional) and has no `entry_id`. CHANGE needs `entry_id` and at least one of `effect` (with its times), `day_type_id`, `name`, `employee_type_ids`; it has no `entry_date`; an omitted field keeps the value of the entry. MOVE needs `entry_id` and `entry_date` and nothing else: it keeps every attribute except the date. REMOVE needs `entry_id` and nothing else. A field that the action forbids answers 422. | Design review c2-F1; BR26, BR28 | schema + service | planned |
| BR39 | Expiry. The expiry is one conditional `UPDATE` of the request from PENDING to EXPIRED. The final approval is one conditional `UPDATE` from PENDING to APPROVED. Both take the locks in the same order: first the calendar lock, then the request row, then the step rows. So one of them wins and the other finds 0 rows (approval answers 409 `CHANGE_EXPIRED`). The final approval, after it holds both locks, checks again every date that an item touches against the most advanced local date of the active locations of the company (BR8; each location uses its own time zone). If any date has begun, the approval does not apply anything: in the same transaction it sets the request EXPIRED and the open steps EXPIRED, commits that expiry, and answers 409 `CHANGE_EXPIRED`. An approval that finds the request not PENDING after it holds the locks answers by the status it finds: 409 `CHANGE_EXPIRED` for EXPIRED, 409 `CHANGE_SUPERSEDED` for SUPERSEDED, and 409 `NOT_PENDING` for APPROVED, REJECTED, or CANCELLED; it changes nothing. A request expires as a whole when any date that an item touches has begun at a location of the company (the old date and the new date of a MOVE, the date of an ADD, CHANGE, or REMOVE entry). A part of the items is never applied, because the approvers decided on the whole set. The expiry job selects as candidates the PENDING requests whose earliest touched date may have begun in some zone, then re-checks the dates under the calendar lock and the request row lock; it expires the request only when a touched date has begun, and otherwise changes nothing and leaves the request PENDING. At expiry the open steps become EXPIRED with no decider; the maker (BR36 for SYNC) is notified. | Design review c3-F2; BR8, BR9 | service + job | planned |

Delta 2026-12-23 (user requirement: "CSV import for every module that can use it; a queue when it is heavy; a loader in the frontend; a template download"). BR40–BR53 and AC69–AC86 are new. They extend BR4 (every entry change is an item of an approved request) and reuse the submit of BR4–BR10, BR17–BR22 without change. The shared CSV platform is `feature/csv-import-platform` (`platform/csvimport`, `platform/importrun`, and `apps/web/src/components/import/`). Its design is written and not merged: see [Platform dependency](#platform-dependency). Round 2 of the same day (review step, job, valid rows only) rewrote BR42 to BR53.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR40 | HR uploads a CSV of days. The import turns the valid rows into ADD items of change requests. It writes no entry and no item of another action. Each request is a manual request: origin MANUAL, the uploader is the maker, and BR4 to BR10, BR17, BR18, and BR22 apply without change. The import adds no approval path and no permission key. | User 2026-12-23; BR4 | service + job | planned |
| BR41 | A row names `COMPANY_CODE` (required, a company in the access list of the actor) and the target calendar. The target is `CALENDAR_NAME` (an active calendar of the company), or `LOCATION_CODE` (a location of the company: the calendar of its assignment on `DATE`, else the default calendar, as BR12), or neither (the default calendar of the company). When both are given, they must resolve to the same calendar. A company that is unknown or outside the access list gives the same row error `COMPANY_NOT_FOUND` (ADR 0035). A `LOCATION_CODE` row whose calendar serves more than one location gets the warning `LOCATION_SHARED_CALENDAR`; a warning does not block (Q-IMP6). A calendar holds days for all of its locations. A day for one location only needs a calendar that only that location uses. | User 2026-12-23 ("per company or location"); BR11, BR12, BR16 | service | planned |
| BR42 | One import makes one change request for each target calendar. The request holds the valid rows of that calendar as ADD items, in file order. A request is atomic: all of its items or none. The worker creates the requests one calendar group at a time, each in its own `db.InTx` with the progress update. A failed group does not undo a committed group. The service takes the locks of the manual submit (the idempotency lock, then any calendar lock of its re-check) in the order of the manual submit. Groups run in ascending calendar id, so two jobs never wait on each other in a cycle. The approval takes the calendar lock first and never the idempotency lock, so no cycle exists with it (data.md → Locks). | User 2026-12-23 ("one change request with many items"); BR9; platform BR13, BR14 | job + service (`db.InTx`) | planned |
| BR43 | A row follows the item rules of BR38 for ADD: `DATE` (YYYY-MM-DD), `EFFECT` (OFF, WORK, or HALF), `DAY_TYPE_CODE` (an active item of the list `day_type`), `NAME` (1 to 100 characters), `WORK_FROM` and `WORK_UNTIL` (HH:MM, only for HALF, BR28), and `EMPLOYEE_TYPE_CODES` (items of `employee_type`, separated by `\|`; empty means every type). The date must not have begun at any active location of the company (BR8). The row must not repeat a calendar, a date, and an overlapping employee-type scope of an earlier row (`DUPLICATE_IN_FILE`), and must not conflict with a live entry (`ENTRY_EXISTS`, BR10). A row with an error issue is an error row; a row with only warnings is a valid row. The preview stores the valid rows only. The preview and the worker use one validation function that the manual submit also uses (DRY). | User 2026-12-23; BR8, BR10, BR28, BR38; platform BR8 | service | planned |
| BR44 | The review comes before the execute. The review shows every issue of the preview, the counts of valid rows and error rows, and one card for each target calendar. The execute is a separate, explicit action. It processes the valid rows only. Its confirm text names both counts, for example "9 baris valid akan diajukan. 1 baris galat tidak ikut." The user may fix the file and upload again instead. An execute with 0 valid rows answers 400 `IMPORT_NO_VALID_ROWS`. | User decision 2026-12-23 (Q-IMP2) | service + web | planned |
| BR45 | Limits are Settings parameters, with seeds. `calendar.import.max_rows` (seed 500, range 1 to 2,000): data rows in one file. `calendar.import.max_items` (seed 100, range 1 to 100): ADD items in one request; the ceiling is BR22 and the check of `calendar_change_items.seq`. `calendar.import.max_file_kib` (seed 256, range 16 to 2,048): file size. The reader gets them as `Limits` and the platform ceilings (10 MiB, 5,000 rows) are above them. A file over the size or the row cap answers 413 before any row check. In one calendar group, the rows after the first `max_items` valid rows (file order) are error rows `ITEM_LIMIT` (Q-IMP3). A change of a value needs no code change. | User 2026-12-23 ("item cap from Settings"); no hardcode (BR21); platform BR2, BR17 | Settings + service | planned |
| BR46 | The preview takes one `reason` (1 to 500) for all requests of the import. The run stores it with the valid rows. Each request freezes the effective workflow of its company when the worker creates it (BR6). A company with no workflow step gets the error row `NO_APPROVAL_FLOW` for each of its rows in the preview. The review shows the steps and the warning `NO_ACTIVE_HOLDER` for each calendar group, as the calendar page does. | BR6, BR19; Q-IMP2 | service | planned |
| BR47 | The preview is a run of the platform store `import_runs`, state `previewed`, with the valid rows as its payload. It belongs to the actor, the module `calendar`, and the type `entries`: another account, another module, or an unknown id gets 404. A preview expires after 30 minutes; an execute after that answers 400 `IMPORT_PREVIEW_EXPIRED`. The file itself is not stored. The worker checks every row again against the current state (BR8, BR10, BR43) when it handles its group. A row that no longer passes (a date began, an entry was added, a calendar was deactivated, the workflow lost its steps) is skipped: it counts in `skipped` and its issue is in the result. The other rows go on. | Platform BR10, BR15, BR16; S05 | platform store + job | planned |
| BR48 | The execute is one transaction: the conditional change `previewed` to `queued`, the River job `InsertTx` (unique by `import_id`), and the activity line. A second execute of the same `import_id` answers 409. Two parallel executes make one job (J03). The key of each request is a UUID v5 of the `import_id` and the calendar id, stored in `calendar_requests` (S11; BR19), so a retry of a group finds its request and makes no second one. A retry also resumes at `chunks_done`. | Platform BR11, BR13; S11, D13, J03 | platform store + DB unique + job | planned |
| BR49 | The execute runs in the River job `calendar_entry_import`, never in the request. The preview (parse and checks) runs in the request under the row cap. The status is `queued`, `active`, `completed`, or `failed`, with progress 0 to 100: the share of calendar groups finished. The job args hold `import_id` and the owner account id only (J04). The last failed attempt gives `failed` with a fixed code; the requests that are already created stay. The payload is deleted at `completed` and at `failed`. The result (counts, the requests, the skipped rows) is kept 7 days. | User decision 2026-12-23 (Q-IMP1); platform BR11 to BR16; J01 to J06 | job | planned |
| BR50 | The template is a CSV from the API: UTF-8 BOM, CRLF, a header row, a `#` marker row, and one `#` example row (the reader skips both). The header list is one ordered list in the API; the web keeps no copy (H01). The template download is next to the upload control. A template uploaded without a change has no data row and answers 400 `IMPORT_FILE_INVALID`. | User 2026-12-23; platform BR9 | platform writer + service | planned |
| BR51 | The source CSV (BR31) follows the same pattern and uses the same platform parts as the entry import (reader, template writer, run helper, web parts), with the import type `source`. Its columns (`DATE`, `KIND`, `NAME`) and its 64 KiB cap stay. It has its own column list, mapper, and template, because its effect differs: a snapshot and the reconcile of BR34, not change requests. The header match ignores case, so the locked lower-case names still work. | User 2026-12-23 (Q-IMP8); DRY (`AGENTS.md` → Coding guidelines 3) | platform + service | planned |
| BR52 | The import routes need `calendar:manage`; `calendar:read` alone answers 403. The execute writes one activity line with the import id and the counts of valid and error rows (S02). Each created request writes the activity line of BR20 in the same transaction as its items, with the calendar name, the item count, and `via = import`. No cell of the file goes into a log. | S01, S02; BR20 | service | planned |
| BR53 | Each created request notifies the holders of its first step (BR17). The preview and execute routes are rate limited (S15) and the preview has a body limit (S06). A cell that starts with `=`, `@`, a tab, or a carriage return is the row issue `FORMULA_CHARACTER`. A cell that starts with `+` or `-` gets it too, because no calendar column is a number or a phone number. | BR17; S06, S15; platform BR7 | platform reader + middleware | planned |
| BR54 | Review of the source CSV. The preview of the import type `source` shows the counts of days and years, the issues, and the check of BR30 for each year (at most 100 days a year, every date in a year of the file). The execute is allowed only when the preview has 0 error rows, and the screen disables "Jalankan Impor" while `error_rows` is above 0. Reason: the source CSV is a full snapshot of the covered years. The reconcile (BR34) compares the live entries with the whole snapshot. A run of the valid rows only would store a snapshot with missing days, and the reconcile would propose false REMOVE items for the entries of those days. The approvers would have to find each false REMOVE by hand. HR fixes the file and uploads it again. This is the one exception to the rule of BR44 (valid rows only), which fits the entry import because each row there is an independent ADD item. The execute answers 409 `SYNC_RUNNING` while a worker run is `QUEUED` or `RUNNING` (BR33). | ARC decision 2026-12-23 (Q-IMP9 = 1, closed; the user may change it); user 2026-12-23 (Q-IMP8); BR30, BR33, BR34; Q-IMP2 | service | planned |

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
| AC33 | BR22 | Given a request with 101 items, when HR submits, then 422. | `/calendar/changes/new` | test |

Delta 2026-12-22 (user requirement, source "user 2026-12-22"). AC34–AC53 are new.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC34 | BR23 | Given the source lists 2027-03-11 as a national holiday and 2027-03-12 as cuti bersama, when a run succeeds, then the snapshot has two rows with the two kinds, and the proposed items use the day types `HOLIDAY_NATIONAL` and `COLLECTIVE_LEAVE`, both with the effect OFF. | `/calendar/source` | adapter test |
| AC35 | BR24 | Given a successful snapshot of 2027, an approved entry for 2027-03-11, and a source that fails every call, when a feature asks the reader for 2027-03-11, then the answer comes from the database and no HTTP call is made. | - | test |
| AC36 | BR24 | Given the request paths (reader, entry list, submit, approve), when they run with an HTTP client that fails on any call, then no call happens; the only caller of the source client is the sync worker. | - | archtest + test |
| AC37 | BR25, BR32 | Given calendar K1 follows the source and K2 does not, and a new snapshot has a day that K1 lacks, when the run succeeds, then K1 has exactly one pending request with one ADD item, the origin SYNC, and no maker account; K2 has none. | `/calendar/changes` | test |
| AC38 | BR25 | Given the request of AC37, when its last step approves, then the entry is live with the origin SOURCE and holds its source date, name, and kind. | `/calendar/changes/[id]` | test |
| AC39 | BR25 | Given K1 has a live source entry for 2027-03-12 and the next snapshot no longer lists it, when the run succeeds, then K1 gets one REMOVE item for that entry; given K1 equals the snapshot, then the run creates no request. | - | test |
| AC40 | BR26, BR27 | Given HR cancelled the imported holiday 2027-03-11 by an approved REMOVE, when the next weekly run lists 2027-03-11 again, then it creates no item, the entry stays cancelled, and the run shows `skipped_overrides` = 1. | `/calendar/source` | test |
| AC41 | BR26 | Given the imported holiday 2027-03-11, when HR submits a CHANGE to the effect HALF with work-until 12:00 and the request is approved, then the effective entry is HALF until 12:00, the day row links to the request, and the request detail shows the source value ("Libur Nasional") beside the new value with the proposer, the decider, and the time. | `/calendar/changes/$id` | test |
| AC42 | BR26, BR27 | Given HR added a holiday on 2027-05-14 by an approved ADD (origin MANUAL), when the next run lists a different set of source days, then no item touches 2027-05-14. | - | test |
| AC43 | BR28 | Given an item with effect HALF and no time, or OFF with a time, or work-from 13:00 with work-until 12:00, when HR submits, then 422. | `/calendar/changes/new` | test |
| AC44 | BR28 | Given an approved HALF entry with work-until 12:00 at a WITA location, when a feature asks for that date, then the reader returns effect HALF, work-until 12:00, and no shift data. | - | test |
| AC45 | BR29 | Given `calendar.sync.enabled` is false, when the weekly job fires, then the run is SKIPPED and no call is made; when HR presses "Sinkronkan", then 409 `SYNC_DISABLED`. | `/calendar/source` | job test + test |
| AC46 | BR29 | Given the weekly schedule, when it is Monday 03:00 in `Asia/Jakarta`, then one run starts; a second trigger in the same minute makes no second run. | - | job test |
| AC47 | BR30 | Given the configured source host resolves to a private address, or the source answers a redirect to another host, when a run calls it, then the run is FAILED with a short code and writes no snapshot row. | - | adapter test |
| AC48 | BR30 | Given a response with a date in 2031 when 2027 and 2028 were requested, or 101 days in one year, or a body above the size cap, when the adapter checks it, then the run is FAILED and the snapshot is unchanged. | - | adapter test |
| AC49 | BR31 | Given a valid SKB CSV, when HR previews, confirms, and the job ends, then a SUCCEEDED run of kind CSV and trigger UPLOAD exists and requests follow as in AC37; given a CSV with a bad date on line 3, then the preview shows an error issue at row 3 and the execute is refused (AC87). | `/calendar/source/import` | test |
| AC50 | BR32 | Given calendar K2 does not follow the source, when HR sets its flag, then the next run proposes a request for K2 and not before. | `/calendar/$id` | test |
| AC51 | BR33 | Given a run is QUEUED or RUNNING, when HR presses "Sinkronkan" again, then 409 `SYNC_RUNNING`. | `/calendar/source` | test |
| AC52 | BR33 | Given the source answers 500, when the run ends, then it is FAILED with an error code, the last snapshot stays in use, and the screen shows the last success and the last failure. | `/calendar/source` | job test |
| AC53 | BR8, BR25 | Given a source difference on a date that has begun at a location of the company, when the run succeeds, then no item is created for it and the run counts it in `skipped_past`. | - | test |
| AC54 | BR34 | Given K1 has no live entry for 2027-03-11 and a pending SYNC request R1 with an ADD named "Libur A" for that date, and the next run lists 2027-03-11 as "Libur B", when the run succeeds, then R1 is SUPERSEDED with its open steps SKIPPED, K1 has one new pending SYNC request with an ADD named "Libur B" (the diff reads live entries only), and an approval of R1 answers 409 `CHANGE_SUPERSEDED`. Given K1 has a live source entry "Libur A" and the next run lists "Libur B", then the new request has a CHANGE item. | `/calendar/changes/$id` | test |
| AC55 | BR34 | Given K1 has a pending SYNC request and the next run has no difference for K1, when the run succeeds, then R1 is SUPERSEDED and K1 has no pending SYNC request. | `/calendar/changes` | test |
| AC56 | BR34 | Given K1 has a pending MANUAL request with an ADD for 2027-04-01 and a later run creates a SYNC ADD for the same date, when the SYNC request is approved first, then the approval of the MANUAL request answers 409 `CONFLICT`. | - | test |
| AC57 | BR35 | Given an approved MANUAL CHANGE on the source entry of 2027-03-11, when the next run lists 2027-03-11 with another name, then the replacement entry has the origin MANUAL and the old source values, no item is created, and the run counts `skipped_overrides`. | `/calendar/source` | test |
| AC58 | BR35 | Given an approved MANUAL MOVE of the source entry of 2027-03-11 to 2027-03-12, when the next run lists 2027-03-11 and not 2027-03-12, then no item is created for either date. | - | test |
| AC59 | BR35 | Given an approved SYNC CHANGE on a source entry, when the next run lists a new name, then the replacement entry has the origin SOURCE with the new source values. | - | test |
| AC60 | BR36 | Given a SYNC request, when it is read, then `maker` is null and `source_run` is set; when its last step approves, then the holders of the first-step approver key get the notification; a cancel by any account answers 409 `NOT_CANCELLABLE`; any holder of a step key may decide it. | `/calendar/changes/$id` | test |
| AC61 | BR37 | Given a run that fetches 2027 and 2028 and the 2028 answer fails a check, when the run ends, then it is FAILED and the days of 2027 and 2028 stay at the earlier snapshot, and the old pending SYNC request of K1 stays PENDING; given a failure inside the transaction, then no day and no request is stored. | `/calendar/source` | job test |
| AC67 | BR31, BR37 | Given K1 has a pending SYNC request R1 and a run or a CSV job that passed its checks, when the creation of the replacement request fails inside the transaction, then the snapshot is not promoted, R1 stays PENDING with its steps unchanged, no new request exists, and the run row does not exist for the CSV job; River retries, and the last failed attempt gives the import run `failed` (the worker run is FAILED). | `/calendar/source/import` | job test |
| AC68 | BR39 | Given a pending request whose last step is waiting and an item date has begun, when the holder of the last step approves before the expiry job runs, then the request is EXPIRED with its open steps EXPIRED, nothing is applied, the answer is 409 `CHANGE_EXPIRED`, and the expiry is committed (not rolled back). | `/calendar/changes/$id` | test |
| AC62 | BR38 | Given a MOVE item with `effect`, a REMOVE item with `entry_date`, a CHANGE item with `entry_date` or with no changed field, or an ADD item with `entry_id`, when HR submits, then 422. | `/calendar/changes/new` | test |
| AC63 | BR38 | Given an entry HALF until 12:00 with the employee type "Tetap", when an approved MOVE changes its date, then the new entry keeps the effect, the times, the day type, the name, and the employee types. | - | test |
| AC64 | BR31, BR37 | Given a valid CSV and two calendars that follow the source, when HR previews, confirms, and the job ends, then the status is `completed`, the result has `run_id` and `requests_created` 2, and no entry changes before approval. | `/calendar/source/import` | test |
| AC65 | BR39 | Given a pending request with items on 2027-03-11 and 2027-03-20, and 2027-03-11 begins, when the expiry job runs, then the whole request is EXPIRED, its open steps are EXPIRED with no decider, and nothing is applied; given a candidate whose dates have not begun in the zones of its company (the candidate filter is wider than the check), when the job runs, then the request and its steps stay unchanged and PENDING. | `/calendar/changes/$id` | job test |
| AC66 | BR39 | Given the final approval and the expiry run in parallel on one request, when both commit, then one wins: the request is APPROVED or EXPIRED, never both. When the job wins, the approval takes the locks, finds the request EXPIRED, changes nothing, and answers 409 `CHANGE_EXPIRED`; when the approval wins, the job finds the request no longer PENDING. The job that loses finds the request no longer PENDING and changes nothing; both take the calendar lock, then the request row, in that order. | - | concurrency test |

Delta 2026-12-23 (user requirement, CSV import). AC69–AC86 are new.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC69 | BR40, BR42 | Given a valid file with 3 rows for calendar K1 and 2 rows for calendar K2, when HR previews, confirms, and the job ends, then exactly 2 PENDING requests exist with 3 and 2 ADD items, the maker is the uploader, no entry exists yet, the reader answers as before, and the result lists the 2 requests. | `/calendar/changes/import` | test |
| AC70 | BR41 | Given location L uses K1 from 2027-01-01, when a row names `LOCATION_CODE` L and a date after it, then the target is K1; given a row with `CALENDAR_NAME` K2 and `LOCATION_CODE` L, then the row error is `TARGET_MISMATCH`; given a row with neither and a company with no default calendar, then the row error is `NO_CALENDAR`; given a row with neither and a default calendar, then the target is the default calendar. | `/calendar/changes/import` | test |
| AC71 | BR41 | Given an actor whose access list lacks company B, when a row names the code of B, and another row names an unknown code, then both rows show the same error `COMPANY_NOT_FOUND` and the same message. | `/calendar/changes/import` | test |
| AC72 | BR41 | Given a `LOCATION_CODE` row whose calendar serves 3 locations, when HR previews, then the row has the warning `LOCATION_SHARED_CALENDAR`, it counts as a valid row, and the execute is allowed. | `/calendar/changes/import` | test |
| AC73 | BR43 | Given rows with HALF and no time, OFF with a time, WORK with a time, and work-from 13:00 with work-until 12:00, when HR previews, then each row has its error (`TIME_REQUIRED`, `TIME_NOT_ALLOWED`, `TIME_ORDER`) with its row number. | `/calendar/changes/import` | test |
| AC74 | BR43 | Given the time zone case of AC13 (a Bali and a Jakarta location, 2026-12-25 begun in Bali), when a row has the date 2026-12-25, then the row error is `DATE_BEGUN`. | `/calendar/changes/import` | test |
| AC75 | BR43 | Given two rows with the same calendar, date, and scope, a row on a date where a live entry has the same scope, and a row for a type-specific scope on a date where a live entry holds all types, when HR previews, then the errors are `DUPLICATE_IN_FILE`, `ENTRY_EXISTS`, and `ENTRY_EXISTS`. | `/calendar/changes/import` | test |
| AC76 | BR44 | Given a file of 10 rows with 1 error row, when HR previews, then the answer is 201 with 9 valid rows and 1 error row, and the confirm text names "9" and "1"; when HR confirms, then the request holds 9 items and the error row is nowhere stored; given a file with 0 valid rows, then the execute answers 400 `IMPORT_NO_VALID_ROWS` and the screen disables "Jalankan Impor". | `/calendar/changes/import` | test |
| AC77 | BR45 | Given `calendar.import.max_rows` is 500, when a file has 501 data rows, or is larger than `calendar.import.max_file_kib`, then 413 and no row check ran; given `max_items` is 100 and a calendar has 101 valid rows, then the 101st row in file order is the error row `ITEM_LIMIT` and the other 100 run; given HR changes a value in Settings, then the next call uses it with no deploy. | `/calendar/changes/import` | test |
| AC78 | BR46 | Given company A has a workflow and company B has none, when one file holds rows of both and HR previews, then the rows of B are error rows `NO_APPROVAL_FLOW`, the steps of A show, and the execute creates the request of A only; given the workflow of A loses its steps between the preview and the job, then the rows of A are skipped with `NO_APPROVAL_FLOW` in the result. | `/calendar/changes/import` | test |
| AC79 | BR47 | Given a good preview, when the date of a row begins, or another request applies an entry on a row date, before the job handles its group, then that row is skipped with its code in the result issues and `skipped` counts it; the other rows of the group still make the request. | `/calendar/changes/import` | test |
| AC80 | BR47 | Given an `import_id` of another account, of another module, or unknown, when a call reads its status or executes it, then 404 with the body of an unknown id; given a preview older than 30 minutes, when it is executed, then 400 `IMPORT_PREVIEW_EXPIRED`. | - | test |
| AC81 | BR48 | Given a previewed run, when the execute is sent twice in series, then the second answers 409; when it is sent twice in parallel, then one job exists; given the job fails after group 2 of 3 and River retries it, then group 3 runs, groups 1 and 2 make no second request, and the keys of `calendar_requests` hold one row each. | `/calendar/changes/import` | test + concurrency test |
| AC82 | BR49 | Given an executed import of 3 calendar groups, when the status is read during and after the job, then the states go `queued`, `active`, `completed`, the progress rises to 100, and the result has the counts `created`, `skipped`, `failed` and the requests; given the last attempt fails, then the state is `failed` with a fixed code, the created requests stay, and the payload is deleted. | `/calendar/changes/import` | job test |
| AC83 | BR50 | Given the template download, when it is read, then it has the BOM, CRLF, the header list of the API, and the `#` rows; given the file is uploaded as it is, then 400 `IMPORT_FILE_INVALID`. | `/calendar/changes/import` | test |
| AC84 | BR51 | Given the source CSV preview, when the file has a BOM, semicolons, or lower-case headers, then it is accepted; given a cell `=1+1`, then the row has the issue `FORMULA_CHARACTER` at its line; given the template of the source CSV is downloaded, then it has the headers `DATE`, `KIND`, `NAME` and the `#` rows; the 64 KiB cap and the one transaction of BR37 do not change. | `/calendar/source/import` | test |
| AC85 | BR52, BR53 | Given an actor with `calendar:read` only, when it calls the template, preview, execute, or status route, then 403; with no session, 401; given an execute and a job that create 2 requests, then 1 activity line of the execute and 2 lines of the requests exist with no cell of the file, and the holders of step 1 of each request get one notification. | - | test |
| AC86 | BR44, BR49 | Given the import page, when a call is pending, then a loader shows and the buttons are disabled; given the job runs, then a progress bar shows the status and stops polling at `completed` or `failed`; given the result, then each request shows its calendar, its item count, and a link to its page; given a 400, 413, or 429, then the page shows the message of its error code. | `/calendar/changes/import` | UI test |
| AC87 | BR54 | Given a source CSV with 2 error rows (a bad date, a day of another kind), when HR previews, then the review shows the 2 issues with their row numbers and the counts of days and years; when the execute is sent, then 422 `IMPORT_HAS_ERRORS` and nothing is stored; the screen disables "Jalankan Impor" while `error_rows` is above 0. | `/calendar/source/import` | test |
| AC88 | BR33, BR54 | Given a worker run is `QUEUED` or `RUNNING`, when HR sends the execute of a source CSV, then 409 `SYNC_RUNNING`; given the active run starts after the execute was accepted, then the CSV job waits for River to retry and ends when the run has ended. | `/calendar/source/import` | test + job test |
| AC89 | BR37 | Given the CSV job committed and the completion of the run record failed, when River retries, then the job finds `chunks_done` 1 and only completes the run record: no second run, no second snapshot, and no second request. | - | job test |
| AC90 | BR31, BR49 | Given the page `/calendar/source/import`, when a call is pending, then a loader shows; given the job runs, then the bar shows the progress and polling stops at `completed` or `failed`; given the result, then it shows the run id, the number of requests created, and a link to the worklist; the menu item "Unggah CSV SKB" on `/calendar/source` opens this page. | `/calendar/source/import` | UI test |

QA scope: report needed: black box AC1–AC90, white box BR1–BR54. `feature-plan` copies this line into `Execution Context`.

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
| AB8 | Poisoned source | The source API (or a hijacked host) lists a day that does not exist | Only a pending request exists; nothing applies without the approval of the workflow | S23, BR25 | AC37, AC38 | planned |
| AB9 | Server-side request forgery | An actor tries to set the source URL, or the source redirects to an internal address | No input sets the host; private addresses and redirects are refused | S21, BR30 | AC47 | planned |
| AB10 | Sync flood | A client presses "Sinkronkan" in a loop | One active run; the next answers 409; the endpoint is rate limited | S15, BR33 | AC51 | planned |
| AB11 | Oversized or malformed file | An upload of a huge CSV or one with a formula or a bad date | 413 or 400 at the preview, or error issues in the review; the execute is refused; nothing stored | S06, BR31, BR54 | AC49, AC87 | planned |
| AB12 | Override wiped by a sync | A sync tries to re-add a day that HR cancelled | No item is created; the entry stays | BR27 | AC40, AC42 | planned |
| AB13 | Formula in a cell | A name cell starts with `=`, `@`, `+`, or `-` and a later export opens in a spreadsheet | The platform reader refuses the row (`FORMULA_CHARACTER`); the row is not in the run payload | S06, BR53 | AC84 | planned |
| AB14 | Cross-company import | A row names a company outside the access list, or probes codes to learn which exist | The same error for unknown and out of scope; no request for that company | S05, BR41 | AC71 | planned |
| AB15 | Replay or stale execute | The execute is sent twice, or after the state changed | 409 for the second execute; one job; a stale row is skipped by the re-check and reported; no duplicate request after a retry | S11, J03, BR47, BR48 | AC79, AC81 | planned |
| AB16 | Oversized or huge-row file | A file with millions of rows, a giant line, or a file that is not CSV | 413 or 400 before any row check; the run stores only valid-size data | S06, BR45 | AC77 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Calendars: deactivate. Entries, items, requests, assignments, runs, and snapshot rows: never delete | History (BR2, BR9, BR14); the volume is small (under 100 entries per calendar per year, about 30 snapshot rows per run) |
| D10, FD04 | `/calendar` and `/calendar/changes` are paged lists (user, design round 1, Q1 and Q2). Lists inside the detail page show in full | User; precedent `organization/ui.md` |
| D12, D13, D14 | Request and step transitions are conditional updates; BR10 is a service re-check under a calendar lock plus a partial unique index for the same scope | The ALL-types versus one-type overlap cannot be one DB constraint |
| J01, J02, J09 | The manual "Sinkronkan" inserts a River job with the run row in one transaction; the weekly run is a periodic job with a fixed ID | The API never calls the source (BR24) |
| S01 | `calendar:read`, `calendar:manage`, `calendar:approve` guard the routes; the step key is checked in the service | The step key comes from the workflow |
| S11 | Submit of a change request has an `idempotency_key` | It starts a document with approvals (BR19) |
| S15 | `POST /source/runs` is rate limited and allows one active run | BR33 |
| S21, S23 | The source host is process configuration; the client reuses the pattern of `platform/push` | BR30 |
| H06 | The API is new: additive only; no breaking change | New module |
| BR17, J02 | A notification failure never rolls back a decision (savepoint). The escalation job insert commits with its data and rolls back with it | BR17 says the decision stands; J02 says the job commits with its data. Both hold, each for its own write |
| D12 (T13 to T16) | Accepted deviations are listed in `api.md` → Notes on endpoints 8 to 13, and the lock order in `flow.md` → Lock order | Recorded by the be-calendar track |
| S02 | The sync worker writes one activity log line per run and per created request, with the system as the actor | BR20 |
| S06, S15 | The import routes have a body limit and a rate limit; the reader checks formula cells | BR53 |
| D03, D12, D13 | The worker creates each request in its own `db.InTx` with the progress update; the idempotency key of each request is a UUID v5 of the `import_id` and the calendar id | BR42, BR48 |
| J01 to J06 | The entry import executes in the River job `calendar_entry_import` (unique by `import_id`, args hold ids and the owner account id, `InsertTx` with the run change and the activity line). The run record is the platform `import_runs` | BR48, BR49; user decision Q-IMP1 |
| H06 | Endpoints 19 to 24 are additive; endpoint 18 does not change | New routes only |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `Problem and impact`; issue #33 |
| C2 | Actors, permissions, scope | Clear | `Actors and permissions`; ADR 0035. Key names are a proposal that `feature-design` confirms (Decision A5) |
| C3 | Scope and non-goals | Clear | `Scope`; Q3 default |
| C4 | Rules and examples | Clear | BR1–BR22, AC1–AC33 |
| C5 | Data, lifecycle, delete strategy | Clear | BR1, BR2, BR9 (nothing is deleted; D11); retention: Decision A4 |
| C6 | States and transitions | Clear | Request: pending → approved, rejected, expired, cancelled (BR7, BR8). Entry: live, cancelled |
| C7 | UX flow and list mode | Clear | [`ui.md`](ui.md); list modes: user, design round 1 (Q1, Q2) |
| C8 | Edge, failure, abuse cases | Clear | AB1–AB7; time zone edge AC13 |
| C9 | Integrations and background work | Clear | BR17, BR18, BR23–BR33 (River jobs, notify, one external holiday source with a snapshot, a kill switch, and a failure state; J01–J03) |
| C10 | Non-functional, privacy, compliance | Clear | No personal data in the module. Audit BR20. Volume: under 40 dates per company per year |
| C11 | Impact on modules and contract | Clear | `Codebase findings` → Affected; new OpenAPI paths and keys come in design |
| C12 | Terminology | Partial | New terms (Kalender, Entri hari, Perubahan kalender, Penunjukan kalender) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC86 |
| C14 | CSV import of entries (delta 2026-12-23) | Partial | BR40–BR54, AC69–AC90. Q-IMP1 to Q-IMP9 are closed; none is open |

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

### Design session 2026-12-22

- Design round 1 (Q1–Q2 of this session) → A: `/calendar` is a paged list, page size 20; `/calendar/changes` is a paged worklist, page size 25 (user, 2026-12-22). The acknowledgement answer (Q4 of the session) belongs to `privacy-notice`.
- User requirement 2026-12-22 (the orchestrator relayed it): the calendar uses an external Indonesian holiday source and HR can still adjust every date (BR23–BR33, AC34–AC53).
- Design round 2: source → API JSON adapter (host from the environment) with a CSV of the SKB as the fallback, and the API result stored as a snapshot in the database, so the calendar and attendance always read the database and never call the API in a request; when the API is down, the last snapshot stays; outbound calls only from the weekly job and the manual "Sinkronkan" (user, 2026-12-22). Cadence → weekly, Monday early morning in the business time zone, plus the button (user). Half day → effect HALF with work-from and/or work-until (user). Path of changes → every sync proposal and every override is a change request with approval (user, Q4 = 1); BR4 and AC6 do not change.
- Decision (agent, `ARC`, no rule change): the flag "follows the source" (BR32) and the run record (BR33) are needed so that one national source serves several companies without touching a calendar that does not want it. The kill switch and the sync years are Settings parameters (BR29); the host is process configuration (BR30), because a URL is infrastructure and not a business value (Settings non-goals).
- Decision (agent, `ARC`): `calendar:manage` runs the manual sync and the CSV upload; no new permission key. The run list is readable with `calendar:read`.
- Decision (agent, `ARC`): the half day is stored as bounds of local time only. The real source API shape is unknown to this design: a plan task probes it before the adapter is built (L578). The adapter port isolates the shape.
- ASSUMPTION A8: the default source in the first deployment is `libur.deno.dev` or an equivalent community JSON API, set in the environment; its licence and availability are checked in the plan probe. If the probe fails, the first deployment uses the CSV path (BR31). [Guessing]
- ASSUMPTION A9: the sync fetches the current year and one year ahead (`calendar.sync.years_ahead` seed 1) and runs on Monday 03:00 `BUSINESS_TIME_ZONE`. [Guessing for 03:00 and the seed]

### Design session 2026-12-23 (CSV import of entries)

Round 1 (agent, first draft): superseded by round 2 below where they differ. Round 2 (user and `ARC`, `/tmp/next/import-common.md` → Decisions 2026-12-23, and the platform design `docs/modules/import-platform/` on `feature/csv-import-platform`, read with `git show`):

- User requirement: every module that can import a CSV gets it, with a queue when the work is heavy, a visible loader with progress, and a template download. For calendar: entries (extra holidays, special work days, half days with hours, per company or location) through the same approval as a manual change, with the item cap from Settings.
- Q-IMP1 (user): the execute runs in a River job through the platform run helper (`platform/importrun`). No synchronous path. The preview runs in the request under the row cap.
- Q-IMP2 (user): the review step comes before the execute. The execute processes only the valid rows. The confirm text names both counts, valid and invalid. The user may fix the file and upload again instead.
- Q-IMP3 (agent, `ARC`; the user may change it): a calendar group over `calendar.import.max_items` is cut at the cap in file order. The rows over the cap are error rows `ITEM_LIMIT` and do not run. The import never splits one calendar into two requests and never raises the ceiling 100 of BR22. Reason: the user rule "valid rows only" gives each row its own verdict, and the locked migration is not edited. HR uploads the rest as a second import.
- Q-IMP4 (agent, `ARC`; the user may change it): ADD only. MOVE, CHANGE, and REMOVE name an existing entry by id; a spreadsheet has no id, and a key of calendar and date is ambiguous after a move. HR uses the request form for those.
- Q-IMP5 (user): the import uses the platform store `import_runs`, the platform issue schema `ImportRowIssue`, and the shared schemas of `components/import.yaml`. No local cache and no local error schema.
- Q-IMP6 (agent, `ARC`; the user may change it): a `LOCATION_CODE` row resolves to the calendar of the assignment on its date. The review shows the warning `LOCATION_SHARED_CALENDAR` when that calendar serves more than one location. A warning does not block. Reason: a refusal would force one calendar per location and would break the mall-calendar model (Q1 of 2026-12-22).
- Q-IMP7 (user): the review issue table is paged, 20 rows per page (client paging of at most 200 issues, as the platform `ImportRowErrors`).
- Decision (agent, `ARC`): one import makes one change request per target calendar, because a request belongs to one calendar (`calendar_changes.calendar_id`). A request is atomic: all of its items or none. The requests of one import are separate transactions, one per calendar group. A failed group does not undo a committed group (the platform rule BR14: earlier chunks stay).
- Decision (agent, `ARC`): no new permission key and no calendar table. `calendar:manage` already means "submit a request". The platform table `import_runs` holds the run (migration 00029 of the platform). The idempotency table `calendar_requests` and the activity log carry each request (BR48, BR52).
- Decision (user, Q-IMP8, third round): the source CSV moves to the same pattern as the entry import: template, preview, review, execute in a job, status, with the import type `source`. The two imports share the platform reader, the run helper, the template writer, and the web parts. They do not share a column list or a mapper (BR51).
- Decision (agent, `ARC`): the reason of the requests is a text field of the preview upload. It is stored in the run payload with the valid rows (the job args hold the import id and the actor only, J04).
- Q-IMP9 (agent, `ARC`; the user may change it): a source CSV with error rows is never run. The execute stays blocked until the review shows 0 error rows (BR54). The file is a full snapshot, so a run of the valid rows only would store missing days and the reconcile would propose false REMOVE items. This is the one exception to Q-IMP2.

#### Platform dependency

The shared platform is on `staging` (PR #95, `feature/csv-import-platform`). Calendar uses these parts and writes no second parser, store, or upload component. The names below match the code of 2026-12-23:

| # | Part (platform name) | Used by | Note |
|---|---|---|---|
| P1 | Go `csvimport` (`apps/api/internal/platform/csvimport/`): `Limits`, `Spec`, `ReadUpload(r, spec, lim, UploadOptions)`, `Read`, `Table`, `CheckRow`, `Issues`, `Issue` (BOM, comma or semicolon, header check that ignores case, `#` rows skipped, formula check BR7 with code `FORMULA_CHARACTER`) | entry import, source CSV | The caps come from the Settings parameters of calendar. `Limits.Check()` runs at load |
| P2 | Go `csvimport`: `WriteTemplate`, `ServeTemplate` (BOM, CRLF, header, `#` note rows) | both | One marker row and one example row |
| P3 | Go `importrun` (`apps/api/internal/platform/importrun/`): `Store.Create`, `Get`, `Enqueue`, `Start`, `AdvanceTx`, `Complete`, `Fail`, `RunChunks`, `FixedSpans`, `HandleWorkError`, `ToStatus`, `RegisterCleanup`; table `import_runs` (platform migration 00029); preview kept 30 minutes, result kept 7 days. The owner of a run is `Scope.OwnerAccountID` (the account id), with `Module` and `ImportType` | entry import, source CSV | Job args hold `ImportID` and the owner account id, not an email |
| P4 | Contract `components/import.yaml`: `ImportRowIssue` (with `params`), `ImportRunState`, `ImportSampleRow`, `ImportPreview`, `ImportEnqueued`, `ImportRunResult`, `ImportRunStatus` | entry import, source CSV | Calendar extends `ImportPreview` and `ImportRunResult` with `allOf` |
| P5 | Web `apps/web/src/components/import/`: `TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`, `ImportWizard`, `deriveImportStep`, `ImportSteps`, `CsvRulesAlert`, `ImportRunAlerts`, `IMPORT_RATE_LIMIT_MESSAGE`. BFF helpers in `apps/web/src/lib/`: `handleCsvUpload`, `handleCsvDownload` (`import-file-route.server.ts`), `uploadCsv` (`import-upload.ts`), `importStatusPollInterval` (`import-status-poll.ts`) | entry import, source CSV | Calendar writes no second upload component |

Follow-ups of the platform design. F1 to F3 are closed by the platform code on `staging`; F4 stays:

| # | Need | Status |
|---|---|---|
| F1 | A request is one unit per calendar group, so the chunk must be one group | Closed. `RunChunks(ctx, pool, store, run, spans, write)` takes the spans from the module. Calendar builds one `Span` per calendar group, sorted by calendar id, and sets `CreateParams.ChunkTotal` to the group count. `RunChunks` writes each span in one transaction with `AdvanceTx`, and a retry resumes at `chunks_done`. The source import has one span (`FixedSpans(total, 0)`) |
| F2 | Calendar also sends the text field `reason` | Closed. `csvimport.UploadOptions{Fields: []string{"reason"}}` makes `ReadUpload` return the trimmed field in its second result. The web rule `CsvUploadRule.fields` and `uploadCsv(path, file, fields)` forward it |
| F3 | An issue must name a number | Closed. `csvimport.Issue.Params` and `ImportRowIssue.params` (at most 4 entries, values of at most 64 characters, never cell text). A message may use a `{name}` placeholder |
| F4 | The platform reader returns file errors as 400 and 413. The built endpoint 18 of calendar answers 422 with `errors[]` (`line`, `code`) | Open until T63 and T65. The old route maps a file error with `FileError.Issue()` (line and code) into its 422 body. The new source import uses `FileError.AppError()` (400, 413). Endpoint 18 leaves the contract in T65 |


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

Ready delta (2026-12-23, CSV import): the user decided that every module with a possible CSV import gets it (`/tmp/next/import-common.md`). BR40–BR54 and AC69–AC90 are new; BR1–BR39 and AC1–AC68 are unchanged. Second round of the same day: the user decided the review step, the job, the valid-rows-only execute, the platform store, and the paged review table (`/tmp/next/import-common.md` → Decisions 2026-12-23). BR40–BR53 and AC69–AC86 were rewritten to match. Third round: the user moved the source CSV to the same pattern (Q-IMP8); BR31, BR37, BR51, and AC49, AC64, AC67, AC84 changed and BR54 and AC87–AC90 are new. Q-IMP9 is closed by ARC (BR54: the source CSV is a full snapshot, so no run with error rows). No question stays open. The Ready of this delta is asked in the start bundle of the plan delta.

Ready delta (2026-12-22): the user added the requirement "Indonesian holiday API with overrides" after the Ready stop, and answered design round 2. BR23–BR33 and AC34–AC53 are new (BR34–BR39 and AC54–AC66 were added by design review 1); BR1–BR22 and AC1–AC33 are unchanged. The orchestrator asks the user for the Ready of the delta in the start bundle.

## Open questions

- Place and shape of the shared approval-step package — owner: ARC (feature-design), blocks: plan.

CSV import of entries (delta 2026-12-23). The questions Q-IMP1 to Q-IMP9 are closed (see Clarifications → Design session 2026-12-23). No question of this delta is open.
