# Schedule — Data

Source of truth after the build: the goose files in `apps/api/migrations/` and `apps/api/internal/modules/schedule/queries.sql`. This file shows tables, relations, and the decisions. It does not copy every column type. Rules: [README](README.md). Every item is `planned`.

Planned migrations: four files, in this order: patterns, assignments, rosters, requests and notices (the plan assigns the numbers; built as `00020`–`00023`). The UX delta adds a fifth file, `00024_schedule_work_mode_cycles.sql` (see "UX delta" below and open question UX2-Q4).

## ERD

```mermaid
erDiagram
  schedule_patterns ||--o{ schedule_pattern_versions : "has"
  schedule_pattern_versions ||--o{ schedule_pattern_days : "FIXED or FLEXIBLE"
  schedule_pattern_versions ||--o{ schedule_shifts : "SHIFT"
  schedule_patterns ||--o{ schedule_assignments : "assigned by"
  schedule_pattern_versions ||--o{ schedule_rosters : "shift list"
  locations ||--o{ schedule_rosters : "per location"
  schedule_rosters ||--o{ schedule_roster_entries : "has"
  schedule_shifts ||--o{ schedule_roster_entries : "used by"
  employees ||--o{ schedule_roster_entries : "planned"
  schedule_rosters ||--o{ schedule_roster_warn_reasons : "WARN reasons"
  schedule_rosters ||--o{ schedule_roster_notices : "notified once"
  schedule_rosters ||--o| schedule_rosters : "supersedes"
```

## Tables

| Table | Purpose | Key constraints (the DB enforces the invariant) | BR |
|---|---|---|---|
| `schedule_patterns` | One work pattern: company, name, type (FIXED, FLEXIBLE, SHIFT), active flag | Unique `(company_id, lower(name))`. `UNIQUE (id, pattern_type)` for the composite FKs below | BR1 |
| `schedule_pattern_versions` | One version with a `daterange` period and a type snapshot | FK `(pattern_id, pattern_type)` → patterns (type cannot drift). `EXCLUDE USING gist (pattern_id WITH =, period WITH &&) WHERE cancelled_at IS NULL`. CHECK: `substitute_start` and `substitute_end` both set or both null. CHECK: cancelled_at and reason both set or both null. `row_version` for D12. An unbegun version is edited in place by a full replace of its days or shifts in one transaction. The service refuses a begun version (`VERSION_BEGUN`); "begun" depends on location time zones, so a CHECK cannot hold it. An edit of `valid_from` moves the upper bound of the previous version in the same transaction, and the EXCLUDE constraint is the backstop. One activity line per edit holds the values before and after | BR2 |
| `schedule_pattern_days` | Weekday rows of a FIXED or FLEXIBLE version | PK `(version_id, weekday)`; CHECK weekday 1 to 7; CHECK day off XOR times; CHECK per type (FIXED has start and end, FLEXIBLE has the window columns) | BR1 |
| `schedule_shifts` | Shifts of a SHIFT version | Unique `(version_id, code)`; version type CHECK through composite FK; CHECK `(ends_next_day AND end_time < start_time) OR (NOT ends_next_day AND end_time > start_time)`; CHECK break minutes ≥ 0. A shift is "used" when its version has begun or any `schedule_roster_entries` row references it (BR38). A used shift never changes: the service checks it under the company roster entries lock. Removal of a used shift is also stopped by the FK from the entries (RESTRICT). Shift hours are not versioned | BR1, BR7, BR38 |
| `schedule_assignments` | A pattern assigned to one target (company, location, division, position, employee type, employee) for a period | CHECK exactly one target column matches `target_level`. Generated `target_key`. `EXCLUDE USING gist (company_id WITH =, target_key WITH =, period WITH &&) WHERE cancelled_at IS NULL`. CHECK cancelled_at and reason together | BR3, BR4 |
| `schedule_rosters` | One roster revision of a location and period | `UNIQUE (location_id, period_start, revision_no)`. Partial unique `(location_id, period_start) WHERE status IN ('DRAFT','SUBMITTED','APPROVED')` (one open revision, changed by review r2-F2). CHECK `revision_kind IN ('NORMAL','CORRECTION')`. FK `pattern_version_id` to a SHIFT version (composite with the type). `row_version` for D12. `is_current` boolean, true only for a LOCKED revision. Partial unique `(location_id, period_start) WHERE is_current`: one current LOCKED revision per chain (BR33). CHECK `NOT is_current OR status = 'LOCKED'`. `settings_used` jsonb keeps the Settings versions read at submit | BR11, BR13, BR16, BR33 |
| `schedule_roster_entries` | One employee on one date: a shift or a day off | `UNIQUE (roster_id, employee_id, work_date)`. CHECK `is_day_off = (shift_id IS NULL)`. Composite FK `(shift_id, pattern_version_id)` so the shift belongs to the roster's version; FK to the shift is RESTRICT. A cell "Ikut pola" has no row (BR37) | BR12, BR37 |
| `schedule_roster_warn_reasons` | The reason text for each fired WARN rule at submit | `UNIQUE (roster_id, rule_code)` | BR15 |
| `schedule_roster_notices` | Marks that an employee was notified for a roster revision | `UNIQUE (roster_id, employee_id)`: a repeat lock never notifies twice | BR23 |
| `schedule_requests` | Idempotency identity (S11), also for the entry save | `UNIQUE (actor_account_id, idempotency_key)`; stores `request_hash` and the result (for the entry save: the new `row_version` and the findings) | S11, BR32 |

## Roster chain and corrections (BR33)

A chain is one location and one period start. Its revisions are numbered. At most one revision of a chain is open (DRAFT, SUBMITTED, or APPROVED): a partial unique index on `(location_id, period_start) WHERE status IN ('DRAFT','SUBMITTED','APPROVED')`. This replaces the DRAFT and SUBMITTED index of the table above.

Every step below runs in one transaction. The first statement takes the chain lock (`schedule roster by location and period`).

| Step | Source revision | Effect on `is_current` |
|---|---|---|
| First lock (revision 1, APPROVED → LOCKED) | none: the chain has no current row | The locked row gets `is_current = true` |
| Full revision start (BR16) | the current LOCKED revision (`is_current`). It is refused (409 `INVALID_STATE`) when the chain has no current LOCKED row | The copy is a new DRAFT, `is_current = false`. The old row stays current |
| Later lock (revision N, APPROVED → LOCKED) | – | The old current row gets `is_current = false`, then the locked row gets `is_current = true`, in this order, in one transaction |
| Correction (BR18) | the current LOCKED revision. Refused (409 `REVISION_OPEN`) when an open revision exists, so the copy never goes stale | The new row is LOCKED at once and current. The old row gets `is_current = false` first |

Readers read the row with `is_current`. A chain with no current row (revision 1 is APPROVED, not locked) is read from that APPROVED revision (BR5). A chain with a current row ignores every open revision, also an APPROVED one, until that revision locks. A DRAFT or SUBMITTED revision is never read. So a date has one effective entry per employee in a chain. The partial unique index on `is_current` refuses a second current row if the service has a bug.

Cross-roster rules that one table cannot hold stay in the service, under a lock: one live entry per employee per date across the chain heads of the company (BR12), and no overlap of two periods of one location. The partial unique index above is the DB backstop for the open revision.

## Normalization

| Table | Key | Depends on | Note |
|---|---|---|---|
| `schedule_pattern_days` | `(version_id, weekday)` | the version only | No pattern field repeated |
| `schedule_shifts` | `(version_id, code)` | the version only | Shift data lives once per version |
| `schedule_roster_entries` | `(roster_id, employee_id, work_date)` | the roster, the shift | Times are read through `shift_id`, never copied |
| `schedule_roster_notices` | `(roster_id, employee_id)` | – | One fact: "notified" |

Ids only cross the module boundary. A reader answer holds the ids of the version, the assignment, the roster, and the entry (BR19).

## Enums

Parity with the spec (`components/schedule.yaml`): `pattern_type` FIXED, FLEXIBLE, SHIFT; `target_level` COMPANY, LOCATION, DIVISION, POSITION, EMPLOYEE_TYPE, EMPLOYEE; `roster_status` DRAFT, SUBMITTED, APPROVED, LOCKED; `revision_kind` NORMAL, CORRECTION; `plan_status` PLANNED, DAY_OFF, NO_SCHEDULE_MATCH, SCHEDULE_AMBIGUOUS, SUBSTITUTE_UNDEFINED; `plan_reason` NO_ASSIGNMENT, NO_ROSTER_ENTRY, NO_PATTERN_VERSION, OUTSIDE_EMPLOYMENT; `rule_code` EMPTY_SHIFT, DOUBLE_ASSIGNMENT, OVERLAP, INACTIVE_EMPLOYEE, WEEKLY_OFF_COUNT, MIN_REST, TIME_ZONE, PLACEMENT_MISMATCH; `severity` BLOCK, WARN.

## Delete strategy (D11)

No row is deleted once it is used. A pattern is deactivated. A version and an assignment are cancelled with a reason, only while unbegun (BR2, A7). An unbegun version may also be edited in place (BR2, answer a). A revision is never deleted. A bulk fill (BR36) only creates DRAFT rosters; a DRAFT it creates is cancelled by the normal flow, never deleted. A LOCKED roster is never edited (BR16). A DRAFT revision that was never submitted may be discarded by its maker through `Batal` before it is saved (no row exists then).

## Queries

All SQL lives in `queries.sql` of the module (list and detail reads, the roster entry replace, the chain head read, the conflict reads). The reader queries live in `apps/api/internal/platform/plannedwork/queries.sql`: effective assignment by level, the pattern version on a date, the roster entry on a date. Every query takes `store.DBTX`. A list uses one query with `take` and `page` (D10). The entry replace is one statement per set (delete missing, upsert the rest) inside `db.InTx`, never a query per row.

## Locks (D14)

Names only. The ledger assigns the numbers in the plan, from the registry in `.agents/skills/backend-database/references/queries.md`.

| Lock | Scope | Taken by |
|---|---|---|
| `schedule idempotency request` | actor and key hash | every route with an idempotency key, first statement |
| `schedule roster entries by company` | company | entry save, bulk fill, submit, lock, revision, correction, version edit that touches a shift (cross-roster double assignment, shift in use) |
| `schedule roster by location and period` | location and period start (the roster chain) | roster create, bulk fill (one lock per period, ascending, after the company lock), revision, lock, correction (each after the company lock) |

| `plannedwork employee` (change request S2, S3) | one employee; namespace `7_311_001`, second key `hashtext(employee_id)`; shared and exclusive pair owned by `platform/plannedwork` | exclusive: entry save, copy, bulk fill (real), lock of a revision, correction, generation, for every employee whose entries differ from the saved set (the same set that the attendance port receives). Shared: a clock-in of `attendance` (later), before it reads the planned work |

Order (CHANGED, review d3-F1; S2): idempotency first, then the company lock, then the chain locks, then the exclusive employee locks, then the port call and the writes. A chain lock is never taken before the company lock. Several chain locks are taken in ascending order of location and period start. Several employee locks are taken in ascending employee id, in one statement over an ordered, de-duplicated id list. An employee lock is never taken before a chain lock. A clock-in takes one shared employee lock and no other lock of this list, so no wait cycle is possible. Each side effect (insert, notify) comes after its locks. The effect of the pair: a save that changes an employee waits for a clock-in of that employee that is in flight, then the port sees the attendance and the save answers 422 `ATTENDANCE_EXISTS` (AC144); a clock-in that arrives while the save holds the lock waits, then reads the planned work after the save commits.

**Namespace (S3).** The registry (`.agents/skills/backend-database/references/queries.md`) lists up to `7_307_001` on this branch. Taken ranges: `7_308_xxx` calendar-privacy, `7_309_001`–`7_309_009` schedule (N3), `7_310_001` announcement (branch `feature/announcement`). The next free namespace is `7_311_001`, and this module owns it as the holder of `platform/plannedwork`; attendance asked for the same number (change request S3). Task T79 adds the registry row (a skill reference file: the other-family reviewer rule of `AGENTS.md` applies).

Every operation that writes entries, or reads entries or shifts to decide, takes the company lock first: entry save, bulk fill, roster create with `copy_previous`, submit, lock, revision, correction, a version edit that touches a shift, and a version cancel. A version edit or cancel takes the company lock of the pattern and no chain lock. The company lock already excludes every entry writer, because each of them takes it first, so no chain is relevant to the edit and no wait cycle is possible. A roster create without entries takes only the chain lock of its location and period.

## UX delta: work mode, Siklus, roster without a shift list (migration `00024`)

One file, `00024_schedule_work_mode_cycles.sql`. It changes the tables of `00022` and adds three tables and one list kind. It seeds no row. Its Down part reverses each step (a Down that finds rows in the new columns or tables is refused with a clear message, as the Down of `00009` keeps used rows). Rules: [README](README.md) BR46–BR53.

```mermaid
erDiagram
  schedule_roster_entries }o--o| reference_list_items : "wfa_area_id (kind wfa_area)"
  schedule_cycles ||--o{ schedule_cycle_members : "has"
  schedule_cycle_members ||--o{ schedule_cycle_cells : "plans"
  schedule_cycle_cells }o--o| reference_list_items : "wfa_area_id (kind wfa_area)"
  locations ||--o{ schedule_cycles : "per location"
  employees ||--o{ schedule_cycle_members : "member"
```

| Change | Detail | BR |
|---|---|---|
| Enum `schedule_work_mode` | New enum `WFO`, `WFA`. Same members as the spec enum `ScheduleWorkMode` (parity) | BR46 |
| `schedule_pattern_versions` new columns | `cycle_weeks SMALLINT NOT NULL DEFAULT 1` (CHECK 1 to 4) and `cycle_anchor DATE NULL`. CHECK `(cycle_weeks = 1) = (cycle_anchor IS NULL)` and the anchor is a Monday (`isodow` = 1). CHECK `pattern_type <> 'SHIFT' OR cycle_weeks = 1`. New unique key `(id, pattern_type, cycle_weeks)` as the composite FK target of the days. Each version keeps its own cycle and anchor, so a later version can change them without changing an older date. The reader picks the week as `((date - cycle_anchor) div 7) mod cycle_weeks + 1` (floor division), and reads the anchor of the version that applies on the date. The rotation never depends on the month. The form prefills a new version with the anchor of the previous version (the stored anchor is always explicit; the database has no default). The same rule is `scheduleCycleWeekOf` in `packages/shared/src/schedule/cycle-week.ts` | BR61 |
| `schedule_pattern_days` changed key | New columns `week_no SMALLINT NOT NULL DEFAULT 1` and `cycle_weeks SMALLINT NOT NULL DEFAULT 1` (a copy of the version value, held by the FK, so that the database checks `week_no <= cycle_weeks`). The primary key changes from `(version_id, weekday)` to `(version_id, week_no, weekday)`. The FK is now `(version_id, pattern_type, cycle_weeks)` → versions, `ON DELETE CASCADE ON UPDATE RESTRICT`: a change of `cycle_weeks` needs the days of the version removed first, and the service replaces the days in one transaction (delete the days, update the version, insert the days). CHECK `week_no BETWEEN 1 AND 4 AND week_no <= cycle_weeks`. A table CHECK cannot require seven rows per week, so the service and the shared form schema check it (AC139). The old rows keep `week_no` 1 and `cycle_weeks` 1 | BR61 |
| `schedule_pattern_days` periods (split shifts) | New column `period_no SMALLINT NOT NULL DEFAULT 1` (CHECK 1 to 3), and the key becomes `(version_id, week_no, weekday, period_no)`. A generated stored column `span INT4RANGE` holds the minutes that the period occupies (the hours of a FIXED period, the core hours of a FLEXIBLE period; null for a day off). `EXCLUDE USING gist (version_id =, week_no =, weekday =, span &&)` refuses two overlapping periods of one weekday. CHECK `NOT is_day_off OR period_no = 1`. A table constraint cannot require that the periods are 1 to k in time order, so the service and the shared form schema check it. Old rows are period 1 | BR62 |
| `schedule_roster_entries` periods | New column `period_no SMALLINT NOT NULL DEFAULT 1` (CHECK 1 to 3). The unique key is `(roster_id, employee_id, work_date, period_no)` (it replaces `(roster_id, employee_id, work_date)`). CHECK `NOT is_day_off OR period_no = 1`. The overlap of two periods needs the hours of the shifts, so it is a service rule (422 `PERIOD_OVERLAP`) and a finding, not a constraint. A work-mode entry of period k reads period k of the pattern day. Old rows are period 1 | BR62 |
| `schedule_cycle_cells` periods | New column `period_no SMALLINT NOT NULL DEFAULT 1` (CHECK 1 to 3), key `(cycle_id, employee_id, day_no, period_no)`, CHECK `NOT is_day_off OR period_no = 1` | BR62 |
| `schedule_roster_entries` new columns | `work_mode schedule_work_mode NULL`, `wfa_area_id TEXT NULL`, and a generated stored column `wfa_area_kind` that is `'wfa_area'` when the id is set and null otherwise. FK `(wfa_area_kind, wfa_area_id)` → `reference_list_items(kind, id)` (`ON DELETE RESTRICT ON UPDATE RESTRICT`: PostgreSQL refuses `ON UPDATE CASCADE` on a FK that holds a generated column, and an item id never changes; the unique key `(kind, id)` exists since `00003`), so an item of another list kind is refused (AB21) | BR46, BR49 |
| `schedule_roster_entries` CHECK | The old `day_off_check` (`is_day_off = (shift_id IS NULL)`) is dropped. New: exactly one of shift, day off, work mode: `(shift_id IS NOT NULL)::int + is_day_off::int + (work_mode IS NOT NULL)::int = 1`; and `wfa_area_id IS NULL OR work_mode = 'WFA'` | BR46, BR49 |
| `schedule_rosters.pattern_version_id`, `.pattern_type`, and `schedule_roster_entries.pattern_version_id` | `DROP NOT NULL`. The composite FKs stay (a null part skips them, MATCH SIMPLE). New CHECK on the roster: `pattern_version_id IS NULL OR pattern_type = 'SHIFT'`, and `(pattern_version_id IS NULL) = (pattern_type IS NULL)`. A shift entry needs a roster with a version: CHECK on the entry `shift_id IS NULL OR pattern_version_id IS NOT NULL` | BR50 |
| Enum `schedule_rule_code` | The type is rebuilt with twelve members in one `CREATE TYPE` (the old type is renamed, the column `schedule_roster_warn_reasons.rule_code` is converted, the old type is dropped), not extended with `ALTER TYPE ... ADD VALUE`: the parity check reads only `CREATE TYPE`, and a new value of an extended type cannot be used in the same transaction. The new members are `MODE_WITHOUT_HOURS`, `MODE_ON_DAY_OFF`, `MODE_ARRANGEMENT_MISMATCH`, `EMPTY_WORK_MODE`. The Down part rebuilds the eight-member type with `format()`, so the last literal `CREATE TYPE` of the file stays the Up one. The CHECK of `schedule_roster_warn_reasons.rule_code` is replaced to allow the three WARN codes (not `MODE_WITHOUT_HOURS`, which is BLOCK and has no reason). The spec enum `ScheduleRuleCode` gets the same four members | BR51 |
| Reference list kind | `INSERT INTO reference_list_kinds ('wfa_area') ON CONFLICT DO NOTHING`. Items are deployment data in Data Master (tab "Area WFA", submenu Penempatan). No item is seeded | BR49 |
| `schedule_cycles` | Siklus header: `id`, `location_id` (FK RESTRICT), `name`, `weeks` (CHECK 1 to 52; the Settings maximum is checked in the service), `anchor_date`, `active`, `row_version`, `created_at`, `updated_at`, actor columns without FK (as `00022`). Unique `(location_id, lower(name))` | BR52 |
| `schedule_cycle_members` | PK `(cycle_id, employee_id)`; FK to the cycle (ON DELETE CASCADE: the rows live and die with the cycle row, which is never deleted by the service) and to `employees` (RESTRICT) | BR52 |
| `schedule_cycle_cells` | PK `(cycle_id, employee_id, day_no)`; FK `(cycle_id, employee_id)` to the members (CASCADE); `day_no` CHECK ≥ 1 (the upper bound 7 × weeks is checked in the service); `shift_code TEXT NULL`, `is_day_off BOOLEAN NOT NULL DEFAULT false`, `work_mode`, `wfa_area_id` (same `(kind, id)` FK as an entry). CHECK exactly one of shift code, day off, work mode; CHECK area only with WFA. A day with no row means "Ikut Pola Kerja". A shift cell stores the **code** because shifts belong to a pattern version, and a Siklus outlives versions | BR52 |

Indexes: `schedule_cycles (location_id) WHERE active`; `schedule_cycle_members (employee_id)` (find the Siklus of an employee for the board); `schedule_roster_entries (work_date, work_mode) WHERE work_mode IS NOT NULL` is not added: a reader reads one employee and one date, which the unique key `(roster_id, employee_id, work_date)` and the existing employee-date index already serve.

Normal form: a Siklus is one fact per cell. The employee, the cycle, and the day number are the key; no value repeats. The area is an id, never a name copy. The planned hours of a work-mode entry are not copied: the reader reads the pattern of the date (BR46), as it reads times through `shift_id`.

Delete strategy (D11): a Siklus is deactivated, never deleted (AC129). A cell replace on save is `DELETE` of the cells of the cycle and a bulk `INSERT` in one transaction (the cells are template rows, not used records, so the delete strategy of used rows does not apply). Roster entries keep their rule: a DRAFT's entries are replaced as a set; no entry of another state is deleted.

Locks (D14): a Siklus save takes no advisory lock beyond the unique name key; it touches no entry. A generation (BR53) takes the same locks as a bulk fill: idempotency, the company entries lock, then chain locks in ascending order. The registry rows of `7_309_001` to `7_309_003` cover it; no new namespace.

Queries (all in `queries.sql`, `= ANY($1)` for batches): the cycle read with members and cells; the board read gains `work_mode` and `wfa_area_id` per entry and the area names; the generation reads the cells of the members for each date of the range, the board list, the calendar OFF dates (port), the attendance pairs (port), and the live roster chains of the periods, each as one batched read.

No schema change for the filter and the scoped save (BR60): the unique key `(location_id, period_start, revision_no)` and the one-roster-per-chain rule stay. A scoped save is `DELETE` of the entries of the scoped employees and a bulk `INSERT` in one transaction under the company lock and the chain lock, and it bumps `row_version`. **Employee version (BR60).** The version of an employee is computed, not stored. It is a SHA-256 (lowercase hex) over the full row set of that employee's entries in one roster, ordered by `work_date`. For each row the canonical text is the stored values of these columns, in this order, each as text with the separator `0x1F` and a NULL written as the single marker `0x00`: `work_date` (ISO date), `period_no` (BR62), `shift_id`, `is_day_off` (`t` or `f`), `work_mode`, `wfa_area_id`, `pattern_version_id`; rows are ordered by `work_date` and `period_no` and joined with `0x1E`; an employee with two periods on one date has two rows, so a change of period 2 alone changes the version (AC150). These are **every column that a save can change or that decides what the reader returns** in `schedule_roster_entries` after migration `00024`. The columns left out on purpose are `id`, `roster_id`, `employee_id` (the key of the set), and `created_at` and `updated_at` (a rewrite of the same value would otherwise raise a false conflict). The table has no note, hours, or flag column: the hours come from the shift (`shift_id`), which BR38 locks once it is used, and the flags are `is_day_off` and `work_mode`. An employee with no row has the SHA-256 of the empty string. A test over the sqlc row struct fails when a column exists that is neither in this list nor in the excluded list, so a later column (a note, for example) cannot be forgotten. The service recomputes the version after it has taken the locks and compares it with the version that the client sent (409 `STALE_SCOPE`); the entries of the other employees are never read for writing or deleted.

**Where a version is required.** A save of entries, a copy of a source period, and a bulk fill (value source or Siklus source) that carries `scope_employee_ids` or `employee_ids` also carries `scope_versions[]`. For the entries save and the copy, one version per scoped employee of the target roster. For a bulk fill, which can write many periods, one version for **every** `(period_start, employee_id)` pair in the scope that the fill reads, changes, or removes: each in-scope employee (selected employees, or the active Siklus members on the board, limited by the scope) in each period of the range that the fill writes (a DRAFT chain or a period with no roster; a skipped period has no pair). A pair is required even when the dry run counted no change for it, because the generation removes the entry of a date whose cycle cell is absent (BR53), and an entry that appears after the dry run must make the fill stale. The `dry_run` answer returns all these pairs with their versions (a period with no roster yet, or an employee with no row, has the empty-set version), and the real request sends them back. A pair that is missing from the request answers 422 `VALIDATION_ERROR`; a pair whose stored version differs answers 409 `STALE_SCOPE` with the pairs, and the whole request rolls back (as AC83).

Settings keys added (BR59): `schedule.pattern.default_break`, `schedule.work_mode.by_arrangement`, `schedule.cycle.max_weeks`; `schedule.conflict.rules` gains `MODE_ON_DAY_OFF`, `MODE_ARRANGEMENT_MISMATCH`, `EMPTY_WORK_MODE`. The rows for the Settings README delta are in the plan (task T57).

## CSV import of assignments (BR40–BR45)

No new schedule table. The import writes only `schedule_assignments`; the exclusion constraint on `(company_id, target_key, period)` is the database backstop of the overlap rule, as for the manual create (BR3). A row of the import and a manual row differ in no column.

The preview cache and the run record (state, progress, committed chunk offset, result, owner) belong to the shared platform (`platform/csvimport`) and its store choice (Redis with TTL, or a Postgres table, platform note N2). Schedule adds a table only if the platform design tells it to keep the result in Postgres (J10); the migration then goes with the contract task. Result retention is an open input from the platform.

Lock and order: an import chunk takes no advisory lock beyond the one that the manual create takes. If the manual create takes none (the exclusion constraint decides, D03), the chunk maps a violation `23P01` to a skipped row: the chunk runs one bulk statement first; on `23P01` it replays the chunk row by row, each in a savepoint, and lists the failed rows. The replay is the exception path, not a loop of queries in the normal path (D09).

## Settings keys

The import adds two keys: `schedule.import.max_rows` (first value 2000) and `schedule.import.max_file_bytes` (first value 1048576), registered in the Go catalog with the others (BR45).


Other keys are in [Settings delta: schedule](../settings/README.md#delta-schedule-parameters). A value is never in code (BR20).

## Seed

No migration seeds a row. The Settings catalog is registered in Go, and the first values come from the catalog defaults of the Settings delta (BR20).
