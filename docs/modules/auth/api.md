# Auth — API (change 2026-12-23: session persistence, implemented)

After the contract lock, the source of truth is the OpenAPI files `packages/contract/openapi/paths/auth.yaml` and
`packages/contract/openapi/paths/me.yaml`. This file lists the delta: endpoints, guards, and error codes. It does not copy schema
fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. The browser never calls these endpoints; the web server calls them
with the BFF credential (ADR 0033). Status of every item: `implemented` (PR #104, records 2026-12-24).

The existing endpoints `POST /api/auth/login`, `POST /api/auth/refresh`, `POST /api/auth/logout`, and `GET /api/auth/me` are in the legacy docs
(`apps/api/docs/auth/`). This file names only what changes.

## Changed endpoints

| Method | Path | Change | Errors added |
|---|---|---|---|
| POST | `/api/auth/login` | Answer `AuthSession` gains `sessionExpiresIn` (seconds to the absolute end). `refreshTokenExpiresIn` becomes the refresh token life: the earlier of the idle limit and the absolute end. The BFF cookie `Max-Age` uses `sessionExpiresIn`. Creates the `auth_sessions` row | none |
| POST | `/api/auth/refresh` | Same answer shape. The request body gains an optional `attemptId` (32 hexadecimal characters, the BFF makes it per refresh attempt; absent means no grace). Deploy order: every API instance first, then the BFF (plan N1); an old API may refuse the unknown field. **Rollback order is the reverse: BFF first, then API** (data.md → Rollback). A new BFF on an old API risks 422 on every refresh. Adds the grace rule (SP-BR6: `<= 60 s` inclusive, replacement unused, `attemptId` hash matches), the idle and absolute checks, and `last_seen_at`. A 401 body carries a stable `code` | 401 `SESSION_IDLE_EXPIRED`, `SESSION_ABSOLUTE_EXPIRED`, `SESSION_REUSE`, `SESSION_REMOTE_ENDED`, `SESSION_PASSWORD_CHANGED`, `SESSION_ENDED` (revoked, reason unknown). The existing messages ("Invalid refresh token", "Refresh token not recognized", "Refresh token expired") keep their text; the code is new |
| POST | `/api/auth/logout` | Also sets `ended_at` and `end_reason LOGOUT` in the same transaction | none |
| POST | `/api/app/me/password` | **Response changes** from the plain result to `AuthSession`: the new session of the device that changed the password (SP-BR10). The text of `me.yaml` says "revokes the other sessions"; the code revokes all (`modules/me/profile.go:171-177`). The new rule makes the text true | none |

`ARC` re-reads the current `me.yaml` schema before the lock. The password route is a breaking response change for its one consumer, the BFF.

## New endpoints (self-service, `modules/me/`)

Route chain (S01 exception for `internal/modules/me/`): `Authenticate` → `RequireActive` → `ForbidActAs` → [`RequireRecentAuth`] → `Validate`. There is no `RequirePerm`:
the routes touch only the rows of the token's account (S05). The browser sends no account ID.

| Method | Path | Purpose | Guards | Success | Errors |
|---|---|---|---|---|---|
| GET | `/api/app/me/sessions` | List the live sessions of the account. Items: `id`, `device_label`, `ip`, `last_ip`, `started_at`, `last_seen_at`, `expires_at` (absolute end), `current`; plus one top-level `step_up_valid_until` (the end of the 5-minute step-up window, or null; the UI shows the password field only when it is null or past, [ui.md](ui.md)). The API shortens the last block of an IPv4 address (`103.10.x.x`) in `ip` and `last_ip`. Sorted by `last_seen_at` desc. No paging and no item cap in the spec: an account has a handful of sessions, and the list keeps every live session (see OI1 below) | none beyond the chain | 200 | 401, 403 `ACT_AS_BLOCKED` |
| POST | `/api/app/me/reauth` | Step-up. Body `password`. Sets `reauth_at` of the token's session | rate limit `auth-reauth`, 5 per 300 s per session | 200 `{ valid_until }` | 401 (wrong password; the BFF keeps the session), 403 `ACT_AS_BLOCKED`, 422, 429 |
| DELETE | `/api/app/me/sessions/{id}` | End one other session of the account | `RequireRecentAuth(5 min)`; rate limit `auth-session-end`, 10 per 60 s per account | 200 `OkResult` | 401, 403 `REAUTH_REQUIRED`, 403 `ACT_AS_BLOCKED`, 404 (not found, ended, other account, or the current session), 429 |
| DELETE | `/api/app/me/sessions` | End every other live session of the account (the current one stays) | same as above | 200 `{ ended: <count> }` | same as above |

- The current session ends through `POST /api/auth/logout`. `DELETE .../sessions/{id}` with the current ID answers 404, so the list button "Akhiri Sesi" is hidden on the current row. An end of a session that ended already answers 404; the UI treats it as "Sesi sudah berakhir" (an end is safe to repeat).
- A route that needs step-up adds the guard `x-guards: step-up` to the OpenAPI operation (decided: `check-parity` and the route table test read it; a step-up route also carries `forbid-act-as` or `act-as-capability`, which run first).
  `GET /api/app/me/sessions` carries `forbid-act-as`; so does `POST /api/app/me/reauth`. The step-up test itself lives in `modules/me` (T8).
- The list has no cap rule in v1. The cap of live sessions per account is open item OI1.

## Step-up on other routes

`RequireRecentAuth(5 min)` also guards `POST /api/app/me/act-as/session` (start act-as) in `modules/me/`, per Q4. `ARC` lists any other route that Q4 adds. It answers
403 `REAUTH_REQUIRED` with no side effect. The BFF shows the password dialog and repeats the call once.

## BFF answers (not API endpoints)

| Answer | When | Cookie |
|---|---|---|
| 503 `SESSION_BUSY` | the refresh lock stays busy, or the refresh call times out or fails with a network error or 5xx | stays |
| 503 `SESSION_UNAVAILABLE` | Redis is unreachable (fail closed, SP-BR23); no API call is made | stays |
| 401 with a reason | the refresh answered 401 (SP-BR17) | cleared; `/login?notice=<enum>` |

The browser-facing `notice` values: `idle`, `expired`, `ended`, `password_changed`, `security` (new), plus the existing `inactive`, `rate_limited`, `account_changed`.

## Settings

Two catalog entries in the settings module: `auth.session_idle_days`, `auth.session_absolute_days` ([data.md](data.md) → Settings keys). The auth module reads
them through the platform settings reader (ADR 0036). It reads at sign-in (absolute end) and at each refresh (idle limit, absolute end of old sessions
is the stored value, so a lowered key applies to new sign-ins and a lowered idle key applies at the next refresh).
If the stored `absolute_expires_at` is later than `started_at + the current limit`, the earlier value wins (SP-BR3: a change applies at the next refresh).

The settings module checks the pair of limits at save and at approval (SP-AC5). A pair that breaks the rule gets 422 `VALIDATION_ERROR` with the issue
`session_idle_exceeds_absolute` (idle above absolute) or `session_absolute_below_idle` (absolute below idle) on field `value`.

`RequireRecentAuth` accepts a step-up that is at most 5 minutes old. An older or missing step-up fails closed with 403 `REAUTH_REQUIRED`. It guards the two end routes and the act-as start route.

## Permission keys

None. No `permissions.yaml` change. The two Settings keys use `settings:manage` of the settings module.

## Activity log (S02)

New entries, each with the account email and no secret (SP-BR20): `Session ended: <reason>`, `Session ended from another device`, `Step-up passed`, `Step-up failed`,
`Refresh token reuse detected`. The existing `User logged in` and `User logged out` stay.

## Notification

One event `SESSION_REUSE_DETECTED` for the account (platform `notify`, web push and in-app): "Sesi di <device_label> dihentikan demi keamanan." The text has no IP.

## Open items for ARC

- OI1: the cap of live sessions per account (suggest 20) and what happens at the cap. Not in the first build unless `ARC` or the user asks.
- OI2: whether `RefreshResult` carries the end reason in the body or in a header. Suggest the body `code`, as above.
- OI3 (**decided by ARC 2026-12-23: header `X-Client-User-Agent`**, constant `middleware.HeaderClientUserAgent`, text in `openapi.yaml` → description; the BFF sender is an FE task, the API reader a BE task) (**blocker for the device list**, **[Certain]**): the BFF forwards no browser user agent. `apps/web/src/lib/api.server.ts` has no `User-Agent` header,
  and `device()` in `modules/auth/handler.go` reads the request `User-Agent`, which is the BFF's own HTTP client. Today every `refresh_tokens.user_agent` holds the server
  client name. "Perangkat aktif" would show the server, not the phone. The contract task must add a BFF header that carries the browser user agent
  (for example `X-Client-User-Agent`; the API trusts it only on a request that passed the BFF credential, as it does for the client IP header, ADR 0033 §8) and the API
  `device()` must read it. The grace rule does **not** compare user agents.
