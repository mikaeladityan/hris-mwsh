# Activity log — API

Base path: `/api/app/activity-logs`. Route: `apps/api/src/modules/application/activity-log/activity-log.route.ts`.
Contract: `packages/shared/src/activity-log/activity-log.schema.ts`. Envelope and casing: `apps/api/docs/CONVENTIONS.md`.

| Method and path | Purpose | Permission | Success | Errors | Status |
|---|---|---|---|---|---|
| `GET /` | List and filter (`QueryActivityLogSchema`); response `ResponseActivityLogListSchema` | `activity_log:read` | 200 | 401, 403, 422 | implemented |
| `POST /clean` | Enqueue a manual clean (`RequestActivityLogSchema`) | `activity_log:clean` | 202 `{ jobId }` | 401, 403, 409 `CONFLICT` (a clean runs), 422 `VALIDATION_ERROR` | implemented |
| `GET /clean/:jobId` | Status of a clean job and its deleted count | `activity_log:clean` | 200 | 401, 403, 404, 422 | implemented |

## Change of `POST /clean` (implemented, BR5, H06 breaking)

- `RequestActivityLogSchema` accepts only `mode: "olderThan"` with an integer `days` in the range of [README BR5](README.md#business-rules).
- `mode: "all"` is refused with 422 `VALIDATION_ERROR`.
- The schema keeps `mode` as a literal, so the body shape of the web app stays the same.
- Consumers: the clean dialog (`ui.md`). No external caller.

## Change of `GET /` (implemented, bounded list count)

Plan: [2026-11-25-activity-log-bounded-count](../../plans/2026-11-25-activity-log-bounded-count.md).

- Order: `created_at` newest first, then `id` highest first ([README BR7](README.md#business-rules)). The query has no sort parameter.
- `total`: the number of matching rows, at most 10,000 (`MAX_LIST_WINDOW`).
- `total_capped` (new, boolean, optional in the schema so the change stays additive; the API always sends it): true when more than 10,000 rows match. Without `search` or `email`, the service counts at most 10,001 rows; with them, it counts every match through the trigram index ([README BR8, BR9](README.md#business-rules)).
- Additive change (H06): `ResponseActivityLogListSchema` is not `.strict()`. Consumer: the list screen `/activity-log` (`ui.md`). No other caller.
- `search` and `email` accept at most 100 characters; a longer value answers 422 `VALIDATION_ERROR` (S22, CODE review be r1 F1).
- Unchanged: the other query parameters, the list window 422, and the permission.

## Removed

- No endpoint ever exposed the semiannual wipe. The job is removed (`flow.md`).

## Delta: company access scope (implemented, design 2026-12-22)

Rules: [README → Delta](README.md#delta-company-access-scope-discovery-2026-12-22-branch-featurecompany-access-scope-tier-full).
The permission keys do not change. Every item is `implemented`. The paging keeps `page` and `take` (no cursor): for a
reader without the all-companies scope, each company statement reads `skip + take` rows and Go merges them in the order
`created_at DESC, id DESC` (see [`data.md`](data.md), decision D02-A). The OpenAPI operations of the two clean routes name
`company:access:all` in `x-permission-also`.

| Method and path | Change | Permission | Success | Errors | Status |
|---|---|---|---|---|---|
| `GET /` | Rows follow BR-L2 and BR-L3. Each item gets `company_code` (string or `null`). `total` and `total_capped` count visible rows (BR-L4) | `activity_log:read` | 200 | 401, 403, 422 | implemented |
| `POST /clean` | New second guard `company:access:all` (BR-L6). Chain: key, then all-key | `activity_log:clean` and `company:access:all` | 202 `{ jobId }` | 401, 403, 409, 422 | implemented |
| `GET /clean/{jobId}` | Same second guard | `activity_log:clean` and `company:access:all` | 200 | 401, 403, 404, 422 | implemented |

- `company_code` is the code of the company of the row, from a join at read time. It is `null` for an untagged row and for a
  row whose company no longer exists. A non-all reader sees only rows of companies in its scope, so it never reads a code
  outside its scope. Order of the fields: after `created_at`, additive (H06).
- No query parameter is added (Q2: column only, no filter). The existing filters apply inside the scope (BR-L4).
- A list has no id route, so no 404 applies; a hidden row only leaves the list (ADR 0035 point 5).
- Consumers: the list screen `/activity-log` (`ui.md`). No other caller.

## Contract changes (company access scope)

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | Additive: `company_code` on the list item. Behavior change: a holder of `activity_log:clean` without `company:access:all` gets 403 on the clean routes (was 202 or 200); a reader without the all-companies scope sees fewer rows. The web app is the only client and hides the clean button ([`ui.md`](ui.md)) | no | planned (plan path TBD <!-- verify: feature-plan -->) |

Old fields of the list item: all kept.
