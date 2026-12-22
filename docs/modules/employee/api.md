# Employee — API

After the contract lock, the source of truth is the OpenAPI path file
`packages/contract/openapi/paths/employee.yaml` and the route file
`apps/api/internal/modules/employee/routes.go`. This file lists endpoints, permissions, and error
cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).
Every item is `implemented`.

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

## Account effects of a call

| Call | Account change (BR10, BR12) |
|---|---|
| POST create, join date today or earlier | account ACTIVE with the default password and the flag |
| POST create, join date in the future | account PENDING |
| POST status → SUSPENDED, OFFBOARDING, INACTIVE | account SUSPENDED, refresh tokens revoked, revocation time stamped |
| POST status → ACTIVE | account ACTIVE |
| POST status → CANCELLED | account deleted, `employees.account_id` set to null |

## Changes to endpoints of other modules

| Module | Endpoint | Change | Breaking (H06) |
|---|---|---|---|
| `user` | `PATCH /api/app/users/{id}/role`, `PATCH /api/app/users/{id}/status`, `DELETE /api/app/users/{id}` | Answer 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` when `employees.account_id` holds the account (BR13) | no (new error case) |
| `user` | `GET /api/app/users`, `GET /api/app/users/{id}` | Response gains `employee_id` and `employee_number` (null for other accounts) for the badge | no (additive; the web client is changed in the same plan) |
| `auth` | login and `GET /api/app/me` responses | Add `must_change_password` | no (additive) |
| `me` | `PATCH /api/app/me/password` | Clears the flag, revokes the other sessions, logs one line; the new password must differ from the default (BR23) | no |
| all `/api/app/*` | middleware `RequireActive` | Answers 403 `PASSWORD_CHANGE_REQUIRED` while the flag is true, except the routes of BR23 | yes for a flagged account only (intended) |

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
