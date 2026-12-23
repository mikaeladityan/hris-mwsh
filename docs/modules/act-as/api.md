# Act-as — API

After the contract lock, the source of truth is the OpenAPI spec (`packages/contract/openapi/paths/me.yaml`
and `packages/contract/openapi/paths/user.yaml`) and the route files. This file lists
endpoints, guards, and error cases. It does not copy Zod fields. Error envelope and codes:
`apps/api/docs/ERROR_HANDLING.md`.

Two route groups:
- The grant belongs to the account in Manage User: `apps/api/internal/modules/user/routes.go:42-44`
  (`/api/app/users/{id}/act-as-grant`, code in `grant.go`). It keeps `RequirePerm` (S01, BSEC001) and adds `RequireSystem` (BR1).
- The session and the target list belong to the token's own account:
  `apps/api/internal/modules/me/routes.go:89-91` (`/api/app/me/act-as`, code in `actas.go`; self-service, S01 "authenticated-only"). The
  scope comes only from the token account's grant or system Position (S05).

## Endpoints

| Method | Path | Purpose | Guard | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/api/app/users` | Existing list; each row becomes a `ResponseUserListItemSchema` item with `can_act_as` (BR4, BR5 for the caller) and `has_act_as_grant` (`null` unless the caller is a system account) per row | `user:read` | 200 | 401, 403 | implemented |
| GET | `/api/app/users/:id/act-as-grant` | The grant of one account: `division_ids` and Division names | `user:read` + `requireSystem` | 200 | 401, 403, 404 | implemented |
| PUT | `/api/app/users/:id/act-as-grant` | Set the grant Divisions (replace the set); the activity log entry holds the Division set before and after (S14, Q23) | `user:update` + `requireSystem` | 200 | 401, 403, 404, 409, 422 | implemented |
| DELETE | `/api/app/users/:id/act-as-grant` | Revoke the grant; the activity log entry holds the revoked Division set | `user:update` + `requireSystem` | 200 | 401, 403, 404 | implemented |
| GET | `/api/app/me/act-as` | `can_start` (the caller has a grant with at least one Division, or is a system account) and the active `session` (target, `started_at`, `expires_at`) or `null` | authenticated-only | 200 | 401 | implemented |
| GET | `/api/app/me/act-as/targets` | Eligible targets of the caller (BR4, BR5), paged, `search` on name and email | `requireActAsCapability` | 200 | 401, 403 | implemented |
| POST | `/api/app/me/act-as/session` | Start act-as on `target_account_id`; replaces an active session of the caller (Q20); returns `tokens` (`accessToken`, `accessTokenExpiresIn`, as login does; README → SOP decisions H04), `started_at`, `expires_at`, and the target | `requireActAsCapability`; own token only | 201 | 401, 403, 404, 422 | implemented |
| POST | `/api/app/me/act-as/session/resume` | A new act-as token for the caller's active session, after a reload (Q19); writes one `LOGIN` entry "Lanjut act-as sebagai …" | own token only; the service re-checks BR10: on failure it ends the session (compare-and-delete), writes one end entry, and answers 403 `ACT_AS_NOT_ELIGIBLE` | 200 | 401, 403, 404 | implemented |
| DELETE | `/api/app/me/act-as/session` | End the caller's session. With an act-as token it ends only the session of that token's `sid`. Without a key (never started, already ended, or past the cleanup TTL) it answers 200 with `ended: false` and writes no entry (Q21); a repeat is safe | authenticated-only; own token or act-as token | 200 | 401 | implemented |

"Own token only": an act-as token gets 403 `ACT_AS_BLOCKED` (ASSUMPTION A1, no nesting).

`requireActAsCapability` is an explicit middleware on `GET /targets` and `POST /session`. It reads the database:
the caller holds a grant with at least one Division, or holds a system Position. Otherwise it
answers 403 `ACT_AS_NOT_ELIGIBLE`. The `me/` folder is outside the BSEC001 scan
(`scripts/check-security-quality.ts:24-25`), so this guard and its 401/403 route tests carry
S01 for these routes. The services then scope every row to BR4 or BR5 (S05).

## Company scope (BR15)

The eligible list and every check use one predicate: BR4 or BR5, and the company list of the target is inside the
scope of the actor (`FindActAsTarget` in `platform/db`, `ListActAsTargets` and `CountActAsTargets` in `me`, and the
`user` list flag `can_act_as`). The scope of the actor is read from the database per request.

- `GET /me/act-as/targets`: returns only targets inside the scope. `total` counts only those rows. `search` finds
  nothing outside the scope.
- `POST /me/act-as/session`: a target outside the scope answers 404; a target that fails only BR4 or BR5 answers 403.
- `POST /me/act-as/session/resume`: the same check runs again. On failure the session ends with the end entry
  "(tidak berhak lagi)", and the answer is 404 (company) or 403 (rank).
- Every request with an act-as token: the same check runs in `Authenticate` (BR10). On failure the session ends and
  the answer is 401 `ACT_AS_ENDED`.

## Target row

| Field | Source |
|---|---|
| `id`, `email` | `Account` |
| `name` | `User.first_name` and `User.last_name` |
| `role_name` | the target's Role: Division name and Position name, as Manage User shows a Jabatan today |
| `division_name` | `Role.division.name` |

## Guards that change existing routes

| Guard | Where | Rule | Status |
|---|---|---|---|
| Act-as resolution in `authenticate` | every route with `authenticate` | A token with the actor claim is checked against Redis and the database (BR10). On success, `c.get("user")` holds the target's id, email, Role, and the target's permission keys read from the database (BR6), `is_system: false`, plus the actor (`act`). On failure: 401 `ACT_AS_ENDED` | implemented |
| `ForbidActAs` | Settings `POST /changes/{changeId}/approve`, `POST /changes/{changeId}/reject`, `POST /workflows/{key}/versions`, `POST /templates/{key}/versions` | BR7: 403 `ACT_AS_BLOCKED` before the handler | implemented |
| `forbidActAs` | every write under `/api/app/me` except `DELETE /me/act-as/session`; `POST /api/app/me/sso/authorize` | BR8: 403 `ACT_AS_BLOCKED` | implemented |
| Refresh | `POST /api/auth/refresh` | An act-as token is never refreshed; its expiry is the session `expires_at` (BR9). The refresh cookie stays the actor's own | implemented |

The `forbidActAs` route list is fixed by a test that names every guarded route. A new route that
decides an approval, starts an approval flow, or fills a print signature slot must join the list
(BR7). The plan records this check.

## List query

| Endpoint | Param | Values | Default |
|---|---|---|---|
| `GET /me/act-as/targets` | `search` | text on first name, last name, email | empty |
| `GET /me/act-as/targets` | `page`, `take` | page ≥ 1; take 1–500 (ADR 0026) | 1, 25 |
| `GET /me/act-as/targets` | sort | fixed: first name, then email | – |

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 401 | `ACT_AS_ENDED` | The act-as session ended: expired (also when the token itself is past its `exp`: `authenticate` reads the `act` claim of an expired token, ends the session, and writes the end entry), ended, replaced, or the BR10 check failed | implemented |
| 403 | `ACT_AS_BLOCKED` | A BR7 or BR8 action, or a start or resume with an act-as token | implemented |
| 403 | `ACT_AS_NOT_ELIGIBLE` | Start on a target outside BR4 or BR5, or a target that is not active | implemented |
| 404 | `NOT_FOUND` | Start or resume on a target outside the company scope of the actor (BR15). The company check comes before the rank check, so the answer equals the answer for an unknown id | implemented |
| 403 | `FORBIDDEN` | A grant endpoint called by a non-system account (`requireSystem`) | implemented |
| 404 | `NOT_FOUND` | Unknown account; no grant on GET or DELETE; no active session on resume | implemented |
| 409 | `ACT_AS_GRANTEE_SYSTEM` | A grant for a system account | implemented |
| 409 | `DIVISION_HIDDEN` | A grant that adds a hidden Division (ASSUMPTION A4) | implemented |
| 422 | `VALIDATION_ERROR` | Empty `division_ids`, an unknown Division id, a duplicate id, more than 100 ids | implemented |

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-11-17 | New `packages/shared/src/me/act-as/act-as.schema.ts` (status, target query and row, session start and resume) and `packages/shared/src/user/act-as-grant.schema.ts` (grant request and response, user list item) | no (new) | plan `2026-11-17-act-as` |
| 2026-12-23 | No wire change. The eligible list, the start, the resume, and the per-request check add the company scope (BR15); a start or resume outside the scope answers 404 | no | [plan](../../plans/2026-12-22-company-access-scope.md) |
| 2026-11-17 | New `ResponseUserListItemSchema` extends `ResponseUserSchema` with `can_act_as` and `has_act_as_grant`; the list endpoint returns it; `ResponseUserSchema` does not change (plan N1) | no (additive) | plan `2026-11-17-act-as` |
