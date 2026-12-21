# <Module name> — API

After the contract lock, the source of truth is `@hris/shared`
(`packages/shared/src/<module>/`) and the route files in
`apps/api/src/modules/application/<module>/`. This file lists endpoints, permissions, and error
cases. It does not copy Zod fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
Before a plan tests an empty value, write its JSON form here: `null`, a missing key, or `""` (L482).

| Method | Path | Purpose | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/api/app/<base-path>` | List, page and take (D10) | `<module>:<feature>:read` | 200 | 401, 403 | planned |
| POST | `/api/app/<base-path>` | Create | `<module>:<feature>:create` | 201 | 401, 403, 409, 422 | planned |
| POST | `/api/app/<base-path>/import` | Import file as a BullMQ job | `<module>:<feature>:import` | 202 | 401, 403, 413, 422 | planned |

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1–100 | 1, 20 |
| `sortBy` | enum of sortable columns (D05) | `updated_at` |
| `sortOrder` | `asc`, `desc` | `desc` |

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 409 | `CONFLICT` | <unique rule> | planned |
| 422 | `VALIDATION_ERROR` | <rule> | planned |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| YYYY-MM-DD | <change> | no | [plan](../../plans/YYYY-MM-DD-<topic>.md) |
