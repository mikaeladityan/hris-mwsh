# Overtime — API

Base `/api/app/overtime`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/overtime.yaml` and the route file `apps/api/internal/modules/overtime/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md). Screens: [ui.md](ui.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **S01 exception, a rule change.** The catalog (`backend-dev-flow/references/rules.md:153`, `references/rules/security.md:50`) limits the no-`RequirePerm` exception to eight named attendance routes. This design adds exactly four routes to that list and to the BSEC001 allow-list: `GET /api/app/overtime/me/orders`, `GET /api/app/overtime/me/orders/{id}`, `POST /api/app/overtime/me/orders/{id}/accept`, and `POST /api/app/overtime/me/orders/{id}/decline`. They chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. The plan has a task "S01 and BSEC001 list change" reviewed by another model family. Each handler reads the employee from the token and never from the request. Tests per route: 401, and own-row isolation (another employee's order gives 404). Routes that accept several keys use `RequireAnyPerm` (`platform/httpx/middleware/perm.go:28`); the service narrows the scope by the key that matched. Every mutating endpoint writes the activity log in the same transaction (S02). Every body refuses an unknown field with 422. A mutation takes an `idempotency_key` (UUID) (S11). A missing key gives 422. The server never reads `status`, `day_type`, `minutes`, `credit_units`, `approver`, or a step from the body (AB8).

**Act-as.** Every writing route carries `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED` and nothing is written.

**Empty values.** An optional field that is empty is a missing key. `note` is a missing key or a string of 1 to 500 characters; `""` gives 422.

**Ports (no HTTP).** `attendance` reads this module through `attendanceports.OvertimeOrderReader` (BR10). `overtime` reads effective punches from `attendance` and the work days from `plannedwork` through ports, and calls `leave` through `timeoffports.CompCreditor`. These are not endpoints.

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/orders` | Own orders, `chip` (`all`, `to_accept`, `active`, `done`: defined in [ui.md](ui.md)), keyset `cursor`, `limit` ≤ 100. Consumer: `/me/permohonan/lembur` | none (own rows) | 200 | 401, 422 | implemented |
| GET | `/me/orders/{id}` | Own order with steps and `row_version` (the version that accept and decline send as `expected_version`). Another owner gives 404. Consumer: `/me/permohonan/lembur/$id` | none (own rows) | 200 | 401, 404 | implemented |
| POST | `/me/orders/{id}/accept` | Accept an own `APPROVED` order (`ACTIVE`) before the window start. Body: `expected_version`, `idempotency_key`. Stores the time and the account. Consumer: accept dialog | none (own rows) | 200 (200 for a replay) | 401, 403 (act-as), 404, 409 (status, stale version, or after the start), 422, 429 | implemented |
| POST | `/me/orders/{id}/decline` | Decline an own `APPROVED` order (`DECLINED`) before the start, optional `note`. The service stores a given `note` in `overtime_orders.decline_note` (amendment A8). No response returns it, because no screen shows it. Same body rule. Consumer: decline dialog | none (own rows) | 200 (200 for a replay) | 401, 403 (act-as), 404, 409, 422, 429 | implemented |
| GET | `/orders` | Order list: `page`, `take` ≤ 100 (default 25), `search` (employee name or number, server side before paging), `status`, `employee_id`, `from`, `to`, `day_type`, `sortBy`, `sortOrder`. The scope is the union of the rights of the caller's keys, every branch cut by the company access list and merged without duplicates before the count and the paging (BR15). The list always answers 200 and never reveals a hidden row. Consumer: `/lembur/perintah` | `overtime:order:create`, `overtime:order:approve`, or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | implemented |
| GET | `/orders/{id}` | Order with steps, `row_version` (the version that cancel sends as `expected_version`), and realization. Out of scope and missing give the same 404 body. Consumer: `/lembur/perintah/$id` | same as the list | 200 | 401, 403, 404 | implemented |
| POST | `/orders/preview` | Take `employee_id`, `window_start`, `window_end` (UTC). Derive `work_date`, the day type, and the minutes, check the schedule overlap, the daily and weekly sums, and the overlap with other orders. Returns the day and week totals. Writes nothing. Consumer: create panel | `overtime:order:create` | 200 | 401, 403, 404, 422, 429 | implemented |
| POST | `/orders` | Create an order for a direct report on the date of the window start. Starts the workflow, notifies. Consumer: create panel | `overtime:order:create` | 201 (200 for a replay) | 401, 403 (not a direct report, act-as), 404, 409, 422, 429 | implemented |
| POST | `/orders/{id}/cancel` | Cancel before the window start (`PENDING`, `APPROVED`, or `ACTIVE`). The creator only. Body: `expected_version`, `idempotency_key`. Consumer: `/lembur/perintah/$id` | `overtime:order:create` | 200 (200 for a replay) | 401, 403 (not the creator, act-as), 404, 409, 429 | implemented |
| GET | `/lookups/employees` | Direct reports on `work_date` (query param `work_date`, required) for the create panel: id, number, name, and `time_zone` of the work location on that date. The list changes when the date changes. Consumer: create panel | `overtime:order:create` | 200 | 401, 403, 422 | implemented |
| GET | `/realizations` | HR list, `page`, `take`, `tab` (`pending`, `done`). Consumer: `/lembur/verifikasi` | `overtime:verify` or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | implemented |
| GET | `/realizations/{id}` | One realization with `worked_intervals` (every attendance pair the proposal used), `proposed_minutes`, the current `revision_no`, and the verification history. Consumer: `/lembur/verifikasi/$id` | `overtime:verify` or `overtime:read` | 200 | 401, 403, 404 | implemented |
| POST | `/realizations/{id}/verifications` | Verify: `verified_minutes` (0 up to the proposal), `reason` (required when the value differs from the proposal or the row corrects an earlier revision, 422 otherwise), `expected_revision` (0 for the first verification), `idempotency_key`. A stale revision gives 409 `STALE_VERSION`. HR and Admin cannot verify own overtime. Consumer: verify form | `overtime:verify` | 201 (200 for a replay) | 401, 403 (own record, act-as), 404, 409, 422, 429 | implemented |
| GET | `/holiday-work` | HR list, `page`, `take`, `tab` (`pending`, `done`). Consumer: `/lembur/hari-libur` | `overtime:holiday-work:validate` or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | implemented |
| POST | `/holiday-work/{id}/decisions` | `APPROVE` (writes the credit through the port in the same transaction) or `REFUSE` (`note` required, 10 to 500 characters; `APPROVE` takes an optional `note` of 1 to 500 characters). The record must be `PROPOSED` after the row lock (409 otherwise). The body carries `expected_proposal_revision`: another value gives 409 `STALE_PROPOSAL` with the current units. A record that still waits for a realization of another qualifying order gives 409 `REALIZATION_PENDING`. The response of `GET /holiday-work` returns `proposal_revision` and `ready` on every row (the catalog has no detail route for holiday work; the dialog uses the list row, to4-s0-F8). `REALIZATION_PENDING` applies to both `APPROVE` and `REFUSE`. A `STALE_PROPOSAL` or `REALIZATION_PENDING` answer makes the client reload the list row. HR cannot decide own record. Admin may (AC17). Takes `idempotency_key`. Consumer: holiday work dialog | `overtime:holiday-work:validate` | 200 (200 for a replay) | 401, 403 (own record for HR, act-as), 404, 409, 422, 429 | implemented |

**Decisions on an order** have no route in this file. They run in the shared Antrean Persetujuan: the routes `GET /api/app/permohonan/inbox`, `GET /api/app/permohonan/inbox/overtime-orders/{id}`, and `POST /api/app/permohonan/inbox/overtime-orders/{id}/decisions` ([`permohonan` api.md](../permohonan/api.md)) call this module through the platform port `approvalinbox.Source` (kind `OVERTIME_ORDER`). The list route accepts any of the four queue keys `permohonan:approve`, `permohonan:hr-step:approve`, `overtime:order:approve`, or `overtime:hr-step:approve` (`RequireAnyPerm`). The overtime detail route and the overtime decision route accept `overtime:order:approve` or `overtime:hr-step:approve` (to3-s1-F6). Each source cuts the rows by the keys, the company access list, and the step of the caller. An account that holds only `overtime:read` sees no queue item. The port methods are `ListWaiting`, `Get`, and `Decide`. This module implements them and applies the same rules as in [flow.md](flow.md) §3. The port is internal: it adds no route here (AB10).

New permission keys for `permissions.yaml` (six): `overtime:order:create`, `overtime:order:approve` (opens the queue items of orders), `overtime:hr-step:approve` (decides the HR step, held by HR, not by an Atasan), `overtime:read`, `overtime:verify`, `overtime:holiday-work:validate`. The route `GET /orders` accepts `create`, `approve`, or `read`. The service builds the union of the rights, and cuts every branch by the company access list: `create` reads the subordinate tree, `approve` reads orders that have a step for the caller (the snapshot of the step, not the tree at the read date), `read` reads the company access list.

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 25 |
| `tab` | `pending`, `done` (realizations and holiday work) | first tab |
| `search` | 2 to 100 characters (orders), employee name or number | none |
| `status` | the order status enum | all |
| `employee_id`, `from`, `to` | uuid, date, date (`from` ≤ `to`, at most 366 days) | none |
| `day_type` | `WORKDAY`, `WEEKLY_REST`, `PUBLIC_HOLIDAY` | all |
| `sortBy` | `work_date`, `created_at` (D05) | `work_date` |
| `sortOrder` | `asc`, `desc` | `desc` |

The own list uses `cursor` (opaque) and `limit` (1–100, default 30).

## Error cases (names, not text)

| Code | Status | When |
|---|---|---|
| `OVERTIME_DAILY_LIMIT` | 422 | A workday order above `overtime.max_minutes_per_day` (BR5) |
| `OVERTIME_WEEKLY_LIMIT` | 422 | The weekly sum would pass `overtime.max_minutes_per_week` (BR5) |
| `NOT_ELIGIBLE` | 422 | `overtime.eligible` is false for the employee (BR3) |
| `OVERLAP` | 422 | The window overlaps a `PENDING`, `APPROVED`, or `ACTIVE` order (BR7). The exclusion constraint maps to this code |
| `PAST_DATE` | 422 | `work_date` is before today (BR1) |
| `INSIDE_SCHEDULE` | 422 | The window overlaps a planned window, in full or in part, of any date it touches or of the day before its start, for any day type (BR1, AC29). Preview and create use the same range check |
| `STALE_PROPOSAL` | 409 | `expected_proposal_revision` of a holiday work decision is not the current one (BR11) |
| `REALIZATION_PENDING` | 409 | A qualifying order of the same date has no realization yet, so the record is not ready (BR11) |
| `WORK_DATE_MISMATCH` | 422 | The body `work_date` differs from the local date of `window_start` (BR1) |
| `STALE_VERSION` | 409 | `expected_version` or `expected_revision` is not the current one (AB9) |
| `IDEMPOTENCY_CONFLICT` | 409 | The same `idempotency_key` with a different payload hash (S11) |
| `NOT_DIRECT_REPORT` | 403 | The employee is not a direct report of the caller (BR1, AC19) |
| `SELF_DECISION` | 403 | The decider is the creator, or HR or Admin verifies own realization, or HR decides own holiday work record. Admin is allowed only on a holiday work record (AB2, AC17) |
| `ORDER_NOT_APPROVED` | 409 | Accept or decline of an order that is not `APPROVED` (AC7) |
| `ORDER_STARTED` | 409 | Cancel after the window start (AC18) |
| `ALREADY_DECIDED` | 409 | A step or record already decided (AB9) |
| `VERIFY_ABOVE_PROPOSAL` | 422 | `verified_minutes` above the proposal (AC11) |
| `CREDIT_FAILED` | 409 | The `leave` port failed. The record stays `PROPOSED` (AC16) |

## Contract notes (H06)

- Times on the wire are ISO 8601 UTC. The form converts local clock times with the work location zone before the call.
- The enums in the spec match the CHECK lists in [data.md](data.md) (L261).
- `OvertimeOrderReader` is a Go port. It adds no route (AB10).
- Each response that shows `window_start` and `window_end` to someone other than the owner carries a required, read-only `time_zone` (an IANA name): `GET /orders`, `GET /orders/{id}`, `GET /realizations`, `GET /realizations/{id}`, and `GET /inbox/overtime-orders/{id}`. It is the work location zone of the employee on the work date. The page shows the times in this zone, not in the zone of the viewer. The server reads the zone from the work location on the work date (`platform/placement` or the existing location zone reader). The own order routes (`/me/orders`) also carry `time_zone` (Amendment A2), because an order of a past date can have another zone than the zone of today. `GET /orders/{id}` carries a read-only `can_cancel` (Amendment A2): true only for the creator who still holds the effective `overtime:order:create` permission (a creator who lost the key gets `false` here and 403 on cancel), in `PENDING`, `APPROVED`, or `ACTIVE`, before the window start, outside an act-as session. `GET /holiday-work` shows dates and `decided_at` only, so it has no field. Amendment of 2026-12-25 (additive for a client, see the table below).

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-25 | Add required `time_zone` to `OvertimeOrderRow`, `ResponseOvertimeOrder`, `OvertimeRealizationRow`, `ResponseOvertimeRealization`, and `ResponsePermohonanInboxOvertimeOrder` | no (response field; the handlers do not exist yet) | `docs/plans/2026-12-24-time-off.md` → Amendment A1 |
| 2026-12-25 | Add required read-only `can_cancel` to `ResponseOvertimeOrder`, and required read-only `time_zone` to `OvertimeMyOrderRow` and `ResponseOvertimeMyOrder` | no (response field; the handlers do not exist yet) | `docs/plans/2026-12-24-time-off.md` → Amendment A2 |
