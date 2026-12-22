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
| 18 | `POST /source/csv` (retired, see T65) | `calendar:manage` | 201 | 401, 403, 409 `SYNC_RUNNING`, 413, 415, 422, 500 | AC49, AC64 |
| 19 | `GET /import/source/template` | `calendar:manage` | 200 `text/csv` | 401, 403 | AC84 |
| 20 | `GET /import/entries/config` | `calendar:manage` | 200 | 401, 403 | AC77, AC83 |
| 21 | `GET /import/entries/template` | `calendar:manage` | 200 `text/csv` | 401, 403 | AC83 |
| 22 | `POST /import/entries/preview` | `calendar:manage` | 201 | 400, 401, 403, 413, 415, 429 | AC70–AC77, AC83 |
| 23 | `POST /import/entries/execute` | `calendar:manage` | 202 | 400, 401, 403, 404, 409, 429 | AC76, AC80, AC81 |
| 24 | `GET /import/entries/status/{import_id}` | `calendar:manage` | 200 | 401, 403, 404 | AC69, AC79, AC82, AC85 |
| 25 | `GET /import/source/config` | `calendar:manage` | 200 | 401, 403 | AC84 |
| 26 | `POST /import/source/preview` | `calendar:manage` | 201 | 400, 401, 403, 413, 415, 429 | AC49, AC84, AC87 |
| 27 | `POST /import/source/execute` | `calendar:manage` | 202 | 400, 401, 403, 404, 409, 422, 429 | AC87, AC88 |
| 28 | `GET /import/source/status/{import_id}` | `calendar:manage` | 200 | 401, 403, 404 | AC49, AC64, AC67, AC89 |

Endpoints 19 to 28 are the delta 2026-12-23 (additive, H06). Endpoint 18 is retired (third round, Q-IMP8). The entry import has the type `entries` (endpoints 20 to 24) and the source CSV has the type `source` (endpoints 19 and 25 to 28). Each type has the four routes of the platform pattern (`docs/modules/import-platform/api.md` §3: template, preview, execute, status) plus a config route. The module is `calendar`. The platform adds no route and no permission key.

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

### Notes on endpoints 8 to 13 (built in T13 to T16)

These are accepted deviations and clarifications. The code is the source for the details.

1. Route key and step key. Endpoints 11 and 12 chain `RequirePerm(calendar:approve)`. The service then checks the key of the current step (or the escalation key after `due_at`). An account that decides a step whose key is not `calendar:approve` must hold both keys.
2. A reject or approve by the maker answers 403. A cancel by an account that is not the maker answers 403. A cancel of a SYNC request answers 409 `NOT_CANCELLABLE` before the maker check.
3. `CONFLICT` (409) names the first conflicting item only, not the full list.
4. An approved SYNC `CHANGE` item stores the new source fields (origin `SOURCE`), as flow F2 says.
5. The escalation key may decide the step only after `due_at` of that step.
6. The service does not send notifications itself. It calls two ports, `ChangeNotifier` (submit) and `DecisionNotifier` (every other event), inside its transaction. `NewNotifyingService` wires the real notifier (T16).
7. Notifications (BR17): templates `calendar.change_submitted`, `calendar.change_decided`, `calendar.step_escalated`. A notification is written in a savepoint. A failure is logged and rolls back only the savepoint, so it never rolls back the decision. The insert of the escalation job is not in a savepoint: a failed insert rolls back the whole transaction (J02).
8. Recipients. Submit and step opening: holders of the step key, the maker left out. Approve, reject, expire: the maker; for a SYNC request, the holders of the first step key (BR36). Cancel: the maker and the holders of the step that waited, both with the decided template. Escalation: the holders of the escalation key.
9. The routes of endpoints 9 to 13 are rate limited with the global limiter pattern. The limiter is off only when `NODE_ENV` is `test`.
10. An activity line that a job writes has the email `system` (`LogAsTx`). A request writes the line of the user.
11. The job kind names `calendar_step_escalation` and `calendar_expire_changes` are constants of `modules/calendar/jobs.go`, not of `platform/jobs`.

### 14. `GET /source/status`

Answer: `enabled` (the Settings parameter `calendar.sync.enabled`), `configured` (the source host is set), `source_host` (the host name only), `last_success_at`, `last_failure` (`at`, `error_code`, `message`) or null, `next_run_at`.

### 15. `GET /source/runs`

Row: `id`, `kind` (`API`, `CSV`), `trigger` (`SCHEDULE`, `MANUAL`, `UPLOAD`), `status` (`QUEUED`, `RUNNING`, `SUCCEEDED`, `FAILED`, `SKIPPED`), `started_at`, `finished_at`, `rows_fetched`, `requests_created`, `skipped_overrides`, `skipped_past`, `error_code`.

### 16. `POST /source/runs`

Body: none. Header `Idempotency-Key` is not needed: the unique index of one active run is the guard. In one transaction the service inserts the run (`QUEUED`) and the River job `calendar_source_sync` with `InsertTx`. The answer is 202 with the run. The route is rate limited (S15). The service refuses with 409 `SYNC_DISABLED` when the kill switch is off. The handler makes no outbound call (BR24).

### 17. `GET /source/days`

Query: `year` (2000 to 2100). Row: `source_date`, `day_kind` (`NATIONAL_HOLIDAY`, `COLLECTIVE_LEAVE`), `name`, `run_finished_at`. The rows come from the latest `SUCCEEDED` run that covers the year.

### 18. `POST /source/csv` (retired)

Replaced by the import type `source`: endpoints 19 and 25 to 28. The built route stays until the rework tasks T52 and T63 and the web rework have moved every caller. The contract task T65 removes it from the spec. Until then it keeps its body: content type `text/csv`, up to 64 KiB, columns `date`, `kind`, `name`, one transaction (BR37), 201 with `run_id`, `status`, `rows_fetched`, `requests_created`, `skipped_overrides`, `skipped_past`, 422 with `errors[]` (`line`, `code`) on a bad file, and 409 `SYNC_RUNNING`.

Built today (T21):

Content type `text/csv`, up to 64 KiB. Columns: `date`, `kind` (`NATIONAL_HOLIDAY` or `COLLECTIVE_LEAVE`), `name`. The service runs the checks of BR30 on the whole file first. A bad file answers 422 with `errors[]` (`line`, `code`) and stores nothing (BR31). A good file runs in one transaction, the same as the worker path (flow F4): the run of kind `CSV` and its status SUCCEEDED, the source days, the covered years, the supersede of pending SYNC requests, and one new SYNC request per calendar that follows the source and has a difference (BR34, BR37). It applies no entry: only the approval does (flow F2). The answer is 201 with `run_id`, `status` (`SUCCEEDED`), `rows_fetched`, `requests_created`, `skipped_overrides`, and `skipped_past`. A company that follows the source and has no approval flow answers 422 `NO_APPROVAL_FLOW` and stores nothing. Any other failed transaction stores nothing, not even the run row, and answers 500 `INTERNAL_ERROR`. A worker run that is `QUEUED` or `RUNNING` answers 409 `SYNC_RUNNING` before any write. The year coverage of a CSV is the set of years of its dates.

### Notes on endpoints 14 to 18 (built in T19 to T21)

These are accepted deviations and clarifications. The code is the source for the details.

1. Failed-run codes. A promotion that fails stores a short code in the run row: `INVALID_SNAPSHOT`, `DAY_TYPE_MISSING`, `NO_APPROVAL_FLOW`, `TOO_MANY_ITEMS`, `RUN_NOT_ACTIVE`, or `INTERNAL`. A fetch or parse failure stores `SOURCE_FETCH_FAILED` or `SOURCE_PARSE_FAILED`. The status screen maps each code to a fixed Indonesian message. The run row never holds remote text.
2. A failed fetch or parse sets the run `FAILED`, and the job returns nil. The job does not retry in a loop (J06). The next weekly run or a manual start tries again.
3. A run ends `SKIPPED` when the kill switch is off or the source has no URL. The worker makes no outbound call then (BR24, BR29).
4. `next_run_at` in endpoint 14 is null when the kill switch is off.
5. The worker had no job client. `cmd/worker/jobs.go` builds an insert-only client, so a SYNC request can queue its escalation job in the same transaction (J02).
6. The route of endpoint 16 allows 5 starts per account in 10 minutes (namespace `calendar-source-run`).
7. The route of endpoint 18 needs the permission `calendar:manage`. It has no rate limiter: the body limit (64 KiB), the issue cap, and the single active run guard bound the cost.
8. Platform change for endpoint 18. The Sanitize middleware now allows the content type `text/csv`, and the request validator reads a `text/csv` body as plain bytes (`PlainBodyDecoder`). Without both, a production upload answers 415, and the strict default decoder gives no line numbers.
9. A bad file lists at most 20 issues (`line`, `code`). Codes: `FILE_TOO_LARGE`, `ENCODING`, `MALFORMED`, `HEADER`, `COLUMN_COUNT`, `DATE_INVALID`, `DATE_RANGE`, `KIND_INVALID`, `NAME_EMPTY`, `NAME_TOO_LONG`, `NAME_FORMULA` (a name that starts with `=`, `+`, `-`, or `@`, AB11), `NAME_CONTROL`, `DUPLICATE_DATE`, `TOO_MANY_DAYS`, `NO_ROWS`. A repeated date is an issue, so the snapshot has one row per date.


### 19. `GET /import/source/template`

Answer by `csvimport.ServeTemplate`: `text/csv`, UTF-8 BOM, CRLF. Header `DATE,KIND,NAME`, a `#` marker row, and one example row `#2027-03-11,NATIONAL_HOLIDAY,Contoh Libur Nasional` (the reader skips `#` rows). `Content-Disposition` names the file `template-sumber-hari-libur.csv`. No activity log line. The header list is one list in the API and the web keeps no copy (BR50, BR51). The reader matches headers without case, so a file with `date,kind,name` is still valid.


### 20. `GET /import/entries/config`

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


### 21. `GET /import/entries/template`

Answer by `csvimport.ServeTemplate`: `text/csv; charset=utf-8`, UTF-8 BOM, CRLF, `Cache-Control: no-store`. The header row of endpoint 20, a `#` marker row (`#PETUNJUK`, with the rule that a row of this kind is skipped), and one `#` example row, for example `#MDL,Kalender Kantor,,2027-05-14,OFF,HOLIDAY_COMPANY,Hari Ulang Tahun Perusahaan,,,TETAP|KONTRAK`. File name `template-hari-kalender.csv`. No activity line. An unedited template has no data row (BR50).

### 22. `POST /import/entries/preview`

Multipart with the part `file` and the text part `reason` (1 to 500). The route has the body limit and a path in `uploadPaths`, and is rate limited (S06, S15, S19). In the request, under the row cap, the handler:

1. reads the Settings limits (BR45) and calls `csvimport.ReadUpload` with the `Spec` of endpoint 20 and `UploadOptions{Fields: []string{"reason"}}`; the second result holds `reason` (follow-up F2). A file error answers 400 `IMPORT_FILE_INVALID` or `IMPORT_HEADER_INVALID`, or 413 `IMPORT_FILE_TOO_LARGE` or `IMPORT_ROW_LIMIT` (platform codes);
2. per row: `CheckRow` (formula guard), then the rules of BR41 and BR43, with the batched checks of flow F8;
3. marks the rows after the first `max_items` valid rows of one calendar as `ITEM_LIMIT`, and every row of a company with no workflow step as `NO_APPROVAL_FLOW` (BR45, BR46);
4. stores the run with `importrun.Store.Create` (`CreateParams` with `Scope{Module: "calendar", ImportType: "entries", OwnerAccountID: <actor account id>}`, `ChunkTotal` = the number of calendar groups, payload `{reason, groups[]}` with the valid rows of each calendar; error rows are not stored; BR47).

The answer is 201, the schema `EntryImportPreview` = `ImportPreview` (`import_id`, `total_rows`, `valid_rows`, `error_rows`, `warning_rows`, `issues` at most 200, `issues_total`, `headers`, `sample_rows` at most 10, `expires_at`) plus `groups[]` (one per target calendar): `calendar` (`id`, `name`), `company` (`id`, `code`), `item_count` (valid rows), `flow` (`steps[]` with `step_order`, `approver_permission`, `time_limit_hours`; `warnings[]` `NO_ACTIVE_HOLDER`). An issue is the platform `ImportRowIssue` (`row_number`, `column`, `code`, `severity`). The code is the enum `EntryImportIssueCode` (the table of `ui.md` → Import messages) or the platform code `FORMULA_CHARACTER`.

A row with an error does not stop the preview. The file errors stop it before any row check.

### 23. `POST /import/entries/execute`

Body: `import_id`. No other field: the reason is in the run (BR46). One transaction (`db.InTx`): `importrun.Store.Enqueue` (the conditional change `previewed` to `queued`), `Jobs.InsertTx` of the job `calendar_entry_import` (unique by `import_id`, args `ImportID` and `OwnerAccountID`), and the activity line of the execute with the import id and the counts of valid and error rows (BR52). The answer is 202 `ImportEnqueued` (`import_id`, `state`).

| Case | Answer |
|---|---|
| Unknown run, another account, another module, or another type | 404 (BR47) |
| The preview is older than 30 minutes | 400 `IMPORT_PREVIEW_EXPIRED` |
| The run has 0 valid rows | 400 `IMPORT_NO_VALID_ROWS` |
| The run is not `previewed` (a second execute) | 409 |

The route is rate limited (S15). The handler makes no outbound call.

### 24. `GET /import/entries/status/{import_id}`

Answer by `importrun.ToStatus`: `ImportRunStatus` (`import_id`, `state` `queued`, `active`, `completed`, `failed`, `progress` 0 to 100, `total_rows`, `failed_code` `INVALID_PAYLOAD` or `INTERNAL` or null, `result`). A `previewed` run answers 404. The result is `EntryImportResult` = `ImportRunResult` (`created`, `updated`, `skipped`, `failed`, `issues` at most 200, `issues_total`) plus `requests[]` (`change_id`, `calendar` (`id`, `name`), `item_count`). `created` counts the rows that became items, `updated` is always 0, `skipped` counts the rows that the re-check refused (BR47), and `failed` counts the rows of a group whose transaction failed. The status is kept 7 days. Owner only (BR47).

### The job `calendar_entry_import`

The worker follows the pattern of `docs/modules/import-platform/api.md` §2. It refuses an empty `ImportID` or `OwnerAccountID` with `river.JobCancel`, reads the run with `Store.Get` (the scope holds the owner account id), calls `Start`, and decodes `{reason, groups[]}` (a bad payload wraps `importrun.ErrInvalidPayload`, so the run fails with `INVALID_PAYLOAD`). It builds one `importrun.Span` per calendar group in ascending calendar id and calls `importrun.RunChunks`. The write function of a span is one `db.InTx` that checks every row again (BR47) and creates the request with the submit function of endpoint 9 (items, steps, idempotency row with the UUID v5 key, activity line, notification job; BR42, BR46, BR52). `RunChunks` calls `AdvanceTx` in the same transaction and resumes at `chunks_done`. The job then calls `Complete` with the result. Errors go through `HandleWorkError` (README → Platform dependency, F1).

### 25. `GET /import/source/config`

Answer: `template_version` (1), `columns[]` (`name`, `required`), `max_file_kib` (64, fixed by BR30), `max_days_per_year` (100, fixed by BR30), and `max_rows` (the largest file that fits the byte cap). The screen shows the rules from this answer. The columns are `DATE` (`YYYY-MM-DD`), `KIND` (`NATIONAL_HOLIDAY` or `COLLECTIVE_LEAVE`), and `NAME` (1 to 200 characters), all required. The values of BR30 are invariants of the source client, not business values, so they are not Settings parameters.

### 26. `POST /import/source/preview`

Multipart with the part `file` and no other part. The route has the body limit and a path in `uploadPaths`, and is rate limited (S06, S15, S19). In the request the handler calls `csvimport.ReadUpload` (file errors: 400 `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, 413 `IMPORT_FILE_TOO_LARGE`, `IMPORT_ROW_LIMIT`), then per row `CheckRow` and the checks of BR30 and the mapping of BR23: a date outside the years of the file, a day of another kind, a duplicate date in one year, and more than 100 days in one year are error rows. It stores the run with `importrun.Store.Create` (`Scope{Module: "calendar", ImportType: "source", OwnerAccountID: <actor account id>}`, `ChunkTotal` 1, payload of all rows). The answer is 201 `SourceImportPreview` = `ImportPreview` plus `years[]` (`year`, `day_count`) and `day_count`. The execute needs `error_rows` = 0 (BR54).

### 27. `POST /import/source/execute`

Body: `import_id`. One transaction: `Store.Enqueue`, `Jobs.InsertTx` of the job `calendar_source_csv_import` (unique by `import_id`, args `ImportID` and `OwnerAccountID`), and the activity line of the execute with the import id and the number of days. The answer is 202 `ImportEnqueued`.

| Case | Answer |
|---|---|
| Unknown run, another account, another module, or another type | 404 |
| The preview is older than 30 minutes | 400 `IMPORT_PREVIEW_EXPIRED` |
| The preview has an error row | 422 `IMPORT_HAS_ERRORS` (BR54) |
| A worker run is `QUEUED` or `RUNNING` | 409 `SYNC_RUNNING` (BR33) |
| The run is not `previewed` (a second execute) | 409 |

### 28. `GET /import/source/status/{import_id}`

Answer by `importrun.ToStatus`. The result is `SourceImportResult` = `ImportRunResult` plus `run_id`, `requests_created`, `skipped_overrides`, and `skipped_past`; `created` is the number of days stored and `updated`, `skipped`, `failed` are 0. A `previewed` run answers 404. Owner only. The status is kept 7 days.

### The job `calendar_source_csv_import`

The worker follows the pattern of `docs/modules/import-platform/api.md` §2 and has one chunk. It refuses empty args with `river.JobCancel`, reads the run, calls `Start`, and decodes the payload. If `chunks_done` is 1, it calls `Complete` only (BR37, AC89). Otherwise it calls `importrun.RunChunks` with one span (`FixedSpans(total, 0)`). The write function runs the transaction of flow F4 (the lock of one active run, then the days, the covered years, the run row of kind `CSV` and trigger `UPLOAD` set `SUCCEEDED`, then per calendar that follows the source the supersede, the diff, and one new SYNC request), and `RunChunks` calls `AdvanceTx` with progress 100 inside the same transaction. A worker run that is active makes the insert of the run row fail on the unique index; the job returns the error and River retries it (AC88). It then calls `Complete`. Errors go through `HandleWorkError`.

## Error codes

| HTTP | Code | When |
|---|---|---|
| 422 | `IMPORT_HAS_ERRORS` | The source CSV preview has an error row (BR54). |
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
| 422 | `NO_APPROVAL_FLOW` | The effective workflow has no step. Also a CSV upload for a company with no flow. |
| 413, 415 | – | The CSV is too large or not `text/csv`. |
| 400 | `IMPORT_FILE_INVALID` | The file is not text CSV, or a line has the wrong number of cells (the platform code). |
| 400 | `IMPORT_HEADER_INVALID` | A required header is missing, duplicated, or unknown; the header name is in `details` (the platform code). |
| 400 | `IMPORT_NO_VALID_ROWS` | The run has 0 valid rows (BR44). |
| 400 | `IMPORT_PREVIEW_EXPIRED` | The preview is older than 30 minutes (BR47). |
| 413 | `IMPORT_FILE_TOO_LARGE` | The file is over `calendar.import.max_file_kib` (BR45). |
| 413 | `IMPORT_ROW_LIMIT` | More data rows than `calendar.import.max_rows` (BR45). |
| 429 | `RATE_LIMITED` | The route limit (S15). |

## Out of the API

- No endpoint deletes an entry or a request (D11). A removal is a request item.
- The reader for other modules is not an HTTP route: it is `platform/calendar` (ADR 0038). Its signature: `Resolve(ctx, db, locationID, employeeTypeID, date)` returns the effect, the times, and the day type of one local date. The range form returns a slice for a date range. An unknown location or a missing calendar returns "no calendar".
