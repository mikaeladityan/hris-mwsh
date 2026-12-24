# User — API

Delta for the company access scope. The source after the contract lock is the OpenAPI path file
`packages/contract/openapi/paths/user.yaml` and
`apps/api/internal/modules/user/routes.go`. This file lists endpoints, permissions, and error cases. It copies no schema
field. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. The browser never calls these endpoints; the web
server calls them with the BFF credential (ADR 0033). Every item is `implemented`.

The permission keys do not change. No new key is added. The scope is a row filter, not a key (S05).

## Changed endpoints

| Method | Path | Change | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/api/app/users` | Rows follow [README BR1](README.md#business-rules). New query `without_company` (boolean). Each item gets `company_all` and `company_count`. `total` counts visible rows | `user:read` | 200 | 401, 403, 422 | implemented |
| GET | `/api/app/users/{id}` | Out of scope: 404. The item gets `company_all` and `company_count` | `user:read` | 200 | 401, 403, 404 | implemented |
| POST | `/api/app/users` | New optional `company_ids` (string array). The server writes the list in the account transaction ([BR3](README.md#business-rules)) | `user:create` | 201 | 401, 403, 404, 409, 422 | implemented |
| PATCH | `/api/app/users/{id}/profile` | Out of scope: 404 | `user:update` | 200 | 401, 403, 404, 422 | implemented |
| PATCH | `/api/app/users/{id}/role` | Out of scope: 404 | `user:update` | 200 | 401, 403, 404, 409, 422 | implemented |
| PATCH | `/api/app/users/{id}/status` | Out of scope: 404 | `user:update` | 200 | 401, 403, 404, 422 | implemented |
| POST | `/api/app/users/{id}/reset-password` | Out of scope: 404 | `user:update` | 200 | 401, 403, 404, 422 | implemented |
| DELETE | `/api/app/users/{id}/hard` | The service runs the same scope check as `GET /users/{id}` (`GetUser` with the scope predicate) on the target, inside its own transaction and after it takes the existing locks, before any delete. A target out of scope answers 404 with the text of a missing account, and nothing is deleted ([`flow.md`](flow.md#hard-delete-of-an-account-br2)) | `user:delete` | 200 | 401, 403, 404, 409 | implemented |
| GET, PUT, DELETE | `/api/app/users/{id}/act-as-grant` | Out of scope: 404. The route keeps the system-only guard, so a non-system actor still gets 403 first | `user:read`, `user:update` plus system | 200 | 401, 403, 404, 422 | implemented |
| GET | `/api/app/users/role-options` | none (global lookup, BR4) | `user:read` | 200 | 401, 403 | implemented |
| GET | `/api/app/me/act-as/targets` (module `act-as`, `me/routes.go:67`) | The eligible-target list follows [BR5](README.md#business-rules) | act-as capability | 200 | 401, 403 | implemented |
| POST | `/api/app/me/act-as/session` (module `act-as`, `me/routes.go:68`) | A target outside BR5 answers 404 | act-as capability | 200 | 401, 403, 404 | implemented |
| POST | `/api/app/me/act-as/session/resume` (module `act-as`, `me/routes.go:69`) | The same check as start runs again | act-as capability | 200 | 401, 403, 404 | implemented |

Every route keeps the chain Authenticate → RequireActive → RequirePerm → Validate (S01). The company scope check runs in
the service, after the key check, so 401 comes before 403 and 403 before 404.

## Query `without_company`

| Param | Values | Default | Rule |
|---|---|---|---|
| `without_company` | `true` | absent | Keeps only accounts with an empty company list that hold no all-companies key and no system position. A non-all actor sees no such account, so the answer is an empty page with `total` 0 (no 422). The web shows the control to a holder of `company:access:all` only |

## Request and response notes

- `company_ids` in the create body: JSON `null`, a missing key, and `[]` all mean "no company". A group administrator may
  send any of the three. A non-all actor gets 422 on `company_ids` for all three. Each id is a company id; the service
  dedupes the list (L482).
- Order of the checks in the service: key (403), validator shape (422), company outside the scope or unknown to a non-all
  actor (404), the empty list of a non-all actor (422), an unknown or inactive company for a group administrator (422).
  The 404 comes first so the answer never tells a non-all actor whether a company outside its scope exists
  (`rbac` precedent: `service_account_companies.go`, the loop before `assertCompaniesAssignable`).
- `company_count` counts only the companies of the account that are inside the scope of the actor. A non-all actor never
  learns how many other companies an account holds. A group administrator sees the full count.
- `company_all` is true for an account whose Jabatan holds `company:access:all`, or whose Position is a system one (same
  rule as `ListRbacAccounts`).
- The two fields tell three account kinds apart; no extra field is needed. Kind 1: `company_all` true (all-key or system
  Position). Kind 2: `company_all` false and `company_count` 0 (an empty list). Kind 3: `company_all` false and
  `company_count` 1 or more. A non-all actor never receives kind 1 or kind 2: BR1 leaves those rows out, and a row whose
  companies all lie outside the actor scope is left out too (404 on the detail). So for a non-all actor the count is
  always 1 or more, and `company_count` 0 means "empty list" only for an all-scope actor.
- The out-of-scope 404 uses the same status, code, and text as a missing account (AC5).

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | Additive: query `without_company`; fields `company_all`, `company_count` on the user item; optional `company_ids` on the create request. The scope narrows rows and answers 404 where it answered 200: a behavior change for a non-all actor, not a schema break. The web app is the only client | no | planned (plan path TBD <!-- verify: feature-plan -->) |

Old fields of the user item and of the create request: all kept.

---

# Delta 2026-12-24: account activation and reset by link (implemented)

The full contract of the link routes is in [`auth/api.md`](../auth/api.md) → "Account links". This section lists the `user` part. No new permission key (`user:update`).

| Method | Path | Change | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| POST | `/api/app/users/{id}/access-link` | **New.** Makes or replaces the link of an account with no employee. Body: optional `replace_link_id` (the `link_id` the caller saw). An account of an employee answers 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` (UA-BR3) | `user:update` (not `user:create`) | 201 `{ token, purpose, expires_at, whatsapp_number }`, `no-store` | 401, 403, 404, 409 (`LINK_ALREADY_LIVE`, `LINK_CHANGED`, `ACCOUNT_SUSPENDED`, `ACCOUNT_MANAGED_BY_EMPLOYEE`), 422, 429, 503 | implemented |
| DELETE | `/api/app/users/{id}/access-link?link_id=` | **New.** Voids the live link that has this id (`link_id` required; no live link, an expired one included, gives 409 `LINK_NOT_LIVE`; a live link with another id gives 409 `LINK_CHANGED`) | `user:update` | 200 | 401, 403, 404, 409, 422, 429, 503 | implemented |
| POST | `/api/app/users/{id}/reset-password` | **Removed** (breaking, user decision 2026-12-24). Replacement: `access-link`. All old response fields dropped (`OkResult` only) | – | – | the route answers 404 | removed |
| POST | `/api/app/users` | The request keeps the typed `password`. The account is made with `must_change_password = true` (UA-BR1). The answer is unchanged | `user:create` | 201 | 401, 403, 404, 409, 422 | implemented (behavior) |
| GET | `/api/app/users`, `/api/app/users/{id}` | The list item gains `link_state` and `activated_at`. The detail also gains `link_id`, `link_purpose`, and `link_expires_at` (all nullable), so the detail shows the expiry on a later visit (UA-BR4). Additive | `user:read` | 200 | as today | implemented |

The description text of `user:update` in `permissions.yaml:145` says "reset password"; the plan changes it to "buat tautan akun" (text only, no key change).

Route chain of both new routes: Authenticate → RequireActive → ForbidActAs → RequirePerm → Validate (S01). The user scope check (BR1, BR2) runs in the service as on the other mutation routes: out of scope answers 404.
The actor is not the target (own account: 403). A system or developer target follows the protected-target rules of `accountadmin` (as role and status changes do). The service reads scope, employee owner, and target protection again after the account session lock (user/flow.md; aa-s3-F1).

Compatibility (H06): the removal is breaking for the one consumer, the BFF; both deploy in one release (`auth/api.md` → Rollout). A test asserts that the old path answers 404.
