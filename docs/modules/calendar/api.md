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
| 18 | `POST /source/csv` | `calendar:manage` | 201 | 401, 403, 409 `SYNC_RUNNING`, 413, 415, 422, 500 | AC49, AC64 |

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

### 18. `POST /source/csv`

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
| 422 | `NO_APPROVAL_FLOW` | The effective workflow has no step. Also a CSV upload for a company with no flow. |
| 413, 415 | – | The CSV is too large or not `text/csv`. |
| 429 | `RATE_LIMITED` | The route limit (S15). |

## Out of the API

- No endpoint deletes an entry or a request (D11). A removal is a request item.
- The reader for other modules is not an HTTP route: it is `platform/calendar` (ADR 0038). Its signature: `Resolve(ctx, db, locationID, employeeTypeID, date)` returns the effect, the times, and the day type of one local date. The range form returns a slice for a date range. An unknown location or a missing calendar returns "no calendar".
