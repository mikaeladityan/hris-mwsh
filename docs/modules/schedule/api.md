# Schedule — API

Base `/api/app/schedule`. After the contract lock the source is `packages/contract/openapi/paths/schedule.yaml` and `apps/api/internal/modules/schedule/routes.go`. This file lists endpoints, permissions, and error cases; it copies no schema field. Error envelope: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Every item is `planned`.

The browser never calls these endpoints; the web server does, with the BFF credential (ADR 0033).

All routes chain Authenticate → RequireActive → RequirePerm → Validate (S01). Exceptions: the three lookups of this module chain Authenticate and RequireActive and need no key, except the employee lookup (`schedule:manage`). The self-service route is in module `me` (S01 exception of `modules/me`). A mutating route writes the activity log (S02). A row outside the company access list of the actor answers 404, and a list leaves it out (S05, BR21). The date of "today" and "has begun" uses the time zone of the location (Settings BR9 pattern).

## Endpoints

| Method | Path | Permission | Consumer (screen) | Notes | AC |
|---|---|---|---|---|---|
| GET | `/patterns` | `schedule:read` | Pola Kerja | Paged (`page`, `take` ≤ 100, default 25); `search`, `pattern_type`, `company_id`, `active`; `sortBy` enum (`name`, `created_at`), stable tie-break `id` | AC1, AC30 |
| POST | `/patterns` | `schedule:manage` | Tambah Pola | 201; creates the pattern and its first version in one transaction; `idempotency_key` | AC1–AC3 |
| GET | `/patterns/{id}` | `schedule:read` | Detail pola | Pattern, all versions with days or shifts | AC1, AC32 |
| PATCH | `/patterns/{id}` | `schedule:manage` | Detail pola, list row | `name`, `active`; type and company never change (BR1) | AC1 |
| POST | `/patterns/{id}/versions` | `schedule:manage` | Tambah Versi | 201; `idempotency_key`; `valid_from` has not begun; closes the open version (BR2) | AC32, AC33 |
| PATCH | `/patterns/{id}/versions/{version_id}` | `schedule:manage` | Tambah Versi form in edit mode | NEW (answer a). Edits an unbegun version in place: `row_version`, `valid_from`, days or shifts, substitute hours. A begun version answers 422 `VERSION_BEGUN`. A used shift answers 422 `SHIFT_IN_USE` (BR38). The previous version end moves with `valid_from`. Writes one activity line with the values before and after. A full replace, so no idempotency key (D12 `row_version` guards it) | AC74, AC33, AC79 |
| POST | `/patterns/{id}/versions/{version_id}/cancel` | `schedule:manage` | Detail pola | Body `reason`; a begun version answers 422; the previous version is open-ended again | AC54, AC55 |
| GET | `/assignments` | `schedule:read` | Penetapan Pola | Paged; `search`, `pattern_id`, `target_level`, `status` | AC4–AC7 |
| POST | `/assignments` | `schedule:manage` | Penetapan panel | 201; `idempotency_key`; closes the previous row of the same target (BR3) | AC4, AC5, AC34 |
| POST | `/assignments/{id}/end` | `schedule:manage` | End dialog | Body `valid_until` (date that has not begun) | AC56 |
| POST | `/assignments/{id}/cancel` | `schedule:manage` | Cancel dialog | Body `reason`; only a row that has not begun | AC56 |
| GET | `/assignments/import/template` | `schedule:manage` | Impor Penetapan, `Unduh Template` | NEW (BR41). CSV file: header row and one example row, UTF-8 BOM, CRLF. Written by the template writer of the platform; the header list comes from the contract | AC86 |
| POST | `/assignments/import/preview` | `schedule:manage` | Impor Penetapan, upload | NEW. `multipart/form-data` with one `file`; 201. Parse, validate, batched database checks, cache the result for the actor with a TTL. Writes nothing. 400 (file, header, separator), 413 (bytes or rows over the Settings limit). Needs a `BodyLimit` and a path in `uploadPaths` (S06, S19) | AC87–AC89, AC91–AC93 |
| GET | `/assignments/import/config` | `schedule:manage` | Impor Penetapan (columns and limits) | NEW (platform pattern, as the calendar import; it replaces the preview reload route, which the platform does not have). Answers the six columns, the target levels, and the Settings limits `max_rows` and `max_file_bytes` at the call | AC93, AC101 |
| POST | `/assignments/import/execute` | `schedule:manage` | Impor Penetapan `Jalankan Impor` | NEW. Body `{ import_id }` (no mode: the import only creates, BR40); 202 `{ import_id, state }`. River job unique by `import_id`, `InsertTx`. 400 when valid is 0 or the preview expired; 409 when a job for the id exists | AC94, AC95, AC97 |
| GET | `/assignments/import/status/{import_id}` | `schedule:manage` | Impor Penetapan (polling) | NEW. The platform `ImportRunStatus`: `{ import_id, state (queued, active, completed, failed), progress 0 to 100, total_rows, failed_code, result }`. Owner only, else 404; a `previewed` run answers 404. `result` is `ScheduleAssignmentImportResult` (`created`, `updated` always 0, `skipped`, `failed`, `closed`, and the issue list with row numbers) | AC94, AC96, AC99, AC102 |
| GET | `/lookups/start-date` | active account | Atur Jam Kerja, Tambah Perubahan | NEW (BR57, AC125). Optional `company_id` (absent: the company of the own primary placement); returns `earliest_valid_from`: the day after the latest local date among the active locations of the company (BR2), or null when no company applies. It also returns `own_location_id` and `own_location_name`: the location of the own primary placement (the account follows it, `platform/placement`), null when the account has no employee or no primary placement; the menu "Jadwal Mingguan" reads them to open the next week of the own location (BR55, AC156). No key (a lookup, the own data only); inside the access list | AC125, AC156 |
| GET | `/lookups/pattern-defaults` | `schedule:manage` | Atur Jam Kerja | NEW (BR57, BR59, AC125). Returns `default_break_minutes` and `default_break_paid` from the Settings key `schedule.pattern.default_break`. The form needs it because `GET /settings/parameters` needs `settings:read`, which a holder of `schedule:manage` may not have. Same chain as the other lookups, with the key `schedule:manage` | AC125 |
| GET | `/lookups/employees` | `schedule:manage` | Assignment panel target | `search` (name or number), `take` ≤ 50; fields `id`, `employee_number`, `name`, `company_id` only; inside the access list | AC6 |
| GET | `/rosters` | `schedule:read` | Daftar Jadwal Mingguan | Paged; `location_id`, `status`, `period_from`, `period_to`, `company_id`; a Store Head sees its own location only (BR24). The total (`take=1`) feeds the sidebar count (BR55, AC122) | AC16, AC30, AC43, AC122 |
| GET | `/rosters/board` | `schedule:read` | Jadwal Mingguan (grid) | NEW (BR54, AC118). `location_id`, `period_start`. Returns the current roster of that chain with its entries and findings, or, when the chain has no roster, a blank board: no `id`, the shifts of the SHIFT version that applies (none when BR50), the board employees, the calendar day entries, `employee_versions` (employee id → the version hash of that employee's entries, BR60), for each employee the Divisi (id and name for the filter), the `pattern_type` resolved on the first day of the period (A-U11), and the arrangement rule (`SCHEDULED`, `ALWAYS_WFO`, `ALWAYS_WFA`, or none, BR48), and the active Area WFA items. It writes nothing. A Store Head or team lead gets its own location only (BR24), else 404 | AC118 |
| POST | `/rosters` | `schedule:roster:manage` | Jadwal Mingguan, first `Simpan Konsep` | 201; `idempotency_key`; revision 1 of a location and period; `copy_previous` with an optional `source_period_start`; the response holds the new `row_version` and a `skipped` list when it copied. The pattern version is set when the location has a SHIFT assignment, else the roster has none (BR50) | AC16, AC43, AC111, AC118, AC119 |
| GET | `/rosters/{id}` | `schedule:read` | Jadwal Mingguan (grid) | Roster, shifts, entries (each with `work_mode` and `wfa_area_id`), employees of the board, calendar day entries per date, findings, revision list. Query `revision` selects a revision of the same chain | AC10, AC17–AC22 |
| PUT | `/rosters/{id}/entries` | `schedule:roster:manage` | Jadwal Mingguan `Simpan Konsep` | Replaces all entries of a DRAFT. Body: `idempotency_key`, `row_version`, `entries[]` (max 4000), each as in the locked contract (`shift_code` is required; null means a day off) plus two additive optional fields `work_mode` and `wfa_area_id`: a shift code with no mode is a shift; null code with no mode is a day off; null code with `work_mode` is a Tempat Kerja entry; a code together with a mode answers 422 (BR46, BR49). A retry with the same key and body returns the stored result (BR32). Optional scope (UX2-Q3, BR60): `scope_employee_ids[]` with `scope_versions[]` (one base version per scoped employee, read from `employee_versions` of the board read; the version is the SHA-256 over every stored value of the employee's entries in the roster, defined in [data.md](data.md) → Employee version). The save replaces only the entries of those employees under the company and chain locks; an entry for another employee answers 422 `OUT_OF_SCOPE`; a scoped employee whose stored version differs answers 409 `STALE_SCOPE` (with the employee ids) and nothing is saved; the roster `row_version` is not compared but it bumps. Without a scope the save replaces all entries and checks `row_version`. The wire fields exist only after the contract task T56 of the plan has landed; no handler or screen task starts before that lock. 409 `STALE_VERSION`, 409 `DOUBLE_ASSIGNMENT`, 409 `IDEMPOTENCY_KEY_REUSED`, 422 `DUPLICATE_ENTRY`, 422 `NO_SHIFT_LIST` (BR50), 422 `ATTENDANCE_EXISTS` (BR34). A WARN finding never refuses the save (BR15) | AC17, AC18, AC46, AC62, AC64, AC69, AC73, AC103, AC111 |
| POST | `/rosters/bulk-fill` | `schedule:roster:manage` | Jadwal Mingguan `Isi Sekaligus`, `Isi dari Siklus` | NEW (answer b, BR36; UX delta BR53). Body: `idempotency_key`, `location_id`, `from_period_start`, `until_date`, `dry_run`, and **either** (`employee_ids[]`, `weekdays[]`, `value`: a shift code, a day off, a Tempat Kerja with an optional area, or follow pattern) **or** `cycle_id` (with an optional `scope_employee_ids[]` that limits the members, BR60). Every real request (not a dry run) carries `scope_versions[]`: one `{period_start, employee_id, version}` for **every** pair in the scope that the fill reads, changes, or removes (each in-scope employee in each written period, also a pair with no counted change, because the Siklus source removes entries where a cell is absent; a skipped period has no pair). With `dry_run` it returns the counts, all these pairs with their versions, and saves nothing (200). A missing pair answers 422 `VALIDATION_ERROR`; a stale pair answers 409 `STALE_SCOPE` with the pairs, and nothing is saved. Otherwise it creates or fills one DRAFT roster per period (201). At most N periods (Settings). 422 `EMPLOYEE_NOT_ON_BOARD` refuses the whole request (the employee-ids source only). The answer lists skipped cells and periods with a reason (`ATTENDANCE_EXISTS`, `SHIFT_NOT_IN_VERSION`, `CALENDAR_OFF`, `NOT_ON_BOARD`, `NOT_ACTIVE`, `PERIOD_NOT_DRAFT`) | AC75–AC77, AC115–AC117 |
| POST | `/rosters/{id}/copy-previous` | `schedule:roster:manage` | Jadwal Mingguan `Salin dari Minggu Lain` | Body `row_version`, optional `source_period_start` (default: the previous period; BR56), optional `scope_employee_ids[]` with `scope_versions[]` (replace only those rows; a stale version answers 409 `STALE_SCOPE` and copies nothing; without a scope `row_version` is checked, BR60); DRAFT only; copies every entry kind | AC57, AC119 |
| GET | `/cycles` | `schedule:read` | Daftar Siklus | NEW (BR52). Paged; `location_id`, `active`, `search`; a team lead sees its own location only | AC113 |
| POST | `/cycles` | `schedule:roster:manage` | Siklus (new) | NEW. 201; `idempotency_key`; body `location_id`, `name`, `weeks`, `anchor_date`, `members[]`, `cells[]` (max 12000, A-U8). 409 `CYCLE_NAME_TAKEN`; 422 `VALIDATION_ERROR` (day number, weeks over the Settings maximum, member of another company) | AC112, AC113 |
| GET | `/cycles/{id}` | `schedule:read` | Siklus (edit) | The header, the members, the cells, and `row_version` | AC112 |
| PUT | `/cycles/{id}` | `schedule:roster:manage` | Siklus `Simpan` | NEW. Replaces the header, members, and cells (D12 `row_version`; no idempotency key: a full replace). 409 `STALE_VERSION` | AC112 |
| PATCH | `/cycles/{id}` | `schedule:roster:manage` | Siklus list row | NEW. `active` only (BR52, AC129). There is no delete route | AC129 |
| GET | `/rosters/{id}/candidates` | `schedule:roster:manage` | Jadwal Mingguan `Tambah Karyawan` | `search`, `take` ≤ 50; fields `id`, `employee_number`, `name` | AC46 |
| POST | `/rosters/{id}/submit` | `schedule:roster:manage` | Submit dialog | Body `row_version`, `warn_reasons[]`; 422 on a BLOCK finding or a missing reason | AC18, AC19, AC24 |
| POST | `/rosters/{id}/return` | `schedule:roster:approve` | Return dialog | Body `reason`; SUBMITTED → DRAFT | AC23 |
| POST | `/rosters/{id}/approve` | `schedule:roster:approve` | `Setujui` | SUBMITTED → APPROVED | AC23, AC27 |
| POST | `/rosters/{id}/lock` | `schedule:roster:lock` | `Kunci Jadwal` | APPROVED → LOCKED; notifies the employees (BR23) | AC24, AC41 |
| POST | `/rosters/{id}/revisions` | `schedule:roster:lock` | `Buat Revisi` | 201; `idempotency_key`; copies the LOCKED head into a DRAFT revision | AC25 |
| POST | `/rosters/{id}/corrections` | `schedule:roster:lock` | `Ubah Satu Hari` | 201; `idempotency_key`; creates a LOCKED revision of kind CORRECTION (BR18). CHANGED (UX-Q6): the date may be one that has not begun; the window is N days back through the last day of the period; the value is a shift code, a day off, a Tempat Kerja with an optional area, or follow pattern | AC35–AC38, AC42, AC120 |
| GET | `/api/app/me/schedule` (module `me`) | none (own rows) | Jadwal Saya | Optional `from` (date, default today, at most 60 days away); returns 14 days; each day holds `planned` (the first occurrence) and `occurrences` (one for each work period, BR62). Always the own employee; no id parameter | AC39, AC40 |

The five import routes (template, config, preview, execute, status) sit under `/assignments/import/`. The literal segment `import` and the `{id}` of `/assignments/{id}/end` do not collide on the `net/http` router (a literal wins over a wildcard); the route test covers it. Every import route chains Authenticate → RequireActive → RequirePerm (`schedule:manage`) → Validate (S01). Execute writes the activity log (S02, BR45). The import writes two kinds of lines, and both carry the `import_id`: the line `Mulai impor penetapan` at execute (the route, in the same transaction as the job insert, S02), and the line `Impor penetapan pola` with the result counts at the end of the job (AC100). The job also writes one line for each assignment that it writes or closes, under the uploader.

There is no delete route for a pattern version. There is no edit or delete route for a begun pattern version (the PATCH above refuses it, BR2), a live assignment row, a roster entry of a LOCKED roster, or a revision (BR2, BR16, AC26, AC33).

The employee shell, the profile route move (BR30), and the web app manifest (BR29) are web-only. They add no endpoint. The only auth delta is the additive nullable `employee_id` on `GET /api/auth/me` (BR26).

External reader: `platform/plannedwork` is called in process by `me` (the route above) and later by `attendance`. It has no HTTP endpoint of its own.

## Permission keys

| Key | Level | Depends on | Description (Indonesian, for `permissions.yaml`) | Status |
|---|---|---|---|---|
| `schedule:read` | view | – | "Lihat pola kerja, penetapan pola, jadwal mingguan, dan siklus" (CHANGED, BR58) | built; text changes in the UX contract task |
| `schedule:manage` | manage | `schedule:read` | "Kelola pola kerja dan penetapan pola" | built |
| `schedule:roster:manage` | manage | `schedule:read` | "Susun, ubah, dan ajukan jadwal mingguan lokasi sendiri, serta kelola siklus" (CHANGED) | built; text changes |
| `schedule:roster:approve` | full | `schedule:read` | "Setujui atau kembalikan jadwal mingguan" (CHANGED) | built; text changes |
| `schedule:roster:lock` | full | `schedule:read` | "Kunci jadwal mingguan, buat revisi, dan ubah satu hari pada jadwal terkunci" (CHANGED) | built; text changes |

Group `schedule`. The self-service route and the three lookups need no key.

## Error cases

| Status | Code | Case |
|---|---|---|
| 404 | `NOT_FOUND` | Row outside the company access list, another location for `roster:manage`, an account with no employee (BR21, BR24) |
| 403 | `FORBIDDEN` | Missing key (for example `roster:manage` calling `lock`) |
| 409 | `PATTERN_NAME_TAKEN` | Same name (any letter case) in one company |
| 409 | `ASSIGNMENT_OVERLAP` | Overlap on one target (BR3) |
| 409 | `ROSTER_EXISTS` | A roster of that location and period start exists, or an open DRAFT, SUBMITTED, or APPROVED revision exists (BR11, BR33) |
| 422 | `VERSION_BEGUN` | An edit or cancel of a version that has begun (BR2) |
| 422 | `SHIFT_IN_USE` | A change or removal of a used shift (BR38) |
| 422 | `EMPLOYEE_NOT_ON_BOARD` | A bulk fill holds an employee outside the board list (BR36) |
| 422 | `RANGE_TOO_LONG` | A bulk fill range is above the Settings limit of periods (BR36) |
| 409 | `REVISION_OPEN` | A correction while the chain has an open revision (BR33) |
| 422 | `ATTENDANCE_EXISTS` | A save, a lock, or a correction changes an entry on a date that has attendance. The body lists the cells (BR34) |
| 409 | `STALE_VERSION` | `row_version` differs (D12) |
| 422 | `DUPLICATE_ENTRY` | A save body holds two entries for one employee and date (BR12) |
| 409 | `INVALID_STATE` | A transition from the wrong state (BR13) |
| 409 | `DOUBLE_ASSIGNMENT` | The employee already has an entry on that date in another roster (BR12) |
| 409 | `IDEMPOTENCY_KEY_REUSED` | Same key, other payload (S11) |
| 422 | `START_BEGUN` | A version or assignment starts on a begun date (BR2, BR3) |
| 422 | `VALIDATION_ERROR` | Field rules: type fields, times, shift flags, 7 days, `substitute_*` both or none |
| 422 | `BLOCK_FINDINGS` | Submit with a BLOCK finding (BR15); `details` lists them |
| 422 | `WARN_REASON_REQUIRED` | A fired WARN rule has no reason (BR15) |
| 422 | `CORRECTION_WINDOW` | A correction older than N days, for a date that has not begun, or without a reason (BR18) |
| 422 | `EMPLOYEE_COMPANY` | The employee is not in the company of the location (BR12) |
| 409 | `STALE_SCOPE` | A scoped entries save, a scoped copy, or a bulk fill whose employee version (or `(period, employee)` version) differs from the stored one; `details` lists the employees or pairs; nothing is saved (BR60, AC135) |
| 422 | `OUT_OF_SCOPE` | A scoped save, copy, or bulk fill holds an entry for an employee outside `scope_employee_ids` (BR60, AC134) |
| 422 | `PERIOD_OVERLAP` | A save, a copy, a bulk fill, or a Siklus generation puts two periods of one employee and date that overlap (BR62, AC148) |
| 422 | `NO_SHIFT_LIST` | A shift entry for a roster that has no SHIFT version (BR50) |
| 409 | `CYCLE_NAME_TAKEN` | A Siklus with the same name (any letter case) at the location (BR52) |
| 422 | `CYCLE_INACTIVE` | A generation from an inactive Siklus (BR52, AC129) |
| 422 | `VALIDATION_ERROR` | (also) a work-mode combination that breaks BR46 or BR49; a Siklus day number or weeks outside the limits (BR52) |

The `CORRECTION_WINDOW` case (BR18) now means: older than N days, or outside the period of the roster, or no reason. A date that has not begun is no longer a cause.

## CSV import of assignments (BR40–BR45)

Shared platform that this feature uses. It is on `staging` (PR #95); the names below are the real code (A16 closed). Its design is `docs/modules/import-platform/api.md`. The module writes no second parser and no second upload component.

| Part | Where | Used for |
|---|---|---|
| CSV reader (`ReadUpload`: limits for bytes and rows, BOM, comma or semicolon, header check, formula-character check, row issue list) | Go `apps/api/internal/platform/csvimport` | Preview step: the module passes the `Spec` (header list, required headers) and the limits it reads from Settings |
| Template writer (`ServeTemplate`: BOM, CRLF, header row, a `#` marker row, and a `#` example row) | Go `platform/csvimport` | `GET /assignments/import/template` |
| Run store and chunk helper (`Store.Create`, `Enqueue`, `Start`, `AdvanceTx`, `Complete`, `Fail`, `ToStatus`, `RunChunks`, `HandleWorkError`; table `import_runs`, migration `00029`) | Go `apps/api/internal/platform/importrun` | Preview run record, execute, job, status. The module writes only its River job (plan task T46); the platform has no generic job runner |
| Shared schemas `ImportRowIssue`, `ImportRunState`, `ImportPreview`, `ImportEnqueued`, `ImportRunResult`, `ImportRunStatus` | `packages/contract/openapi/components/import.yaml` | The paths of the import; the module adds `ScheduleAssignmentImportPreview` and `ScheduleAssignmentImportResult` |
| `ImportWizard` (the steps, with `import-steps.tsx`, `import-run-alerts.tsx`, `csv-rules-alert.tsx`, `import-load-failed-alert.tsx`), `CsvUploadPanel`, `TemplateDownloadButton`, `ImportProgress`, `ImportRowErrors` (20 rows a page) | Web `apps/web/src/components/import/` | The screen of [ui.md](ui.md) |
| `import-status-poll.ts` | Web `apps/web/src/lib/` | Polling that stops on a terminal state and on 401, 403, 429 |

Module side (not in the platform): the header list `COMPANY_CODE`, `PATTERN_NAME`, `TARGET_LEVEL`, `TARGET`, `VALID_FROM`, `VALID_UNTIL` (one list in the spec; the template and the validation use it), the row loader, and the rule function that the manual create shares (BR40).

Row loader (preview and execute share it): one batched read of the companies of the access list by code, the patterns by `(company, lower(name))`, and the targets by key (locations by `(company, code)`, employee types by reference list code, employees by number; divisions and positions by Q-I1), then one batched read of the live assignments of the target keys for the overlap check (D09). Execute re-runs the rule function per chunk inside the chunk transaction (BR43).

Error codes of the import (platform codes): 400 `IMPORT_FILE_INVALID` (not CSV, no header, unreadable separator) and `IMPORT_HEADER_INVALID` (missing required header), 400 `IMPORT_PREVIEW_EXPIRED` and `IMPORT_NO_VALID_ROWS` (execute), 404 `NOT_FOUND` (foreign, unknown, or `previewed` `import_id`, another module or type), 409 (a second execute of the same run), 413 `IMPORT_FILE_TOO_LARGE` and `IMPORT_ROW_LIMIT` (limits of BR45). Row issue codes: the enum `ScheduleAssignmentImportIssueCode` and the platform code `FORMULA_CHARACTER`. Row messages are fixed Indonesian text; a raw database error never reaches the client (E04).

The division and position `TARGET` is the name (Q-I1 option 1, user answer 2026-12-23): a name that matches more than one row in the company is the row issue `TARGET_AMBIGUOUS`. The run is `Scope{Module: "schedule", ImportType: "assignments", OwnerAccountID: <actor account id>}`. The contract adds no migration: the run table `import_runs` belongs to the platform.

## Idempotency (S11)

The import execute needs no `idempotency_key`: the River job is unique by `import_id`, and a second execute answers 409 (BR43). The job resumes from a committed chunk offset, so a retry never writes a row twice.

`POST` of a pattern, a version, an assignment, a roster, a bulk fill (not a dry run), a revision, and a correction, and `PUT /rosters/{id}/entries`, take `idempotency_key`. The stored result of a `PUT` is the new `row_version` and the findings, so a retry after a lost answer never answers `STALE_VERSION` (BR32). The table `schedule_requests` holds (actor, key, `request_hash`, result id). Same key and same hash replays the result. Same key and another hash answers 409 `IDEMPOTENCY_KEY_REUSED`. The row is inserted in the transaction of the effect, after the advisory lock of the key ([data.md](data.md)). State transitions need no key: a repeat finds the wrong state and answers 409 `INVALID_STATE` (D12). A resend of `PUT .../entries` with the same key and the same body always replays the stored result (BR32). **Built behavior (AC64):** the replay writes nothing and answers the *current* `row_version` and findings of the roster, not a copy of the first answer. After another save, a replay therefore shows the newer `row_version` (AC135 retry case). `STALE_VERSION` is only for a new key or a changed body whose `row_version` is old: the page then reloads.

## Contract changes

| Item | Change | Breaking (H06) | Status |
|---|---|---|---|
| `paths/schedule.yaml`, `components/schedule.yaml` | New files with the paths above and their schemas, enums, and the planned-work answer | no | planned |
| `permissions.yaml` | Five keys above | no | planned |
| `paths/me.yaml` | New `GET /api/app/me/schedule` (`x-permission: "-"`). The route code lives in `modules/me`. Parallel pipelines `image-webp` and `announcement` touch `me`: the plan orders this task after them | no | planned |
| `components/auth.yaml` (`ResponseAuthMe.account`) | New optional nullable `employee_id`; additive. The web guard reads it (BR26). A client that parses strictly ignores a new key only when it allows extra keys; the parity test and the web gate check this (L034) | no (additive) | planned |
| `paths/schedule.yaml`, `components/schedule.yaml` (import) | Five paths under `/assignments/import/` (template, config, preview, execute, status), the header list `ScheduleAssignmentImportHeader`, the issue codes `ScheduleAssignmentImportIssueCode`, the config, the preview request, the execute request, `ScheduleAssignmentImportPreview`, and `ScheduleAssignmentImportResult`. The state, the enqueue answer, and the status are the platform schemas (`components/import.yaml`). The permission is `schedule:manage` (Q-I3 option 1): no `permissions.yaml` change; no migration | no (additive) | locked (T43) |
| UX delta (contract task T56 of the plan, **the first task of the delta**: handler tasks T57–T64 and screen tasks T65–T73 depend on it; additive, H06) | `ScheduleEntryInput` and `ScheduleEntry` gain optional `work_mode` and `wfa_area_id`; the new enum `ScheduleWorkMode` (WFO, WFA); `ScheduleRuleCode` gains four members; the plan reason enum (`components/schedule.yaml:39`) gains `NO_HOURS_FOR_MODE`; the planned-work answer gains `work_mode`, `work_mode_source` (`ROSTER_ENTRY`, `ARRANGEMENT`, `NONE`), `wfa_area` (id and name), `arrangement_item_id`; the roster read gains `wfa` area names and the arrangement rule per board employee; `RequestScheduleBulkFill` gains `cycle_id` (exclusive with the value source); the copy requests gain `source_period_start`; the entries save, the copy, and the bulk fill gain `scope_employee_ids[]` and `scope_versions[]` (BR60; the bulk fill `dry_run` answer returns the version pairs), the board read gains `employee_versions`, and the errors `OUT_OF_SCOPE` and `STALE_SCOPE` are added; the board employee gains `division` and `pattern_type`; new paths `GET /rosters/board`, `GET /lookups/start-date`, `GET /lookups/pattern-defaults`, the five `/cycles` paths; `permissions.yaml` descriptions change (the keys do not); split shifts (BR62): `period_no` (1 to 3, absent means 1) on `ScheduleDay`, `ScheduleEntryInput`, `ScheduleEntry`, `ScheduleCellValue`, and `ScheduleCycleCell`; `days` holds up to 84 rows (up to 3 periods for each weekday of each week); the planned-work answer gains `occurrence_no`, and `ResponseMeScheduleDay` gains `occurrences` (up to 3, `planned` is the first); the error `PERIOD_OVERLAP`; pattern cycle (BR61): `ScheduleDay` gains optional `week_no` (1 to 4); the pattern create, the version create, the version edit, and `ScheduleVersion` gain optional `cycle_weeks` (1 to 4, default 1) and `cycle_anchor` (a Monday, or null); `days` holds up to 28 rows (`7 × cycle_weeks`); the planned-work answer gains optional `cycle_week`; the Go `ResponseMeSchedule` day gains the work place fields. All additive | no (additive) | planned |
| Planned-work answer | Fields: `status`, `reason`, `work_date`, `time_zone`, `local_start`, `local_end`, `starts_at`, `ends_at` (UTC), `planned_minutes`, `break_minutes`, `break_paid`, `holiday_work`, `pattern_type`, `start_window_earliest`, `start_window_latest`, `required_minutes` (the last three for FLEXIBLE only; change request S4), `cycle_week` (BR61), `occurrence_no` (BR62), ids (`assignment_id`, `pattern_version_id`, `roster_entry_id`, `roster_id`, `revision_no`, `calendar_entry_ids`, `settings_version_ids`; UX delta: `work_mode`, `work_mode_source`, `wfa_area`, `arrangement_item_id`, BR47). The enums `status` and `reason` follow BR6 | – | planned |
