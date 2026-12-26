# Settings — API

After the contract lock, the source of truth is the OpenAPI path file
`packages/contract/openapi/paths/settings.yaml` and the route file
`apps/api/internal/modules/settings/routes.go`. This file lists endpoints, permissions, and error
cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).
Every item is `implemented (`docs/plans/2026-12-22-settings.md`)`.

Route chain (S01): `Authenticate` → `RequireActive` → `RequirePerm` → guards → `Validate`. The approve,
reject, workflow version, and template version routes also have `ForbidActAs` (act-as BR7, BR37). A
parameter version write during act-as is refused in the service when its entry is sensitive, because it
starts an approval (BR37). The lookup routes have no `RequirePerm` (ADR 0036 decision 8).

Company scope (ADR 0035): a company-bound row outside the actor's scope answers 404 and is left out of
lists. Company-bound scopes are `company`, `location`, and later `employee`.
This applies to every read and write of this module: catalog versions, history, pending changes, master
data, scope targets, and lookups. A version, history row, or pending change at a scope not bound to one
company (global, division, position, employee type) is readable by every holder of `settings:read`
(`flow.md` → Scope write rule, column Read).

Empty values: an open end date is `"effective_to": null`. A global scope is `"scope_id": null`. A missing
optional `note` is a missing key.

## Endpoints

### Catalog and versions

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/settings/parameters` | Catalog list; `search`, `owner_module`, `sensitive`, `page`, `take` | `settings:read` | 200 | 401, 403, 422 |
| GET | `/api/app/settings/parameters/{key}` | Catalog entry with `value_schema`, `limits`, `earliest_effective_from` | `settings:read` | 200 | 401, 403, 404, 422 |
| GET | `/api/app/settings/parameters/{key}/versions` | Versions; `scope_level`, `scope_id`, `status`, `page`, `take` | `settings:read` | 200 | 401, 403, 404, 422 |
| GET | `/api/app/settings/parameters/{key}/impact` | Impact preview; `scope_level`, `scope_id`, `effective_from`, optional `version_id` (BR33) | `settings:manage` | 200 | 401, 403, 404, 422 |
| POST | `/api/app/settings/parameters/{key}/versions` | New version (not sensitive: 201 version) or pending change (sensitive: 202 change) | `settings:manage` | 201, 202 | 401, 403, 404, 409, 422 |
| PUT | `/api/app/settings/parameters/{key}/versions/{versionId}` | Correct a future version (BR12) | `settings:manage` | 200, 202 | 401, 403, 404, 409, 422 |
| POST | `/api/app/settings/parameters/{key}/versions/{versionId}/cancel` | Cancel a future version (BR12) | `settings:manage` | 200, 202 | 401, 403, 404, 409, 422 |
| GET | `/api/app/settings/history` | Change history; `target_type`, `target_key`, `page`, `take` | `settings:read` | 200 | 401, 403, 422 |

No route writes `/parameters` or `/parameters/{key}` (BR2, AC2): the router answers 405. No route
changes `/history` (BR20, AC27).

### Pending changes

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/settings/changes` | Worklist; `status` (`pending`, `decided`), `assigned_to_me`, `made_by_me`, `page`, `take` | `settings:read`; `assigned_to_me` needs `settings:approve`, `made_by_me` needs `settings:manage` | 200 | 401, 403, 422 |
| GET | `/api/app/settings/changes/{changeId}` | Detail with steps, impact snapshot, and `can_decide` | `settings:read` | 200 | 401, 403, 404, 422 |
| POST | `/api/app/settings/changes/{changeId}/approve` | Approve the current step; body `password`, optional `note`, `idempotency_key` (BR16) | `settings:approve` | 200 | 401, 403, 404, 409, 422, 429 |
| POST | `/api/app/settings/changes/{changeId}/reject` | Reject; body optional `note`, `idempotency_key` | `settings:approve` | 200 | 401, 403, 404, 409, 422 |

The approve route has its own rate limiter (`RateLimitOptions`, namespace `settings-approve`, identity
the account id; AB9). Its numbers come from the process environment with the other limiter values.

### Workflows and templates

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/settings/workflows` | Workflow processes | `settings:read` | 200 | 401, 403, 422 |
| GET | `/api/app/settings/workflows/{key}` | Process with `approver_permissions`, `conditions`, `earliest_effective_from` | `settings:read` | 200 | 401, 403, 404, 422 |
| GET | `/api/app/settings/workflows/{key}/versions` | Versions; `company_id`; the all-companies versions and those of companies in scope | `settings:read` | 200 | 401, 403, 404, 422 |
| GET | `/api/app/settings/workflows/{key}/versions/{versionId}` | One version with its steps | `settings:read` | 200 | 401, 403, 404, 422 |
| POST | `/api/app/settings/workflows/{key}/versions` | Submit a new version for one company or, with `company:access:all`, for all companies (`company_id` null): always a pending change (Q28, BR22). Each step has an optional `approver_kind` (`PERMISSION` by default, or `ATASAN`). A `PERMISSION` step needs a non-empty `approver_permission`. An `ATASAN` step needs `approver_permission` null. The service answers 422 for `ATASAN` in a process with `allows_atasan = false` and for a kind and key that disagree (amendment A3, `delta-time-off.md` §1) | `settings:manage` | 202 | 401, 403, 404, 409, 422 |
| GET | `/api/app/settings/templates` | Templates; `search`, `kind` | `settings:read` | 200 | 401, 403, 422 |
| GET | `/api/app/settings/templates/{key}` | Template with `allowed_placeholders` | `settings:read` | 200 | 401, 403, 404, 422 |
| GET | `/api/app/settings/templates/{key}/versions` | Versions with title and body | `settings:read` | 200 | 401, 403, 404, 422 |
| POST | `/api/app/settings/templates/{key}/versions` | Submit a new version: always a pending change (Q28). A template is global, so the service also needs `company:access:all` (BR27) | `settings:manage` | 202 | 401, 403, 404, 409, 422 |

### Master data

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/settings/companies` | Companies in scope; `search`, `active` | `master-data:manage` | 200 | 401, 403, 422 |
| POST | `/api/app/settings/companies` | Create a company (BR27) | `master-data:manage` + `company:access:all` (service check) | 201 | 401, 403, 409, 422 |
| PATCH | `/api/app/settings/companies/{id}` | Edit `legal_name` or `active` | `master-data:manage` | 200 | 401, 403, 404, 422 |
| DELETE | `/api/app/settings/companies/{id}` | Delete an unused company (BR31) | `master-data:manage` + `company:access:all` | 204 | 401, 403, 404, 409, 422 |
| GET | `/api/app/settings/locations` | Locations in scope; `search`, `company_id`, `active` | `master-data:manage` | 200 | 401, 403, 422 |
| POST | `/api/app/settings/locations` | Create a location (BR29) | `master-data:manage` | 201 | 401, 403, 404, 409, 422 |
| PATCH | `/api/app/settings/locations/{id}` | Edit `name`, `location_type_id`, `time_zone`, `active` | `master-data:manage` | 200 | 401, 403, 404, 422 |
| DELETE | `/api/app/settings/locations/{id}` | Delete an unused location (BR31) | `master-data:manage` | 204 | 401, 403, 404, 409, 422 |
| GET | `/api/app/settings/reference-lists/{kind}/items` | Items of one kind; `search`, `active` | `master-data:manage` | 200 | 401, 403, 404, 422 |
| POST | `/api/app/settings/reference-lists/{kind}/items` | Create an item (BR30) | `master-data:manage` | 201 | 401, 403, 404, 409, 422 |
| PATCH | `/api/app/settings/reference-lists/{kind}/items/{id}` | Edit `name`, `sort_order`, `active` (this also activates and deactivates) | `master-data:manage` | 200 | 401, 403, 404, 409, 422 |
| DELETE | `/api/app/settings/reference-lists/{kind}/items/{id}` | Delete an unused item (BR31) | `master-data:manage` | 204 | 401, 403, 404, 409, 422 |

A `code` is not editable after create: a version, a location, or an import may name it.

A kind that another module manages (`reference_list_kinds.managed_by_module`, for example `leave_type`) answers 409 `MANAGED_BY_MODULE` on the create, edit (including activate and deactivate), and delete routes above. Only the owner module writes that kind, through `platform/referencelist` (amendment A5).

### Scope targets and lookups

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/settings/scope-targets` | Targets for one `level`: companies and locations in scope; divisions (not deleted); positions; employee types. `search`, `page`, `take` | `settings:read` | 200 | 401, 403, 422 |
| GET | `/api/app/settings/lookups/companies` | Active companies in scope: `id`, `code`, `name`, `active` (BR32) | none (active session) | 200 | 401, 422 |
| GET | `/api/app/settings/lookups/locations` | Active locations in scope; optional `company_id` | none (active session) | 200 | 401, 422 |
| GET | `/api/app/settings/lookups/reference-lists/{kind}` | Active items of one kind | none (active session) | 200 | 401, 404, 422 |

### Module `rbac` (company access, ADR 0035)

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/rbac/accounts` (existing) | Adds the optional field `company_access` (`all`, or a count) | `system:account:assign` | 200 | unchanged |
| GET | `/api/app/rbac/accounts/{id}/companies` | Company ids of the account, `has_all_companies`, and the active company list | `system:account:assign` | 200 | 401, 403, 404 |
| PUT | `/api/app/rbac/accounts/{id}/companies` | Replace the list; body `company_ids` (0–100 ids) | `system:account:assign` | 200 | 401, 403, 404, 422 |

## Writes and idempotency

Every `POST` and `PUT` of this module carries `idempotency_key` (UUID) in its body: version create,
correct, and cancel; workflow and template versions; approve and reject; master data create; the rbac
`PUT …/companies` (S11, AB7, DS-M07). The server stores the actor, the key, the request hash,
and the result in `settings_requests` in the same transaction. A replay returns the first result. The
same key with another body answers 409 `IDEMPOTENCY_KEY_REUSED`.

A sensitive write answers 202 with the pending change. A write that is not sensitive answers 201 with the
version. The client reads the status code, not a flag, to choose the next screen.

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100; `page × take` ≤ 10,000 (D10) | 1, 50 |
| order | fixed per list: catalog by `key`; versions by `effective_from DESC, id`; changes by `submitted_at DESC, id`; master data by `code` | – |

## Error cases

| Status | `code` | When |
|---|---|---|
| 401 | `PASSWORD_INCORRECT` | Approve with a wrong password (BR16, AC22); the session stays. Planned: change 2026-12-26 (`docs/modules/auth/README.md` → SR-BR5); today the code is `UNAUTHORIZED` |
| 403 | `FORBIDDEN` | Missing key; a global, division, position, or employee type write without `company:access:all` (BR27, AC33, AC44; `flow.md` → Scope write rule); maker decides own change (BR15, AC21); create or delete a company without `company:access:all` |
| 403 | `ACT_AS_BLOCKED` | During act-as: approve, reject, a sensitive parameter write, a workflow or template version (BR37, AC49, AC50) |
| 404 | `NOT_FOUND` | Unknown key or id; a company-bound row or scope target outside the actor's scope (BR26, AC32) |
| 409 | `CONFLICT` | Change to a version whose start date began (BR11, AC17); a second decision (BR17, AC24); a pending change already open for the same target and scope; a delete of an item in use (BR31, AC37); a duplicate code (BR30, AC36) |
| 409 | `CHANGE_EXPIRED` | Approve after the start date began; the change becomes `expired` (BR18, AC25) |
| 409 | `IDEMPOTENCY_KEY_REUSED` | Same key, other body (S11) |
| 409 | `MANAGED_BY_MODULE` | Create, edit, activate, deactivate, or delete of an item of a kind with `managed_by_module` (for example `leave_type`; amendment A5) |
| 422 | `VALIDATION_ERROR` | Value outside its schema (BR3, AC3, AC4); scope level not allowed (BR4, AC5); start date already begun at an active location (BR9, AC14); no reason (BR19, AC26); unknown placeholder (BR24, AC30); location without time zone or with an unknown zone (BR29, AC35) |
| 429 | `TOO_MANY_REQUESTS` | Approval password limiter (AB9) |

## Import (Data Master) — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). Rules: `README.md` BR41–BR59. All routes chain Authenticate → RequireActive → RequirePerm → Validate (S01). The shared schemas come from the platform contract `packages/contract/openapi/components/import.yaml` ([`import-platform/api.md`](../import-platform/api.md) §3): `ImportPreview`, `ImportRowIssue`, `ImportEnqueued`, `ImportRunStatus`, `ImportRunResult`. A module may extend `ImportPreview` and `ImportRunResult` with `allOf`. The run is a row of `import_runs` with `module` = `settings` and `import_type` = the `{list}` value (platform BR10). Execute writes the activity line (S02, BR55); template and preview write none.

`{list}` is one of `companies`, `locations`, `location-types`, `employee-types`, `work-arrangements`, `assignment-types`, `status-change-reasons`: the same values as `MASTER_DATA_LISTS` in the web app. Another value answers 422 from the request validator, which checks the `list` enum of the contract before the handler runs (decision 2026-12-23). The service itself answers 404 for an unknown list, for a caller that skips the validator; 404 stays for a foreign or unknown run.

| Method | Path | Permission | Consumer | Notes | AC |
|---|---|---|---|---|---|
| GET | `/api/app/settings/master-data/import/{list}/template` | `master-data:manage` (+ `company:access:all` for `companies`) | Button "Unduh Templat CSV" | CSV, BOM, CRLF; header row and one `#CONTOH` row (`ServeTemplate`); no activity line | AC63, AC77 |
| POST | `/api/app/settings/master-data/import/{list}/preview` | same | Unggah step | Multipart `file`. The review: 201 `ImportPreview` extended with `actions` (`create`, `update`, `skip` counts of the valid rows). The issues hold the first 200 with the exact total; `KEY_EXISTS` is a `WARNING`. The valid rows are stored in `import_runs.payload` for 30 minutes. 400 file or header; 413 size or rows | AC64, AC70, AC71, AC76, AC85 |
| POST | `/api/app/settings/master-data/import/{list}/execute` | same | "Jalankan Impor" after the confirm | Body `import_id`, `mode` = `skip` or `update`. 202 `ImportEnqueued`. Reply mapping in check order (BR59): 404 unknown, foreign, or other-list `import_id`; 409 when the run is not `previewed`; 400 `IMPORT_PREVIEW_EXPIRED` when the preview expired; 400 `ErrNoValidRows` of the platform when `valid_rows` is 0; 500 with the run still `previewed` when the enqueue transaction fails (BR52) | AC65, AC66, AC74, AC84 |
| GET | `/api/app/settings/master-data/import/{list}/status/{import_id}` | same | Loader and result | `ImportRunStatus`: `state`, `progress` 0–100, `total_rows`, `failed_code` (fixed code), `result` (`ImportRunResult` extended with `rejected`). Uploader only, else 404; a `previewed` run is 404 | AC72, AC75, AC78 |

No route returns a preview by id: the review stays in the page state. The page keeps `import_id` in its URL search once the job starts, so a reload resumes the polling (`ui.md` → Import). A finished run is readable for 7 days.

Idempotency: execute changes the run from `previewed` to `queued` in one transaction with the unique job and the activity line (`importrun.Store.Enqueue`, `flow.md` → Delta: Data Master import). A repeat finds a run that is not `previewed` and answers 409 (BR52).

### Import columns

The header row is one ordered list per `{list}`, in the OpenAPI spec (the validator and the template read it). A column marked R is required; an empty required cell is a row error when the key is new. When the key exists, an empty cell keeps the stored value (BR46). Key columns are not updated. Update columns are changed only in mode `update`, and only when the cell is not empty (BR46).

| `{list}` | Key | Columns in order | Update columns | Reference columns | Create check |
|---|---|---|---|---|---|
| `companies` | `code` | `code` R, `legal_name` R | `legal_name` | none | `code` format `^[A-Z0-9_-]{1,20}$`; `legal_name` 1–200 characters. Needs `company:access:all` (BR27) |
| `locations` | `company_code` + `code` | `company_code` R, `code` R, `name` R, `location_type_code` R, `time_zone` R | `name`, `location_type_code`, `time_zone` | `company_code` → company in the access list; `location_type_code` → active item of `location_type` | Same checks as `CreateLocation`: code format, name length, IANA zone format and known zone |
| `location-types`, `employee-types`, `work-arrangements`, `assignment-types`, `status-change-reasons` | `code` (inside the kind) | `code` R, `name` R, `sort_order` | `name`, `sort_order` | none | Code format `^[A-Z0-9_-]{1,20}$`; name 1–200; `sort_order` an integer 0–9999. An empty `sort_order` on create is 0, the column default (ASSUMPTION) |

The value `Asia/Jakarta` style of `time_zone` and the code format are the manual rules; the import adds none.

Import error cases (`code` of the error body; texts are fixed Indonesian messages, E04):

| Status | `code` | When |
|---|---|---|
| 400 | `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID` | Not a CSV, empty after the comment rows, wrong cell count; unknown, missing, or repeated header (names it) |
| 400 | `IMPORT_PREVIEW_EXPIRED` (`importrun.CodePreviewExpired`) | Execute for a `previewed` run whose preview expired (30 minutes). It is not used for 0 valid rows |
| 400 | `IMPORT_NO_VALID_ROWS` (`importrun.CodeNoValidRows`) | Execute for a run with 0 valid rows (platform BR21; the UI disables the button, so this is the API guard). The platform has no other code for `ErrNoValidRows`; the two codes of this table are shared by every import (`importrun.EnqueueError`) |
| 403 | `FORBIDDEN` | Missing key (BR53) |
| 404 | `NOT_FOUND` | An unknown, foreign, or other-list `import_id`; a status of another account or of a `previewed` run (BR54). An unknown `{list}` is 422 at the router (see above) |
| 422 | `VALIDATION_ERROR` | `{list}` is not one of the seven values (the request validator); `mode` is not `skip` or `update` |
| 409 | `CONFLICT` | Execute of a run that is not `previewed`: a second execute (BR52, BR59) |
| 413 | `IMPORT_FILE_TOO_LARGE`, `IMPORT_ROW_LIMIT` | File over the byte limit, or over `master_data.import.max_rows` (BR43) |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | New path file `settings.yaml`; new rbac paths `/accounts/{id}/companies`; optional `company_access` on the account list; keys `settings:read`, `settings:manage`, `settings:approve`, `master-data:manage`, `company:access:all`; key `system:settings:manage` removed | yes for the removed key: the web route guard of `/system-settings` and the sidebar change in the same plan | [plan](../../plans/2026-12-22-settings.md) |
| 2026-12-23 (planned) | Four paths under `/api/app/settings/master-data/import/{list}/` (template, preview, execute, status); parameter `master_data.import.max_rows`; no new permission key | no (additive) | [plan](../../plans/2026-12-23-master-data-import.md) |
