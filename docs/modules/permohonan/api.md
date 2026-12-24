# Permohonan — API

Base `/api/app/permohonan`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/permohonan.yaml` and the route file `apps/api/internal/modules/permohonan/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md). Screens: [ui.md](ui.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `planned ([plan](../../plans/2026-12-24-time-off.md))`.

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **Exception** (same as attendance A13): the eight routes below with the path prefix `/me/` chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. Each `/me/` handler reads the employee from the token and never from the request (own rows only). The BSEC001 list names these routes one by one, with no wildcard: `GET /me/form-options`, `POST /me/requests/preview`, `POST /me/requests`, `GET /me/requests`, `GET /me/requests/{id}`, `POST /me/requests/{id}/cancel`, `POST /me/requests/{id}/cancellations`, `GET /me/requests/{id}/attachments/{aid}`. A new `/me/` route needs a change of the list in the same plan task.

**Decision key rules.** `permohonan:approve` opens the queue and decides a step that names the caller (an `ATASAN` step). `permohonan:hr-step:approve` decides an HR step. The two keys are distinct. A decision checks in this order (to4-s1-F2): 1) identity, the operation permission, and the company access list now; 2) the stored command by `(account, scope, idempotency key)`: a replay (same key, target, and hash) returns the stored result with 200 and stops, also after the request left `PENDING` and the active step is gone; 3) only for a **new** command: the request is `PENDING` after the header lock, the submitted `step_order` equals the active step, the caller is the step approver (`resolved_approver_employee_id` or the key), and the caller is neither the requester nor the creator (both step kinds, BR5). Test: an HR-step-only holder repeats the final approval after the answer was lost and gets 200 (AC29). A decision carries `step_order` and an `idempotency_key`. The three queue routes accept the keys of both modules; see the endpoint rows. Every mutating endpoint writes the activity log in the same transaction (BR22, S02). Every body refuses an unknown field with 422. A mutation takes an `idempotency_key` (UUID) in the body or the multipart payload (S11). A missing key gives 422. The server never reads `status`, `units`, `approver`, or `kind` attributes from the body (AB7). It reads `step_order` only as a **precondition** (the step the approver saw): the server takes the current step and its approver from the database and compares the submitted value with it (409 `STALE_STEP` on a difference). The body never chooses the step or the approver (to3-s2-F7).

**Act-as (AB13).** Every writing route (create, cancel, cancellation, decision) carries `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED` and nothing is written.

**Empty values.** An optional field that is empty is a missing key. `note` is a missing key or a string of 1 to 500 characters; `""` gives 422. `previous_request_id` is a missing key for a first request. `end_date` of a time off request is a missing key for a one-day request (the server sets it equal to `start_date`).

**Multipart.** Create is `multipart/form-data`: a part `payload` (JSON) and up to 3 parts `files`. A request with no file may send plain JSON. The server checks size (5 MiB), MIME type, and magic bytes (skill `file-upload`).

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/form-options` | Types the employee may use with their limits (`max_days`, `backdate_limit`, `half_day`, `document_rule`), the attendance kinds, and whether `DAY_CHANGE` is allowed (FIXED or FLEXIBLE). Reads `leave` through a port. Consumer: `/me/permohonan/baru` | none (own rows) | 200 | 401 | planned |
| POST | `/me/requests/preview` | Count the days, hold check (no write), `attachment_required` (the form must ask for a file) and `attachment_allowed` (the type has a document rule, so an optional file is accepted before the threshold is met, to3-s2-F10), `available_units`. Writes nothing. Consumer: the balance hint | none (own rows) | 200 | 401, 422, 429 | planned |
| POST | `/me/requests` | Create a request (`TIME_OFF`, `DAY_CHANGE`, `ATTENDANCE`) with optional `previous_request_id` (the server first looks the parent up inside the requester's own rows. A parent of another employee and an unknown id give the same 422 `RESUBMIT_INVALID`, so no history leaks. Only for an own parent the chain is checked: a parent that already has a parent, the chain R1 → R2 → R3, gives 422 `RESUBMIT_LIMIT`; an own parent that is not `REJECTED` or not of the same kind and type gives 422 `RESUBMIT_INVALID`; to3-s2-F8). Holds the balance for `TIME_OFF` only when the type deducts `ANNUAL` or `COMPENSATORY`. Consumer: create form | none (own rows) | 201 (200 for a replay) | 401, 403 (act-as), 409, 413, 422, 429 | planned |
| GET | `/me/requests` | Own requests, `status`, `page`, `take` ≤ 100. Consumer: `/me/permohonan` | none (own rows) | 200 | 401, 422 | planned |
| GET | `/me/requests/{id}` | Own request detail with steps. Another owner gives 404. Consumer: `/me/permohonan/$id` | none (own rows) | 200 | 401, 404 | planned |
| POST | `/me/requests/{id}/cancel` | Cancel an own `PENDING` request. Releases the hold. Takes `idempotency_key`. Consumer: cancel dialog | none (own rows) | 200 (200 for a replay) | 401, 403 (act-as), 404, 409, 422, 429 | planned |
| POST | `/me/requests/{id}/cancellations` | Open a cancellation request for future days of an own `APPROVED` `TIME_OFF` or `DAY_CHANGE`. The body names the chosen claims (dates) and takes `idempotency_key`; a chosen day that is already past at submit gives 422 `DAY_PASSED` (AC17). A day that was valid at submit and becomes released or passed before approval gives 409 at approval, and nothing changes (AC28). At submit, a chosen day that is already released gives 409. Consumer: cancel sheet | none (own rows) | 201 (200 for a replay) | 401, 403 (act-as), 404, 409, 422, 429 | planned |
| GET | `/me/requests/{id}/attachments/{aid}` | Short presigned URL (60 s) of an own attachment. Another owner gives 404. Consumer: detail | none (own rows) | 200 | 401, 404 | planned |
| GET | `/inbox` | Worklist. `tab=waiting`: steps that name the caller as the resolved approver or a key holder of the current step, plus overtime order items that the `platform/approvalinbox` sources return (`kind = OVERTIME_ORDER`). `tab=team`: requires `permohonan:approve` on the server (another caller gets 403 `FORBIDDEN` and no row), and shows requests of the whole subordinate tree (direct and indirect) with `status`, `kind`, `employee_id`, `from`, `to`, `page`, `take` ≤ 100 (default 25). The response holds `waiting_count` and `team_count`, so both tab counts come from one call. `waiting_count` is `null` whenever `partial = true`, whichever operation failed (`ListWaiting` or `CountWaiting` of any source the caller may read), and never a sum of the sources that answered (to6-s0-F2, to7-s0-F1). A response with `partial = false` always has a number. `team_count` is `null` (the key stays) for a caller without `permohonan:approve`, so a holder of an HR-step or overtime key alone learns nothing about the subordinate tree (to3-s2-F4, to3-s3-F2). Rows of `permohonan` appear for a holder of `permohonan:approve` or `permohonan:hr-step:approve`. Overtime rows appear for a holder of `overtime:order:approve` or `overtime:hr-step:approve`. `waiting_count` and `team_count` count only the sources that the caller may see. The merged page is ordered by `submitted_at` descending, then source name, then id (a total order). For page `p` and take `n`, each source returns its first `p × n` items in that order, the queue merges them and returns the slice of positions `(p−1)×n` to `p×n`, so a direct jump to page 2 works and equal times never swap. The rows the service loads per request are bounded: `page × take` must not exceed 1,000 (the merge window), and a larger value gives 422 `PAGE_TOO_DEEP` before any source is called. Each source runs a `LIMIT` query, never a full read (S22, to3-s2-F9, to3-s3-F5). Continuation past the window (to4-s1-F6): a complete response holds `next_cursor` (opaque: the `submitted_at`, source name, and id of the last row). When a source the caller may read fails, the response has `partial = true`, the failed sources, and **no** `next_cursor`; the client repeats the same request (to5-s0-F3). A cursor is therefore never placed after a position that a failed source did not report, and the request accepts `cursor` **instead of** `page`. With a cursor each source returns its first `take` items strictly after that position in the same total order, so the cost is `take` rows per source and the queue reaches any depth: the oldest task after 1,000 newer ones is reachable by following `next_cursor`, without deciding another task. `cursor` and `page` together give 422. Tests on a large queue: page 41 with take 25 (1,025) gives 422, page 10 with take 100 (1,000) gives 200 with a stable order, and following `next_cursor` from that page returns the 1,001st task. The total is the sum of the source counts. Consumer: `/permohonan/persetujuan` | any of `permohonan:approve`, `permohonan:hr-step:approve`, `overtime:order:approve`, `overtime:hr-step:approve` (`RequireAnyPerm`; each source cuts the rows by its own keys) | 200 | 401, 403, 422 | planned |
| GET | `/inbox/overtime-orders/{id}` | Detail of one overtime order item through the port `approvalinbox.Source.Get`. Same scope rules as `/requests/{id}`. Consumer: `/permohonan/persetujuan/lembur/$id` | `overtime:order:approve` or `overtime:hr-step:approve` (`RequireAnyPerm`; the overtime source checks the step) | 200 | 401, 403, 404 | planned |
| POST | `/inbox/overtime-orders/{id}/decisions` | Decide an overtime order step through `approvalinbox.Source.Decide`. Body as `/requests/{id}/decisions`. The overtime module checks the step key (`overtime:order:approve` for an `ATASAN` step, `overtime:hr-step:approve` for an HR step). Consumer: decision dialog | `overtime:order:approve` or `overtime:hr-step:approve` (`RequireAnyPerm`; the source decides by the step) | 200 | 401, 403 (not the approver, act-as), 404, 409, 422, 429 | planned |
| GET | `/requests` | HR list in the company access list. Same filters, paged. Consumer: `/permohonan` | `permohonan:read` | 200 | 401, 403, 422 | planned |
| GET | `/requests/{id}` | Detail with steps, the per-kind change details (new hours, attendance values, cancellation dates) and the balance snapshot. Readable inside the read scope: a holder of `permohonan:read`; a holder of `permohonan:approve` for a request of the subordinate tree or a request whose step names the caller; or a holder of `permohonan:hr-step:approve` for a request whose current HR step waits for the caller inside the company access list (to3-s2-F3, to3-s3-F1). An indirect report gives 200 read only. Out of scope and missing give the same 404 body. Consumer: `/permohonan/persetujuan/$id`, `/permohonan/$id` | `permohonan:read`, `permohonan:approve`, or `permohonan:hr-step:approve` (`RequireAnyPerm`) | 200 | 401, 403, 404 | planned |
| GET | `/requests/{id}/attachments/{aid}` | Presigned URL (60 s) for a reader inside scope. Same read scope as `/requests/{id}`, including the HR-step holder of the active step. Writes one activity line for every URL issued to a reader who is not the owner (BR22). The own read on `/me/` is not audited | `permohonan:read`, `permohonan:approve`, or `permohonan:hr-step:approve` | 200 | 401, 403, 404 | planned |
| POST | `/requests/{id}/decisions` | Decide the current step (`APPROVE` or `REJECT`, `step_order`, optional `note`, `idempotency_key`). The route checks access and looks up the command first: a replay (same key, same target, same hash) returns the stored result even after the request is no longer `PENDING`. A new command takes the header lock of a `PENDING` request, then requires `step_order` to equal the current step (409 `STALE_STEP` otherwise, nothing changes). Re-checks the attachment rule (BR13). Runs the applier in the same transaction on the last approval. Consumer: decision dialog | `permohonan:approve` for an `ATASAN` step, `permohonan:hr-step:approve` for an HR step (`RequireAnyPerm`; the service checks which one the step needs) | 200 (200 for a replay) | 401, 403 (not the approver, act-as), 404, 409, 422, 429 | planned |
| GET | `/form-options` | Types, limits, and attendance kinds for one employee (`employee_id` query). Same data as `/me/form-options`. Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 200 | 401, 403, 404 | planned |
| POST | `/requests/preview` | Preview for one employee (`employee_id` in the body). Same result as `/me/requests/preview`. Writes nothing. Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 200 | 401, 403, 404, 422, 429 | planned |
| POST | `/requests` | HR creates for an employee (`employee_id`, `on_behalf_reason`). Multipart as `/me/requests`. An employee outside the company access list gives 404. Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 201 (200 for a replay) | 401, 403, 404, 409, 413, 422, 429 | planned |
| GET | `/lookups/employees` | Employee search for the HR create form (id, number, name; company scope). Consumer: `/permohonan/buat` | `permohonan:create:onbehalf` | 200 | 401, 403 | planned |

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100; on `/inbox` also `page × take ≤ 1000` (else 422 `PAGE_TOO_DEEP`), or `cursor` (from `next_cursor`) instead of `page` | 1, 25 |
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
| 409 | `IDEMPOTENCY_CONFLICT` | the same key with another body, or the same key and body on another target request (the stored hash covers the scope, the target id, and the body) | planned |
| 409 | `STALE_STEP` | the decision names a `step_order` that is not the current step | planned |
| 413 | `FILE_TOO_LARGE` | a file above 5 MiB | planned |
| 422 | `VALIDATION_ERROR` | a malformed field, an unknown field, a missing key | planned |
| 422 | `INSUFFICIENT_BALANCE` | the hold exceeds the available balance (BR16) | planned |
| 422 | `BACKDATE_LIMIT` | the start is past the limit (BR12) | planned |
| 422 | `ATTACHMENT_REQUIRED`, `ATTACHMENT_INVALID` | BR13 | planned |
| 422 | `OVERLAP` | BR15 | planned |
| 422 | `RESUBMIT_INVALID` | the parent of a resubmit is not an own rejected request of the same kind, type, and sub-kind (BR9). A parent that already has a parent gives `RESUBMIT_LIMIT` only when the parent is an own request; a foreign or unknown parent gives `RESUBMIT_INVALID` first (to4-s1-F4) | planned |
| 422 | `NO_WORK_DAY` | the range has no work day (leave BR9) | planned |
| 422 | `TYPE_NOT_ALLOWED` | gender or an inactive type (leave BR13) | planned |
| 422 | `PATTERN_NOT_ALLOWED`, `DATE_PAST` | `DAY_CHANGE` rules (BR19) | planned |
| 422 | `DUPLICATE_REQUEST`, `DEADLINE_PASSED` | attendance kinds (BR10) | planned |
| 422 | `RESUBMIT_LIMIT`, `DAY_PASSED` | `RESUBMIT_LIMIT` only for a parent found inside the requester's own rows that already has a parent; a foreign or unknown parent always gives `RESUBMIT_INVALID` (check order of the create row, BR9, AC8). `DAY_PASSED` BR17 | planned |
| 422 | `PAGE_TOO_DEEP` | `page × take` of `/inbox` is above 1,000 (BR20) | planned |
| 422 | `EMPLOYEE_INACTIVE` | the employee is not active | planned |
| 429 | `RATE_LIMITED` | create, preview, decision, cancel, and cancellation routes, also the overtime inbox decision (QA black box case) | planned |
| 500 | `INTERNAL_ERROR` | an applier failed (the approval rolled back, BR8) | planned |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-24 | New path file `permohonan.yaml` and component file; new permission keys; `attendance` ports become implemented | no | plan not written yet |
