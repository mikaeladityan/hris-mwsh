# Security review: be-golang-bff, track be (T16 checkpoint)

Branch: `refactor/be-golang-bff-be`. Fork SHA `f85de40`. Contract SHA `3ffdc71`. Reviewed range: `f85de40..14872ab` (T01 to T15, then the fix units A and B).
Skill: backend-security-review. Reviewers: two read-only review units (S1 platform, S2 modules), the orchestrator (O-F1), and the BE worker (fix units A and B).

Scope: apps/api (Go API: `internal/platform/**`, `internal/app/**`, `internal/modules/{auth,me,rbac,user,activitylog,master}/**`, `internal/seed/**`, `cmd/**`, `migrations/`), plus `scripts/check-security-quality.ts` and `.github/workflows/sop-gate.yml`
Skill: backend-security-review

Confidence labels: **[Pasti]** read in code or run. **[Kemungkinan Besar]** inferred from library source. **[Menebak]** not verified.
Routes reviewed: 55 in S2 (activitylog 3, master 1, me 22, rbac 20, user 12 with the act-as grant routes) and the route chain of S1 (`internal/app/app.go`, the auth routes).

## Verification run

Run at HEAD `14872ab` (the last source commit; the evidence commit adds only this file). Output saved under `/tmp/hris-gobff/be/`.

| Command | Exit code | Last output |
| --- | --- | --- |
| `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/api gate` | 0 | `go vet`, `fmt:check`, `golangci-lint` `0 issues.`, `sqlc diff`, archtest `ok  …/internal/archtest 2.064s` |
| `bun run --cwd apps/api test` | 0 | 26 packages `ok`, 0 `FAIL` (for example `modules/me 29.428s`, `modules/rbac 19.897s`, `modules/user 19.294s`) |
| `bun test scripts/__tests__` | 0 | `231 pass`, `0 fail`, `Ran 231 tests across 15 files` |
| `bun scripts/check-parity.ts --strict` | 0 | `module-parity: 0 error`, `0 error, 0 warn` |

`go tool govulncheck ./...` (S1 and S2): `No vulnerabilities found.` `check:security` and its result are in the `Re-review:` line.

## Findings

Findings: 21 (S1: 13, S2: 7, O-F1: 1). Order: severity, then id. Every line: id, severity, file:line, one sentence.

Medium:

1. **O-F1 (medium, BR1)** `internal/app/app.go` chain: the TypeScript `sanitizer` middleware (NUL byte or over 2000 characters in a query value, content type outside JSON, multipart, or form) had no Go port, so a NUL byte reached Postgres and answered 500.
2. **S1-F1 (medium, API4)** `internal/app/app.go:91`, `internal/platform/httpx/middleware/limits.go:66`: the global rate limiter of the TypeScript API (`app.ts:86`) was not wired.
3. **S1-F2 (medium, BR14, AC16)** `internal/modules/auth/jobs.go:41`: the refresh-token cleanup job kept the default `ByState` (includes `completed`), so a finished job skipped the next daily insert and the job ran every second day.
4. **S1-F3 (medium, API4)** `internal/platform/httpx/middleware/validator.go:79`, `internal/modules/auth/routes.go:38`: `checkJSON` read the whole body with no cap; login and most JSON routes had no `BodyLimit`.
5. **S1-F4 (medium)** `internal/seed/seed.go:78-86`: a seed run with `NODE_ENV` unset used the public password `ChangeMe123!` and the upsert overwrote the real Super Admin password.
6. **S1-F5 (medium, lowered to low by the orchestrator)** `scripts/check-security-quality.ts:88-129`: BSEC001 did not see `mux.HandleFunc(`, another receiver, or a comment line, and passed a route file with one unprotected handler.
7. **S2-F1 (medium, A01)** `internal/modules/user/handler.go:177-295`, `internal/modules/rbac/handler_account.go:35`: in an act-as session the "not your own account" checks compared with the target, so the real actor could change its own Role, status, or password.
8. **S2-F2 (medium, A01, API5)** `internal/modules/user/service.go:200` (`fetchManageable`), `:400` (`resetPassword`): a plain `user:update` holder could reset the password of an account that holds more keys, and sign in as it.
9. **S2-F3 (medium, API4)** `internal/modules/me/reencode.go:36,65-98`: a 16-bit PNG of 6000×6000 px (36 MP) passed the 40 MP cap and needed about 290 MB to decode; no concurrency cap.

Low:

10. **S1-F6 (low)** `internal/platform/config/config.go:17`: `NODE_ENV` defaults to `development`, and the safe settings (Secure cookie, origin guard, limiter) follow it.
11. **S1-F7 (low, BR3)** `internal/platform/config/config.go:20`, `validate()` line 93: the private bind is a default, not a check; `LISTEN_HOST=0.0.0.0` starts without a warning.
12. **S1-F8 (low, BR7)** `internal/platform/httpx/middleware/bff.go:57-63`: an IPv6 address with a zone (`fe80::1%eth0`) kept the zone, exceeded `refresh_tokens.ip VARCHAR(45)`, and gave a 500.
13. **S1-F9 (low)** `internal/modules/auth/service.go:223`: no concurrency cap on argon2id verify (64 MiB each).
14. **S1-F10 (low)** `internal/modules/auth/service.go:92-95`: no per-email login counter across IPs (same as the TypeScript API).
15. **S1-F11 (low, API4)** `internal/platform/db/db.go:32`, `cmd/api/main.go:79-87`: no request deadline, so a slow query holds a pool connection.
16. **S1-F12 (low)** `internal/platform/config/config.go:40,123,50-55`, `internal/platform/storage/storage.go:64-77`: the config accepts weak production values (empty `CORS_ORIGINS`, an `http` S3 endpoint, empty S3 keys).
17. **S1-F13 (low, A03)** `.github/workflows/sop-gate.yml:182,278,336`: the `setup-go` pin comment said `# v6`, not an exact tag.
18. **S2-F4 (low, API4)** `internal/modules/me/notification.go:35`, `internal/modules/me/actas.go:186`: `page` was unbounded on two list routes; the `int32` offset wrapped, and Postgres answered 500.
19. **S2-F5 (low, API4)** contract `GET /api/app/master/users` and `GET /api/app/users` `search` (no `maxLength`), `RequestRolePermission.permissions` and `RequestPositionOrder.ids` (no `maxItems`); `internal/modules/rbac/service_role.go` `uniqueKeys` is O(n²).
20. **S2-F6 (low, S26)** `internal/platform/activity/activity.go:74`: `describe` kept control characters from user values, so a line break could forge a log line.
21. **S2-F7 (low, S15, S22)** `internal/modules/me/routes.go:58,60,79`: no per-route rate limit on `PATCH /me/password` and the two upload routes.

High: none.

## Remediation

Remediation: each finding has a disposition below. Every fix was test-first: the new test failed before the code change and passed after it (RED runs of unit B in the list at the end of this section).

| Id | Disposition | Fix commit | What changed, and the test |
| --- | --- | --- | --- |
| O-F1 | Fixed (unit A) | `5d23a75`, `115dfe4` | The sanitizer is one global middleware after `ClientIP` with the same codes and messages. Tests: `sanitizer_test.go`, `chain_test.go`. |
| S1-F1 | Fixed (unit A) | `115dfe4` | `middleware.RateLimit(GlobalRateLimitOptions(cfg.Env))` is in the `app.go` chain; `/health` stays outside. Test: `chain_test.go`. |
| S1-F2 | Fixed (unit A) | `f3cfd63` | The cleanup job `UniqueOpts.ByState` has no `completed`. Test: complete, insert again, not a duplicate. |
| S1-F3 | Fixed (unit A) | `5d23a75`, `115dfe4` | One default body limit of 1 MiB; the uploads and the rbac 64 KiB routes keep their own. Test: login with 2 MiB gives 413. |
| S1-F4 | Fixed (unit A) | `94620e6` | The public seed password is refused unless `NODE_ENV` is `development` or `test`; the email is lower-cased; a configured password passes the password rule. The upsert stays as in TypeScript (unit A decision). |
| S1-F5 | Fixed (unit A) | `bdbac0f` | BSEC001 matches `.Handle(` and `.HandleFunc(` on any receiver and ignores comment lines. The Go route-table test of T14 stays the real gate. Tests in `scripts/__tests__`. |
| S1-F6 | Accepted risk | none | Same default as the TypeScript API. Deploy note to T25: set `NODE_ENV=production` on the host. |
| S1-F7 | Accepted risk | none | `LISTEN_HOST` is a deploy setting. Deploy note to T25: keep the API on a private interface. |
| S1-F8 | Fixed (unit A) | `5d23a75` | `addr.WithZone("")`. Test with `fe80::1%eth0` in `bff_test.go`. |
| S1-F9 | Accepted risk | none | The login counters and the global limiter bound the rate. Deploy note to T25. |
| S1-F10 | Accepted risk | none | Same as the TypeScript API; a per-email block allows a lockout of a victim. |
| S1-F11 | Fixed (units A and B) | `5d23a75` (60 s deadline), `a8bdd9d` (504) | A 60 s `context.WithTimeout` middleware (TypeScript `timeout(60000)`). `httpx.WriteError` maps `context.DeadlineExceeded` to 504 `HttpException`. No `statement_timeout` (unit A decision). Test: `httpx_test.go`. |
| S1-F12 | Accepted risk | none | Production config checks go to the deploy notes of T25. |
| S1-F13 | Fixed (unit A) | `0baddf8` | The `setup-go` pin is v6.5.0 `924ae3a1cded613372ab5595356fb5720e22ba16` with the comment `# v6.5.0` on all three lines. |
| S2-F1 | Fixed (unit B, variant) | `6db9fe8` (user), `5b60b9f` (rbac) | A user write (profile, role, status, reset-password, hard delete) and an rbac role assignment refuse when the target is the token subject **or the real actor** (`Act.ID`). The answer is the existing self-refusal. No contract change. Tests: `user/actas_self_test.go` (a real act-as session in Redis; RED showed the status of the real actor changed to `SUSPENDED`), `rbac/account_test.go`. |
| S2-F2 | Fixed (unit B, user decision 2026-12-21) | `14872ab` | A non-system actor manages (profile, status, reset-password, role) only an account whose Role keys the actor holds (`rbac.MissingPermissions`). It runs in `fetchManageable`, again in `recheckManageableLocked` under `RBAC_GRANT` with keys read in the transaction, and in both `assertRoleAssignable` functions. Refusal: 403 `FORBIDDEN`. This differs from the TypeScript API on purpose; T25 updates `docs/modules/rbac`. Tests: `user/delegation_test.go`, `user/recheck_test.go`, `rbac/account_test.go`. |
| S2-F3 | Fixed (unit B) | `b5d9616` | The 40 MP cap stays. A decoded-size budget (width × height × bytes per pixel of the color model, at most 160 MiB) and a process semaphore of 2 concurrent decodes that honors `ctx` run before and around the decode. A refused image answers 422. Tests: `me/reencode_test.go`. |
| S2-F4 | Fixed (unit B) | `9285dcb` | `httpx.CheckListWindow` in `listNotifications` and `actAsTargets`; the false `nolint` reason is replaced. A page beyond the window answers 422 (the TypeScript API had no window here: an accepted hardening). Tests: `notification_test.go`, `actas_test.go`. |
| S2-F5 | Fixed in Go (unit B); contract part to T23 | `21c0143` | `len(permissions) > len(rbac.Keys)` and `len(ids) > 500` are refused with the validator error shape before any loop. The contract `maxLength` (100) on both `search` fields and `maxItems` on the two arrays go to T23 (ARC). Tests: `role_test.go`, `position_test.go`. |
| S2-F6 | Fixed (unit B) | `8093b84` | `describe` strips `unicode.IsControl` runes, also from the act-as target email. Tests: `activity_test.go`. |
| S2-F7 | Accepted risk | none | The global limiter of S1-F1 covers these routes (TypeScript parity). A per-account limit on the password and upload routes is a later hardening. |

Choices that the ADRs did not decide (unit B):

- The 504 body is the `HttpException` body with the message `Gateway Timeout` (hono/timeout wording).
- A decoded image over the pixel cap or the byte budget answers 422 `ValidationError` with a new message per route (`Image dimensions too large`, `Dimensi gambar tanda tangan terlalu besar`). Before, an image over 40 MP answered 500 `IMAGE_PROCESS_ERROR`.
- The decode slot covers the decode and the downscale, because the full-size source lives until `fit` has copied it.
- S2-F1: the check is a handler pre-check on the path id. The service rules stay. The delegation read in an act-as session still uses the keys of the target account (the session subject).
- S2-F2 covers the rbac `PATCH /accounts/{id}/role` too, not only the user module, so that the rule has no second path. Hard delete does not use the key rule (the decision lists four actions). The existing test `TestChangeRole` ("a non-system actor changes a Role inside its access") used a richer target; it now uses a target inside the actor keys.
- S2-F5: the position order limit is 500 ids, the permission list limit is the registry size.

RED runs of unit B (each before the code change; output under `/tmp/hris-gobff/be/red-*.txt`):

- 504: `status = 500, want 504` (bare and wrapped).
- Control characters: the NUL entry was not written at all (`entries = []`), and a line break stayed in the act-as description.
- Page window: `got 500 … OFFSET must not be negative` on both lists.
- S2-F5: `status = 409, want 422` (position order) and `got 200` (permissions).
- Decode: `got 500 … IMAGE_PROCESS_ERROR, want 422`, plus the budget and slot unit tests.
- S2-F1: the real actor was suspended and its profile changed through the act-as token (`status = 200, want 403`); rbac `status = 200, want 403`.
- S2-F2: `status = 200, want 403` for profile, role, status, and reset-password. The in-transaction recheck was checked by break-and-restore: with the key rule removed from `recheckManageableLocked`, `TestRecheckManageableLockedRefusesAnAccountWithKeysTheActorLacks` failed (`a richer account: err = <nil>, want 403`), and the code was restored.

## OWASP coverage

Integrity classes:

| Class | Result |
| --- | --- |
| Idempotency | n/a: no stock, money, or document POST in this scope. Cleanup jobs are unique jobs (River `UniqueOpts`). |
| Race conditions | Not found. Session lock, then `RBAC_GRANT`, then the account row (D14); hard delete re-checks status in the statement; addresses use a `FOR UPDATE` user lock; signature upload uses the partial unique index (23505 → 409); the key rule of S2-F2 runs again under the lock. |
| N+1 | Not found. List flags come from one batch, position order from one `unnest` write; no query in a loop (S2 hand review). |

OWASP Top 10:2025:

| OWASP | Result |
| --- | --- |
| A01 Broken Access Control | Found: S2-F1, S2-F2 (both fixed). All 36 non-`me` routes carry `Authenticate`, `RequireActive`, then `RequirePerm` or `RequireAnyPerm`; the 22 `me` routes filter by the token account; a foreign id gives 404. Tenant isolation: n/a (S09). |
| A02 Security Misconfiguration | Found: S1-F3 (fixed), S1-F6, S1-F7, S1-F12 (accepted, deploy notes). CORS on `CORS_ORIGINS`; no debug route. |
| A03 Software Supply Chain Failures | Found: S1-F13 (fixed). `govulncheck`: no vulnerabilities. Dependencies did not change in unit B. |
| A04 Cryptographic Failures | Not found: PASETO v3.local, argon2id, refresh cookie `HttpOnly`, secrets from config. TLS ends at the proxy (outside this repo). |
| A05 Injection | Not found: all queries are sqlc statements with bound parameters; `ILIKE` escapes `\`, `%`, `_`; no client-chosen `ORDER BY`. NUL bytes: O-F1 (fixed). |
| A06 Insecure Design | Found: S2-F2 (fixed by user decision). Abuse-case walk below. |
| A07 Authentication Failures | Found: S1-F9, S1-F10 (accepted), S1-F4 (fixed). Login and refresh rate limits exist; refresh rotation and revocation are in one transaction (BR8, ADR 0010). |
| A08 Software or Data Integrity Failures | Found: S1-F2 (fixed), S2-F6 (fixed). Every POST, PUT, PATCH, DELETE handler writes the activity log. |
| A09 Security Logging and Alerting Failures | Found: S2-F6 (fixed). No secret in a log line; request id on every answer. Alerting on 5xx and auth failures has no rule here. |
| A10 Mishandling of Exceptional Conditions | Found: S1-F11 (fixed: 504). Store errors map to a generic 500 body; no SQL text or stack in a response. |

OWASP API Security Top 10:2023:

| OWASP | Result |
| --- | --- |
| API1 Broken Object Level Authorization | Not found: every `me` query filters by the token `account_id` or `user_id`; a foreign id gives 404. |
| API2 Broken Authentication | As A07. |
| API3 Broken Object Property Level Authorization | Not found: bodies pass the contract validator; DTOs carry no password or hash. |
| API4 Unrestricted Resource Consumption | Found: S1-F1, S1-F3, S1-F11, S2-F3, S2-F4, S2-F5 (fixed; the contract bounds go to T23). List window `page × take` at most 10 000 on every list. No database `statement_timeout` (accepted). |
| API5 Broken Function Level Authorization | Found: S2-F2 (fixed). One permission key per action; the act-as grant routes add `RequireSystem`. |
| API6 Unrestricted Access to Sensitive Business Flows | Found: S1-F1 (fixed), S2-F7 (accepted). |
| API7 Server Side Request Forgery | n/a: no outbound request from a user value in this scope. |
| API8 Security Misconfiguration | As A02. |
| API9 Improper Inventory Management | Not found: the route table test of T14 checks method, path, and permission per spec route. |
| API10 Unsafe Consumption of APIs | n/a: no third-party API in the modules of this scope. |

## Abuse-case walk

| Endpoint group | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `PATCH /users/{id}/{profile,role,status}`, `POST /users/{id}/reset-password` | ok (actor from the token, never the body) | ok (atomic writes under the session lock) | ok after S2-F1 and S2-F2 | n/a | n/a | n/a | n/a |
| `PATCH /rbac/accounts/{id}/role`, `PUT /rbac/roles/{id}/permissions` | ok | ok | ok after S2-F1, S2-F2, S2-F5 | n/a | ok (array caps) | n/a | n/a |
| `POST /me/photo`, `POST /me/signature` | ok | ok | ok | ok | ok after S2-F3 | n/a | ok (type from the bytes, re-encoded, random key) |
| `GET /me/notifications`, `GET /me/act-as/targets` | ok | n/a | ok | ok (own rows) | ok after S2-F4 | n/a | n/a |
| `POST /activity-logs/clean` | ok (days bounds 365 to 36 500) | ok (unique job) | ok | n/a | ok | n/a | n/a |

## Open items outside the findings

- Contract bounds (S2-F5): `maxLength: 100` on the two `search` fields, `maxItems` on `RequestRolePermission.permissions` and `RequestPositionOrder.ids`. Owner: T23 (ARC).
- Deploy notes to T25: S1-F6 (`NODE_ENV=production`), S1-F7 (private `LISTEN_HOST`), S1-F9 (argon2id load), S1-F12 (production config).
- Docs to T25: `docs/modules/rbac` records the key rule of S2-F2 as a deliberate difference from the TypeScript API.

## Re-review:

Re-review: fix units A and B (commits `5d23a75` to `14872ab`) were checked with `bun run --cwd apps/api gate` (exit 0), `bun run --cwd apps/api test` (exit 0, 26 packages `ok`),
`bun test scripts/__tests__` (exit 0, 231 pass), and `bun scripts/check-parity.ts --strict` (exit 0).
Findings O-F1 and S1-F1 to S1-F5, S1-F8, S1-F11, S1-F13, and S2-F1 to S2-F6 are fixed (S2-F5 in part: the contract bounds go to T23). S1-F6, S1-F7, S1-F9, S1-F10, S1-F12, and S2-F7 are accepted risks.
No high or medium finding stays open.
`bun run check:security -- --base "$(git merge-base origin/staging HEAD)" --head HEAD` exit 0: `security-quality: PASS (273 changed files, 1 security scope(s))`.

Status: PASS
