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

---

# Session persistence retro defects — API (change 2026-12-26, implemented (`docs/plans/2026-12-26-session-persistence-retro-defects.md`))

Rules: `README.md` → Change 2026-12-26 (SR-BR4, SR-BR5). No new endpoint, no new field, no status change: each change adds a
stable `code` to an existing 401 (H06: additive; ADR 0032: the spec text follows the behavior).

| Method | Path | Change | 401 codes after the change |
|---|---|---|---|
| POST | `/api/auth/refresh` | A readable refresh token whose refresh row or session no longer exists (for example deleted by the cleanup) answers `SESSION_ENDED` | `SESSION_IDLE_EXPIRED`, `SESSION_ABSOLUTE_EXPIRED`, `SESSION_REUSE`, `SESSION_REMOTE_ENDED`, `SESSION_PASSWORD_CHANGED`, `SESSION_ENDED`; `UNAUTHORIZED` with no session code for: no token in the body and none in the cookie, a token that does not decrypt, a row whose account or family differs from the token claims, a missing or inactive account (unchanged), and a refused BFF credential (before any token check) |
| POST | `/api/app/me/reauth` | A wrong password answers `PASSWORD_INCORRECT` | `PASSWORD_INCORRECT`; `SESSION_ENDED` (the session ended during the check, unchanged); `UNAUTHORIZED` (a stale or missing access token); `ACT_AS_ENDED` (from `Authenticate` when the act-as session ended, for example an expired act-as token; unchanged) |
| PATCH | `/api/app/me/password` | A wrong current password answers `PASSWORD_INCORRECT` | `PASSWORD_INCORRECT`; `UNAUTHORIZED` (a stale or missing access token); `ACT_AS_ENDED` (from `Authenticate` when the act-as session ended, for example an expired act-as token; unchanged) |
| POST | `/api/app/settings/changes/{changeId}/approve` | A wrong password answers `PASSWORD_INCORRECT` (settings `api.md` → Error cases) | `PASSWORD_INCORRECT`; `UNAUTHORIZED` (a stale or missing access token); `ACT_AS_ENDED` (from `Authenticate` when the act-as session ended, for example an expired act-as token; unchanged) |

Contract text (`packages/contract/openapi/`): `components/responses.yaml` → `Unauthorized` lists the refresh codes, says which
refresh 401s carry no session code, and adds `PASSWORD_INCORRECT` for the three password-entry operations. `paths/auth.yaml`
(refresh) and the operations of the three routes repeat the case in their 401 text. Messages keep their text.

The BFF use of `PASSWORD_INCORRECT` (keep the session only for that code; refresh once and retry once for any other 401) is
branch C (PRD row "Session persistence web fixes (C)"). Until then the BFF keeps `keepSessionOn401`, so nothing regresses.

# Account links — API (change 2026-12-24, implemented)

After the contract lock, the source of truth is the OpenAPI files (`packages/contract/openapi/paths/auth.yaml`, `employee.yaml`, `user.yaml`). This section lists the delta. Rules: [README.md](README.md) → AA-BR1 to AA-BR20.
The browser never calls these endpoints; the BFF does (ADR 0033). Status of every item: `implemented`. Consumers are the `Elements` rows of [ui.md](ui.md) → "Change 2026-12-24".
No new permission key (user assumption A6): the issue routes use `employee:manage` and `user:update`.

## AA New endpoints

Route chains are written in the order of S01. The shared code is `internal/platform/accountlink/` (issue, void, redeem, state read). The routes live in the module that owns the permission.

| Method | Path | Purpose (consumer) | Chain | Success | Errors |
|---|---|---|---|---|---|
| POST | `/api/auth/link/redeem` | A person sets a password with a link (`/aktivasi`, `linkRedeemFn`). **Public**: no token, no permission | BFF credential → rate limit `auth-link-redeem` (20 per 900 s per client IP, Redis) → `Validate` | 200 `{ purpose, account_active }`; no token, no cookie (AA-BR8) | 404 `LINK_INVALID` (the one uniform answer for unknown, used, expired, voided, purpose-mismatch, and suspended-account, AA-BR6), 422 (shape, or password policy, never for a suspended account or a purpose mismatch: those 404 first), 429, 503 `SERVICE_UNAVAILABLE` (Redis down, the link stays usable) |
| POST | `/api/app/employee/employees/{id}/account-link` | HR makes or replaces the link of an employee account (shared dialog, `employee` detail) | `Authenticate` → `RequireActive` → `ForbidActAs` → `RequirePerm(employee:manage)` → `Validate` | 201 `{ token, purpose, expires_at, whatsapp_number }`; `Cache-Control: no-store` | 401, 403 (own employee, act-as, no key), 404 (scope or unknown), 409 `LINK_ALREADY_LIVE` (no `replace_link_id`), 409 `LINK_CHANGED`, 409 `ACCOUNT_SUSPENDED`, 409 `EMPLOYEE_INACTIVE`, 409 `RESIGN_DATE_SET`, 422, 429, 503 (limiter down) |
| DELETE | `/api/app/employee/employees/{id}/account-link` | HR voids the live link (detail, "Batalkan Tautan") | same chain. Query `link_id` (required): the id of the link the HR confirmed | 200 `OkResult` | 401, 403, 404, 409 `LINK_NOT_LIVE` (no live link, an expired one included), 409 `LINK_CHANGED` (a live link has another id; nothing changes), 422 (no `link_id`), 429, 503 |
| POST | `/api/app/employee/account-links/bulk` | One bulk run, at most 200 (list "Aksi" menu) | same chain | 200 `{ items[], counts }`; `no-store` | 401, 403, 422 (0 or more than 200 ids, a repeated id, a non-UUID), 429, 503 |
| GET | `/api/app/employee/employees/selection` | The ids that match the list filters, for "Pilih semua hasil filter" | `Authenticate` → `RequireActive` → `RequirePerm(employee:manage)` → `Validate` | 200 `{ ids[], total, capped }` (at most 200 ids, in the sort order of the list) | 401, 403, 422 |
| POST | `/api/app/employee/account-links/preview` | The dialog "Buat tautan untuk N karyawan?" shows how many of the exact selected ids can get a link; one rule for "Pilih semua hasil filter" and for a manual or cross-page selection (aa2-s0-F6, aa2-s1-F2) | `Authenticate` → `RequireActive` → `ForbidActAs` → `RequirePerm(employee:manage)` → `Validate` | 200 `{ eligible, items[] }`: one item per id, `{ employee_id, skip_reason }` with `skip_reason` null when the id is eligible. It applies the bulk skip rules and the order of flow.md → Bulk run (scope `OUT_OF_SCOPE` first, then no account, own account, state, live link), reads the rows without locks, and writes nothing. It is advisory: the bulk run decides again under the locks | 401, 403, 422 (0 or more than 200 ids, a repeated id, a non-UUID) |
| POST | `/api/app/users/{id}/access-link` | An administrator makes or replaces the link of an account with no employee (`/user` row menu) | `Authenticate` → `RequireActive` → `ForbidActAs` → `RequirePerm(user:update)` → `Validate` | 201, same body as the employee route | 401, 403, 404, 409 (`ACCOUNT_MANAGED_BY_EMPLOYEE`, `LINK_ALREADY_LIVE`, `LINK_CHANGED`, `ACCOUNT_SUSPENDED`), 422, 429, 503 |
| DELETE | `/api/app/users/{id}/access-link` | An administrator voids the live link | same chain (`RequirePerm(user:update)`). Query `link_id` (required) | 200 `OkResult` | 401, 403, 404, 409 (`LINK_NOT_LIVE` when no live link exists, also an expired one; `LINK_CHANGED` when the live id differs; `ACCOUNT_MANAGED_BY_EMPLOYEE`), 422, 429, 503 |

The permission of the User route is `user:update` for both issue and void. An administrator who holds `user:create` only can create an account but not make or void a link (aa-s3-F13; ui.md matrix).
Body of both issue routes: optional `replace_link_id` (string, the `link_id` of the live link that the caller saw). Rules: no live link and no id: make a link. A live link and no id: 409 `LINK_ALREADY_LIVE`. A live link whose id equals the sent id: void it (`REPLACED`) and make a new one in one transaction.
Any other id (another live link, or a link that is no longer live): 409 `LINK_CHANGED`, nothing changes. An expired unused row never counts as live: it is voided (`REPLACED`) and the issue goes on (data.md → Live link).
There is **no idempotency key** on an issue route: the answer holds a secret that no store keeps, so a replay could not return the same value (flow.md → Why an issue is not replay-safe). The id is the guard for a retry.
Each issue route answers 201 and is not cached. The issue routes and the void routes share the actor rate limit `link_issue` (data.md → Rate limit, issue): 60 per 900 s per actor; a bulk call counts 1. A 429 or a 503 makes no link.

Bulk item (one per requested id, in the request order; a missing, out-of-scope, or unknown id is an item with `skip_reason OUT_OF_SCOPE`, never a 404 for the whole run, so a mix of ids leaks nothing):
`employee_id`, `employee_number`, `full_name`, `division_name`, `phone`, `result` (`CREATED`, `SKIPPED`, `FAILED`), `skip_reason` (`ALREADY_ACTIVE`, `ACCOUNT_SUSPENDED`, `EMPLOYEE_INACTIVE`, `RESIGN_DATE_SET`, `OWN_ACCOUNT`, `LINK_LIVE`, `OUT_OF_SCOPE`, `NO_ACCOUNT`; priority in flow.md → Bulk run), and for `CREATED`: `token`, `purpose`, `expires_at`, `whatsapp_number`.
`OWN_ACCOUNT` is the employee of the actor: the item is skipped, the other ids still run (the single route answers 403 for the same case, AA-BR10). The facts of each item are read after the locks (flow.md → Issue).
A `SKIPPED` or `FAILED` item holds no token. For an `OUT_OF_SCOPE` item the name, number, division, and phone fields are empty (S09). `counts` holds `selected`, `created`, `skipped`, `failed`.
Each employee runs in its own transaction (AA-BR14, AC21); a server error in one marks `FAILED` and the run goes on. The call is synchronous: at most 200 short transactions and no password hash, so it stays far below the 60 s request limit (J02: a direct call, no River job; DS-M05).

`whatsapp_number` is the digits of the phone, or null: strip every non-digit, drop a leading `+`, replace one leading `0` with `auth.link.default_country_code`; a result shorter than 8 or longer than 15 digits is null (E.164 allows up to 15 digits;
the lower bound is a guard against an obvious typo [Guessing]). The server computes it so the web holds no country-code rule (AA-AC18).

## AA Changed endpoints

| Method | Path | Change | Compatibility |
|---|---|---|---|
| GET | `/api/app/employee/employees` | Query gains `account_state` (`NOT_ACTIVATED`, `LINK_LIVE`, `LINK_EXPIRED`, `ACTIVATED`). Each row gains the flat field `account_state` (the list does not carry the `account` object). The filter and the column need `employee:read`, which `employee:import` includes (permissions.yaml dependency). | additive |
| GET | `/api/app/employee/employees/{id}` | `account` gains `activated_at`, `link_state` (`NONE`, `LIVE`, `EXPIRED`), `link_id`, `link_purpose`, `link_expires_at`. All nullable. | additive |
| GET | `/api/app/users/{id}` | The user detail gains the same five fields (`activated_at`, `link_state`, `link_id`, `link_purpose`, `link_expires_at`), so the detail can show "Tautan berlaku sampai <date>" on a later visit (AA-BR18, UA-BR4; aa-s0-F7). See user/api.md. | additive |
| POST | `/api/app/employee/employees` | Unchanged request and answer. The account is made with the unusable hash and no default password. The answer never holds a token (AA-BR16). | behavior change, same shape |
| POST | `/api/app/employee/import/batches/{id}/approve` (it enqueues the publish job; the route and its answer are unchanged) | The publish **job** makes accounts with unusable hashes and no credential file (AA-BR16). The HTTP contract of `/approve` does not change. | behavior change in the job only |
| GET | `/api/app/employee/import/batches/{id}/credentials` | **Kept for draining, then removed in a later chore** (assumption A9). It answers the files that exist; no new file is made. Marked deprecated in the spec. | no change now; removal later |
| PATCH | `/api/app/me/password` | Same request and answer. The trigger sets `activated_at` when the flag clears, and the same transaction voids the live ACTIVATE link of the account (`void_reason PASSWORD_SET`; data.md → First password change). | none (side effect only) |
| POST | `/api/auth/login` | Unchanged. | none |

## AA Removed endpoints (breaking, H06; user decision 2026-12-24, batch 1 Q4)

| Method | Path | Old behavior | Replacement | Old response fields |
|---|---|---|---|---|
| POST | `/api/app/users/{id}/reset-password` | Took a typed password, wrote the hash, ended every session | `POST /api/app/users/{id}/access-link` (the person sets the password) | `OkResult` only: dropped, no field to keep |

The route, its spec operation, its sqlc query use (`user` `UpdateAccountPassword` belongs to the `user` store, so the redeem cannot call it (A04, A08). The redeem writes the hash through a platform function `accountlink.SetPassword`, which the plan adds beside `me`'s own `SetAccountPassword`. The `user` query is deleted when `reset-password` was its last caller; `me/password` keeps its own query: aa-s3-F7), its handler, its web server function, its service, and its dialog `reset-password.tsx` go in the same release. The parity script and the
route table test must show the route gone (a test asserts a 404 for the old path). The only consumer is the web BFF (grep of `reset-password` in `apps/web/src` found `user.functions.ts`, `user.service.ts`, `use.user.ts`, the dialog, `api-paths.ts`, and two tests).

## AA Rollout

The new routes are additive. The removal of `reset-password` breaks an old BFF: a BFF that still calls it gets 404 and the old dialog fails. API and BFF deploy in one release; the window of a mismatched pair is the length of the roll (minutes), and the failure is a clear error,
not data loss. The `activated_at` trigger keeps an old API instance working against the new schema (data.md → Data rules). Deploy order: migration, API instances, BFF.

## AA Headers and logging

- Every route above that returns a token sends `Cache-Control: no-store`.
- The request log of `POST /api/auth/link/redeem` and of the three issue routes omits the body (S03, S26: the redaction of `credential endpoints` extends to the key `token`, `password`, and `replace` has no secret). The list of routes without body logging gains these routes.
- The BFF adds `Referrer-Policy: no-referrer` and `Cache-Control: no-store` to the `/aktivasi` response (AA-BR9).
- No access log of the API or the BFF holds the token: it is never in a URL (the link has it in the fragment; the redeem route has it in the body).

## AA Activity log and notification (cross-module, owner of the text: `auth`)

| Event | Written in the same transaction | Notification |
|---|---|---|
| Issue | `activity.Create`: "Tautan <aktivasi\|reset> dibuat untuk <nomor karyawan atau id akun>, berlaku sampai <tanggal>" (company-tagged by `LogTxCompanies` for an employee account). Audit columns: actor account id, target account id, employee number (null for a non-employee), purpose, link id, `expires_at`; plus `replaced_link_id` when one was voided | RESET on an activated account: one in-app `GENERAL` notification to the owner: "Tautan reset kata sandi dibuat untuk akun Anda." No link, no phone |
| Void | `activity.Delete` (in the void transaction): "Tautan <…> dibatalkan untuk <…>". Audit columns: actor, target account id, employee number, purpose, link id, the voided link's `expires_at`, `void_reason` | none |
| Redeem | `activity.Update` with the account email as actor, written **in the redeem transaction** by `LogAsTx` or `LogAsTxCompanies` (`activity.go:194`, `:168`), never `LogFor` (`activity.go:210` writes outside the transaction; aa2-s0-F2): "Kata sandi diatur dengan tautan (<aktivasi\|reset>)". Audit columns: actor email (own), target account id, employee number (null for a non-employee), purpose, link id, `expires_at` | RESET: exactly one in-app notification to the owner at redeem, in addition to the one at issue: "Kata sandi Anda diubah dengan tautan reset." It lands for the next sign-in (every session ended). A retry after success finds a used link and sends no second one |
| Bulk | one `activity.Create` line **per created link**, as the single issue (legacy §4.2: audited per account) | none |
| First password change (`/me/password`) voids an ACTIVATE link | `activity.Delete`: "Tautan aktivasi dibatalkan karena kata sandi sudah diatur" with the columns of Void and `void_reason PASSWORD_SET`; the actor is the account owner | none |

No line holds a token, a password, an email of another person, or a phone number.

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
