# Security review: account activation links (be)

Branch: `feature/account-activation-be`. Plan: `docs/plans/2026-12-24-account-activation.md` (T10 to T19). Reviewed range: `5848a783..HEAD` (commits `fbbc6b8d` T10, `2aa40bd1` and `8aa2d727` T11, `cda7cb14` T12, `de49ee72` T13, `7f70fcd2` T14, `f39e79a5` T15, `b1c8c0ba` T16, `a17f2647` T17, `16364f03` T18, `c8d71901` T19).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review, ledger row `self-review BE`). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/platform/accountlink, apps/api/internal/platform/accountadmin, apps/api/internal/platform/authsettings, apps/api/internal/modules/auth (link redeem), apps/api/internal/modules/user (access-link routes, create flag, status), apps/api/internal/modules/employee (account-link routes, import credentials, deadline job), apps/api/internal/app
Skill: backend-security-review
Findings: no must-fix and no should-fix finding; 4 observations (O1 to O4), none a security defect
Remediation: none needed for a security defect. O1 and O3 go to the records task. O2 and O4 need no change.
Re-review: first review of the track. The scan `bun run check:security -- --base 5848a7833ce490363b38be5b8450f2af88eeef72 --head HEAD` and `bun run --cwd apps/api vulncheck` are CI only (user decision 2026-12-23, temporary deviation); the worker ran no gate and no database test.
Re-review after CODE review r1 (part A): four product changes touch the reviewed surface. (1) The bulk run returns personal data only for an item whose scope the run confirmed under the lock; a FAILED item holds none (S09). (2) The user access-link issue and void take RBAC_GRANT after the account session lock, so the actor and target key check serializes with a Role change (UA-BR8, D14). (3) `accountlink.Issue` voids expired rows a second time when the live read finds none, so no 409 comes from a link that expires mid-call (D03). (4) The redeem audit line adds the link expiry and the employee number; it holds no token and no password. Each change has a test (CI only, user decision 2026-12-23, temporary deviation). The worker ran no scan, no gate, and no database test.
Re-review after CODE review r1 (part B): three product changes touch the reviewed surface. (1) `InsertLink` stores the employee or profile name of the issuer in `issued_by_name`, read in the same statement from `employees` and `users` by the issuer account id; the passed email stays only as the fallback, and the audit lines are unchanged (no token, no password). (2) The state reads (`GetLinkState`, the employee list, count, selection, preview, and the user list and detail) order the unused, unvoided row first, so a `created_at` tie never hides a live link; no read gains a column or a write. (3) `auth.UnusableHash` takes its 32 bytes from a reader through `unusableHashFrom`; production passes `crypto/rand`. `authsettings.ReadLinkSettings` moves its clamp into `clampLinkSettings` with no change of behavior. Each change has a test (CI only, user decision 2026-12-23, temporary deviation). The worker ran no scan, no gate, and no database test.
Re-review after CODE review r2: one product change touches the reviewed surface. The seven state reads (`GetLinkState`, the employee list, count, selection, preview, and the user list and detail) now order by `created_at DESC` first and use the unused, unvoided row only to break a tie, so a voided latest link gives `NONE` as the State read of `auth/data.md` says (AA-BR18). No read gains a column, a write, or a token. The other r2 fixes change tests only. The worker ran no scan, no gate, and no database test (CI only, user decision 2026-12-23, temporary deviation).
Status: PASS

Routes reviewed: 8 new or changed (`POST /api/auth/link/redeem`, `POST` and `DELETE /api/app/users/{id}/access-link`, `POST` and `DELETE /api/app/employee/employees/{id}/account-link`, `POST /api/app/employee/account-links/bulk`, `POST /api/app/employee/account-links/preview`, `GET /api/app/employee/employees/selection`) and `POST /api/app/users` and `PATCH /api/app/users/{id}/status` (behavior change). The other routes of the user and employee route tables were read for a missing gate: none is missing.

## What changed

- A new platform package `accountlink` makes, reads, and voids the link, and counts the rate limits. A token is 256 random bits; the table stores only its SHA-256.
- The public route `POST /api/auth/link/redeem` sets the password from a token. The issue and void routes exist for an employee and for a User-menu account.
- The User-menu create sets `must_change_password` (T19). A status change to ACTIVE reactivates a deadline-locked account (T19). The deadline job also selects an account with no employee (T16).

## Observations

1. **O1, own-account check order (S05, UA-AC4)**: `linkService.lockTarget` answers 403 for the own account before the scope read (`user/access_link.go:65`). The accepted deviation of the plan says the scope check comes first. The order leaks nothing: the actor knows its own id, and an own account is always in its own scope. The records task aligns `flow.md` with the code.
2. **O2, reactivate keeps the sessions (S25)**: `setStatusLocked` calls `accountadmin.Reactivate` for ACTIVE. It revokes no session. The deadline job already ended every session when it locked the account, and the flag keeps the new login on the change-password step, so no gap exists.
3. **O3, unused queries (G-rules)**: T15 left three sqlc queries unused (`CountImportAccountRows`, `ListCredentialEntryInfo`, `InsertImportCredentials`). They carry no risk. The records task lists them for cleanup.
4. **O4, client IP source of the redeem limit (S15, S20)**: the redeem limit counts `middleware.ClientIPFrom`. That middleware is unchanged and was not re-reviewed here. The check `TestNoRouteSkipsTheBFFCredential` and the BFF credential keep the route behind the BFF. QA checks the forwarded address in the staging black-box run.

## Business rules without a test (L007)

None found for the BE rows of this track. The rows map to tests: AA-BR2 to AA-BR12 (`accountlink_test.go`, `link_redeem_test.go`, `account_link_test.go` of `app`, `employee`, and `user`), AA-BR17 and UA-BR1 (`must_change_test.go`, `user_create_flag_test.go`, `password_deadline_noemployee_test.go`), UA-BR3 and UA-BR5 (`access_link_test.go`, scope lock race tests). Tests run in CI.

## Checklist coverage (BE hand-off result)

### 1. Authorization (S01, S05)
- Every new `/api/app` route has Authenticate, RequireActive, the permission (`user:update` for the User menu, `employee:manage` for the employee routes), then the body limit and the validator. The permission is wrapped in `ForbidActAs`, so an act-as token cannot issue or void a link.
- `POST /api/auth/link/redeem` is the one new public route (S24). Its chain is body limit, IP limiter, validator, handler. It reads no identity from the request: the token decides the account.
- IDOR: the issue and void paths take the account session lock, then read the actor scope, the employee owner, the protected target, and the held keys again under the lock (`lockTarget`). A scope miss and an unknown id give one 404 body (UA-AC4). An employee-owned account answers 409 from the User menu (UA-BR3). The own account answers 403.
- The actor is `auth.UserFrom` / `middleware.UserFromRequest`, never the body (S10).

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql` and sqlc. No string-built SQL. The redeem is one conditional update (`MarkLinkUsed`: unused, not voided, not expired, account not SUSPENDED, purpose matches the flag) with the clock read after the lock wait. The bulk path runs one transaction per item; no query runs in a loop over the whole result without a bound (the bulk run is capped at 200 employees by the spec).

### 3. Input (H02, H03, S06)
- The issue, bulk, and preview routes carry `BodyLimit` of 64 KiB. The redeem route carries the session body limit. The token has a fixed 43-character base64url shape (`HashToken` rejects any other text with no database call). The User-menu issue body accepts only `replace_link_id`; another field, such as `password`, answers 422 (UA-AC5).

### 4. Data exposure and token handling (H04, E04, S03)
- The plain token exists only in the issue answer (single, bulk). Every such answer sets `Cache-Control: no-store`. The table stores only the hash. No token or password is in an activity line, a notice, an error, or a log: the code of the track has no `slog` call, and the Go API has no request body logger.
- The redeem answer returns the purpose and the account state only: no token and no cookie.
- The audit line of an issue holds the link id, the purpose, and the expiry. The line of a deadline suspend holds the account id and the days, no email and no name (BR41).
- Import credentials: the account is made with an unusable hash and no default password (T15). No password reaches the credential file any more.

### 5. Configuration (S04, S07, S08)
- New settings and variables are in `config.go` and `.env.example`. The link limits are code constants, not settings, so no business user can weaken them. No secret is in code, tests, or fixtures. No new dependency. `govulncheck` needs the vulnerability database, so it is CI only.

### 6. Jobs and integrations (J04, J06, C04)
- The deadline job branches on a null `employee_id`: it takes the account session lock directly, then runs `LockForDeadline` (a conditional update), revokes the sessions, writes the activity line, and sends the notice in one transaction. It does not void the live link. The redeem of such a link answers the uniform 404 while the account is SUSPENDED.
- No outbound call was added. The `wa.me` number is built from stored digits and a settings country code, never from the request.

### 7. Organization scope (S09)
- No organization or tenant boundary added. The company access scope of ADR 0035 is applied by the existing `recheckScopeLocked` and the deadline notice recipients.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- Uniform answers: an unknown, malformed, used, expired, voided, purpose-mismatch, and suspended-account link give the same 404 `LINK_INVALID` body. The preread runs before the password policy, so a weak password does not show that a link is live (AA-AC33).
- Rate limit: 20 redeems per client IP and 60 issue or void calls per actor in a 900 s fixed window, counted by one Lua script. There is no per-token key, so no counter shows which tokens exist. The limiter fails closed with 503 when Redis is down, and a nil limiter also gives 503.
- Idempotency (S11): a link is not a balance, money, or document post. The guard is the `replace_link_id` check (`LINK_ALREADY_LIVE`, `LINK_CHANGED`, 409) under the session lock, and a unique live link per account. The void takes `link_id` and answers `LINK_NOT_LIVE` or `LINK_CHANGED`.
- Races: the redeem, the issue, the void, the status change, and the deadline lock all take the account session lock (D14). Tests: `TestT18_LockForDeadlineWaitsForAHeldAccountRow`, the scope lock race tests of `user` and `employee`, and `TestRedeemRaceHasOneWinner` and `TestRedeemWaitingForTheLockPastExpiryAnswers404`.
- Revocation (S25): the redeem ends every session with `ResetSessions` in the same transaction; a manager suspend or resign voids the live link with `ACCOUNT_ENDED` (T17).
- The flag "must change password" is enforced by `RequireActive` with a deny-by-default allowlist: the new User-menu account reaches only `PATCH /api/app/me/password` and `GET /api/app/me` (UA-AC1, AA-AC24).
- DB constraints back the service checks: the two period CHECKs of migration 00035 and the link table constraints (T10).

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- The redeem accepts only the link token. A refresh token or an access token in the body is not a valid 43-character link token and gives the uniform 404.
- Cost (S22): redeem work is bounded by the IP limit and the hash is one SHA-256. The argon2id hash runs only after the preread finds a live link and the password passes the policy, so a dead token costs no argon2id work.
- No debug route, no redirect, no outbound request (S21, S24, S26).

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /auth/link/redeem | ok: account and purpose come from the token row | ok: one atomic mark, the second call gets 404 | n/a (public, IP limit) | n/a | ok: password policy 422, link kept | n/a | n/a |
| POST /users/{id}/access-link | ok: other body field gives 422 | ok: `replace_link_id` guard, 409 | ok: 401 and 403 tests | ok: 404, same body as unknown id (UA-AC4) | n/a | n/a | n/a |
| DELETE /users/{id}/access-link | ok: `link_id` must match | ok: `LINK_NOT_LIVE` 409 | ok | ok: 404 after the lock | n/a | n/a | n/a |
| POST /employees/{id}/account-link, DELETE | ok | ok: same guards | ok | ok: employee scope BR14 | n/a | n/a | n/a |
| POST /account-links/bulk, /preview | ok: eligibility read again per item under the locks | ok: per-item result, no replay of tokens | ok | ok: out-of-scope item reads as unknown | ok: capped at 200 items by the spec | n/a | n/a |
| POST /users (flag) | ok: the server sets the flag; the body cannot clear it | ok: unique email, 409 | ok | ok: company scope 404 | n/a | n/a | n/a |
| PATCH /users/{id}/status | ok | ok: Reactivate is a conditional update, a second call falls back to SetStatus | ok | ok | n/a | n/a | n/a |

## Coverage (owasp.md)
- Idempotency: found, handled: the guard is the `replace_link_id` and `link_id` check under the lock (see section 8).
- Race conditions: not found: every write path takes the account session lock; the redeem decides in one conditional statement.
- N+1: not found: the bulk run is bounded at 200 employees and runs one transaction per item by design.
- A01 Access control / API1 / API5 / API7: not found: see section 1; no outbound request.
- A02 Misconfiguration / API8: not found: the limits are constants; the redeem has a body limit; no debug route.
- A03 Supply chain: n/a: no dependency changed; `govulncheck` is CI only.
- A04 Cryptography: not found: 256-bit random token from `crypto/rand`, SHA-256 at rest, constant shape check, argon2id for the password.
- A05 Injection: not found: sqlc only; no string-built SQL.
- A06 Insecure design / API6: not found: the abuse-case walk above.
- A07 Authentication / API2: not found: uniform 404, IP limiter, fail closed, sessions ended at redeem.
- A08 Data integrity: not found: the activity line is written in the transaction of the change; a rollback removes it.
- A09 Logging and alerting: not found: no token, password, or email value in a line.
- A10 Exceptional conditions: not found: a limiter failure gives 503 without the cause; a redeem failure rolls back the mark.
- API3 Object properties: not found: generated response types; the token field exists only in the issue answers.
- API4 Resource consumption: not found: body limits, IP and actor limits, 60 s timeout.
- API9 Inventory: not found: the spec holds every new operation; the route table test checks the match.
- API10 Third-party APIs: n/a: no third-party call.
