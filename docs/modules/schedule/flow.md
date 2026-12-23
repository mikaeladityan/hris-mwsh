# Schedule — Flow

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `planned`.

## Roster state machine (BR13)

```mermaid
stateDiagram-v2
  [*] --> DRAFT: create or revision
  DRAFT --> SUBMITTED: submit (no BLOCK, WARN reasons given)
  SUBMITTED --> DRAFT: return (reason)
  SUBMITTED --> APPROVED: approve
  APPROVED --> LOCKED: lock
  LOCKED --> [*]: never edited
  [*] --> LOCKED: correction revision
```

Each transition is one atomic `UPDATE ... WHERE status = <from> AND row_version = <n>`. Zero rows answers 409 (D12). A LOCKED roster starts a new DRAFT revision (BR16) or a LOCKED CORRECTION revision (BR18, A5).

## Save, submit, approve, lock

```mermaid
sequenceDiagram
  participant W as Web server
  participant S as Schedule service
  participant DB as Postgres
  participant N as platform notify
  W->>S: PUT entries (row_version)
  S->>DB: idempotency lock then company entries lock
  S->>DB: replace entries where status DRAFT and row_version matches
  S-->>W: findings (BLOCK and WARN)
  W->>S: POST submit (warn reasons)
  S->>DB: conflict rules read, BLOCK refuses submit, WARN needs reasons (save never refused by a rule)
  S->>DB: UPDATE status SUBMITTED, store reasons and settings used
  W->>S: POST approve then POST lock
  S->>DB: UPDATE status, in one transaction
  S->>N: Insert notices once per employee (unique notice row)
  S->>DB: activity log in the same transaction
```

Lock order: idempotency request, then roster entries by company, then roster by location and period (data.md → Locks). Conflict rules read the Settings version for each rule at submit and keep the ids in `settings_used` (BR14, BR20).

## Revision and correction (BR16, BR18)

1. `Buat Revisi`: the service takes the chain lock, checks the current LOCKED revision exists and no open DRAFT, SUBMITTED, or APPROVED revision exists, and copies the entries into a new DRAFT with `revision_no + 1` and `supersedes_id`. The old revision stays current until the new one locks (data.md → Roster chain).
2. `Ubah Satu Hari` (the correction): the service takes the chain lock, checks no open revision exists (409 `REVISION_OPEN`), the date lies inside the period of the roster and at most N days back (Settings key; a date that has not begun is allowed, UX-Q6), a reason is given, and the date has no attendance (BR34). It copies the current LOCKED revision, changes one entry, writes the revision as LOCKED at once with the reason, and moves `is_current` in the same transaction.
3. After a revision locks, an employee whose shift changed gets one notice per revision (BR23).

## Reader resolution (BR4 to BR10, BR19)

**Split shifts (BR62).** The resolution below runs for each period. The weekday row read returns 1 to 3 rows of the picked week (BR61), and a roster entry read returns 1 to 3 entries of the date. The answer is a list of occurrences in time order, `occurrence_no` 1 to 3, each with its own window, break, work place, and area. A calendar HALF entry (BR10) is applied to each occurrence, and an occurrence with an empty intersection drops out; a calendar OFF entry (BR8) gives one DAY_OFF answer. A Tempat Kerja entry of period k takes the hours of period k of the pattern day; without it the answer is NO_SCHEDULE_MATCH with the reason NO_HOURS_FOR_MODE. `NextPlannedStart` reads the first occurrence that starts after the instant. **Findings:** OVERLAP reads the windows of every period of every date (also across midnight). MIN_REST measures the rest from the last period of one date to the first period of the next date; two periods of one date have no rest rule. WEEKLY_OFF_COUNT counts a date with a period as a work day. The save checks the overlap of the periods of one date before the findings (422 `PERIOD_OVERLAP`).

```mermaid
flowchart TD
  A["employee and date"] --> A2{"inside employment period: join date to exit date, exit date included. Until the column resign_date exists: an INACTIVE employee ends on the local date its status was set (temporary fallback, BR39)"}
  A2 -->|no| N0["NO_SCHEDULE_MATCH, reason OUTSIDE_EMPLOYMENT"]
  A2 -->|yes| B["effective placement on the date"]
  B --> C["assignments by level: employee, employee type, position, division, location, company"]
  C -->|none| N1["NO_SCHEDULE_MATCH, reason NO_ASSIGNMENT"]
  C -->|several at one level| N2["SCHEDULE_AMBIGUOUS"]
  C --> D["pattern version on the date"]
  D -->|none| N3["NO_SCHEDULE_MATCH, reason NO_PATTERN_VERSION"]
  D -->|SHIFT| E["roster entry APPROVED or LOCKED"]
  E -->|none| N4["NO_SCHEDULE_MATCH, reason NO_ROSTER_ENTRY"]
  D -->|FIXED or FLEXIBLE| F["weekday row"]
  E --> G["shift, day off, or work-mode entry"]
  F --> G
  G -->|"work-mode entry"| G2["hours from the weekday row of FIXED or FLEXIBLE; SHIFT or none: NO_SCHEDULE_MATCH NO_HOURS_FOR_MODE; day off row: DAY_OFF"]
  G --> H["calendar entry OFF, WORK, HALF"]
  G2 --> H
  H --> I["PLANNED, DAY_OFF, or SUBSTITUTE_UNDEFINED, with ids"]
  I --> J["work place: entry value, else arrangement mapping, else none (BR47)"]
```

A roster entry (APPROVED or LOCKED) beats the pattern (BR5). The work date is the local start date of the shift (BR7). The reader never writes.

Reader notes (plan T9, README → Notes on rules):
- The reader reads the roster entry first. One usable entry answers from its shift or day off. More than one usable entry answers SCHEDULE_AMBIGUOUS. No entry falls through to the pattern.
- FLEXIBLE: the planned window is the core hours (`core_start` to `core_end`); `planned_minutes` is `min_work_minutes`. The Go answer also carries the kind FLEXIBLE and the start range (`earliest_start`, `latest_start`) for `attendance`.
- The nearest level wins in the order employee, employee type, position, division, location, company. At the division level the nearest ancestor division wins.

Roster create notes (plan T14, README → Notes on rules):
- The roster binds to the SHIFT version live on `period_start` of the most specific live SHIFT assignment (LOCATION, else COMPANY). It keeps that version when the live version changes inside the period.
- No SHIFT assignment on `period_start` answers 422 on `location_id`. The start weekday and the period length come from Settings at the location on `period_start`; the stored `period_end` keeps an older roster at its own length.

## Work place resolution (BR47, BR48)

```mermaid
flowchart TD
  A["PLANNED answer of the date"] --> B{"APPROVED or LOCKED entry with work_mode"}
  B -->|yes| R["work_mode and area from the entry, source ROSTER_ENTRY"]
  B -->|no| C["effective placement: Mode Kerja item"]
  C --> D{"Settings mapping by_arrangement"}
  D -->|ALWAYS_WFO| W1["WFO, source ARRANGEMENT"]
  D -->|ALWAYS_WFA| W2["WFA, source ARRANGEMENT"]
  D -->|"SCHEDULED or no mapping"| N["null, source NONE"]
```

Attendance reads `work_mode`. A DAY_OFF or NO_SCHEDULE_MATCH answer has `work_mode` null.

## Weekly grid: open, edit, save (BR54)

```mermaid
sequenceDiagram
  participant U as Team lead
  participant W as Web server
  participant S as Schedule service
  U->>W: open Jadwal Mingguan (next period of the own location)
  W->>S: GET /rosters/board (location, period start)
  S-->>W: roster or blank board (no write)
  Note over U,W: paint, cell menu, Salin dari Minggu Lain, Isi dari Siklus: local edits
  U->>W: Simpan Konsep
  alt the board has no roster id
    W->>S: POST /rosters (idempotency key)
    S-->>W: 201 row_version, or 409 ROSTER_EXISTS then reload
  end
  W->>S: PUT /rosters/{id}/entries (row_version, idempotency key)
  S-->>W: new row_version and findings
```

The web server makes the two calls in order. A lost answer repeats with the same keys. Opening a period never creates a row.

With a filter (Divisi or Siklus, BR60) the save is scoped: `PUT .../entries` carries `scope_employee_ids` and replaces only those employees' entries. The guard of a scoped save is a version per employee row: the board read returns `employee_versions`, the save sends `scope_versions`, and the service compares them under the company and chain locks. Two team leads who save different teams both succeed. A save that touches an employee whose row another lead changed since the board was read answers 409 `STALE_SCOPE` and saves nothing; the page reloads, keeps the local cells of the rows that did not clash, and shows the clashing rows with the saved values. `Ajukan` needs the current `row_version`, so it answers 409 after any later save and the page reloads (the submit covers the whole location roster). The version of an employee is a hash over every stored value of that employee's entries (data.md → Employee version). The same guard covers the scoped copy and the bulk fill: the fill preview returns a version for each `(period, employee)` pair, the real request sends them back, and any stale pair answers 409 `STALE_SCOPE` and rolls the whole request back.

## Siklus generation (BR52, BR53)

```mermaid
flowchart TD
  R["request: cycle_id, from period, until date, dry_run"] --> V{"cycle active and range within the limit"}
  V -->|no| X["422, nothing saved"]
  V -->|yes| P["per period, ascending: chain lock"]
  P --> S{"chain state"}
  S -->|"other than none or DRAFT"| K["skip and list the period"]
  S -->|"none or DRAFT"| F["for each date: day_no = ((date - anchor) mod 7N) + 1"]
  F --> M["for each member on the board: replace the entry with the cell, or remove it when no cell"]
  M --> Q["skip and list: attendance, missing shift code, calendar OFF, not on board, not ACTIVE"]
```

A calendar OFF date is skipped with no entry; the board shows the holiday mark in that cell and gives no EMPTY_WORK_MODE warning. The next week continues by its date, so the holiday shifts nothing (BR53, AC137).

One transaction for the whole range, as the bulk fill (flow "Bulk fill"). A dry run counts only.

## Quick form "Atur Jam Kerja" (BR57)

```mermaid
sequenceDiagram
  participant U as HR
  participant W as Web server
  participant S as Schedule service
  U->>W: Simpan (groups, hours, break, targets, start date)
  loop each group
    W->>S: POST /patterns (key = form key + group)
    S-->>W: 201 pattern with its first version
    loop each target of the group
      W->>S: POST /assignments (key = form key + group + target)
      S-->>W: 201, or 409/422 with the cause
    end
  end
  W-->>U: result per group and target; Terapkan Lagi repeats only the failed targets
```

No transaction spans the calls. A pattern without an assignment is a valid state and is reported as such. Same keys make a retry safe (S11).

## Approval list and count (BR55)

An account with `schedule:roster:manage` and a placement lands on the grid. Another account lands on the list with a default status by key: SUBMITTED for the approve key, APPROVED for the lock key only. The sidebar count is the `GET /rosters` total (`take=1`) for the same status, read with a 60 second stale time. Each step stays one action: `Setujui` and `Kunci Jadwal` are separate and each writes its own activity line.

## Bulk fill (BR36)

```mermaid
flowchart TD
  R["request: employees, weekdays, value, range"] --> V{"all employees on the board list and range within the limit"}
  V -->|no| X["422, nothing saved"]
  V -->|yes| P["for each period in ascending order: take the chain lock"]
  P --> S{"chain state"}
  S -->|"none"| C["create DRAFT revision 1"]
  S -->|"DRAFT"| F["fill the DRAFT"]
  S -->|"other or open revision"| K["skip and list the period"]
  C --> F
  F --> Q["skip and count cells: attendance, missing shift code"]
```

Before it writes a period, the request compares the `scope_versions` of that period with the stored employee versions (409 `STALE_SCOPE` rolls everything back). The whole request runs in one transaction: it takes the company lock first, then the chain locks in ascending order, and one failure in any period rolls back every period (AC83). A period in a state other than DRAFT or none is skipped, not failed (AC84). A dry run only counts and takes no write lock. "Ikut pola" removes the entry of the date (BR37).

## CSV import of assignments (BR40–BR45)

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as Web server (BFF)
  participant S as Schedule service
  participant P as platform csvimport and importrun
  participant J as River worker
  participant DB as Postgres
  B->>W: upload file (BFF file route)
  W->>S: POST preview (multipart)
  S->>P: read file: limits, BOM, separator, header, formula check
  S->>DB: batched reads: companies, patterns, targets, live assignments
  S->>P: importrun Store.Create (run previewed, owner = actor)
  S-->>W: 201 import_id, counts, row errors
  B->>W: Jalankan Impor
  W->>S: POST execute (import_id)
  S->>DB: InsertTx unique job by import_id, activity line "Mulai impor penetapan" (S02); the job later writes "Impor penetapan pola" with the counts (AC100)
  S-->>W: 202 queued
  loop poll until completed or failed
    W->>S: GET status
    S-->>W: state, progress, result
  end
  J->>DB: per chunk (one transaction): re-check rows, close previous rows, insert, activity lines, progress offset
  J-->>S: state completed or failed with result
```

Rules of the flow:

1. The preview is synchronous: parse, validate, and batched reads under the row cap. It writes nothing (A16).
2. A row is checked in file order by the rule function that the manual create uses. A row that overlaps an earlier row of the same file is an error; a row never closes an earlier row of the file (BR42, A15).
3. Execute is a River job, unique by `import_id`. It takes the valid rows from the cache, writes them in chunks, and commits the progress offset in each chunk transaction. A retry resumes at the offset (AC99).
4. At execute the job checks each row again. A row that now begins, overlaps, or lost its target is skipped and listed. The other rows still write (BR43, AC96). Q-I2 option 2 would instead refuse the file at the preview and the job would not skip.
5. The previous live row of a target closes in the same chunk transaction as the insert of the new row (BR3).
6. The job ends in `completed` or `failed`. `failed` keeps the written rows and shows a fixed message (E04).

## Copy previous and copy from another week (BR11, BR56)

The source period is the previous period by default, or the `source_period_start` that the user picks (UX-Q4). Every entry kind is copied: shift, day off, and Tempat Kerja with its area. The service reads the entries of the source period of the same location and maps each shift by its code to the shift of the new roster. A code with no match becomes an empty cell and a finding. The copy runs in the same transaction as the create or the replace.

## Login landing and forced password change (BR26, BR30)

```mermaid
flowchart TD
  L["login or any page"] --> M{"must_change_password"}
  M -->|"yes, employee_id set"| P1["/me/change-password"]
  M -->|"yes, no employee_id"| P2["/account/change-password"]
  M -->|no| D{"backoffice destination"}
  D -->|yes| BO["/"]
  D -->|no| E{"employee_id"}
  E -->|yes| ME["/me/schedule"]
  E -->|no| BO
```

The guard is UX only. The API `RequirePerm` stays the authority.

## Jobs

One River job: the assignment import (BR43, kind constant in `apps/api/internal/platform/jobs/jobs.go`, registered in `apps/api/cmd/worker/jobs.go`; if the platform provides the job helper, the module only supplies the chunk function). It sends no notification. Otherwise no new River job in v1. A lock, a revision lock, and a correction notify in the same transaction (`notify.Insert`, BR23). The notice names the changed dates and links to `/me/schedule`. The employee reads it through the bell and `/me/notifications` of the employee shell (BR35). Reminders are out of scope.

## Attendance port (BR34)

Before a save, a revision lock, or a correction commits, the service collects the entries that differ from the saved set. After the company and chain locks it takes the **exclusive employee lock** of `platform/plannedwork` (namespace `7_311_001`) for every employee of that set, in ascending employee id, in one statement (change request S2). Then it calls the attendance port once for all employee-and-date pairs. A pair with attendance answers 422 `ATTENDANCE_EXISTS` and the transaction rolls back. A clock-in of `attendance` takes the shared lock of the same employee, so a save and a clock-in of one employee never run at the same time: the later one sees the result of the earlier one (AC144). The same lock step runs in the bulk fill (real request), the copy, the lock of a revision, the correction, and the generation of a Siklus. Today the default port answers none. The `attendance` module implements the port later (ASSUMPTION A10, closed by S2).

## Cross-module calls

| Caller | Callee | How | Rule |
|---|---|---|---|
| `me` | `platform/plannedwork` | in process, one read | A02, A08 |
| `attendance` (later) | `platform/plannedwork` | in process | A08 |
| `schedule` | `platform/placement` | effective placement read | A08 |
| `schedule`, reader | `platform/settings` | reader with the employee subject | BR20 |
| `schedule`, reader | `calendar` reader | calendar day entries (contract of the other branch, A4) | A4 |
| `schedule` | `platform/notify` | `Insert` in the transaction | BR23 |
| `schedule` | attendance port (`platform/plannedwork`, answered by `attendance` later) | one batch call in the save transaction | BR34 |
