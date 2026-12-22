# Calendar — API

Base path: `/api/app/calendar`. The browser never calls it; the BFF does (ADR 0033).
Every item is `planned`. The wire contract is the OpenAPI spec in `packages/contract/openapi/` (ADR 0032). This file is the design input for the contract lock. Rules: [README](README.md). Fields: [data.md](data.md). Screens: [ui.md](ui.md).

## Conventions

- Every route chains Authenticate → RequireActive → RequirePerm → Validate (S01). A mutating route also writes the activity log (S02).
- Success: `httpx.WriteSuccess`. Error: `*httpx.AppError` with the codes of the table at the end.
- A company out of the account scope answers 404, not 403 (ADR 0035, S05).
- A list takes `page` (default 1) and `take` (default 25, max 500, ADR 0026). A list answers `data` with `items`, `total`, `page`, `take`, and `query`, the same as the other modules (D10). The contract lock follows this shape.
- Time: dates are `YYYY-MM-DD` and times are `HH:MM`, both local to the calendar business time zone. Instants are RFC 3339 UTC.
- Reading a calendar never calls the holiday source. Only the River worker calls it (BR24).
- A day type is an item of the list `day_type`. The request carries its `id`.

## Endpoints

| # | Method and path | Permission | Success | Errors | AC |
|---|---|---|---|---|---|
| 1 | `GET /calendars` | `calendar:read` | 200 list | 401, 403 | AC1 |
| 2 | `POST /calendars` | `calendar:manage` | 201 | 401, 403, 404, 409 `NAME_TAKEN`, 409 `DEFAULT_EXISTS`, 422 | AC1, AC50 |
| 3 | `GET /calendars/{id}` | `calendar:read` | 200 | 401, 403, 404 | AC1, AC8 |
| 4 | `PATCH /calendars/{id}` | `calendar:manage` | 200 | 401, 403, 404, 409 `NAME_TAKEN`, 409 `DEFAULT_EXISTS`, 409 `CALENDAR_IN_USE`, 422 | AC2, AC50 |
| 5 | `GET /calendars/{id}/entries?from&to&include_cancelled` | `calendar:read` | 200 | 401, 403, 404, 422 | AC4, AC16 |
| 6 | `GET /calendars/{id}/assignments` | `calendar:read` | 200 | 401, 403, 404 | AC19 |
| 7 | `POST /location-assignments` | `calendar:manage` | 201 | 401, 403, 404, 409 `ASSIGNMENT_OVERLAP`, 422 | AC19, AC20, AC21 |
| 8 | `GET /changes?scope&page&take` | `calendar:read` | 200 list with `counts` | 401, 403, 422 | AC28, AC37 |
| 9 | `POST /changes` | `calendar:manage` | 201 | 401, 403, 404, 409, 422, 429 | AC3, AC4, AC13, AC33, AC43 |
| 10 | `GET /changes/{id}` | `calendar:read` | 200 | 401, 403, 404 | AC4, AC37 |
| 11 | `POST /changes/{id}/approve` | `calendar:approve` | 200 | 401, 403, 404, 409 `CHANGE_EXPIRED`, 409 `CHANGE_SUPERSEDED`, 409 `STEP_NOT_CURRENT`, 409 `CONFLICT`, 422 | AC4, AC10, AC11, AC14, AC15, AC54, AC66 |
| 12 | `POST /changes/{id}/reject` | `calendar:approve` | 200 | 401, 403, 404, 409 `STEP_NOT_CURRENT`, 422 | AC12 |
| 13 | `POST /changes/{id}/cancel` | `calendar:manage` | 200 | 401, 403, 404, 409 `NOT_PENDING`, 409 `NOT_CANCELLABLE` | AC3, AC60 |
| 14 | `GET /source/status` | `calendar:read` | 200 | 401, 403 | AC45, AC52 |
| 15 | `GET /source/runs` | `calendar:read` | 200 (last 20, no paging) | 401, 403 | AC40, AC51 |
| 16 | `POST /source/runs` | `calendar:manage` | 202 | 401, 403, 409 `SYNC_RUNNING`, 409 `SYNC_DISABLED`, 429 | AC45, AC51 |
| 17 | `GET /source/days?year` | `calendar:read` | 200 | 401, 403, 422 | AC34 |
| 18 | `POST /source/csv` | `calendar:manage` | 201 | 401, 403, 409 `SYNC_RUNNING`, 413, 415, 422, 500 | AC49, AC64, AC84 |
| 19 | `GET /source/csv/template` | `calendar:manage` | 200 `text/csv` | 401, 403 | AC84 |
| 20 | `GET /entry-import/config` | `calendar:manage` | 200 | 401, 403 | AC77, AC83 |
| 21 | `GET /entry-import/template` | `calendar:manage` | 200 `text/csv` | 401, 403 | AC83 |
| 22 | `POST /entry-import/preview` | `calendar:manage` | 201 | 400, 401, 403, 413, 415, 429 | AC70–AC77 |
| 23 | `GET /entry-import/preview/{import_id}?state&page&take` | `calendar:manage` | 200 list | 401, 403, 404, 422 | AC70–AC76, AC80 |
| 24 | `POST /entry-import/execute` | `calendar:manage` | 201 | 400, 401, 403, 404, 409, 422, 429 | AC69, AC76, AC78, AC79, AC80, AC81, AC85 |

Endpoints 19 to 24 are the delta 2026-12-23 (additive, H06). Endpoint 18 does not change. The entry import has no status endpoint, because it runs in the request (BR49; Q-IMP1). If Q-IMP1 moves to a job, `GET /entry-import/status/{import_id}` and the 202 answer of the execute are added.

Reference data for the forms comes from the existing lookups, which need no key: `/api/app/settings/lookups/companies`, `/locations`, and `/reference-lists/day_type` and `/employee_type`.

## Request and response shapes

### 1. `GET /calendars`

Query: `search`, `company_id`, `active`, `page`, `take`. Row: `id`, `company` (`id`, `name`), `name`, `is_default`, `follows_source`, `active`, `location_count`.

### 2. `POST /calendars`

Body: `company_id`, `name` (1 to 100), `is_default`, `follows_source`. Answer: the calendar. The service takes the calendar lock only when `is_default` is true, to unset nothing: a second default answers 409 `DEFAULT_EXISTS` (database: partial unique index).

### 3. `GET /calendars/{id}`

Answer: the calendar fields of endpoint 1, `last_sync_at`, and `approval_flow`: `workflow_version_id`, `steps[]` (`step_order`, `approver_permission`, `escalation_permission`, `time_limit_hours`), `warnings[]` (`NO_ACTIVE_HOLDER` with the `step_order`). The flow comes from `platform/approval` (ADR 0038).

### 4. `PATCH /calendars/{id}`

Body: any of `name`, `is_default`, `follows_source`, `active`. `company_id` cannot change. Deactivating a calendar that is default or linked to a location answers 409 `CALENDAR_IN_USE` (BR19). The check runs under the calendar lock.

### 5. `GET /calendars/{id}/entries`

Query: `from`, `to` (required, a range of at most 366 days), `include_cancelled` (default false). Row: `id`, `entry_date`, `effect` (`OFF`, `WORK`, `HALF`), `work_from`, `work_until`, `day_type` (`id`, `code`, `name`), `name`, `employee_types[]` (empty means all), `status` (`LIVE`, `CANCELLED`), `origin` (`SOURCE`, `MANUAL`), `moved_from_entry_id`, `replaces_entry_id`, `created_by_change_id`, `cancelled_by_change_id`. The row has no source value, proposer, decider, or time: the request detail (endpoint 10) holds them, and the screen links to it (BR26).

### 6. `GET /calendars/{id}/assignments`

Row: `id`, `location` (`id`, `name`, `time_zone`), `start_date`, `end_date` (null means open), `status` (`ACTIVE`, `UPCOMING`, `CLOSED`).

### 7. `POST /location-assignments`

Body: `calendar_id`, `location_id`, `start_date`. The location and the calendar must have the same company (database: composite foreign keys). `start_date` must be after the most advanced local date of the company (BR20; a past date answers 422). A new assignment closes the open one of the location at `start_date` in the same transaction. The service takes `FOR SHARE` on the calendar row (BR19).

### 8. `GET /changes`

Query: `scope` (`waiting_me`, `mine`, `decided`), `page`, `take` (default 25). Row: `id`, `calendar` (`id`, `name`), `maker` (`id`, `name`) or null, `origin` (`MANUAL`, `SYNC`), `submitted_at`, `item_count`, `current_step`, `status`. Meta adds `counts` (`waiting_me`, `mine`, `decided`). `waiting_me` lists the pending requests whose current step key the account holds, inside the company scope, excluding its own requests (BR11).

### 9. `POST /changes`

Body: `calendar_id`, `reason` (1 to 500), `idempotency_key` (uuid), `items[]` (1 to 100). Item: `action` (`ADD`, `MOVE`, `REMOVE`, `CHANGE`), `entry_id` (not for `ADD`), `entry_date` (`ADD`, `MOVE`), `effect`, `day_type_id`, `name` (1 to 100), `work_from`, `work_until`, `employee_type_ids[]`. Required and forbidden fields per action (BR38). "R" is required, "F" is forbidden (422), "O" is optional:

| Field | ADD | CHANGE | MOVE | REMOVE |
|---|---|---|---|---|
| `entry_id` | F | R | R | R |
| `entry_date` | R (the date) | F | R (the new date) | F |
| `effect` | R | O | F | F |
| `work_from`, `work_until` | by BR28 | only with `effect` | F | F |
| `day_type_id` | R | O | F | F |
| `name` | R | O | F | F |
| `employee_type_ids` | O (empty = all) | O (given = replace the set) | F | F |

A CHANGE needs at least one of `effect`, `day_type_id`, `name`, `employee_type_ids`. An omitted optional field of a CHANGE keeps the value of the entry. A MOVE keeps every attribute of the entry except the date, including the source values. The origin of the entries that result is in BR35.

Rules:

1. The service validates every item against BR8, BR22, BR28, and BR38 on the current state. It checks the full set again at approval (AC14).
2. The same `idempotency_key` with the same body answers 201 with the first change. The same key with another body answers 409 `IDEMPOTENCY_KEY_REUSED` (`request_hash`, S11).
3. The service resolves the effective workflow version, freezes it on the request, and copies the steps (`calendar_change_steps`). A flow with no step answers 422 `NO_APPROVAL_FLOW`.
4. In one transaction: request, items, steps, activity log, and the `InsertTx` of the notification job (J02).

### 10. `GET /changes/{id}`

Answer: the fields of a row of endpoint 8, `reason`, `proposer` (`id`, `name`; null for `SYNC`), `decider` (`id`, `name`) and `decided_at` for a decided request, `source_run` (`id`, `finished_at`) for `SYNC`, `items[]` (the item fields plus `result` and, for an item on an entry, the current `entry` with its `source` (`date`, `name`, `day_kind`) and `origin`), `steps[]` (`step_order`, `approver_permission`, `status`, `due_at`, `decided_by`, `decided_at`, `reason`), `can_decide` (true for the holder of the current step who is not the maker).

### 11. `POST /changes/{id}/approve`

Body: none. The service reads the step list of the request (it never changes) and knows if the current step is the last one. Lock order, the same as the expiry job (BR39): at the last step, first the calendar lock, then the request row, then the step rows; at an earlier step, the request row and the step rows only. One conditional `UPDATE` decides the current step (D12): it succeeds only when the step is `WAITING`, the request is `PENDING`, the account holds the step key (or the escalation key after `due_at`), and the account is not the maker. At the last step, after it holds both locks, the service checks every date that an item touches (BR39). If one date has begun, it applies nothing, sets the request and the open steps `EXPIRED`, commits that, and answers 409 `CHANGE_EXPIRED`. Otherwise it applies all items and checks BR8 and BR10 again. A failed check rolls back the whole decision and answers 409 `CONFLICT` with the item numbers. The final `UPDATE` of the request runs `WHERE status = 'PENDING'`; 0 rows means the request was expired, superseded, or cancelled, and the whole transaction rolls back with 409 `CHANGE_EXPIRED`, `CHANGE_SUPERSEDED`, or `NOT_PENDING` (BR34, BR39). A SYNC request has no maker, so any holder of the step key may decide (BR36).

### 12. `POST /changes/{id}/reject`

Body: `reason` (0 to 500). The decision of any step rejects the request. The calendar lock is not taken.

### 13. `POST /changes/{id}/cancel`

Body: none. Only the maker, only while `PENDING`. A conditional `UPDATE` sets `CANCELLED` and its open steps `SKIPPED`. A request with the origin `SYNC` has no maker and answers 409 `NOT_CANCELLABLE` (BR36).

### 14. `GET /source/status`

Answer: `enabled` (the Settings parameter `calendar.sync.enabled`), `configured` (the source host is set), `source_host` (the host name only), `last_success_at`, `last_failure` (`at`, `error_code`, `message`) or null, `next_run_at`.

### 15. `GET /source/runs`

Row: `id`, `kind` (`API`, `CSV`), `trigger` (`SCHEDULE`, `MANUAL`, `UPLOAD`), `status` (`QUEUED`, `RUNNING`, `SUCCEEDED`, `FAILED`, `SKIPPED`), `started_at`, `finished_at`, `rows_fetched`, `requests_created`, `skipped_overrides`, `skipped_past`, `error_code`.

### 16. `POST /source/runs`

Body: none. Header `Idempotency-Key` is not needed: the unique index of one active run is the guard. In one transaction the service inserts the run (`QUEUED`) and the River job `calendar_source_sync` with `InsertTx`. The answer is 202 with the run. The route is rate limited (S15). The service refuses with 409 `SYNC_DISABLED` when the kill switch is off. The handler makes no outbound call (BR24).

### 17. `GET /source/days`

Query: `year` (2000 to 2100). Row: `source_date`, `day_kind` (`NATIONAL_HOLIDAY`, `COLLECTIVE_LEAVE`), `name`, `run_finished_at`. The rows come from the latest `SUCCEEDED` run that covers the year.

### 18. `POST /source/csv`

Content type `text/csv`, up to 64 KiB. Columns: `date`, `kind` (`NATIONAL_HOLIDAY` or `COLLECTIVE_LEAVE`), `name`. The service runs the checks of BR30 on the whole file first. A bad file answers 422 with `errors[]` (`line`, `code`) and stores nothing (BR31). A good file runs in one transaction, the same as the worker path (flow F4): the run of kind `CSV` and its status SUCCEEDED, the source days, the covered years, the supersede of pending SYNC requests, and one new SYNC request per calendar that follows the source and has a difference (BR34, BR37). It applies no entry: only the approval does (flow F2). The answer is 201 with `run_id`, `status` (`SUCCEEDED`), `rows_fetched`, `requests_created`, `skipped_overrides`, and `skipped_past`. If the transaction fails, nothing is stored, not even the run row, and the answer is 500 `INTERNAL_ERROR`. A worker run that is `QUEUED` or `RUNNING` answers 409 `SYNC_RUNNING` before any write. The year coverage of a CSV is the set of years of its dates.

### 19. `GET /source/csv/template`

Answer: `text/csv`, UTF-8 BOM, CRLF. Header `DATE,KIND,NAME` and one example row `#2027-03-11,NATIONAL_HOLIDAY,Contoh Libur Nasional` (the reader skips the row). `Content-Disposition` names the file `template-sumber-hari-libur.csv`. No activity log line. The header list is one list in the API and the web keeps no copy (BR50, BR51). The reader of endpoint 18 matches headers without case, so a file with `date,kind,name` is still valid.

### 20. `GET /entry-import/config`

Answer: `template_version` (1), `columns[]` (`name`, `required`, `description` code for the screen), `max_rows`, `max_items`, `max_file_kib` (the Settings values of BR45 at the call), `list_separator` (`|`). The screen shows the limits and the columns from this answer.

Columns, in order. "R" is required.

| Column | R | Value |
|---|---|---|
| `COMPANY_CODE` | R | `companies.code` of a company in the access list (BR41) |
| `CALENDAR_NAME` | | Name of an active calendar of the company; case ignored |
| `LOCATION_CODE` | | `locations.code` of the company (BR41) |
| `DATE` | R | `YYYY-MM-DD` |
| `EFFECT` | R | `OFF`, `WORK`, or `HALF` |
| `DAY_TYPE_CODE` | R | `code` of an active item of the list `day_type` |
| `NAME` | R | 1 to 100 characters |
| `WORK_FROM`, `WORK_UNTIL` | | `HH:MM`, only for `HALF` (BR28) |
| `EMPLOYEE_TYPE_CODES` | | Codes of the list `employee_type`, separated by `\|`; empty means every type |

### 21. `GET /entry-import/template`

Answer: `text/csv`, UTF-8 BOM, CRLF, the header row of endpoint 20, and one example row whose first cell starts with `#`, for example `#MDL,Kalender Kantor,,2027-05-14,OFF,HOLIDAY_COMPANY,Hari Ulang Tahun Perusahaan,,,TETAP|KONTRAK`. File name `template-hari-kalender.csv`. No activity line.

### 22. `POST /entry-import/preview`

Multipart with one part `file`. The route has a body limit of `max_file_kib` plus the multipart overhead, and is rate limited (S06, S15). The service reads the file with the platform reader (P1): the size cap and the row cap come from Settings (BR45), the check of the header, and the formula check (BR53). It then validates every row (BR41, BR43) with the batched checks of flow F8. The parsed rows go to the preview cache with the actor id (BR47). The answer is 201:

- `import_id` (uuid), `expires_at`, `template_version`;
- counts: `row_count`, `valid_count`, `error_count`, `warning_count`;
- `groups[]` (one per target calendar): `calendar` (`id`, `name`), `company` (`id`, `code`), `item_count`, `flow` (`steps[]` with `step_order`, `approver_permission`, `time_limit_hours`; `warnings[]` `NO_ACTIVE_HOLDER`), `errors[]` (`ITEM_LIMIT`, `NO_APPROVAL_FLOW`);
- `rows` (the first page of endpoint 23).

A row with an error does not stop the preview. The 413 and the 400 stop it before any row check.

### 23. `GET /entry-import/preview/{import_id}`

Query: `state` (`all`, `error`, `warning`, `ready`; default `all`), `page`, `take` (default 50, max 500). Owner only: another account, or an expired id, answers 404 (BR47). Row: `row_number`, `company_code`, `calendar` (`id`, `name`) or null, `entry_date`, `effect`, `day_type` (`code`, `name`), `name`, `work_from`, `work_until`, `employee_types[]`, `issues[]` (`severity` `ERROR` or `WARNING`, `column`, `code`, `params`). The code is the enum `EntryImportIssueCode` (the table of `ui.md` → Import messages). The answer has the counts of endpoint 22.

### 24. `POST /entry-import/execute`

Body: `import_id`, `reason` (1 to 500). The service:

1. reads the preview of the actor (404 when missing, foreign, or expired);
2. refuses with 422 `IMPORT_HAS_ERRORS` when the preview has an error row or a group error (BR44);
3. in one `db.InTx`: takes the idempotency lock of each calendar key in ascending calendar id, returns the stored requests when every key exists with the same `request_hash` (BR48), validates every row again against the current state (BR47), resolves the effective workflow of each company, and creates each request with the submit function of endpoint 9, which takes its own calendar lock; the order is ascending calendar id (items, steps, idempotency row, activity log, notification job; BR42, BR46, BR52);
4. answers 201 with `import_id` and `requests[]` (`change_id`, `calendar`, `item_count`).

A row that fails the second check answers 409 `IMPORT_STALE` with `rows[]` (`row_number`, `code`) and stores nothing. A company with no workflow step answers 422 `NO_APPROVAL_FLOW` with the company code and stores nothing (AC78). The same `import_id` with another `reason` answers 409 `IDEMPOTENCY_KEY_REUSED` (the hash of the first request differs). Each request key is a UUID v5 of the `import_id` and the calendar id. The route is rate limited (S15). The handler makes no outbound call.

## Error codes

| HTTP | Code | When |
|---|---|---|
| 409 | `NAME_TAKEN` | The calendar name exists in the company. |
| 409 | `DEFAULT_EXISTS` | The company has a default calendar. |
| 409 | `CALENDAR_IN_USE` | The calendar is default or linked, so it cannot be deactivated. |
| 409 | `ASSIGNMENT_OVERLAP` | The location has an assignment in the period. |
| 409 | `CONFLICT` | The items conflict with the calendar at approval (BR8, BR10). |
| 409 | `CHANGE_EXPIRED` | The request passed its date or its time. |
| 409 | `STEP_NOT_CURRENT` | The step is not the current step. |
| 409 | `NOT_PENDING` | The request is not pending. |
| 409 | `CHANGE_SUPERSEDED` | A newer sync run replaced the request (BR34). |
| 409 | `NOT_CANCELLABLE` | A request with the origin SYNC has no maker, so nobody cancels it (BR36). |
| 409 | `SYNC_RUNNING` | A run is `QUEUED` or `RUNNING`. |
| 409 | `SYNC_DISABLED` | The kill switch is off. |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was used with another body. |
| 422 | `NO_APPROVAL_FLOW` | The effective workflow has no step. |
| 413, 415 | – | The CSV is too large or not `text/csv`. |
| 400 | `IMPORT_FILE_INVALID` | The file is not text CSV, or a line has the wrong number of cells (the platform code). |
| 400 | `IMPORT_HEADER_INVALID` | A required header is missing, duplicated, or unknown; the header name is in `details` (the platform code). |
| 400 | `IMPORT_NO_DATA` | The file has no data row, for example the template as downloaded (BR50). |
| 413 | `IMPORT_FILE_TOO_LARGE` | The file is over `calendar.import.max_file_kib` (BR45). |
| 413 | `IMPORT_ROW_LIMIT` | More data rows than `calendar.import.max_rows` (BR45). |
| 409 | `IMPORT_STALE` | A row no longer passes at the execute; `rows[]` names them (BR47). |
| 422 | `IMPORT_HAS_ERRORS` | The preview has an error row or a group error (BR44). |
| 429 | `RATE_LIMITED` | The route limit (S15). |

## Out of the API

- No endpoint deletes an entry or a request (D11). A removal is a request item.
- The reader for other modules is not an HTTP route: it is `platform/calendar` (ADR 0038). Its signature: `Resolve(ctx, db, locationID, employeeTypeID, date)` returns the effect, the times, and the day type of one local date. The range form returns a slice for a date range. An unknown location or a missing calendar returns "no calendar".
