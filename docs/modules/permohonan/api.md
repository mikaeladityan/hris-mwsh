# Permohonan — API

Base `/api/app/permohonan`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/permohonan.yaml` and the route file `apps/api/internal/modules/permohonan/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md). Screens: [ui.md](ui.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `planned` (no plan file yet).

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **Exception** (same as attendance A13): the routes under `/me/` chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. Each `/me/` handler reads the employee from the token and never from the request (own rows only). The rule S01 and its check BSEC001 already have this exception in the plan task of `attendance`; `permohonan` reuses it. Every mutating endpoint writes the activity log in the same transaction (BR22, S02). Every body refuses an unknown field with 422. A mutation takes an `idempotency_key` (UUID) in the body or the multipart payload (S11). A missing key gives 422. The server never reads `status`, `units`, `approver`, `kind` attributes, or a step from the body (AB7).

**Act-as (AB13).** Every writing route (create, cancel, cancellation, decision) carries `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED` and nothing is written.

**Empty values.** An optional field that is empty is a missing key. `note` is a missing key or a string of 1 to 500 characters; `""` gives 422. `previous_request_id` is a missing key for a first request. `end_date` of a time off request is a missing key for a one-day request (the server sets it equal to `start_date`).

**Multipart.** Create is `multipart/form-data`: a part `payload` (JSON) and up to 3 parts `files`. A request with no file may send plain JSON. The server checks size (5 MiB), MIME type, and magic bytes (skill `file-upload`).

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/form-options` | Types the employee may use with their limits (`max_days`, `backdate_limit`, `half_day`, `document_rule`), the attendance kinds, and whether `DAY_CHANGE` is allowed (FIXED or FLEXIBLE). Reads `leave` through a port. Consumer: `/me/permohonan/baru` | none (own rows) | 200 | 401 | planned |
| POST | `/me/requests/preview` | Count the days, hold check (no write), `attachment_required`, `available_units`. Writes nothing. Consumer: the balance hint | none (own rows) | 200 | 401, 422 | planned |
| POST | `/me/requests` | Create a request (`TIME_OFF`, `DAY_CHANGE`, `ATTENDANCE`) with optional `previous_request_id`. Holds the balance for `TIME_OFF`. Consumer: create form | none (own rows) | 201 (200 for a replay) | 401, 403 (act-as), 409, 413, 422, 429 | planned |
| GET | `/me/requests` | Own requests, `status`, `page`, `take` ≤ 100. Consumer: `/me/permohonan` | none (own rows) | 200 | 401, 422 | planned |
| GET | `/me/requests/{id}` | Own request detail with steps. Another owner gives 404. Consumer: `/me/permohonan/$id` | none (own rows) | 200 | 401, 404 | planned |
| POST | `/me/requests/{id}/cancel` | Cancel an own `PENDING` request. Releases the hold. Consumer: cancel dialog | none (own rows) | 200 | 401, 403 (act-as), 404, 409, 422 | planned |
| POST | `/me/requests/{id}/cancellations` | Open a cancellation request for future days of an own `APPROVED` `TIME_OFF` or `DAY_CHANGE`. Consumer: cancel sheet | none (own rows) | 201 | 401, 403 (act-as), 404, 409, 422 | planned |
| GET | `/me/requests/{id}/attachments/{aid}` | Short presigned URL (60 s) of an own attachment. Another owner gives 404. Consumer: detail | none (own rows) | 200 | 401, 404 | planned |
| GET | `/inbox` | Worklist. `tab=waiting`: steps that name the caller as the resolved approver or a key holder of the current step. `tab=team`: requests of the whole subordinate tree (direct and indirect) with `status`, `kind`, `employee_id`, `from`, `to`, `page`, `take` ≤ 100 (default 25). Counts in the response. Consumer: `/permohonan/persetujuan` | `permohonan:approve` | 200 | 401, 403, 422 | planned |
| GET | `/requests` | HR list in the company access list. Same filters, paged. Consumer: `/permohonan` | `permohonan:read` | 200 | 401, 403, 422 | planned |
| GET | `/requests/{id}` | Detail with steps and the balance snapshot. Readable by a holder of either key inside the read scope. Out of scope and missing give the same 404 body. Consumer: `/permohonan/persetujuan/$id`, `/permohonan/$id` | `permohonan:read` or `permohonan:approve` (`RequireAnyPerm`) | 200 | 401, 403, 404 | planned |
| GET | `/requests/{id}/attachments/{aid}` | Presigned URL (60 s) for a reader inside scope. Writes no activity line (the own read is not audited; the reader of another person is, see BR22) | `permohonan:read` or `permohonan:approve` | 200 | 401, 403, 404 | planned |
| POST | `/requests/{id}/decisions` | Decide the current step (`APPROVE` or `REJECT`, optional `note`). Runs the applier in the same transaction on the last approval. Consumer: decision dialog | `permohonan:approve` | 200 (200 for a replay) | 401, 403 (not the approver, act-as), 404, 409, 422 | planned |
| POST | `/requests` | HR creates for an employee (`employee_id`, `on_behalf_reason`). Multipart as `/me/requests`. Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 201 (200 for a replay) | 401, 403, 404, 409, 413, 422 | planned |
| GET | `/lookups/employees` | Employee search for the HR create form (id, number, name; company scope). Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 200 | 401, 403 | planned |

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 25 |
| `status` | `PENDING`, `APPROVED`, `REJECTED`, `CANCELLED`, `EXPIRED` | all |
| `kind` | `TIME_OFF`, `DAY_CHANGE`, `ATTENDANCE`, `CANCELLATION` | all |
| `employee_id`, `from`, `to` | uuid, date, date (`from` ≤ `to`, at most 366 days) | none |
| `sortBy` | `submitted_at`, `start_date` (D05) | `submitted_at` |
| `sortOrder` | `asc`, `desc` | `desc` |

The `team` tab reads the tree with one query, not one per employee (see flow.md, subordinate tree).

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 401 | `UNAUTHORIZED` | no session | planned |
| 403 | `FORBIDDEN` | the key is missing, or a key holder decides a step that is not theirs (AC3, AC25), or HR decides their own request (AC5) | planned |
| 403 | `ACT_AS_BLOCKED` | an act-as token on a write | planned |
| 404 | `NOT_FOUND` | the id is missing or outside the read scope | planned |
| 409 | `CONFLICT` | a parallel decision lost (AC6), or the request is not `PENDING` | planned |
| 409 | `IDEMPOTENCY_CONFLICT` | the same key with another body | planned |
| 413 | `FILE_TOO_LARGE` | a file above 5 MiB | planned |
| 422 | `VALIDATION_ERROR` | a malformed field, an unknown field, a missing key | planned |
| 422 | `INSUFFICIENT_BALANCE` | the hold exceeds the available balance (BR16) | planned |
| 422 | `BACKDATE_LIMIT` | the start is past the limit (BR12) | planned |
| 422 | `ATTACHMENT_REQUIRED`, `ATTACHMENT_INVALID` | BR13 | planned |
| 422 | `OVERLAP` | BR15 | planned |
| 422 | `NO_APPROVER` | BR4 | planned |
| 422 | `NO_WORK_DAY` | the range has no work day (leave BR9) | planned |
| 422 | `TYPE_NOT_ALLOWED` | gender or an inactive type (leave BR13) | planned |
| 422 | `PATTERN_NOT_ALLOWED`, `DATE_PAST` | `DAY_CHANGE` rules (BR19) | planned |
| 422 | `DUPLICATE_REQUEST`, `DEADLINE_PASSED` | attendance kinds (BR10) | planned |
| 422 | `RESUBMIT_LIMIT`, `DAY_PASSED` | BR9, BR17 | planned |
| 422 | `EMPLOYEE_INACTIVE` | the employee is not active | planned |
| 429 | `RATE_LIMITED` | create and decision routes (QA black box case) | planned |
| 500 | `INTERNAL_ERROR` | an applier failed (the approval rolled back, BR8) | planned |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-24 | New path file `permohonan.yaml` and component file; new permission keys; `attendance` ports become implemented | no | plan not written yet |
