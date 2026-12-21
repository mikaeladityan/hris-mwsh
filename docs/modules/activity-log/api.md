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
