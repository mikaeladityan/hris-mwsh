# Employee — API

After the contract lock, the source of truth is the OpenAPI path file
`packages/contract/openapi/paths/employee.yaml` and the route file
`apps/api/internal/modules/employee/routes.go`. This file lists endpoints, permissions, and error
cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).
Every item is `implemented`, except the items marked `planned` (job `employee-import`; plan: [`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)).

Route chain (S01): `Authenticate` → `RequireActive` → `RequirePerm` → guards → `Validate`. The state-change route also has
`ForbidActAs` (a state change during act-as is refused, as the approve routes of `settings`).

Company scope (ADR 0035): an employee outside the company access list of the actor answers 404 and is left out of lists.
A company in a create body that is outside the list answers 404 `NOT_FOUND`.

Empty values: an optional text field that HR clears is `null`; a missing key leaves it unchanged. An optional date is `null`.
The employee number is never in a request body (BR3); a request that holds it answers 422 (the validator rejects unknown keys).
The response holds the generated number, for example `MDL202612220042` (company code, join date, 4-digit sequence; BR3). The create and edit bodies hold the optional `personal_email` (BR20); the seed of `employee.required_fields` makes it required for the create (BR9).

## Endpoints

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/employee/employees` | List; `search`, `company_id`, `status`, `division_id`, `location_id`, `page`, `take`, `sortBy`, `sortOrder` | `employee:read` | 200 | 401, 403, 422 |
| POST | `/api/app/employee/employees` | Create employee, profile, account, company access row, and first primary assignment in one transaction; body has `idempotency_key` | `employee:manage` | 201 | 401, 403, 404, 409, 422 |
| GET | `/api/app/employee/employees/{id}` | Detail with the account summary (email, status) and the effective primary assignment | `employee:read` | 200 | 401, 403, 404 |
| PATCH | `/api/app/employee/employees/{id}` | Edit personal data (BR21) | `employee:manage` | 200 | 401, 403, 404, 409, 422 |
| POST | `/api/app/employee/employees/{id}/status` | Change the employment state and the account state in one transaction (BR5, BR6, BR12); body `to_status`, `reason_id`, optional `note` | `employee:status:change` | 200 | 401, 403, 404, 409, 422 |
| GET | `/api/app/employee/employees/{id}/status-history` | Status history, newest first, full list | `employee:read` | 200 | 401, 403, 404 |
| GET | `/api/app/employee/form-config` | Required field names for the create form (always-required fields plus the Settings list) | `employee:manage` | 200 | 401, 403 |

Lookups that the screens use already exist in `settings` (companies, locations, reference lists:
`employee_type`, `work_arrangement`, `status_change_reason`) or are added by `organization` (divisions, positions). The
employee picker for "Atasan" reuses `GET /employees` with `take` ≤ 20; this lookup needs `employee:read` and the company scope.

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 (ADR 0026 allows up to 500 for slim lists; this list stays 100) | 1, 25 |
| `sortBy` | `employee_number`, `full_name`, `join_date`, `status` | `employee_number` |
| `sortOrder` | `asc`, `desc` | `asc` |
| `status` | the seven states | all |
| `search` | max 100 characters; matches the full name (trigram) or the number (prefix) | empty |

`page × take` stays at or below 10,000 (D10, ADR 0013).

## Import endpoints (planned)

Base path `/api/app/employee/import` and one action under `employees`. Route chain (S01): `Authenticate` → `RequireActive` → `RequirePerm` (or `RequireAnyPerm`) → guards → `Validate`. The approve and reject routes also run `ForbidActAs` (an act-as token never decides a batch, as the approve routes of `settings`, BR37 there). Every batch endpoint answers 404 for a batch that the actor may not read (BR25, BR30).

Readers (design review r1, finding d2-F1): a holder of `employee:import` or of `employee:import:approve` reads every batch whose resolved companies are all in its company access list. A batch with a row that names a company outside the list is invisible to that actor (404). Only the account that uploaded a batch may continue, submit, or cancel it: another account that holds `employee:import` gets 403 `FORBIDDEN` on `submit` and `cancel`. The check order of `submit` and `cancel` is fixed: 401 (no session), 403 (permission), 404 (batch outside the company scope), 403 `FORBIDDEN` (the actor is not the uploader), then the state check (409, 422). A batch outside the company scope stays 404 for every account. The wizard continue route is a screen only: it reads the batch with the detail call and uses `uploaded_by_me` and the state (`ui.md`). The detail response carries `uploaded_by_me` (boolean) for the screen.

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/employee/import/config` | The ordered column list with required marks (always-required fields plus `employee.required_fields`), `template_version`, the file limit, and `max_rows`. The wizard shows it; the web keeps no copy (BR26) | `employee:import` | 200 | 401, 403 |
| GET | `/api/app/employee/import/template` | The CSV template (BR27): header row, the `#` mark row, the `#` example row. Content type `text/csv`. No activity line | `employee:import` | 200 | 401, 403 |
| POST | `/api/app/employee/import/batches` | Upload one CSV (multipart `file`). Parse, validate, stage in one transaction. Answers the batch summary (BR24–BR28, BR34) | `employee:import` | 201 | 400, 401, 403, 413 |
| GET | `/api/app/employee/import/batches` | List; `status`, `uploader` (`me`), `page`, `take`, `sortBy`, `sortOrder` | `employee:import` or `employee:import:approve` | 200 | 401, 403, 422 |
| GET | `/api/app/employee/import/batches/{id}` | Batch detail: state, counts, companies, template version, `content_hash`, decision and result fields. The screen polls it (BR40) | same | 200 | 401, 403, 404 |
| GET | `/api/app/employee/import/batches/{id}/rows` | Staged rows, paged, with `state` (`all`, `error`, `warning`, `duplicate`, `ready`), `page`, `take`, `sortBy`, `sortOrder`. Empty after the retention (BR36) | same | 200 | 401, 403, 404, 422 |
| POST | `/api/app/employee/import/batches/{id}/submit` | STAGED → SUBMITTED. Body: `content_hash`, `warnings_acknowledged` (BR31, BR34) | `employee:import` (uploader only) | 200 | 401, 403, 404, 409, 422 |
| POST | `/api/app/employee/import/batches/{id}/approve` | SUBMITTED → APPROVED and the publish job in one transaction. Body: `content_hash` (BR31, BR32) | `employee:import:approve` | 202 | 401, 403, 404, 409 |
| POST | `/api/app/employee/import/batches/{id}/reject` | SUBMITTED → REJECTED. Body: `reason` (required, max 500) | `employee:import:approve` | 200 | 401, 403, 404, 409, 422 |
| POST | `/api/app/employee/import/batches/{id}/cancel` | STAGED or SUBMITTED → CANCELLED, uploader only | `employee:import` | 200 | 401, 403, 404, 409 |
| POST | `/api/app/employee/employees/{id}/account/reactivate` | Enable again an account that the password deadline disabled (BR39). No body | `employee:manage` | 200 | 401, 403, 404, 409 |

The approve call answers 202 with the batch and its state `APPROVED` (queued; the job moves it to `PUBLISHING`). It never answers the HTTP status of the service (L358). A repeated approve answers 409 (the state moved), never a second job (BR35).

The upload is a multipart route with its own limit of 2 MiB plus the multipart envelope. The path goes into `uploadPaths` in `apps/api/internal/app/app.go` (S06, S19). The server checks the size first, then the content type by the header bytes (text, no NUL byte), then the row limit (BR24). The BFF file route forwards the file; the template download uses a BFF download route (ADR 0033).

`content_hash` is the SHA-256 of the canonical JSON of the staged rows as tuples (row number and every raw cell as JSON strings or `null`), computed at staging and stored. Submit and approve send the value that the screen read. The server recomputes the hash from the rows and compares it with the stored value and with the body value (BR31, L267).

Notification link: the message of the password deadline (BR38) links to `/employee/$id`.

## List query of the batches (planned)

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 25 |
| `sortBy` | `created_at`, `status`, `total_rows` | `created_at` |
| `sortOrder` | `asc`, `desc` | `desc` |
| `status` | the nine batch states | all |
| `uploader` | `me` | all batches in the company scope; `me` narrows to the batches of the own account |

`page × take` stays at or below 10,000 (D10, ADR 0013). The rows list has the same window rule, with `sortBy` = `row_number` only.

## Account effects of a call

| Call | Account change (BR10, BR12) |
|---|---|
| POST create, join date today or earlier | account ACTIVE with the default password and the flag |
| POST create, join date in the future | account PENDING |
| POST status → SUSPENDED, OFFBOARDING, INACTIVE | account SUSPENDED, refresh tokens revoked, revocation time stamped |
| POST status → ACTIVE | account ACTIVE, unless the account carries the password-deadline mark (BR39): then it stays SUSPENDED (planned). When the account becomes ACTIVE with the flag true, the period of BR37 starts (planned) |
| POST status → CANCELLED | account deleted, `employees.account_id` set to null |
| POST `/employees/{id}/account/reactivate` (planned) | account ACTIVE, mark cleared, flag unchanged, a new period starts (BR39) |
| Import publish job (planned) | one account per created row, as the create (BR10): ACTIVE with the flag, or PENDING |
| Password deadline job (planned) | account SUSPENDED, sessions revoked, mark set (BR37) |

## Changes to endpoints of other modules

| Module | Endpoint | Change | Breaking (H06) |
|---|---|---|---|
| `user` | `PATCH /api/app/users/{id}/role`, `PATCH /api/app/users/{id}/status`, `DELETE /api/app/users/{id}` | Answer 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` when `employees.account_id` holds the account (BR13) | no (new error case) |
| `user` | `GET /api/app/users`, `GET /api/app/users/{id}` | Response gains `employee_id` and `employee_number` (null for other accounts) for the badge | no (additive; the web client is changed in the same plan) |
| `auth` | login and `GET /api/app/me` responses | Add `must_change_password` | no (additive) |
| `me` | `PATCH /api/app/me/password` | Clears the flag, revokes the other sessions, logs one line; the new password must differ from the default (BR23) | no |
| all `/api/app/*` | middleware `RequireActive` | Answers 403 `PASSWORD_CHANGE_REQUIRED` while the flag is true, except the routes of BR23 | yes for a flagged account only (intended) |
| `employee` (own) | `GET /api/app/employee/employees/{id}` | The `account` object gains `locked_for_default_password` (boolean) and `password_change_due_at` (date, null when there is no running period). Planned | no (additive; the web client is changed in the same plan) |
| `me` | `PATCH /api/app/me/password` | Also clears the start of the period of BR37 (planned) | no |
| `employee` (own) | all import routes | Not on the allowlist of BR23: a flagged account cannot call them | no |

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 403 | `FORBIDDEN` | The chosen Jabatan holds keys that the actor lacks, or is a system Jabatan; own-employee state change | implemented |
| 403 | `PASSWORD_CHANGE_REQUIRED` | The flag is true and the route is not exempt | implemented |
| 404 | `NOT_FOUND` | Employee or company outside the scope, or unknown | implemented |
| 409 | `CONFLICT` | Email taken; state changed by another request; final employee edited; same `idempotency_key` with another payload | implemented |
| 409 | `ACCOUNT_MANAGED_BY_EMPLOYEE` | A User menu write on an employee account | implemented |
| 422 | `EMPLOYEE_NUMBER_EXHAUSTED` | The sequence of the company passed the width of `employee.number.format` (BR3, AC44). Nothing is saved. HR widens the width in Settings and retries | implemented |
| 422 | `VALIDATION_ERROR` | Missing required field (names in `details`), unknown key, invalid transition, inactive reason, company mismatch, no Jabatan for the pair | implemented |
| 400 | `IMPORT_HEADER_INVALID` | A required header is missing, a header is duplicated or unknown (the header name is in `details`; BR26, AC49) | planned |
| 400 | `IMPORT_FILE_INVALID` | Not a text CSV, no data row, or a line with the wrong number of cells (AC47, AC51) | planned |
| 413 | `IMPORT_FILE_TOO_LARGE` | The file is over 2 MiB (BR24, AC47) | planned |
| 413 | `IMPORT_ROW_LIMIT` | More data rows than `employee.import.max_rows` (BR24, AC46) | planned |
| 403 | `FORBIDDEN` | `submit` or `cancel` of a batch in the actor's company scope that another account uploaded. The check runs after the permission and scope checks and before the state check (AC83) | planned |
| 409 | `IMPORT_CONTENT_CHANGED` | The `content_hash` of the body differs from the staged rows (BR31, AC65) | planned |
| 409 | `CONFLICT` | The batch state does not allow the call (AC58, AC74); the account is not locked or the employee is not ACTIVE (AC79) | planned |
| 422 | `IMPORT_NOT_SUBMITTABLE` | A submit with error rows, or with no creatable row (BR31, AC64, AC73) | planned |
| 422 | `IMPORT_WARNINGS_NOT_ACKNOWLEDGED` | A submit with warning rows and `warnings_acknowledged` false (BR34, AC72) | planned |
| 422 | `VALIDATION_ERROR` | A reject without a reason (AC64) | planned |

Failure codes of a FAILED batch (`failed_code`, spec enum `EmployeeImportFailure`; the same 11 values as the CHECK in `data.md`):

- `ROW_INVALID`: a row no longer passes the required fields, the formats, or the master data.
- `EMAIL_TAKEN`: a login email now belongs to an account.
- `LOCATION_INVALID`: a location is no longer valid for its company.
- `JABATAN_NOT_ASSIGNABLE`: the Jabatan of a row is missing or the uploader lacks its keys.
- `UPLOADER_UNAVAILABLE`: the uploader has no account or no import key.
- `SCOPE_LOST`: the uploader lost access to a company of the batch.
- `CONTENT_CHANGED`: the staged rows differ from the approved hash.
- `ROW_LIMIT`: the rows are over `employee.import.max_rows`.
- `TIMEOUT`: a statement or the job passed its limit.
- `LOCK_TIMEOUT`: a lock wait passed its limit on the last attempt.
- `INTERNAL`: an unexpected error on the last attempt.

Row errors are not HTTP errors: the upload answers 201 and the rows carry their `issues` (column and a fixed code). The result of a failed publish holds `failed_row_number` and a fixed `failed_code`, never a cell value (BR32).

Idempotency (S11): the create stores `(actor account id, idempotency_key, request hash, employee id)` with a unique key
in the same transaction as every create record (`data.md`). A failed create leaves no key row. The same key and the same
hash replay the committed first result with the same status (201) and body. A second request with the same key waits
on the request lock of the first until it commits or rolls back (the Settings pattern, `settings/idempotency.go`); after a
rollback it runs as a new request. The same key and another hash return 409 `IDEMPOTENCY_KEY_REUSED` (as `settings/api.md`).

## Allowlist while `must_change_password` is true (BR23)

One list. `RequireActive` answers 403 `PASSWORD_CHANGE_REQUIRED` for every other `/api/app/*` route. A route joins the list only by a change to this table.

| Route | Reason |
|---|---|
| `PATCH /api/app/me/password` | The change that clears the flag |
| `GET /api/app/me` | Own profile and the flag |
| `GET /api/auth/me` | Own permissions and the flag for the shell (route outside `/api/app`) |
| `POST /api/auth/refresh` | Keep the session (outside `/api/app`, no `RequireActive`) |
| `POST /api/auth/logout` | Leave (outside `/api/app`, no `RequireActive`) |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | New paths `employee.yaml`; new keys; `must_change_password`; 409 on the User menu writes | no (flag: intended 403 for a flagged account) | [`2026-12-22-hr-core`](../../plans/2026-12-22-hr-core.md) |
| planned | Import paths and schemas in `employee.yaml`; keys `employee:import` and `employee:import:approve` in `permissions.yaml`; the column list as an enum with the parity check; `account.locked_for_default_password` and `password_change_due_at`; the reactivate path | no (additive) | planned ([`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)) |
