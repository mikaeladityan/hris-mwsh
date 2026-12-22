# Notification (bell) — API

Source of truth: `packages/contract/openapi/paths/me.yaml` and `apps/api/internal/modules/me/routes.go`. Base path
`/api/app/me/notifications`. Error envelope: `apps/api/docs/ERROR_HANDLING.md`.

| Method | Path | Purpose (consumer) | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/` | Own notifications, newest first, `page` and `take` (popover list) | none: self-service (S01); own rows (BR32) | 200 | 401; 400 or 422 query (list window, unknown field) | implemented |
| GET | `/unread-count` | Own unread count (bell badge) | same | 200 | 401 | implemented |
| POST | `/{slug}/read` | Mark one notification read (row click) | same; refused in act-as | 200, the notification | 401; 403 `ACT_AS_BLOCKED`; 404 unknown slug or another account's row (AB4, AB6) | implemented |

The account is the token account. In act-as the two GET routes stay allowed and return the target account's rows, as
the other `me` reads do. Only the POST route is refused, so an act-as session never changes the target's read state
(AC45). No route takes an account id.

## List query

| Field | Rule |
|---|---|
| `page` | 1 or more; default 1 |
| `take` | 1 to 500; default 50 |
| other fields | 422 `unrecognized_keys` |

Order: `created_at` descending, then `id` descending. `page × take` above the list window is refused.

## Response row

| Field | Source |
|---|---|
| `slug`, `type`, `title`, `message`, `link`, `read_at`, `created_at` | `notifications` |

`type` is `GENERAL` today. `link` is an in-app path or null.

## Mark read

The update carries `read_at IS NULL`. A repeat changes nothing, keeps the first `read_at`, and writes no second
activity row. The first mark read writes one activity row (S02).

## Writer helper

`notify.Insert(ctx, tx, accountIDs, title, message, link)` in `apps/api/internal/platform/notify/notify.go`. It writes
one row per distinct account id in the caller's transaction. An empty list writes nothing. An empty link is stored as
null.
