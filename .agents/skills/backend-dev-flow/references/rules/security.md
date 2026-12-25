# Rules S — Security

Implementation patterns (PASETO, `Authenticate`, `RequirePerm`, the permission catalog) live in
the `backend-auth` skill. The review procedure lives in `backend-security-review`.
`bun run check:security` (`scripts/check-security-quality.ts`) scans changed backend files and
requires a security evidence file. Known gaps: § Gaps at the end.
Examples that name `employee`, `leave`, or `payroll` are patterns for future HRIS modules.

## What `check:security` checks (BSEC001–BSEC004)

The scan reads production Go code under `apps/api/cmd/` and `apps/api/internal/` (not tests, not
`testdata`, not generated `store/` and `internal/contract/`), plus `apps/api/migrations/*.sql` and
`queries.sql` files, for the evidence rule.

| ID | Checks | Rule |
|---|---|---|
| BSEC001 | In `internal/modules/<module>/route.go` or `routes.go` (every module except `auth` and `me`; the named exceptions are the lookup prefixes of `settings` and `organization`, the eight exact `/me/` routes of `attendance`, and the 14 exact `/me/` routes of `permohonan`, `leave`, and `overtime` listed in S01): each direct `mux.Handle` registration names `RequirePerm` or `RequireAnyPerm`, or goes through a local `route(…)` or `protected(…)` helper; the file calls `RequirePerm` or `RequireAnyPerm` | S01 |
| BSEC002 | The same route files mention `Validate` (the request validator) | H02 |
| BSEC003 | No `fmt.Sprintf` that builds `SELECT … FROM`, `INSERT INTO`, `UPDATE … SET`, or `DELETE FROM` | D04 |
| BSEC004 | No `json:"password_hash"`, `passwordHash`, `refresh_token`, `refreshToken`, `access_token`, or `accessToken` tag in `internal/modules/` | H04 |

BSEC005 (worker validates `job.data`) no longer exists; review checks J06.

## S01 — Explicit authorization on every route (BSEC001)

```go
route := func(pattern, perm string, fn func(http.ResponseWriter, *http.Request) error, guards ...httpx.Middleware) {
    chain := []httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(perm)}
    chain = append(chain, guards...)
    chain = append(chain, d.Validate)
    mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
}
route("POST /api/app/rbac/divisions", rbac.SystemDivisionManage, h.createDivision)
```

(`apps/api/internal/modules/user/routes.go` is the reference.)

- `Authenticate` answers 401 for a missing or invalid access token. `RequireActive` answers 401 for a missing account and 403 for an account that is not `ACTIVE`.
- `RequirePerm(key)` answers 403 when the user lacks the key; `is_system` bypasses it. `RequireAnyPerm(keys...)` passes on any one key.
- The order is fixed: 401 before 403, 403 before 422. A new route keeps it.
- Every route gates itself. No route relies on a parent mux. Sub-routes such as `/import/preview`, `/export`, `/report/csv` are the most common misses.
- Permission keys are constants from `apps/api/internal/platform/rbac/permissions_gen.go`, generated from `packages/contract/permissions.yaml`. The spec names the key in `x-permission`.
- Map: list/detail/export/preview/status → `*:read`; create → `*:create`; update → `*:update`; delete → `*:delete`; restore → `*:restore`; sensitive actions → their own key (S14).
- Extra guards: `middleware.RequireSystem` (system accounts only), `ForbidActAs`, `d.Guard.RequireActAsCapability`.

This section owns the S01 exception. Its tests: T02.

- **Settings lookups.** The `GET` routes under `/api/app/settings/lookups/` in `apps/api/internal/modules/settings/routes.go` chain `Authenticate` and `RequireActive` and no key (ADR 0036 §8). They return active reference data only: a code, a name, and an id, filtered by the company scope of ADR 0035. `scripts/check-security-quality.ts` names this one BSEC001 exception; a new lookup route needs an ADR change.
- **Self-service.** A handler under `apps/api/internal/modules/me/` has no `RequirePerm` (the scan skips `auth` and `me`). It takes the account id from the token and reads or writes only rows of that account (S05). Use it for "my profile", "change my password", "my address". Do not use it when a permission key fits, or when the handler reaches another account's row.
- **Attendance self-service.** The routes under `/api/app/attendance/me/` in the `routes.go` file of the attendance module chain `Authenticate`, `RequireActive`, and `Validate`, with no `RequirePerm`, and carry `x-permission: "-"` (plan attendance D1, assumption A13; `modules/me` cannot import a module, A03). Each handler reads the employee from the token and never from the request (BR35, S05). `scripts/check-security-quality.ts` names this exception as an exact list of eight routes (method and path), not as a prefix. A ninth route needs a change of that list. Every other attendance route keeps `RequirePerm`, and the route file must still call it. A new self-service prefix outside `modules/me` needs a rule change reviewed by another model family.
- **Time off self-service (the definitive list).** These 14 method and path pairs chain `Authenticate`, `RequireActive`, and `Validate`, with no `RequirePerm`, and carry `x-permission: "-"` (plan time-off N12). Each handler reads the employee from the token and never from the request (S05), and has a 401 test and an own-row test. `scripts/check-security-quality.ts` holds the same list. It is exact: no prefix, no wildcard. Another method on a listed path, or a new path next to a listed one, keeps `RequirePerm`. A new `/me/` route needs a change of this list and of the checker, reviewed by another model family. The route file must still call `RequirePerm` for its other routes.
  - `permohonan` (8): `GET /api/app/permohonan/me/form-options`, `POST /api/app/permohonan/me/requests/preview`, `POST /api/app/permohonan/me/requests`, `GET /api/app/permohonan/me/requests`, `GET /api/app/permohonan/me/requests/{id}`, `POST /api/app/permohonan/me/requests/{id}/cancel`, `POST /api/app/permohonan/me/requests/{id}/cancellations`, `GET /api/app/permohonan/me/requests/{id}/attachments/{aid}`.
  - `leave` (2): `GET /api/app/leave/me/balances`, `GET /api/app/leave/me/ledger`.
  - `overtime` (4): `GET /api/app/overtime/me/orders`, `GET /api/app/overtime/me/orders/{id}`, `POST /api/app/overtime/me/orders/{id}/accept`, `POST /api/app/overtime/me/orders/{id}/decline`.
- **Public auth routes.** The `auth` module holds login, refresh, and logout. They still pass `BFFCredential`.
- HRIS has no global lookup route. Every list route needs `RequirePerm`.

## S02 — Activity log on every mutation

Every POST/PUT/PATCH/DELETE handler writes an activity log entry after the service succeeds and before `WriteSuccess`.
Use `activity.Writer` from `apps/api/internal/platform/activity/activity.go`: `Log` (fail-safe, uses the request identity),
`LogTx` (inside the caller's transaction, a failure fails the change), `LogFor`, `LogAs`. GET handlers never log.
`activity` is `Create | Update | Delete | Clean | Login | Logout`. No machine check exists in Go
(old R002 is retired): a route test per mutation asserts one `logging_activities` row (T02).
A refresh, an enqueue-only action (the worker logs), and a preview that only writes a cache are the usual exemptions;
write the reason in a comment. Documents with history also write a change row inside the transaction. Pattern: `../audit-log.md`.

## S03 — Logs contain no secrets

Never log tokens, passwords, password hashes, the `Authorization` header, cookies, the BFF secret, or a request body.
Log ids, counts, and outcomes as `slog` attributes. The API has no request-body logger, so no redaction list exists:
the safe rule is to never pass a body or a header map to a log call. `config.Config` prints a safe form; never log its fields one by one.

## S04 — Secrets come from the environment

Database URL, `PASETO_LOCAL_KEY` (64 hex characters), `BFF_SECRET`, and the S3 keys are read once in
`apps/api/internal/platform/config/config.go` (`caarlos0/env`; `notEmpty` stops the process when a required
value is missing). They never appear in code, tests, fixtures, or committed files. `**/.env.*` is gitignored.
`apps/api/.env.example` lists the names with placeholders. Tests read `.env.test`.

## S05 — Ownership and scope checks (IDOR)

A permission says "may read imports". It does not say "may read this import". When data belongs
to a user, the service checks it and returns 404 for an id out of scope, so the response does not confirm the id exists.

- Self-service routes (`/api/app/me/*`) take the account id from the token, never from the path.
- An actor cannot manage their own account (`errSelfManage` in `apps/api/internal/modules/user/errors.go`). In an act-as session the handler compares the path id with the real actor too (`refuseRealActor`).

## S06 — Request size limits

`apps/api/internal/app/app.go` sets `DefaultBodyLimit` of 1 MiB for every route, except the upload paths
that carry their own larger limit (`uploadPaths`). A route with a large body uses `middleware.BodyLimit(max, message)`.
A declared length over the cap is refused before any read; a streaming body that passes the cap fails with 413.
Never derive a storage key from the user's file name (S19). Check upload size before parsing.
Put `BodyLimit` on every route that reads a multipart body: the parser buffers the whole body before any file size check (L404).

## S07 — No CORS, no browser headers on the API

Only the BFF calls the API. The server binds to `127.0.0.1` (`LISTEN_HOST`, ADR 0031 item 8). The API sets no CORS and no CSP headers.
The BFF owns the browser headers (`apps/web/src/lib/csp.ts`). Never add a wildcard CORS header to make a browser call work:
the browser must not call the API. `CORS_ORIGINS` only feeds the origin guard of refresh and logout in the auth module.

## S08 — Supply chain

Commit `go.sum`. After a Go dependency change run `bun run --cwd apps/api vulncheck` (`govulncheck`).
After a JS dependency change run `bun run check:audit` (ignores in `../dependencies.md`). Fix or document each advisory in the PR (G15).

## Fraud and integrity (S09–S19)

HRIS holds personal data, access rights, and, in future modules, money values such as payroll.
Each rule below closes one class of fraud or error. Every module README lists its own abuse
cases; T11 turns each one into a test.

## S09 — Tenant isolation: not applicable

HRIS has no tenant and no organization boundary (`docs/product-context.md`, `AGENTS.md` → Open
decisions). Do not add `tenant_id` and do not claim isolation between organizations. Scope
rules inside one deployment use S05. A design that needs isolation is an open decision first.

## S10 — Server-computed authority and money fields

A client that sends `status`, a higher amount, or `created_by` must not approve its own request.
The request type carries ids, quantities, and user text. The service loads prices and rules from the database and sets the rest:

- `created_by` / `updated_by` = the email from `auth.UserFrom(ctx)`, passed to the service as the actor.
- Document numbers come from a database sequence or a locked counter row, never from the client.
- Status transitions are set by the service.
- Timestamps come from the database; a client `occurred_on` is checked against an allowed window.
- A computed field is not in the request schema of the spec. `additionalProperties: false` makes an extra field a 422.

Test: a request with an extra `status` or `created_by` stores the server value, or returns 422.

## S11 — Idempotency keys for money, balances, and documents

Pattern (HRIS has no implementation yet):

1. The request schema has `idempotency_key` (`format: uuid`) in the body.
2. Scope = operation + actor: `"<operation>:<actor id>"`. Another actor's key is a new request.
3. `request_hash` = SHA-256 of the canonical payload fields.
4. Replay check first: a row with the same scope and key → same hash returns the first result with `replayed: true`; another hash returns 409 `IDEMPOTENCY_CONFLICT`.
5. In the transaction, check the replay again, then write the effect. The effect row carries the scope, key, and hash. `UNIQUE (idempotency_scope, idempotency_key)` is the final judge.
6. A concurrent identical request that loses the unique race gets SQLSTATE `23505`, re-reads, and returns the winner's result.

Test: T08.

## S12 — Money and quantity invariants

- Spec: `minimum: 0` or `exclusiveMinimum` for quantities and amounts unless zero is valid.
- Postgres `numeric(p,s)` and exact decimal arithmetic, never `float64` (D07).
- Named `CHECK` constraints in the migration, mapped to a business error.
- Balance changes go through the module's one posting function, which refuses a negative result (D08).

Test: quantity 0 or negative → 422; a use above the balance → 400 and the balance unchanged; a direct SQL write that breaks a `CHECK` fails.

## S13 — Posted records are immutable

Posted documents, balance movements, approvals, and payroll runs have no update or delete path. A correction is a new row:
`reversal_of_id` (unique, one reversal per document) and status `REVERSED`; `correction_of_id` for movement corrections.
A posting checks the allowed period; write the window in the module docs.

Test: no update or delete function exists for posted tables (review). A reversal restores the balance; a second reversal → 409; a posting outside the period window → 400.

## S14 — Separation of duties

- One permission key per sensitive action (`system:account:assign`, `system:division:manage`; a future `leave:request:approve`), never a generic `write`.
- A required `reason` on reversals, corrections, and cancellations.
- The service blocks self-decisions: `if request.CreatedByID == actor.ID { return httpx.Forbidden(...) }`.
- RBAC delegation (`apps/api/internal/platform/rbac/assign.go`): no change to the actor's own account; protected roles (developer, system positions) stay under system-actor control; an actor cannot assign a role whose permissions they do not hold. The actor's access is read from the database in the same transaction, never from token claims.
- The change row holds `before` and `after`.

Test: the creator decides their own document → 403. An actor without a key assigns a role that has it → 403.

## S15 — Rate limits and lockout

`middleware.RateLimit` (`apps/api/internal/platform/httpx/middleware/limits.go`) is a Redis sliding window.

- A global limiter in `apps/api/internal/app/app.go` (`GlobalRateLimitOptions(env)`): per account (from a valid access token) or per client IP; a temporary block in production.
- The client IP is `middleware.ClientIPFrom(ctx)`. It reads `X-Client-IP` only after `BFFCredential` passed; `X-Forwarded-For`, `Forwarded`, and `X-Real-IP` are never read.
- `Enabled: false` turns a limiter off in tests. The login attempt counter in the auth module still runs.
- Login: attempts per email + IP and per IP in a window (`apps/api/internal/modules/auth`). Refresh and logout bucket by the account of their refresh token (`Identify`).
- Login gives the same response for an unknown account and a wrong password.

Test: N + 1 attempts → 429. Unknown account and wrong password give equal bodies.

## S16 — Verified external callbacks

HRIS has no inbound webhook and no server-to-server API today. The first webhook needs: HMAC over the raw body with a
constant-time compare (`crypto/subtle`, `hmac.Equal`), a timestamp window of 5 minutes or less, a unique provider event id
(replay → 200, no effect), and a re-read from the provider before any state change. Design it with the user first.

## S17 — Audit records that cannot change

The activity log (`logging_activities`) is operational and can be pruned by the cleanup River jobs (ADR 0034). Durable history lives
in domain tables written in the same transaction as the change: change tables of approvals and documents, reversal and correction rows.
- MUST NOT add an update or delete path to these tables.
- Redact before you write `before`/`after`: no passwords, tokens, or file contents (S03).

## S18 — Exports

Pattern (HRIS has no export yet; `export-csv`):
- Permission: the module's `*:read` key, or a dedicated `*:export` key.
- Cap: a row cap checked with a `count` query before rendering → 400 with a filter hint.
- Escaping: cells that start with `=`, `+`, `-`, `@`, tab, or CR get a `'` prefix.
- Report exports write an activity log entry.

## S19 — Uploads

An HTML file named `scan.png` must not run as a page.

- Size: `BodyLimit` on the route (S06) and a check of the file size before decoding.
- Probe the runtime value of the multipart part type before an upload design trusts it: the client sets it (L402).
- Type: magic bytes, with the declared MIME matching (`checkImage` in `apps/api/internal/modules/me/image.go`). The `me` module re-encodes images (`reencode.go`).
- Storage key: `storage.GenerateKey(module, entityID, ext)` (`apps/api/internal/platform/storage/storage.go`) → a random key. Never the user's file name.
- Download: `PresignGet(ctx, key, ttl)`; never serve user content inline from the API domain.
- Uploads reach the API through a BFF server route (ADR 0033 item 10), which applies the size and type limits first.

Test: HTML bytes with an image type → 400; a file over the limit → 413; the stored key never contains the original name.

## Identity, outbound calls, cost, surface (S20–S26)

These rules cover the OWASP API Security Top 10 (2023) items that S01–S19 do not. Where HRIS
does not meet the target today, § Gaps names it.

## S20 — One identity per route group

A refresh token used as an access token, or a role from the body, merges two identities (API5).

- Every route except `GET /health` first passes `BFFCredential` (the shared secret header, constant-time compare, refuses the call with 401 before any other work; BR3).
- `/api/app/*`: `Authenticate` accepts only a PASETO access token. `DecryptAccess` rejects a token of another type, so a refresh token is 401.
- `/api/auth/refresh`: only a refresh token (`DecryptRefresh`). An access token there is 401.
- A new route group gets its own credential and middleware, and a user token on it is 401. Design it with the user first.
- The actor, role, permissions, and `is_system` come from the verified credential, never from a path, header, or body field (S10).

Test: one wrong-credential test per route group: a refresh token as the Bearer token to an `/api/app/*` route → 401; an access token as the refresh token → 401; a call without the BFF secret → 401.

## S21 — No server-side request to a user-supplied URL (SSRF)

A fetch of `http://169.254.169.254/` or an internal host leaks credentials (API7). Current outbound calls use deployment-configured hosts:
object storage (`S3_ENDPOINT`, a key the server generated). For a new user or setting URL: allow only `https` and a host allowlist,
resolve the host and refuse private addresses, connect to that checked address, disable redirects, set a deadline (C04) and a size cap.
Design it with the user first. Test: `http://127.0.0.1`, `http://169.254.169.254`, a host that resolves to `10.0.0.1`, and a redirect to an internal host are each rejected.

## S22 — Bounded cost per request

One slow query or one huge body must not hold the pool for every user (API4).

- Request: `middleware.Timeout(60s)` sets a request context deadline. The handler and the queries must pass `r.Context()` so the deadline cancels the query; `WriteError` answers 504 for `context.DeadlineExceeded`.
- Database: set `statement_timeout` and `idle_in_transaction_session_timeout` on every API and worker connection, and bound the pool (`DATABASE_MAX_CONNS`). Gap: § Gaps.
- Lists: a hard `maximum` for `take` in the spec (D10) and the list window.
- Bodies: `DefaultBodyLimit` and `BodyLimit` (S06).
- Request schemas: every array has `maxItems` and every string `maxLength`.
- Search: free-text search on a large table uses a `gin_trgm_ops` index or a prefix match.
- `middleware.Sanitize` refuses a query value over 2,000 characters or with a NUL byte (400 `INVALID_INPUT`).

Test: an array over the cap → 422. A body over the limit → 413. A list with `take` over the maximum → 422. A query value over 2,000 characters → 400.

## S23 — Third-party responses are untrusted

A wrong value from an outside service must not change pay or status (API10). Parse the response into a known shape and validate it.
Set a deadline (C04) and a size cap. Re-check a value that changes money or status before you store it.

## S24 — Known deployed surface

A debug route or an open job board gives an attacker a map or a control panel (API9).

- Outside `BFFCredential` only `GET /health` is public (`apps/api/internal/app/app.go`).
- Every other route sits behind `BFFCredential`; every route outside the `auth` module sits under `Authenticate`.
- The API serves no documentation, debug, or job-board route. The spec is a committed file, not a route.

Test: a route test confirms that a new route outside `auth` returns 401 without a token.

## S25 — Credential storage

A leaked table of fast-hashed passwords, or a session that survives a password change, gives away accounts (API2).

- Passwords: argon2id PHC strings through `auth.HashPassword` and `auth.VerifyPassword` (`apps/api/internal/platform/auth/password.go`, `alexedwards/argon2id`). Login verifies a dummy hash for an unknown account, so timing does not reveal it.
- Tokens: PASETO v3.local through `aidanwoods.dev/go-paseto` (`apps/api/internal/platform/auth/tokens.go`). Refresh tokens rotate per use; the `refresh_tokens` row holds the `jti`, family, and expiry; a reused token revokes the family.
- Revocation: a password reset, a password change, and a role change revoke the account's refresh tokens.
- A future API key stores only the SHA-256 hash of a 256-bit random secret.
- Never compare a password, token, or key with `==`. Use `crypto/subtle`.

**Revocation of access tokens (ADR 0010).** Postgres is the only authority; no Redis entry exists.
Each revocation site writes `accounts.sessions_revoked_at` from the Postgres clock in its own transaction, under the account session lock.
`Authenticate` reads that time and the token family on every request. A token with `iat` at or before that time, or of a dead family, gets 401.
`RequireActive` blocks a suspended account on every request.

Test: after a password change, the old refresh token → 401. A reused refresh token revokes its family.

## S26 — No injection into logs, headers, or redirects

A newline forges a log line, CR or LF splits a response, and an open redirect phishes.

- Put user values in `slog` attributes, never in the message string. The JSON handler escapes control characters in every field.
- Header values come from code constants or validated values. A `Content-Disposition` file name is built from fixed text or validated numbers, or encoded.
- The API sends no redirect today. A new redirect goes only to a fixed path or an allowlisted origin. The web checks `next` itself (FS04).
- `httpx.RequestID` reads and writes the request id. Treat a client-sent id in logs as client data, not as proof.

Test: a body field `"A\nINFO forged"` produces one JSON log line.

## Gaps

Known places where HRIS does not meet a rule today. A change that touches one fixes it or records it in the review.

| Rule | Gap | Fix trigger |
|---|---|---|
| S02 | No machine check for the activity log on a mutation; a route test is the only guard | A change that adds a mutation adds the assertion |
| S18 | HRIS has no export yet, so the escaping helper does not exist | The first export |
| S20 | A route test that sends a refresh token as the Bearer token to `/api/app/*` is not confirmed for every group | Add it when a change touches `Authenticate` or adds a route group |
| S22 | `db.NewPool` sets no `statement_timeout`, `idle_in_transaction_session_timeout`, or connection timeout; the API and the worker share the setup | A separate task with the user's decision |
| S22 | A handler that does not pass `r.Context()` to its queries ignores the 60 s deadline | Review each new handler |
| S25 | A role (jabatan) permission edit revokes no access token; the token keeps its permissions until `ACCESS_TOKEN_TTL_SEC` (default 900 s). Instant loss is an open decision | An approved design |

## Other checks for the security review

- Workers validate their `Args` before use (J06). Job `Args` carry no secrets or tokens (J04).
- Redis keys are built from validated ids, never raw input.
- Password hashing and credential storage: S25. Rate limits for credential endpoints: S15.
- Outbound calls and third-party data: S21, S23, C04.
- The BFF side (session, CSRF, cookie) is checked by `frontend-security-review`.
