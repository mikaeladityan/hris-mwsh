# Schedule — Discovery: simpler input (UX)

Date: 2026-12-23 · Branch: `feature/schedule` · Job type: discovery round (`feature-discovery`), docs only. Writer: SA position, solo mode.
Related: [README](README.md) (rules BR1–BR45, Open questions), [ui.md](ui.md), [flow.md](flow.md), [data.md](data.md), [plan](../../plans/2026-12-22-schedule.md).

Status: research and proposals only. No rule in README changes until the user answers the open questions (section 8). The questions are copied to [README → Open questions](README.md#open-questions-ux-delta-answer-before-the-ux-design-batch).

## 1. Request and result in short

User request (2026-12-23): make the schedule, the shift, and the roster easy to manage. Make manual input easy, because a user who struggles to enter data makes the feature fail. Look for references. Include WFA and WFO. The user chose: keep the roster, but give it a clearer UI name.

The uncomfortable facts first:

1. **[Certain]** The built design asks the HR user for about 46 actions on two screens to say "everyone works 09:00–17:30". The cause is a 7-row day table and a separate assignment step (section 4, job 1).
2. **[Certain]** A Store Head needs 4 actions to repeat last week, but about 90 to 140 actions to build a week from nothing. The grid has one select per cell and no paint, drag, or copy of a person's week (section 4, job 2).
3. **[Certain]** A one-day change to a LOCKED roster needs 17 actions and 4 people when the date has not begun (revision path). It needs 7 actions and 1 person when the date has begun (correction path). The order is backwards for the user (section 4, job 3).
4. **[Likely]** An employee with a FIXED or FLEXIBLE pattern has no way to get a one-day change at all. A roster is bound to a SHIFT pattern version (`data.md`: `schedule_rosters.pattern_version_id`, composite FK to a SHIFT version; BR1: a SHIFT pattern "gets its days from rosters"). The only path is a new one-day pattern plus an employee-level assignment. I did not read the built code; the claim comes from the design files.
5. **[Certain]** WFO/WFA is not in the schedule design. `work_arrangement` is data only in `organization` (BR15; seeds "Full WFO" and "Hybrid"). The reader answer has no work place field (`api.md:125`). Attendance cannot tell an office day from a remote day.
6. **[Certain]** The screen text of this module breaks the copywriting rules DS-W06 and DS-W07 of branch `docs/ui-copywriting` (not merged yet): "Roster" is English, "Pegawai" is not the glossary term "Karyawan", "Draft" is English. See section 9.

What does not need a change: the data model, the reader, the state machine, the conflict rules, and the permission keys. Almost all of the proposed relief is in the screens (frontend) plus three small additive contract items. The largest backend item is the one-day exception for FIXED/FLEXIBLE employees (decision UX-Q7).

## 2. Challenge of the request (weak points)

| # | Weak point | Evidence | Label |
|---|---|---|---|
| W1 | "Easier" has no measure. Without a target count, the redesign cannot finish. | This document sets action counts per job (section 5). The user confirms them. | [Certain] |
| W2 | The hardest input (a week for a store from nothing) is a business problem, not only a UI problem. Rotating shifts differ per person. A better grid lowers the cost, but only a rotation generator removes it. The user refused a generator in Q4. | README Clarifications Q4. Talenta and Factorial sell auto schedule as an extra (activation by support, Enterprise plan). | [Likely] |
| W3 | The approval chain Submit → Approve → Lock adds 8 or more actions for two other people on every week. Competitor products publish in one step. The user kept the chain in legacy decision 2. This round does not reopen it; UX-Q11 only lowers the walking cost. | Section 4, job 2; README Clarifications (legacy decision 2). | [Certain] |
| W4 | The frontend is partly built. A rename and a form change touch built screens (T30–T32, `/me/schedule`). Screens T33–T35 are not built, so they cost nothing to redesign. | The task brief: be T8–T15 and fe T25–T32 are built. I could not read the fe code: `apps/web/src/features/schedule/components/` does not exist in this worktree (the fe track works in `feature/schedule-fe`). | [Likely] |
| W5 | WFO/WFA touches `attendance`, which does not exist. A design that guesses the attendance rules may be wrong. The safe cut is: the schedule answers the planned work place; attendance decides what to enforce. | README non-goals; `docs/modules/organization/README.md` BR15. | [Certain] |

No organization boundary or deployment isolation is assumed (S09).

## 3. Findings with sources

How I searched: web search, 2026-12-23. I read the search result summaries of the vendor help pages. I did not open each page in full. Vendor pages and blogs are marketing; a "feature exists" claim means "the vendor says so". Where a search did not confirm a feature, the row says so. Confidence labels follow `AGENTS.md`.

### 3.1 Schedule and shift input

| # | Finding | Product and source | Label |
|---|---|---|---|
| F1 | **Copy a past week is standard.** Deputy copies one shift, one day, or a 1, 2, or 4 week block, and skips a person who is no longer available. When I Work has "Copy Previous Week" and asks how to treat a clash: allow duplicates, move the clashing shifts to the open-shift row, or overwrite. Homebase copies to future weeks and lets the user adjust before publishing. Sling pastes several weeks at once as unpublished shifts. Factorial copies a week with its rest days, for chosen days and a chosen target period. | Deputy [Copy shifts](https://help.deputy.com/hc/en-au/articles/4688828103439-Copy-shifts-to-another-date-or-area-on-the-schedule); When I Work [Copying Shifts and Schedules](https://help.wheniwork.com/articles/copying-shifts-and-schedules-computer/); Homebase [Templates and copy](https://support.joinhomebase.com/s/article/How-to-Create-Templates-Copy-Schedules); Sling [Copying shifts](https://support.getsling.com/en/articles/511136-copying-shifts); Factorial [How to create and assign shifts](https://help.factorialhr.com/en_US/shift-management/how-to-create-and-assign-shifts) and [About shift management views](https://help.factorialhr.com/en_US/shift-management/about-shift-management-views) | [Likely] (summaries only) |
| F2 | **Templates.** Deputy saves a finished schedule as a template and loads it into a later period. Homebase makes templates from a weekly view. Sling saves only scheduled shifts, not time off. Connecteam has templates for one shift, one day, or one week, and the user drags them onto the grid. When I Work has shift templates for shifts with fixed times. Factorial has saved shifts. | Deputy [Schedule templates](https://help.deputy.com/hc/en-au/articles/4688863723791-Schedule-templates); Sling [Schedule templates](https://support.getsling.com/en/articles/511144-schedule-templates); Connecteam [Schedule Templates](https://help.connecteam.com/en/articles/3524929-schedule-templates); When I Work [How Shift Templates Work](https://help.wheniwork.com/articles/how-shift-templates-work/); Factorial [About saved shifts](https://help.factorialhr.com/en_US/shift-management/about-saved-shifts) | [Likely] |
| F3 | **Drag, click, and keyboard.** Deputy: drag a person from the list onto the grid, drag shifts, and copy and paste with the keys c and v. Connecteam: drag a user or a template to a slot. Gadjian says its schedule is set by drag and drop. Talenta: tick several employees and assign a pattern in bulk; the scheduler has an index view and a calendar view. | Deputy [Creating shifts](https://help.deputy.com/hc/en-au/articles/4688731978639-Creating-shifts-on-your-schedule); Connecteam [Starting guide to the job scheduler](https://help.connecteam.com/en/articles/4100339-starting-guide-to-the-job-scheduler); Gadjian [features page](https://gadjian.com/features/aplikasi-shift-kerja); Talenta [Scheduler Menu Overview](https://help-center.talenta.co/hc/en-us/articles/11033935341081-Scheduler-Menu-Overview-New) | [Likely] |
| F4 | **Bulk setup by file.** Talenta creates shifts in bulk: download the template, fill it, upload it. It also imports shift updates and shows the status in an inbox. | Talenta [How to Add and Make Shifts](https://help-center.talenta.co/hc/en-us/articles/11230365548441) and [How to Import Shift and Employee Attendance](https://help-center.talenta.co/hc/en-us/articles/9289508418457) | [Likely] |
| F5 | **Conflicts show where the user acts, not later.** When I Work shows icons for "qualified" and "conflict" while the user drags a shift, in the create dialog, and in the publish confirmation. Sling flags a conflict but lets the manager go on. Connecteam says it flags double booking and time off. Infor and Employment Hero (already in README Practice) let the admin pick warn or block. | When I Work [Creating the Schedule](https://help.wheniwork.com/article-categories/creating-the-schedule/); Sling [Conflicts](https://support.getsling.com/en/articles/1821074-conflicts); Connecteam [comparison page](https://connecteam.com/online-rostering-software-list/) (marketing); README Practice rows | [Likely] |
| F6 | **Open shifts** (no person yet; staff claim; manager approves): Homebase, Connecteam, When I Work. | Homebase [Scheduling](https://support.joinhomebase.com/hc/en-us/articles/360050896152-Scheduling); Connecteam [Schedule Templates and open shift pages](https://help.connecteam.com/en/articles/3524929-schedule-templates) | [Likely] |
| F7 | **Mobile for the manager.** Deputy lets a manager copy last week to a future week on the phone. Homebase lets a manager add a shift and copy the week on the phone, and publishing notifies staff. | Deputy [What's new 2021](https://whatsnew.deputy.com/date/2021/5); Homebase [Scheduling](https://support.joinhomebase.com/hc/en-us/articles/360050896152-Scheduling) | [Likely] (old pages) |
| F8 | **Auto schedule** is sold as an extra: Talenta (needs activation by support), Factorial (Enterprise plan only), Homebase. | Talenta [Scheduler Menu Overview](https://help-center.talenta.co/hc/en-us/articles/11033935341081-Scheduler-Menu-Overview-New); Factorial [Automatic shift planning](https://help.factorialhr.com/en_US/shift-management/automatic-shift-planning); Homebase [Auto-scheduling](https://www.joinhomebase.com/employee-scheduling/auto-scheduling) | [Likely] |

Not confirmed: copy of a schedule in Talenta (the search found no article), Excel upload and copy in Gadjian, and shift features of BambooHR, Rippling, and Personio. Personio shift planning is a closed beta according to its own page ([Personio community and product page](https://www.personio.com/product/shift-planning/)); I treat it as not available. I found no BambooHR or Rippling shift source, so I make no claim.

### 3.2 WFO, WFA, and hybrid

| # | Finding | Source | Label |
|---|---|---|---|
| F9 | **The work place is a per-weekday value that repeats every week, with a one-day override.** Odoo: a default location per weekday (office, home, other) that repeats weekly; the module enforces one default and one exceptional location per employee per day. Microsoft Outlook and Teams: a recurring work plan per weekday (hours and location) and a change for one day. Rippling and Personio describe the "fixed hybrid" model as set days in the office and set days remote (blog level). | Odoo [Employees docs 18.0](https://www.odoo.com/documentation/18.0/applications/hr/employees.html) and [hr_homeworking.py](https://sources.debian.org/src/odoo/18.0.0%2Bdfsg-2/addons/hr_homeworking/models/hr_homeworking.py); Microsoft [Set your work hours and location in Outlook](https://support.microsoft.com/topic/af2fddf9-249e-4710-9c95-5911edfd76f6) and [Work plans in Teams](https://support.microsoft.com/en-us/teams/meetings/work-plans-in-microsoft-teams); Rippling [Hybrid workplace](https://rippling.com/blog/hybrid-workplace); Personio [Hybrid policy](https://personio.com/hr-lexicon/hybrid-policy-guide) | [Likely] |
| F10 | **A shift can carry a work place.** Factorial sets the location per shift. "Home" and "Business trip" need no workplace or work area. | Factorial [About work location tracking](https://help.factorialhr.com/en_US/time-tracking/about-work-location-tracking) | [Likely] |
| F11 | **Attendance enforces the place only on office days.** Factorial: geofencing never blocks or flags a clock-in "from home" or "from business trip". Talenta: geofencing and location policy per location or department; it claims support for WFO, WFH, and hybrid (marketing). | Factorial [Restrict clock-in by location](https://help.factorialhr.com/time-tracking/how-to-restrict-clock-in-by-location-geofencing) and [work location tracking](https://help.factorialhr.com/en_US/time-tracking/about-work-location-tracking); Talenta [attendance feature page](https://www.talenta.co/fitur/sistem-absensi-karyawan-online/) | [Likely] (Factorial), [Guessing] (Talenta, marketing) |
| F12 | **The legacy HRIS has no per-day place.** It has a location policy per division with a start date: "Mode Lokasi" (GPS must be inside a zone) and "Mode Fleksibel" (no zone check). | Legacy HRIS PRD §6.1 (`/tmp/next/legacy/PRD.md`) | [Certain] |

### 3.3 Codebase facts used

- `work_arrangement` is a reference list kind with seeds `FULL_WFO` ("Full WFO") and `HYBRID` ("Hybrid"): `apps/api/migrations/00009_hr_core_seed.sql:6,25-26`. HR may add "Remote/WFA" (`docs/modules/organization/README.md` ASSUMPTION A10). BR15: data only; attendance uses it later.
- The assignment row of `organization` holds the arrangement per person per period (`docs/modules/organization/data.md:32`). The schedule reader already reads the effective placement (`platform/placement`, BR4).
- A pattern day row has no place field (`data.md` → `schedule_pattern_days`). The reader answer has no place field (`api.md:125`).
- The Settings catalog supports a value of type `object` (`apps/api/internal/platform/settings/catalog.go:60-73`). A mapping fits there with no code value.
- DS-W06 to DS-W11 are not on `staging`. They are on `origin/docs/ui-copywriting` (`docs/DESIGN.md:727-760`, glossary after line 779). `docs/prd/README.md:66` lists their refactor as an idea row. DS-W01 to DS-W05 are binding now.

## 4. Today's screens and steps, counted

Counting rule: one **action** is one click, one typed field, or one choice. A select costs 2 (open, choose). A date costs 2 (open, choose or type). The numbers come from `ui.md` and are estimates ±10%. The three jobs are the ones the coordinator named.

### Job 1: set office hours for everyone (FIXED, Monday–Friday 09:00–17:30, Saturday 09:00–15:30, Sunday off, whole company)

| Step | Screen | Actions |
|---|---|---|
| 1 | Sidebar → `Pola Kerja` | 1 |
| 2 | `/schedule/patterns` → `Tambah Pola` | 1 |
| 3 | `/schedule/patterns/new`: Nama (1), Perusahaan (2), Tipe (2), Berlaku mulai (2) | 7 |
| 4 | Day table: Sunday `Libur` (1); Monday–Friday start, end, break, paid (4 × 5 = 20); Saturday (4) | 25 |
| 5 | `Simpan` | 1 |
| 6 | Sidebar → `Penetapan Pola` → `Tambah Penetapan` | 2 |
| 7 | Panel: Pola (2), Level (2), Target company (2), Berlaku mulai (2) | 8 |
| 8 | `Simpan` | 1 |
| | **Total** | **46 actions, 2 screens plus 1 panel, 2 saves, about 33 fields** |

Source of the cost: the 7-row table (25 of 46) and the second screen (11 of 46). The form has no "same as Monday" help.

### Job 2: plan next week's shifts for a store (10 employees, 3 shifts, rotating days off)

| Case | Steps | Actions |
|---|---|---|
| A. Repeat last week, change 3 cells | Sidebar (1), `Buat Roster` (1), location (2), period start (2), copy previous toggle (1), `Buat` (1), 3 cells × 2 (6), `Simpan Draft` (1), `Ajukan` (1) | **16** (Store Head) |
| B. From nothing, direct cells | the same create steps without the copy toggle (7), 70 cells × 2 (140), `Simpan Draft` (1), `Ajukan` (1) | **about 150** |
| C. From nothing, with `Isi Massal` | create (7); per shift group: tick employees (about 3), tick weekdays (up to 6), value (2), apply (1) = about 12 × 3 groups (36); a day off differs per person: 10 × about 5 (50); save and submit (2) | **about 95** |
| D. After submit (approver and locker, other people) | Approver: sidebar (1), open the roster (2), `Setujui` (1). Locker: sidebar (1), open (2), `Kunci` (1), confirm (1) | **+9, 2 more people** |

The Store Head needs 3 other actions when a WARN rule fires (reason per rule, BR15).

### Job 3: change one person's day

| Case | Who | Steps | Actions |
|---|---|---|---|
| A. Roster still DRAFT | Store Head | sidebar (1), open (2), cell (2), `Simpan Draft` (1) | **6** |
| B. Roster LOCKED, date not begun (revision path, BR16) | Lock holder, Store Head, approver, lock holder | `Buat Revisi` and confirm (4); open the DRAFT, cell, save, submit (6); approve (4); lock (4) | **about 18, 4 people, 4 hand-offs** |
| C. Roster LOCKED, date begun (correction path, BR18) | Lock holder | sidebar (1), open (2), cell menu (1), shift (2), reason (1), send (1) | **8, 1 person** |
| D. Employee on a FIXED or FLEXIBLE pattern | HR | no roster path. A one-day pattern (about 20) plus an employee assignment (about 11) | **about 31, and the start date must not have begun** |

Case B is the most common real case ("Siti is ill next Thursday") and the worst. Case D has no good path.

### Screens today (all `planned`, from `ui.md`)

`/schedule/patterns` (list), `/new`, `/$id` (detail and versions), `/$id/versions/new`, `/$id/versions/$versionId/edit`; `/schedule/assignments` (list and panel), `/assignments/import`; `/schedule/rosters` (list and panel), `/rosters/$id` (board); `/me/schedule`. Eleven backoffice screens plus the employee shell.

## 5. Proposed flows and targets

The targets below are for approval (UX-Q1 to UX-Q7). "Actions" use the rule of section 4.

| Job | Today | Proposed | Target | How |
|---|---|---|---|---|
| 1. Office hours for everyone | 46 actions, 2 screens | 1 quick form, 1 save | **≤ 8 actions** (≤ 12 with a different Saturday) | UX-Q1: form "Atur Jam Kerja": Nama, Hari kerja (chips, default Senin–Jumat), Mulai, Selesai, Istirahat (default from Settings), Berlaku untuk (default "Seluruh perusahaan"), Mulai berlaku (default: first allowed date). One save creates the pattern, its first version, and the assignment |
| 2A. Repeat last week | 16 actions | open the board of next week, copy, save, submit | **≤ 4 actions** (+2 per changed cell) | UX-Q2 and UX-Q4: sidebar → `Jadwal Shift` opens next week of the own store. `Salin dari Minggu Lain` (default last week). `Simpan Draft`, `Ajukan` |
| 2B. From nothing | about 95 to 150 | paint mode | **≤ 45 actions** | UX-Q3: pick a shift in the palette (1), drag over a run of cells in a row (1 drag). 10 people × about 4 runs = 40, plus save and submit |
| 2D. Approval walk | +9 actions | approver sees the waiting list first | **≤ +4** | UX-Q11: the list opens on "Menunggu Persetujuan" for an approver, with a row action `Setujui` after a preview |
| 3A. DRAFT | 6 | the same | 6 → **≤ 4** | the board opens on the right week at once (UX-Q2) |
| 3B. LOCKED, not begun | about 18, 4 people | one correction by the lock holder | **≤ 8, 1 person** | UX-Q6: the correction path also allows a date that has not begun |
| 3D. FIXED or FLEXIBLE employee | about 31 | one panel on the employee-day | **≤ 8, 1 person** | UX-Q7: "Ubah Satu Hari" as a day exception |

The numbers in the target column are my estimate [Guessing] until a prototype is clicked through; QA counts them again after the build (AC rows in section 10).

### What to keep, simplify, or drop (map of findings to our design)

| Finding | Decision | Reason |
|---|---|---|
| F1 copy a past week | **Keep and extend** | `Salin Minggu Lalu` exists (BR11). Add a source week picker (UX-Q4) and keep the skip list (AC57), which is our version of "skip unavailable people" |
| F2 saved templates | **Drop** | A pattern is already the reusable template of shifts. "Copy from any week" covers a week template. A template table adds a second concept to learn |
| F3 drag and click | **Add** paint mode and drag fill (UX-Q3); keep the cell menu and `Isi Massal` | Keyboard and menu stay as the accessible path (DS rules, `frontend-ui` a11y) |
| F4 bulk by file | **Keep** the CSV import of assignments (BR40–BR45). **Keep** no roster import (BR44) | Paint plus copy week is cheaper than a file for one store |
| F5 conflicts at the point of action | **Simplify** the panel into cell marks, a header count, and the panel as the detail (UX-Q5) | The user sees the problem on the cell, not in a list below |
| F6 open shifts | **Drop** | Needs an employee write action (claim). The employee shell is read-only by decision (BR22, BR27). Revisit if a store asks to cover absent staff |
| F7 mobile manager | **Add** a one-day view on a narrow screen (UX-Q12) | `docs/DESIGN.md` DS-L02: pages are mobile-first |
| F8 auto schedule | **Drop** | User decision Q4 (no rotation generator in v1) |
| F9–F11 per-day work place | **Add** (section 6) | Precedent: Odoo, Microsoft, Factorial |

## 6. WFO and WFA in the schedule

### 6.1 Terms

- **Mode Kerja** is the existing name for the arrangement of a person on the assignment of `organization` (Full WFO, Hybrid, and later Full WFA). It is the entitlement.
- **Tempat Kerja** is the new name for the planned place of one day: **WFO** (office) or **WFA** (anywhere). Two names for two meanings (DS-W07).
- WFO and WFA are fixed values of one enum, `work_mode`. They are an invariant, like `status`. Attendance branches on them, so they cannot be a free list.

### 6.2 Options for where the day value lives

| Option | Meaning | Good | Bad |
|---|---|---|---|
| A. Per pattern day | FIXED and FLEXIBLE day rows get `work_mode` (WFO, WFA, or empty) | One pattern "Hybrid 3-2" serves everyone on that rhythm. Matches Odoo and the Outlook work plan (F9). HR sets it in the same form as the hours | A SHIFT pattern has no day rows, so a hybrid store employee needs option C |
| B. Per assignment | One `work_mode` per assignment period | Smallest change | Cannot say "Monday and Wednesday remote". Hybrid is not expressible. Reject |
| C. Per roster entry | Nullable `work_mode` on a roster entry; empty = inherit | Covers SHIFT hybrid, and a one-day change of place | A column on a table whose save path is built (T14, T15). More cells to edit on the board |
| D. Only the arrangement | Attendance reads `work_arrangement` directly; schedule says nothing | Zero schedule work | Hybrid has no per-day answer. Attendance would carry its own day table. Two sources of "planned work" break the core idea of the module |

### 6.3 Recommended model (layers, most specific first)

1. The roster entry value, when set (option C, later slice, UX-Q8).
2. The pattern day value (option A), used **only** when the arrangement of the person is "per day".
3. The arrangement of the person on the date (`platform/placement`, BR4).

The mapping from arrangement to behavior is data, not code. A Settings parameter of type `object` holds it: arrangement code → `ALWAYS_WFO`, `ALWAYS_WFA`, or `PER_DAY`. Seeds: `FULL_WFO` → `ALWAYS_WFO`, `HYBRID` → `PER_DAY`. HR adds the item "Full WFA" in Master Data → Mode Kerja and maps it to `ALWAYS_WFA` (UX-Q9). A code with no mapping answers `work_mode` empty, with no guess.

Why layers: one pattern can serve a Full WFO person and a Hybrid person. The Full WFO person ignores the day marker. HR does not build one pattern per arrangement.

When the arrangement is `PER_DAY` and the day has no value, the proposed answer is WFO (the stricter case: attendance checks the place). This is [Guessing]; UX-Q8 asks.

### 6.4 What the reader returns and what attendance reads

New fields in the planned-work answer (additive): `work_mode` (WFO, WFA, or null) and `work_mode_source` (`ROSTER_ENTRY`, `PATTERN_DAY`, `ARRANGEMENT`, or `NONE`), plus the id of the arrangement item used (so a stored answer stays explainable, as BR19 does for the other ids).

Attendance (later, #23–#27) reads the one answer:
- `WFO`: the location policy and geofence of the work location apply (issue #20, legacy PRD §6.1 "Mode Lokasi").
- `WFA`: no zone check (legacy "Mode Fleksibel"). Factorial does the same for home clocks (F11). Whether a WFA clock-in needs a selfie or a GPS record is an `attendance` decision.
- `null`: attendance follows its own default for "no answer".

The schedule enforces nothing about the place. It only answers.

### 6.5 Rules that follow

- An employee cannot set the place. `/me/schedule` shows it read-only (AB1: the client never sends it; the server derives it).
- A change of a pattern day value follows the version rules of BR2 (a begun version is locked). The place is part of the pattern content.
- The CSV import of assignments is unchanged. The place is in the pattern, not in the row.
- `Jadwal Saya` shows a badge per day: "WFO" or "WFA" (labels in section 9).

## 7. Impact on built work and on the plan

State from the task brief: be T8–T15 built; fe T25–T32 built; T16 onward (be) and T33 onward (fe) not built. I did not read the code [Likely]. "Size" is S (hours), M (a day), L (several days) [Guessing].

### 7.1 Built tasks

| Task | What exists | Change if accepted | Size |
|---|---|---|---|
| T6 contract and migrations `00020`–`00023` | locked at `d169719` | A contract delta commit (section 7.3): additive fields only. A migration for `schedule_pattern_days.work_mode` (edit `00020` while unmerged, or a new file; ARC decides, N2 reserves `00024` for the import platform) and for UX-Q7 a new table | M |
| T8 catalog (11 keys) | typed keys | Add `schedule.work_mode.by_arrangement` and, for UX-Q1, `schedule.pattern.default_break` (minutes and paid) | S |
| T9, T10 reader | resolution, entry overlay, calendar, employment | Resolve `work_mode` and its source. For UX-Q7 add the day exception between the roster entry and the pattern | M (L with UX-Q7) |
| T11 pattern service | versions, shifts, used-shift lock | Validate `work_mode` on FIXED and FLEXIBLE days only. Nothing else | S |
| T12 assignment service | create, end, cancel | None. The quick form calls the same functions | – |
| T13 handlers (patterns, assignments) | routes | Pass the new field through | S |
| T14 roster create, read, copy previous | built | Optional `source_period_start` on the copy (UX-Q4). Nothing for UX-Q2: the client lists by `location_id` and period (filters exist) and creates on first save | S |
| T15 entry save, findings | built | None. With option C later: a nullable `work_mode` per entry | S |
| T25–T29 shell, auth, profile, bell, data layer | built | T29 only: sidebar labels (section 9) | S |
| T30 pattern list and form | built | **Rework**: quick form "Atur Jam Kerja" as the default `Tambah Pola` path; the full form stays as "Pengaturan Lanjutan"; the day table gets "Samakan Senin–Jumat" and a place chip row; rename strings | M |
| T31 pattern detail, version form | built | Rename "Versi" strings (section 9); place per day in the version form | S |
| T32 assignment list and panel | built | Rename strings only. UX-Q10 option 2 keeps the screen | S |
| `/me/schedule` (day cards) | built per the brief | Add the place badge | S |

### 7.2 Tasks not built

| Task | Change | Effect |
|---|---|---|
| T16 state machine | none for UX-Q1 to Q5. UX-Q11 adds a list filter `status=SUBMITTED` (exists) | none |
| T17 revisions and corrections | UX-Q6: BR18 drops the "date has begun" guard; AC37 changes. The correction window gets an upper bound (end of the locked roster) | S, cheaper now than later |
| T18 bulk fill | UX-Q3: weekday chips get "Semua hari" and "Sen–Jum" presets in the panel (frontend). The service stays | none |
| T19 roster handlers | pass `source_period_start`; no other change | S |
| T33 `Roster Toko` list and create panel | **Replaced** by the week board entry of UX-Q2. The list stays as a secondary view "Riwayat" for approvers and HR | cost of T33 goes down |
| T34 board | paint mode, drag fill, cell marks, week navigator, one-day view on a narrow screen | M to L, the main new cost |
| T35 state actions and bulk fill panel | rename; `Ubah Satu Hari` panel | S |
| T36 Jadwal Saya (if not built) | place badge | S |
| T40, T41, T55 records | docs follow the accepted answers | S |
| T42–T54 CSV import | **No change** except renamed strings. No new CSV column | none |

### 7.3 Proposed plan delta (task labels are proposals; ARC numbers them)

Do these only after the user answers section 8, and after a design delta (`feature-design`: update `ui.md`, `api.md`, `data.md`, BR/AC) and a start bundle for the delta.

| Label | Track | What | Needs answer |
|---|---|---|---|
| UX-A | docs (SA) | Design delta: `ui.md` quick form, week board, names; BR/AC rows | all |
| UX-B | contract (ARC) | Additive: `work_mode` on pattern days and on the planned-work answer; `source_period_start` on copy previous; (UX-Q7) day exception paths and schema; migration | Q4, Q7, Q8 |
| UX-C | be | Catalog keys; reader `work_mode`; pattern day validation; (Q7) day exception service and reader step; (Q6) correction guard change | Q6–Q9 |
| UX-D | fe | Rework T30, T31 (quick form, defaults, rename) | Q1, Q10 |
| UX-E | fe | New T33/T34/T35 content: week board, paint, copy source, cell marks, one-day change, one-day view | Q2–Q6, Q12 |
| UX-F | fe | `Jadwal Saya` badge; sidebar and string rename sweep (case-insensitive grep, lesson L259) | Q8, Q10 |
| UX-G | docs | Glossary rows (Shift, Jadwal Shift, Pola Kerja, Tempat Kerja, WFO, WFA) in the copywriting branch | Q10 |

### 7.4 Order that costs least

1. Quick form (UX-Q1) and the rename (UX-Q10). Only built frontend, no contract change.
2. Week board and paint (UX-Q2 to Q5). T33–T35 are not built, so no rework.
3. One-day change in LOCKED (UX-Q6). T17 is not built.
4. WFO/WFA (UX-Q8, Q9). Small contract and reader change.
5. Day exception for FIXED and FLEXIBLE (UX-Q7). The largest item. It can ship last without blocking the rest.

## 8. Decisions: options and recommendation

Each decision has a recommended default. The user chooses. A different choice changes only the named parts.

**UX-Q1. How does HR set office hours for everyone?**
- Option 1 (recommended): one quick form "Atur Jam Kerja" that makes the pattern, the first version, and the assignment through the **existing** endpoints (the BFF calls them one after the other, with idempotency keys). The full form stays under "Pengaturan Lanjutan". No contract change.
- Option 2: a new atomic endpoint for the three writes. Safer, but needs a contract change, a service function, and the lock design.
- Option 3: keep two screens. Only add "Samakan Senin–Jumat", defaults, and a "Duplikat Pola" row action.
- Risk of option 1: if the second call fails, a pattern exists with no assignment. The page says "Pola dibuat, tetapi belum dipakai. Terapkan lagi." and a retry is safe. [Likely: the retry is safe because of the idempotency keys of FS10; I did not read the handler.] Defaults need a Settings key for the break (new key, first value [Guessing]) and the first allowed start date.

**UX-Q2. How does a Store Head reach the weekly schedule?**
- Option 1 (recommended): the sidebar item `Jadwal Shift` opens a week board for the own store (location locked by BR24) on **next week**, with arrows for other weeks. No `Buat Roster` step: the DRAFT roster is created at the first `Simpan Draft` (the client lists by location and period, then creates). The old list becomes the tab "Riwayat" for approvers and HR.
- Option 2: keep the list and the create panel, but prefill the location and next week.
- Option 3: keep as designed.
- Risk of option 1: two Store Heads of one store save first at the same time; one gets 409 `ROSTER_EXISTS`. The page reloads the board and keeps the local cells where it can. [Likely: rare, one Store Head per store.] Empty DRAFT rows are never created by just opening a week.

**UX-Q3. How are cells filled?**
- Option 1 (recommended): paint mode. The user picks a shift (or `Libur`, or `Ikut Pola Kerja`) in a palette, then clicks cells or drags over a run in a row. The cell menu stays for keyboard and screen reader. `Isi Massal` stays for many people at once.
- Option 2: cell menu and `Isi Massal` only, as designed.
- Option 3: also drag a filled cell to another cell (move or copy). Deputy has it (F3); it is the most code and the most a11y work.
- Risk of option 1: a drag needs a keyboard-equivalent path. The cell menu is that path, so no a11y rule is waived. [Likely]

**UX-Q4. How does copy work?**
- Option 1 (recommended): `Salin dari Minggu Lain`. The source week defaults to last week and can be changed. Skips are listed (AC57). One additive parameter `source_period_start`.
- Option 2: last week only, as built.
- Option 3: saved week templates (Deputy, Homebase). A new table and a new screen. I do not recommend: copy from any week gives the same result with one concept less.

**UX-Q5. How do conflicts show?**
- Option 1 (recommended): after each save, mark the cell (red for "Harus Diperbaiki", amber for "Perlu Dicek"), show a count in the page header, and keep the panel as the detail. A day-off counter per row ("Libur 1 dari 1") needs the Settings value; show it only when the roster answer carries it. No new endpoint.
- Option 2: also check `WEEKLY_OFF_COUNT` and `MIN_REST` in the browser while the user paints. Needs the Settings values and the shift times in the roster answer (additive fields) and a second copy of the rule logic. Two copies can drift.
- Option 3: panel only, as designed.
- Note: two shifts for one person on one day cannot happen in a one-cell-per-day grid, so `OVERLAP` inside one roster cannot occur from the board. Only a second roster at another location can cause `DOUBLE_ASSIGNMENT`, and only the server knows it. [Likely]

**UX-Q6. How does a Store Head or HR change one day of a LOCKED roster?**
- Option 1 (recommended): the correction path (BR18) also accepts a date that has not begun, with a required reason, by the `schedule:roster:lock` holder, and the employee gets the notice (BR23). The full revision stays for many changes. Target 8 actions, 1 person.
- Option 2: keep the rule. Add a shortcut `Ubah Satu Hari` that starts a revision with the cell focused. Still 4 hand-offs.
- Option 3: the Store Head sends a change request and the approver decides. A new object and screens. Not now.
- Risk of option 1: one person can change a future day with no second pair of eyes. The user already accepted the same risk for submit and approve (README Clarifications, round 1 Q5, "follow RBAC only"), and every change is in the activity log with the reason. [Likely]

**UX-Q7. How does HR change one day for a person on a FIXED or FLEXIBLE pattern?**
- Option 1 (recommended, as a separate last slice): a **day exception**: employee, date, day off or a custom window, and a reason. The reader reads it after the roster entry and before the pattern. The same permission and notice rules as a correction. Needs a table, two endpoints, and a reader step.
- Option 2: let any location have a board with shifts taken from a company shift catalog. It also solves a store with FIXED employees, but it changes the data model (shifts leave the pattern version). Too big.
- Option 3: not in this release. HR uses a one-day pattern and an employee assignment (about 31 actions).
- Risk: option 1 adds a second kind of override beside the roster entry. The reader order must stay one fixed chain (BR5). If the user thinks that rare days off for office staff are handled by Leave (`leave`, later), then option 3 is enough. [Guessing: I do not know how often this case happens.]

**UX-Q8. Where does the WFO/WFA day value live?**
- Option 1 (recommended): per pattern day (section 6.2 option A) plus the arrangement layer. A per-entry value (option C) comes later if a store needs it. An unset day under a "per day" arrangement answers WFO.
- Option 2: options A and C together now. Adds the roster entry column and the board cell state in this release.
- Option 3: option D only (attendance reads the arrangement). No schedule change, no per-day place.
- Option 4: option B (per assignment). Not recommended: cannot say which days.
- Sub-question (answer with the main one): an unset day under a "per day" arrangement answers 1 = WFO (recommended, stricter, [Guessing]), 2 = WFA, 3 = empty, and attendance decides.

**UX-Q9. How does the system know that an arrangement is "always office", "always remote", or "per day"?**
- Option 1 (recommended): a Settings parameter of type `object`, arrangement code → `ALWAYS_WFO`, `ALWAYS_WFA`, `PER_DAY`. HR adds "Full WFA" in Master Data and maps it. No code value (BR20, "no hardcode").
- Option 2: an extra attribute on the items of the list `work_arrangement`. Cleaner for the user, but changes the Settings reference list model, which another module owns.
- Option 3: the code reads the item names "Full WFO" and "Hybrid". Rejected: breaks the no-hardcode rule.

**UX-Q10. Menu and names.**
- Option 1 (recommended): three sidebar items, renamed as in section 9: `Pola Kerja`, `Penetapan Pola`, `Jadwal Shift`. Built screens stay. The word "Shift" is a loanword that is not in the DS-W06 glossary yet. Add it as a glossary row (Talenta, Gadjian, and the user use "shift").
- Option 2: two sidebar items. `Penetapan Pola` moves into the pattern detail as a tab "Berlaku Untuk". Fewer items, but the cross-pattern list and the CSV import need a new entry point, and T32 is rework.
- Option 3: avoid the loanword: "Giliran Kerja". Clearer to some, but Indonesian HR products do not use it. [Guessing]
- Also ask: "Draft" → "Konsep" (DS-W06 names no loanword "Draft"). This changes the label in other modules too, so the user decides whether schedule leads or follows the copywriting branch.

**UX-Q11. How does the approver reach the waiting rosters faster?**
- Option 1 (recommended): for an account with the approve key, the list `Riwayat` opens filtered on "Menunggu Persetujuan"; the sidebar item shows the count. For the lock key: the same for "Disetujui".
- Option 2: also a single button `Terbitkan` for a person who holds the submit, approve, and lock keys: it submits, approves, and locks in one click. Needs a server endpoint to stay atomic and keep the three activity lines. Not recommended before the user asks: it changes how the chain looks without changing its rules.
- Option 3: none.

**UX-Q12. Does the board work on a phone?**
- Option 1 (recommended): on a narrow screen, show one day at a time: day tabs, then a list of employees with their shift; tap a row to change it in a sheet. Copy week and submit work the same. Deputy and Homebase do this on the phone (F7).
- Option 2: the week grid with a sticky first column and horizontal scroll. Cheap, hard to use.
- Option 3: desktop only. Breaks DS-L02 (mobile-first pages).
- Ask the user: does a Store Head plan from a phone or from a computer at the store? [Missing]

## 9. UI names (Indonesian) under DS-W01 to DS-W11

Source of the rules: DS-W01–W05 on `staging` (binding now); DS-W06–W11 and the glossary on `origin/docs/ui-copywriting` (not merged; I applied them as the target). Terms marked [Menebak] need the user's word.

### 9.1 Name changes

| Where | Now | Proposed | Rule and reason |
|---|---|---|---|
| Sidebar, title | Roster Toko | **Jadwal Shift** | DS-W06: "Roster" is English. User choice. A store is a location; the title carries the location name: "Jadwal Shift: Toko A, 8–14 Mar 2027" |
| Board title | Papan roster | **Jadwal Shift** (same title) | One meaning, one name (DS-W07) |
| Create | `Buat Roster` | **Buat Jadwal Shift** (only in "Riwayat"; the board creates on save) | DS-W01: Buat for a process object |
| Employee column | Pegawai | **Karyawan** | DS-W07 glossary |
| Status and button | Draft, `Simpan Draft` | **Konsep**, `Simpan Konsep` [Menebak] | DS-W06 (UX-Q10) |
| Cell value | Ikut pola | **Ikut Pola Kerja** | Names the object |
| Bulk panel | Isi Massal | **Isi Sekaligus** | Plainer word [Menebak]. "Massal" is correct Indonesian; keep it if the user prefers |
| Copy | Salin Minggu Lalu | **Salin dari Minggu Lain** | UX-Q4 |
| Findings heading | Temuan | **Masalah Jadwal**, in two groups: **Harus Diperbaiki** (BLOCK), **Perlu Dicek** (WARN) | DS-W08: no developer word (BLOCK, WARN) |
| Approve, lock | `Setujui`, `Kunci` | `Setujui`, **`Kunci Jadwal`** | DS-W11: verb plus object. Toast: "Jadwal dikunci" |
| One-day correction | `Koreksi Entri` | **`Ubah Satu Hari`** | DS-W08: "entri" is a developer word. DS-W11: Ubah |
| Revision | `Buat Revisi` | `Buat Revisi` (keep) | "Revisi" is Indonesian |
| Pattern version | Versi, `Tambah Versi`, `Batalkan Versi` | **Perubahan Pola**, `Tambah Perubahan`, `Batalkan Perubahan` [Menebak] | "Versi" is technical. The user sees "pola berubah mulai tanggal X" |
| Quick form | – | **Atur Jam Kerja** (title); fields Nama Pola, Hari Kerja, Jam Mulai, Jam Selesai, Istirahat, Berlaku untuk, Mulai Berlaku; link "Pengaturan Lanjutan" | New |
| Pattern create button | `Tambah Pola` | `Tambah Pola Kerja` | DS-W01: Tambah for a master-data record |
| Day table | Libur, Mulai, Selesai, Istirahat, Berbayar | same; add `Samakan Senin–Jumat` | DS-W01: Terapkan is for settings; "Samakan" is a plain verb [Menebak] |
| Work place | – | **Tempat Kerja**: `WFO` (Kantor), `WFA` (Di mana saja); badge on `Jadwal Saya` | Different from "Mode Kerja" (the arrangement) |
| Unchanged | Pola Kerja, Penetapan Pola, Jadwal Saya, Impor Penetapan Pola, `Ajukan`, `Setujui`, Diajukan, Disetujui, Terkunci, Libur | – | Already follow DS-W01–W05 |

Search every rename case-insensitively, also lowercase uses inside sentences (lesson L259). Code, API paths, table names, permission keys (`schedule:roster:*`), and the identifier `roster` stay: only the UI text changes.

### 9.2 Glossary rows to add (UX-G)

| Meaning | UI term | Do not write |
|---|---|---|
| Weekly store schedule, one row per employee | Jadwal Shift | Roster |
| A named block of work hours | Shift (loanword) [Menebak] | Giliran, Sif |
| Named weekly hours, shared by many people | Pola Kerja | Pola, Template |
| Planned place of one day | Tempat Kerja | Lokasi Kerja (Lokasi is the Location master) |
| Office day, remote day | WFO, WFA (abbreviation, like NIK and BPJS) | Work From Office |

### 9.3 Sample texts (DS-W03, DS-W05, DS-W09, DS-W11)

- Empty board: headline "Belum ada jadwal shift untuk minggu ini", description "Salin dari minggu lain atau isi sel satu per satu.", action `Salin dari Minggu Lain`.
- Save toast: "Jadwal shift disimpan". Submit toast: "Jadwal shift diajukan". Lock toast: "Jadwal shift dikunci".
- Quick form partial failure: "Pola kerja dibuat, tetapi belum dipakai karyawan. Pilih Terapkan Lagi."
- Date has attendance: "Tanggal ini sudah punya absensi dan tidak dapat diubah." (existing; "presensi" → "Absensi" per the glossary row Absensi; check with the attendance module.)

## 10. Draft rules for the design delta (not binding)

If the user accepts the recommendations, `feature-design` turns these into BR and AC rows. Numbers continue after BR45 and AC102.

| Draft | Rule | Example (Given / When / Then) |
|---|---|---|
| UXBR1 | The quick form creates one pattern, its first version, and one assignment. A failure after the pattern leaves a pattern with no assignment and says so. | Given the assignment call fails, when HR retries, then no second pattern exists and the assignment is made once. |
| UXBR2 | The board of a location and period opens without a roster row. The first save creates the DRAFT and the entries. | Given no roster for next week, when a Store Head opens the board and saves, then one DRAFT exists. Opening alone creates none. |
| UXBR3 | A copy takes a source period. The skip rules of AC57 apply. | Given last week and the week before differ, when the Store Head picks the week before, then its entries are copied. |
| UXBR4 | The correction path accepts a date that has not begun. A reason is required. | Given a LOCKED roster and a date tomorrow, when the lock holder corrects one entry, then a LOCKED correction revision exists and the employee gets one notice (replaces AC37). |
| UXBR5 | `work_mode` is WFO or WFA or empty on a pattern day of type FIXED or FLEXIBLE. A SHIFT pattern has none. | Given a SHIFT pattern day with WFA, then 422. |
| UXBR6 | The reader returns `work_mode` and `work_mode_source` by the layers of section 6.3. An arrangement mapped `ALWAYS_*` ignores the day value. | Given a Full WFO employee on a pattern with Wednesday WFA, then Wednesday answers WFO from `ARRANGEMENT`. Given a Hybrid employee, then Wednesday answers WFA from `PATTERN_DAY`. |
| UXBR7 | The arrangement mapping is a Settings parameter. A code with no mapping answers empty. | Given item "Full WFA" with no mapping, then `work_mode` is empty and the source is `NONE`. |
| UXBR8 | (UX-Q7 option 1) A day exception beats the pattern and loses to a roster entry. | Given a FIXED employee with an exception "Libur" tomorrow, then tomorrow answers DAY_OFF with the exception id. |
| UXBR9 | The client never sends `work_mode` for a day answer, a finding, or a state. | Given a tampered body, then 422 (AB1 pattern). |

QA black box counts the actions of section 5 on the built screens. A target that is missed is a finding.

## 11. Coverage of this round

| Category | Status | Note |
|---|---|---|
| Problem and outcome | Clear | Section 1 |
| Rules and examples | Partial | Draft rows only (section 10); design after the answers |
| Edge, failure, abuse | Partial | Concurrent first save (UX-Q2), tamper (UXBR9). The abuse of a self-set WFA is closed by "employee read-only" |
| UX flow and list mode | Partial | UX-Q2, Q12; the loading mode of the board stays "grid, no list mode" (Q9 of README) |
| Terminology | Partial | Section 9; the user confirms the words |
| Integrations | Clear | Attendance reads the reader answer only |
| Frequency of the one-day change for FIXED staff | Missing | Needs the user (UX-Q7) |
| Planning from phone or computer | Missing | Needs the user (UX-Q12) |

## 12. Sources not cited above

Previously cited in README Practice: Infor WFM and Employment Hero (warn or block), Oracle date effectivity. Legacy HRIS PRD §5.1–§5.4 (shift, weekly pattern, roster, bulk fill) and §6.1 (location policy) are the base of today's design; this round did not change their meaning.
