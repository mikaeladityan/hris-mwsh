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

## Web Push routes

Source after the contract lock: `packages/contract/openapi/paths/me.yaml` (additive paths only, H06 holds) and
`apps/api/internal/modules/me/routes.go`. Base path `/api/app/me/push`. The browser never calls them; the BFF does with
the effective token of the session (ADR 0033). Every route chain: authenticate, requireActive, the guards below, the request validator, the handler.

| Method | Path | Purpose (consumer) | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/config` | `enabled` and the VAPID `public_key` (push control) | none: self-service (S01) | 200 | 401 | implemented |
| PUT | `/subscriptions` | Register or refresh the subscription of this browser: upsert by endpoint (enable button, shell load step 3) | none: self-service; guard `forbid-act-as`; body limit; `RateLimit` per account (S15) | 200 | 401; 403 `ACT_AS_BLOCKED`; 422 `VALIDATION_ERROR`, `PUSH_DEVICE_LIMIT`, `PUSH_KEY_MISMATCH`; 429 | implemented |
| GET | `/subscriptions/{endpoint_hash}` | Is this browser registered for the token account? (status check) | same; own rows | 200, the row summary | 401; 404 not registered or another account's row | implemented |
| DELETE | `/subscriptions/{endpoint_hash}` | Remove the subscription of this browser (disable button, logout) | same; guard `forbid-act-as`; own rows | 200 | 401; 403 `ACT_AS_BLOCKED`; 404 unknown or another account's row | implemented |

`endpoint_hash` is the lower-case hex SHA-256 of the UTF-8 endpoint string, 64 characters. The browser computes it with
`crypto.subtle`; the server computes the same value on register and compares by equality. No route takes an account id
and no response carries the endpoint or a key (BR48, AB12).

### Config response

| Field | Rule |
|---|---|
| `enabled` | `true` only when the VAPID keys are set (BR42) and the Settings list of types that push is not empty (BR35). Else `false` and `public_key` is `null` |
| `public_key` | The VAPID public key, base64url, or `null` |

### Register request (`PUT /subscriptions`)

| Field | Rule |
|---|---|
| `endpoint` | `https` URL, 1 to 2,048 characters, a literal IP host that is not public is refused (BR37) |
| `keys.p256dh` | base64url of 65 bytes (uncompressed P-256 point, first byte `0x04`): 87 characters |
| `keys.auth` | base64url of 16 bytes: 22 characters |
| `application_server_key` | base64url public key the browser used (`subscription.options.applicationServerKey`). Must equal the configured public key, else 422 `PUSH_KEY_MISMATCH` (BR42) |
| other fields | 422 `unrecognized_keys` |

A missing field answers 422 `VALIDATION_ERROR` with the field. An empty string is as invalid as a missing key; JSON `null` is invalid.
The response carries `endpoint_hash` and `created_at`. A repeat of an own endpoint answers 200 and changes only the keys and `updated_at`.
A new endpoint for an account that holds 3 other subscriptions answers 422 `PUSH_DEVICE_LIMIT` (BR39). An endpoint that another account owns moves to the caller (BR38).
The route has a per-account rate limit. QA tests the 429 case as a black-box step; `middleware.RateLimit` is off under `NODE_ENV=test`.

### Delete response

200 with `endpoint_hash`. A second delete of the same hash answers 404; the logout step and the UI treat 404 as done.

### Logout (BFF, no new API route)

`logoutFn` of the web app takes an optional `push_endpoint_hash`. Before it ends the session, it calls `DELETE /subscriptions/{endpoint_hash}` once
with the own access token of the session (never the act-as token), and ignores any failure (BR40, AC61). The auth API routes do not change.

### Activity rows (BR48, S02)

| Event | Activity text (no endpoint, no key) |
|---|---|
| Register a new endpoint | "Mengaktifkan notifikasi perangkat" |
| Register an endpoint that moved from another account | same text; the old owner gets no row |
| Delete (turn off or logout) | "Mematikan notifikasi perangkat" |

## Contract changes (Web Push)

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | Four additive paths under `/api/app/me/push`; error codes `PUSH_DEVICE_LIMIT` and `PUSH_KEY_MISMATCH`. `NotificationType` and the notification list response do not change | no | [2026-12-22-web-push](../../plans/2026-12-22-web-push.md) |

## Contract changes (quiet hours, implemented)

None. The quiet-hours page uses the Settings routes that exist (`docs/modules/settings/api.md` → Catalog and versions). The worker reads the effective value through `Reader.Resolve` with the business date; it calls no route. The value of `notification.quiet_hours` travels in the open `value` field of the version request. The generated types and the OpenAPI files do not change, so the plan has no contract task and no contract lock.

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
