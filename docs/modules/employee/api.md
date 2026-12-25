# Employee — API

After the contract lock, the source of truth is the OpenAPI path file
`packages/contract/openapi/paths/employee.yaml` and the route file
`apps/api/internal/modules/employee/routes.go`. This file lists endpoints, permissions, and error
cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).
Every item is `implemented`, except the items marked `planned` (job `employee-import`; plan: [`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)).

**Revision r2 (2026-12-23, user decisions after a legacy review).** The section "Revision r2 (planned)" at the end of the endpoint tables lists what r2 changes in this file; where an older line says "2 MiB", "500", "email" as the duplicate key, or "11 failure codes", r2 wins (5 MiB, 1,000, the employee number, 13 codes). The rules are in the [README](README.md) (BR42–BR52). The contract lock `42959d6` must change for r2 (list in the hand-off report).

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

Readers (design review r1, finding d2-F1): a holder of `employee:import` or of `employee:import:approve` reads every batch whose stored company set (`employee_import_batch_companies`, r11) is not empty and has only companies in its company access list; the uploader always reads its own batch. The scope never reads the rows, because the rows are deleted at the final state (BR36). A batch with a company outside the list is invisible to that actor (404), also after the purge (AC135). The response `companies` comes from the same set. Only the account that uploaded a batch may continue, submit, or cancel it: another account that holds `employee:import` gets 403 `FORBIDDEN` on `submit` and `cancel`. The check order of `submit` and `cancel` is fixed: 401 (no session), 403 (permission), 404 (batch outside the company scope), 403 `FORBIDDEN` (the actor is not the uploader), then the state check (409, 422). A batch outside the company scope stays 404 for every account. The wizard continue route is a screen only: it reads the batch with the detail call and uses `uploaded_by_me` and the state (`ui.md`). The detail response carries `uploaded_by_me` (boolean) for the screen.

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

## Revision r2 (planned)

Every item is `planned`. The details of each rule are in the README.

**Employee endpoints that change (additive unless noted).**

| Method | Path | Change | Permission | Rule |
|---|---|---|---|---|
| POST | `/api/app/employee/employees` | `email` becomes optional (an empty or missing email makes the placeholder account email, BR43). `employee_number` is still refused with 422 (AC3, AC87). The email `x@no-email.invalid` answers 422 | `employee:manage` | BR43 |
| GET | `/api/app/employee/employees/{id}` | The response gains `birth_place`, `religion`, `marital_status`, `blood_type`, `grade`, `employee_class`, `job_level`, `resign_date`, and `nik_masked` (all digits but the last 4 are `*`). It has no `nik` and no address. `account.email` is `null` for a placeholder account | `employee:read` | BR44, BR49 |
| GET | `/api/app/employee/employees/{id}/sensitive` | **New.** The reveal call: returns `nik`, `address_id_card`, `address_residential`. Writes one activity line (employee id and number, field names, no value). 404 outside the company scope, 403 without the key | `employee:sensitive:read` | BR44, AC90 |
| PATCH | `/api/app/employee/employees/{id}` | Accepts the personal columns of BR49. A body with `nik`, `address_id_card`, or `address_residential` also needs `employee:sensitive:read` (403 without it, AC91); a NIK that is not 16 digits answers 422 without the value. Still no `employee_number` (422) | `employee:manage` (and the key above for the sensitive fields) | BR44, BR49 |
| GET | `/api/app/employee/employees` | No NIK, no address, no new personal column in a list row | `employee:read` | BR44 |

**Import endpoints that change.**

| Method | Path | Change | Rule |
|---|---|---|---|
| GET | `/api/app/employee/import/config` | The response holds the 27 columns (`EmployeeImportColumn`), their required marks, `template_version` 2, the file limit (5 MiB), `max_rows`, `max_new_positions`, and the list of the 35 Talenta headers so that the screen can say which format it will read | BR26, BR45 |
| POST | `/api/app/employee/import/batches` | Multipart `file` plus, for a Talenta file only, the fields `company_code` (a company of the uploader's list) and `work_arrangement` (a code or name of the reference list). 400 `IMPORT_PARAMETERS_REQUIRED` when a Talenta file lacks them. The limit is 5 MiB. The response holds `source_format` | BR24, BR45 |
| GET | `/api/app/employee/import/batches/{id}` | Gains `source_format`, `new_position_count`, `new_jabatan_count`, `new_objects` (a list of `{kind: POSITION or JABATAN, name, division_name, row_count}` for the review section "Posisi dan jabatan baru"; ARC choice, because the docs named no data source for it), `credentials_available`, `expiry_days`, the required server-made `reference` (`IMP-` and 8 upper-case hex digits; `data.md`), and the required counts `resign_count`, `file_number_count`, and `auto_number_count` (wizard steps 2 and 3; stored on the batch, `data.md`). After a final state the row delete is shown by `rows_purged_at` | BR36, BR50 |
| GET | `/api/app/employee/import/batches/{id}/rows` | A row holds `nik_masked` and never an address or a full NIK. It holds the tidied name, the resolved employee number (or null: generated), `resign_date`, and `issues` that may have the severity `WARNING` for a new Jabatan or an unmapped value. Each issue is `{severity, column, code}`; `code` is the enum `EmployeeImportIssueCode` (28 values, with the message of each in `ui.md` → Import issue messages). Empty after every final state of BR36 | BR44, BR47 |
| POST | `/api/app/employee/import/batches/{id}/submit` | A new Jabatan or position counts as a warning for `warnings_acknowledged` | BR50 |
| GET | `/api/app/employee/import/batches/{id}` after a final state | The rows are deleted at PUBLISHED, REJECTED, CANCELLED, EXPIRED; the page shows counts | BR36 |

**Revision r2b (user answer Q5, 2026-12-23): initial passwords and the restricted session.**

| Method | Path | Purpose | Permission | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/employee/import/batches/{id}/credentials` | **New, one time.** Returns the credential CSV of a PUBLISHED batch: employee number, full name, **username (r3 new)**, initial password, active-from date. Content type `text/csv`, `Cache-Control: no-store`, file name `kredensial-<reference>.csv`. The first success deletes the stored file; a second call answers 404. `x-guards: [forbid-act-as]` | `employee:import` (uploader only) | 200 | 401, 403 (not the uploader; act-as), 404 (outside the company scope, no file, expired, or already downloaded), 409 (batch not PUBLISHED), 500 (decrypt failed, the file stays) |

Check order (as `submit`): 401, 403 permission, 404 scope, 403 not the uploader, 409 state, then the read. The reply never goes into a log or the activity line (BR55, AC117). The activity line holds the batch id, the account count, and the actor. The BFF streams the file to the browser as a download and keeps no copy (ADR 0033; the route is a file route like the template download).

The batch detail response gains `credentials_available` (boolean: the file exists and has not expired) so that the screen shows the download button only when it can work; it never holds a password. The allowlist of BR23 and BR54 does not change: no import route is on it. The import never returns a password anywhere else.

Account effects (changed, r2b): the row "Import publish job" of the table "Account effects of a call" now reads: one account per created row, ACTIVE with the flag and **its own random initial password** (BR53), or PENDING; a row with a Resign Date gets a SUSPENDED account with an unusable hash.

| Status | `code` | When | Status |
|---|---|---|---|
| 409 | `CONFLICT` | The credential download of a batch that is not PUBLISHED (AC116) | planned |
| 500 | `INTERNAL` | The stored file does not decrypt (AC118) | planned |

Other modules (r2b): `auth` login and refresh replies keep `must_change_password`; no new field. `me` `PATCH /api/app/me/password` stays the one call that clears the flag. A route test (AC112) closes the allowlist. Configuration: `IMPORT_CREDENTIAL_KEY` is a new optional process variable (`.env.example` and the deployment documents change in the plan). With no key the credential download answers 503 `IMPORT_CREDENTIAL_KEY_MISSING`, and the publish job of a batch that creates accounts ends the batch as FAILED with the same code; a key that is set and invalid stops the start.

The upload route keeps its own limit in `uploadPaths`, now 5 MiB plus the multipart envelope (S06). Row errors stay out of HTTP status codes.

**Changes to endpoints of other modules (r2).**

| Module | Endpoint | Change | Breaking (H06) |
|---|---|---|---|
| `auth` | `POST /api/auth/login` | The body takes `identifier` (the real login email or the employee number, without case). `email` stays one release as a deprecated alias: exactly one of the two is required. The `format: email` check moves from the schema to the service. One reply for a wrong identifier or a wrong password. The rate-limit key uses the lower-case identifier. **Security change** (BR43, AC89, AC106) | no (additive; the old field still works) |
| `auth` | `POST /api/auth/login` (r3) **[r3 changed]** | `identifier` also takes the username (case-insensitive). No field is added to the request; the reply is unchanged. The lookup ignores retired usernames. **Security change** (BR58) | no |
| `me` | `PUT /api/app/me/username` **[r3 new]** | Body `{username}`. Own account only; no `RequirePerm` (S01, S05); `x-guards: [forbid-act-as]`. 200 returns the profile with `username`. 401, 403 (act-as), 409 `USERNAME_TAKEN`, 409 `USERNAME_CHANGE_TOO_SOON` (with `next_allowed_at`), 422 (not exactly 3 lowercase letters a-z). The limit is Settings `employee.username.self_change_interval_days` (BR59). One activity line | no (additive) |
| `me` | `GET /api/app/me` **[r3 changed]** | The reply gains `username` (string) and `username_next_change_at` (date-time or null) | no (additive) |
| `user` | `POST /api/app/users/{id}/username` **[r3 new]** | Body `{username}`. Permission `user:update`; `forbid-act-as`; company scope 404; 403 for the own account; 409 `USERNAME_TAKEN`; 422 (not exactly 3 lowercase letters a-z). No limit. One activity line (BR59). `GET /api/app/users` and the detail reply gain `username` | no (additive) |
| `auth`, `me` | login and `GET /api/app/me` replies | `email` is `null` for a placeholder account | no (the field is nullable now: a client that assumed a string must handle null; the web client changes in the same plan) |
| `user` | `GET /api/app/users`, `POST /api/app/users` | The User menu shows no email for a placeholder; every typed email refuses `no-email.invalid`; an account create writes the identifier row | no |
| `rbac` | positions and Jabatan create code | The create code moves to shared `platform/` code; the routes and replies do not change. A new caller (the import publish) writes through it. **Security change** (BR50) | no |
| `settings` | parameter catalog | `employee.import.retention_days` is replaced by `employee.import.expiry_days` (seed 7); `employee.import.max_rows` seed 1,000; new `employee.import.max_new_positions` (seed 20). Not yet in any release | no |
| `permissions.yaml` | catalog | New key `employee:sensitive:read` (group `employee`, level `view`, `depends_on: ["employee:read"]`); the two import keys stay | no (additive) |

**New and changed error cases (r2).**

| Status | `code` | When | Status |
|---|---|---|---|
| 400 | `IMPORT_PARAMETERS_REQUIRED` | A Talenta file without `company_code` or `work_arrangement` (AC93) | planned |
| 413 | `IMPORT_FILE_TOO_LARGE` | The file is over **5 MiB** (BR24; the row above says 2 MiB for r1) | planned |
| 413 | `IMPORT_ROW_LIMIT` | More data rows than `employee.import.max_rows` (seed **1,000**) | planned |
| 403 | `FORBIDDEN` | A PATCH with a sensitive field and no `employee:sensitive:read`; a reveal without the key | planned |
| 422 | `VALIDATION_ERROR` | The email domain `no-email.invalid`; a NIK that is not 16 digits (no value in the message); a `resign_date` before `join_date` on a row is a row ERROR, not an HTTP error | planned |
| 422 | `EMPLOYEE_NUMBER_EXHAUSTED` | Also after 10 skipped numbers that already exist (BR42) | planned |

Failure codes of a FAILED batch with r2: the 11 values listed above plus `NUMBER_TAKEN` and `JABATAN_CREATE_FORBIDDEN` (13 in all, spec enum `EmployeeImportFailure`).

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
| POST `/employees/{id}/account/email` (planned, BR56) **[r5 new, d5a-F1]** | body `{email}`; permission `employee:manage`, `forbid-act-as`, company scope (404 outside). 403 for the actor's own employee. 409 when the account email is not a placeholder, or the email is taken (any case). 422 for an invalid email or the domain `no-email.invalid`. On 200: `accounts.email` set, one EMAIL identifier row, the account sessions revoked; password, flag, status, period unchanged. The activity line holds no email. Reply: the employee detail |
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

## Platform adoption (implemented, `docs/plans/2026-12-24-employee-import-platform.md`)

Job `employee-import-platform` (README → Import platform adoption delta, BR60 to BR69). The paths, methods, permissions, and success codes of the import endpoints do not change.

| Endpoint | Change |
|---|---|
| `POST /api/app/employee/import/batches` | The handler reads `employee.import.max_rows`, then the multipart body with `csvimport.ReadUpload`; the spec chooses the Talenta or HRIS header list at the header line (`Spec.Choose`, BR60, BR69). Declared text fields: `company_code`, `work_arrangement`. The route validator answers 422 `VALIDATION_ERROR` for any other field, a missing `file` part, or a field over its spec length. `ReadUpload` answers 400 `IMPORT_FILE_INVALID` for a repeated field, a second file, or a field over 2,048 bytes. Headers match without case and edge spaces. New limits: 100 columns, 4,096 bytes per cell (413 `IMPORT_FILE_TOO_LARGE`). A refused file answers the platform body of `csvimport.FileError.AppError`: a fixed English message, `details.detail` (the header names or the limit, never cell text), and `details.line`. `details.header` goes away. The status codes of the four file codes do not change (BR61). A header error comes from the header line, before any data row (approach B). Other newly refused inputs: README → Adoption: codebase findings, item 4 |
| `GET /api/app/employee/import/template` | Sent with `csvimport.ServeTemplate`: a UTF-8 BOM, CRLF, `Content-Type: text/csv; charset=utf-8`, `Cache-Control: no-store`, filename `template-impor-karyawan.csv` (BR62). The rows of BR27 do not change |
| `GET /api/app/employee/import/batches/{id}/rows` | Each item of `issues` is `ImportRowIssue` (`components/import.yaml`): `row_number` (the row's own number), `column` (the column key), `code` (a value of `EmployeeImportIssueCode`), `severity`, and no `params` (BR64). `row_number` of the row is its source line, minimum 2 (BR68). Accepted deviation A-ADP1: a row staged on the staging server before the deploy can answer 1 until its batch ends |
| `GET /api/app/employee/import/batches/{id}` | `failed_row_number` is the source line of the failed row, minimum 2 (BR68). Accepted deviation A-ADP1: a batch staged on the staging server before the deploy can answer 1 until it ends |
| BFF `POST /api/files/employee-import`, `GET /api/files/employee-import-template` | `handleCsvUpload` and `handleCsvDownload` of `apps/web/src/lib/import-file-route.server.ts` with the fields `company_code` and `work_arrangement` (BR66). The upload route refuses an undeclared field, a repeated field, or a second file with 400 and calls no API; it answers 200 with the `BffResult` on success. The credential route `GET /api/files/employee-import-credentials` keeps its own handler (BR55) |

## Name tidy-up (job `name-tidy-up`)

No new endpoint and no new field. The name fields of the requests of BR74 are tidied by the service, and the response holds the stored value (BR75). The wire shape does not change, so the OpenAPI spec, `permissions.yaml`, and the generated types do not change. Check: `git diff --stat origin/staging..HEAD -- packages/contract` prints nothing.

| Endpoint | Change | Status |
|---|---|---|
| `POST /api/app/employee/employees`, `PATCH /api/app/employee/employees/{id}` | `full_name`, `preferred_name`, `birth_place` are tidied; the response and the stored `users.first_name` and `last_name` follow BR76 | implemented |
| `PATCH /api/app/me` (`updateProfile`) | `first_name` and `last_name` are each tidied | implemented |
| `POST /api/app/users`, `PATCH /api/app/users/{id}/profile` | the same two fields | implemented |
| `POST /api/app/rbac/positions`, `PATCH /api/app/rbac/positions/{id}` | `name` is tidied before the unique-name check | implemented |
| Employee import upload (`POST /api/app/employee/import/batches`, which stages and previews) | the rules are read once per file at upload; the staged `*_tidy` values are stored, shown in the preview, and used by the publish. The publish job does not read the rules and does not tidy again, so a rule change after the preview does not change the stored spelling (BR47, BR77, AC165) | implemented |
| Data Master import of positions, preview (`POST /api/app/rbac/positions/import/preview`) | the rules are read once; the tidy name builds the key of the `KEY_EXISTS` and duplicate checks only; the cache keeps the typed name | implemented |
| Data Master import of positions, execute (job) | the rules are read once at the job start; the job tidies the cached typed name, re-checks the key, and writes (AC164, AC181) | implemented |
| `POST /api/app/settings/parameters/name_tidy.rules/versions` (existing) | the consumer is the page of `ui.md` → Name tidy-up page; the Settings validation of the schema is the only check | implemented |

Error cases added: a name write answers 500 when the rules parameter has no value or an invalid one (BR79); no status code or error code of an existing path changes. The 409 `Nama posisi sudah digunakan` of a position now compares the tidy name. The paths are in the order of the module docs: employee `README.md` BR74 lists them, and the other modules hold a delta (`rbac`, `me`, `user`, `settings`).

## Contract changes

**Lock note (r2, 2026-12-23).** The contract lock keeps `email` a required string in the login body, the create body, and four account replies, so that `apps/api` still compiles (lesson L212). Plan task T49 makes them optional or nullable with their readers. The tables above stay the contract of record. The religion value is `OTHERS` (not `OTHER`): `OTHER` made the Go generator rename the `ContractCategory` constants.

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | New paths `employee.yaml`; new keys; `must_change_password`; 409 on the User menu writes | no (flag: intended 403 for a flagged account) | [`2026-12-22-hr-core`](../../plans/2026-12-22-hr-core.md) |
| planned (r2, 2026-12-23) | Beyond the row below: the reveal path, `nik_masked` and the personal fields on the detail, the optional `email` of the create, the login `identifier`, `source_format`, the 27-column enum, the 13 failure codes, `employee:sensitive:read` | no (additive; the nullable `email` is the one change a client must handle) | r2 of the same plan |
| planned (r3, 2026-12-23) | The username: `PUT /api/app/me/username`, `POST /api/app/users/{id}/username`, `username` on the `me` and `user` replies and on the employee account detail, error codes `USERNAME_TAKEN`, `USERNAME_CHANGE_TOO_SOON`, and `USERNAME_ALLOCATION_FAILED` (r8: 409 on `POST /employees` and `POST /api/app/users` when 10 races in a row are lost; retryable; nothing written), the login `identifier` text; migration `00035` adds the kind, `retired_at`, `username_changed_at`, and the email and number backfill; the Go migration `00036_username_backfill.go` (plan task T37) writes the usernames of existing accounts. Security change. A contract lock again before BE or FE code | no (additive) | plan update |
| planned | Import paths and schemas in `employee.yaml`; keys `employee:import` and `employee:import:approve` in `permissions.yaml`; the column list as an enum with the parity check; `account.locked_for_default_password` and `password_change_due_at`; the reactivate path | no (additive) | planned ([`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)) |
| implemented (account links, 2026-12-24) | New: `POST` and `DELETE /api/app/employee/employees/{id}/account-link`, `POST /api/app/employee/account-links/bulk`, `GET /api/app/employee/employees/selection`; changed: `account_state` filter and field, `account.activated_at`, `link_state`, `link_purpose`, `link_expires_at`; the create and the publish make no password. Full contract: [`auth/api.md`](../auth/api.md) → Account links. `credentials_available` keeps its definition (row exists and is not expired) and is true only for a batch published before the release; the batch detail gains no field (the summary uses the existing `created_count`). The publish change is in the job behind `/approve`, not in a new route; the list gains the `account_state` filter for `employee:read`, so a holder of `employee:import` sees it too; the dialog count comes from `POST /api/app/employee/account-links/preview` (auth api.md), and `DELETE .../account-link` needs `link_id` | no for the new routes and fields (additive); the credential route stays until a later chore (marked `deprecated` in the spec) | implemented ([`auth`](../auth/README.md) AA) |
| implemented (2026-12-24, platform adoption) | `ResponseEmployeeImportIssue` is removed; `ResponseEmployeeImportRow.issues` items become `ImportRowIssue`; `row_number` and `failed_row_number` minimum 2; the enums `EmployeeImportIssueCode` and `EmployeeImportIssueSeverity` stay and are registered in `openapi.yaml` `components.schemas`, because no response names them after the switch and the generators would drop them; the file error `details` follow the platform body | yes: the issue items gain `row_number` and lose the enum types of `column` and `code`, and `details.header` goes away. The only consumer is `apps/web` (BFF), changed in the same branch | implemented (`docs/plans/2026-12-24-employee-import-platform.md`) |
