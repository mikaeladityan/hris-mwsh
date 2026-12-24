# Overtime — API

Base `/api/app/overtime`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/overtime.yaml` and the route file `apps/api/internal/modules/overtime/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md). Screens: [ui.md](ui.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `planned` (no plan file yet).

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **Exception** (same as attendance A13 and [`permohonan` api.md](../permohonan/api.md)): the routes under `/me/` chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. Each `/me/` handler reads the employee from the token and never from the request (own rows only). Routes that accept several keys use `RequireAnyPerm` (`platform/httpx/middleware/perm.go:28`); the service narrows the scope by the key that matched. Every mutating endpoint writes the activity log in the same transaction (S02). Every body refuses an unknown field with 422. A mutation takes an `idempotency_key` (UUID) (S11). A missing key gives 422. The server never reads `status`, `day_type`, `minutes`, `credit_units`, `approver`, or a step from the body (AB8).

**Act-as.** Every writing route carries `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED` and nothing is written.

**Empty values.** An optional field that is empty is a missing key. `note` is a missing key or a string of 1 to 500 characters; `""` gives 422.

**Ports (no HTTP).** `attendance` reads this module through `attendanceports.OvertimeOrderReader` (BR10). `overtime` reads effective punches from `attendance` and the work days from `plannedwork` through ports, and calls `leave` through `timeoffports.CompCreditor`. These are not endpoints.

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/orders` | Own orders, `status`, keyset `cursor`, `limit` ≤ 100. Consumer: `/me/permohonan/lembur` | none (own rows) | 200 | 401, 422 | planned |
| GET | `/me/orders/{id}` | Own order with steps. Another owner gives 404. Consumer: `/me/permohonan/lembur/$id` | none (own rows) | 200 | 401, 404 | planned |
| POST | `/me/orders/{id}/accept` | Accept an own `APPROVED` order (`ACTIVE`). Stores the time and the account. Consumer: accept dialog | none (own rows) | 200 (200 for a replay) | 401, 403 (act-as), 404, 409, 422 | planned |
| POST | `/me/orders/{id}/decline` | Decline an own `APPROVED` order (`DECLINED`), optional `note`. Consumer: decline dialog | none (own rows) | 200 (200 for a replay) | 401, 403 (act-as), 404, 409, 422 | planned |
| GET | `/orders` | Order list: `page`, `take` ≤ 100 (default 25), `tab` (`all`, `waiting`), `status`, `employee_id`, `from`, `to`, `day_type`, `sortBy`, `sortOrder`. Scope by the matched key (BR15). Consumer: `/lembur/perintah` | `overtime:order:create`, `overtime:order:approve`, or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | planned |
| GET | `/orders/{id}` | Order with steps and realization. Out of scope and missing give the same 404 body. Consumer: `/lembur/perintah/$id` | same as the list | 200 | 401, 403, 404 | planned |
| POST | `/orders/preview` | Derive the day type and the minutes, check the caps and the overlap, return `week_minutes_used`. Writes nothing. Consumer: create panel | `overtime:order:create` | 200 | 401, 403, 404, 422 | planned |
| POST | `/orders` | Create an order for a direct report. Starts the workflow, notifies. Consumer: create panel | `overtime:order:create` | 201 (200 for a replay) | 401, 403 (not a direct report, act-as), 404, 409, 422 | planned |
| POST | `/orders/{id}/cancel` | Cancel before the window start (`PENDING`, `APPROVED`, or `ACTIVE`). Creator or Admin. Consumer: `/lembur/perintah/$id` | `overtime:order:create` | 200 | 401, 403 (act-as), 404, 409 | planned |
| POST | `/orders/{id}/decisions` | Decide the current step (`APPROVE` or `REJECT`, optional `note`). The approver is not the creator. Consumer: decision dialog | `overtime:order:approve` | 200 (200 for a replay) | 401, 403 (not the approver, act-as), 404, 409, 422 | planned |
| GET | `/lookups/employees` | Direct reports for the create panel (id, number, name). Consumer: create panel | `overtime:order:create` | 200 | 401, 403 | planned |
| GET | `/realizations` | HR list, `page`, `take`, `tab` (`pending`, `done`). Consumer: `/lembur/verifikasi` | `overtime:verify` or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | planned |
| GET | `/realizations/{id}` | One realization with punches and the verification history. Consumer: `/lembur/verifikasi/$id` | `overtime:verify` or `overtime:read` | 200 | 401, 403, 404 | planned |
| POST | `/realizations/{id}/verifications` | Verify: `verified_minutes` (0 up to the proposal), `reason`. HR cannot verify own overtime. Consumer: verify form | `overtime:verify` | 201 (200 for a replay) | 401, 403 (own record, act-as), 404, 409, 422 | planned |
| GET | `/holiday-work` | HR list, `page`, `take`, `tab` (`pending`, `done`). Consumer: `/lembur/hari-libur` | `overtime:holiday-work:validate` or `overtime:read` (`RequireAnyPerm`) | 200 | 401, 403, 422 | planned |
| POST | `/holiday-work/{id}/decisions` | `APPROVE` (writes the credit through the port in the same transaction) or `REFUSE` (note required). HR cannot decide own record. Consumer: holiday work dialog | `overtime:holiday-work:validate` | 200 (200 for a replay) | 401, 403 (own record, act-as), 404, 409, 422 | planned |

New permission keys for `permissions.yaml` (five): `overtime:order:create`, `overtime:order:approve`, `overtime:read`, `overtime:verify`, `overtime:holiday-work:validate`. The route `GET /orders` accepts three of them, and the service chooses the scope: `create` reads the subordinate tree, `approve` reads orders with a step for the caller, `read` reads the company access list.

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 25 |
| `tab` | `all`, `waiting` (orders), `pending`, `done` (realizations and holiday work) | first tab |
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
| `NOT_DIRECT_REPORT` | 403 | The employee is not a direct report of the caller (BR1, AC19) |
| `SELF_DECISION` | 403 | The decider is the creator, or HR verifies or decides own record (AB2) |
| `ORDER_NOT_APPROVED` | 409 | Accept or decline of an order that is not `APPROVED` (AC7) |
| `ORDER_STARTED` | 409 | Cancel after the window start (AC18) |
| `ALREADY_DECIDED` | 409 | A step or record already decided (AB9) |
| `VERIFY_ABOVE_PROPOSAL` | 422 | `verified_minutes` above the proposal (AC11) |
| `CREDIT_FAILED` | 409 | The `leave` port failed. The record stays `PROPOSED` (AC16) |

## Contract notes (H06)

- Times on the wire are ISO 8601 UTC. The form converts local clock times with the work location zone before the call.
- The enums in the spec match the CHECK lists in [data.md](data.md) (L261).
- `OvertimeOrderReader` is a Go port. It adds no route (AB10).
