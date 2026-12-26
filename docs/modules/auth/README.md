# Auth — login, token refresh, logout

Status: implemented (login, refresh, logout, refresh token retention, session persistence)
(`2026-11-16-refresh-token-retention`, branch `feature/refresh-token-retention`)

Commit `40f88c54` (2026-12-21) imported these module docs without the earlier plans, benchmarks, or QA reports. Dated sections keep the code paths and issue numbers of their date; the TypeScript paths ended with ADR 0031.

Owner modules: backend `apps/api/internal/modules/auth/` (cleanup job: `cleanup.go` and `jobs.go` in the same folder); contract `packages/contract/openapi/paths/auth.yaml`
Base path: `/api/auth`
Legacy docs: `apps/api/docs/auth/`, `apps/api/docs/AUTH.md` (behavior before this folder)
Design: [data.md](data.md), [flow.md](flow.md) (no `api.md`, no `ui.md`: the change adds no endpoint and no screen)
Plans: `2026-11-16-refresh-token-retention`

## Purpose

The auth module logs a person in to HRIS, rotates the session, and logs the person out. It
issues a PASETO v3.local access token and a refresh token, and stores one `RefreshToken` row
per issued refresh token. This folder starts with the refresh token retention change (issue
#341). The legacy docs still describe the login, refresh, and logout flows.

## Problem and impact

- Problem: the app never deleted rows of `refresh_tokens`. Logout and revocation only set
  `revoked_at` (`apps/api/src/modules/auth/auth.service.ts:308`). Each login adds one row, and
  each refresh rotation adds one more row, about every 15 minutes while a user is active
  (`ACCESS_TOKEN_TTL_SEC` 900, `apps/api/src/config/env.ts:35`). The table only grows.
- Who has it: the operator of each HRIS deployment (database size, backup time) and every user
  whose IP and user agent stay stored with no end date (personal data, UU 27/2022).
- Evidence (developer dev database, 2026-11-16, issue #341): 1,475 rows, 596 expired, 1,428
  revoked, 37 live, 12 accounts, oldest row 2026-10-07, 968 kB.
- Estimate for production: 100 users active 8 hours a day give about 3,000 rows a day, about
  1 million rows a year (issue #341) [Likely].
- Outcome: a daily background job deletes each row 30 days after its `expires_at`. Login,
  refresh, logout, and reuse detection behave as before.
- Success signal: after a run, no row has `expires_at` older than the retention period, and the
  auth and OIDC test suites stay green.
- Non-goals: no change to the refresh token TTL, the rotation, or the reuse detection; no early
  delete of revoked rows; no screen; no session list for the user; no change to the activity
  log retention; no fix of the login rate limiter (issue #340, branch
  `bugfix/login-limiter-atomic-ttl`).
- Affected modules and data: `auth` (`RefreshToken`), the worker process (`src/worker.ts`),
  `src/config/queue.ts` (`QUEUES`), `src/config/env.ts`, `apps/api/.env.example`.

## Codebase findings

- Exists: `RefreshToken` with `expires_at`, `revoked_at`, `replaced_by_id`, `user_agent`
  (500), `ip` (45), and `@@index([expires_at])` (`apps/api/prisma/schema.prisma:271-288`). The
  index serves the delete query; no migration is needed [Likely].
- Exists: `replaced_by_id` is a plain column, not a relation, so a delete breaks no foreign key
  (`schema.prisma:279`). `SsoSession.erp_family_id` also has no foreign key to `refresh_tokens`
  (`schema.prisma:2212`).
- Exists: the PASETO library refuses a token whose `exp` is past, by default
  (`paseto@3.1.4`, `lib/help/assert_payload.js:109`). `decryptRefresh` does not set
  `ignoreExp` (`apps/api/src/lib/paseto.ts:55-58`). The PASETO `exp` and the row `expires_at`
  both come from `REFRESH_TOKEN_TTL_SEC` (`paseto.ts:44`, `auth.service.ts:106`).
- Exists: every read of a row by family needs a live row: `expires_at > now`
  (`auth.service.ts:47`, `apps/api/src/modules/oidc/token/token.service.ts:165`,
  `apps/api/src/modules/application/me/sso/sso.service.ts:79`).
- Exists: reuse detection reads the row of a rotated token by `jti`. When the row is current
  no more, it revokes the whole family (`auth.service.ts:174-202`). A missing row gives
  401 "Refresh token not recognized" and revokes nothing (`auth.service.ts:175`). So a row
  must stay until its token expires.
- Reuse: the SSO session cleanup is the pattern: a repeatable job, a Redis `SET NX` lock with
  a token, a release script in `finally`, batches of 1,000 (`apps/api/src/modules/oidc/queue/sso-cleanup.worker.ts:8-25`,
  `sso-session.service.ts:16`, `sso-session.service.ts:273-284`, `apps/api/src/queues/sso-session.queue.ts:84-86`).
- Reuse: a retention setting in env: `STOCK_ATTACHMENT_RETENTION_DAYS: positiveInt({ default: 30 })`
  (`env.ts:55`).
- Affected: the other daily jobs run at 03:00 WIB on 1 Jan and 1 Jul (activity log wipe,
  `apps/api/src/queues/activity-log.processor.ts:63`) and 03:30 WIB every day (SSO cleanup,
  `sso-session.queue.ts:85`).
- Affected: the activity log does not replace this table as a login trail. `LoggingActivity`
  stores `email`, `activity`, and `description`, with no IP and no user agent
  (`schema.prisma:312-323`). The activity log is wiped in full on 1 Jan and 1 Jul
  (`activity-log.processor.ts:63`). `refresh_tokens` is the only store of the IP and the user
  agent per login.
- Not found (before this change): no code deleted a `RefreshToken` row (grep `refreshToken.delete` under
  `apps/api/src`). No `docs/modules/auth/` existed before this change.
- Practice: UU 27/2022 Article 9(h): personal data is destroyed or deleted after its retention
  period ends, unless another law says otherwise. The law sets no number of days
  ([pasal.id](https://pasal.id/peraturan/uu/uu-no-27-tahun-2022),
  [JDIH Kemenkeu](https://jdih.kemenkeu.go.id/download/46c17b53-4a45-411c-9b76-c6799e5769fc/UU_Nomor_27_Tahun_2022%20Perlindungan%20Data%20Pribadi.pdf);
  secondary summary, check the official text before a legal citation) [Likely].
- Practice: refresh token rotation with reuse detection keeps enough state about retired
  tokens to recognize a replay of them (RFC 9700 §4.14.2;
  [Auth0 refresh token rotation](https://auth0.com/docs/secure/tokens/refresh-tokens/refresh-token-rotation.md)).
  A replay after the token expires is refused by the expiry check, so the state is not needed
  after `expires_at` [Likely].
- Recommendation (history; built as a River periodic job, ADR 0034): one repeatable job in the auth module that deletes rows with
  `expires_at` older than `REFRESH_TOKEN_RETENTION_DAYS`, in batches. The first design used BullMQ
  and a Redis lock (ADR 0003, superseded by ADR 0034).

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| System (worker process) | Delete expired `RefreshToken` rows on the schedule | none (no endpoint) | all rows | implemented |

The change adds no endpoint, no screen, and no permission key. No user can start or stop the
job.

## Scope

In scope:
- A daily repeatable job that deletes `RefreshToken` rows 30 days after `expires_at`.
- The env setting `REFRESH_TOKEN_RETENTION_DAYS` with its entry in `apps/api/.env.example`.
- The comment at `auth.service.ts:308` names the retention period.

Out of scope:
- Early delete of revoked or rotated rows: reuse detection needs them until expiry (BR2).
- A manual "clean now" endpoint or screen: nobody asked for it.
- Retention of the activity log or `SuspiciousActivity`: other modules.
- The login rate limiter TTL: issue #340, its own branch.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | The job deletes a `RefreshToken` row only when its `expires_at` is earlier than the run time minus `REFRESH_TOKEN_RETENTION_DAYS` days. | Issue #341; user Q1 (Session 2026-11-16) | service | implemented |
| BR2 | The value of `revoked_at` and `replaced_by_id` does not make a row eligible. A revoked or rotated row stays until BR1 applies. | `auth.service.ts:174-202` (reuse detection) | service | implemented |
| BR3 | `REFRESH_TOKEN_RETENTION_DAYS` is a positive whole number of days, with the default 30. The API and the worker refuse to start with any other value. | User Q1; `env.ts:55` | `env.ts` | implemented |
| BR4 | The job runs every day at 04:00 Asia/Jakarta. | User Q6 (Session 2026-11-16) | queue bootstrap | implemented |
| BR5 | One run at a time: a run that cannot take the Redis lock deletes nothing and ends as skipped. The lock is released when the run ends, also after an error. | ADR 0003; J01–J03; `sso-cleanup.worker.ts:17-24` | worker | implemented |
| BR6 | One delete statement removes at most 1,000 rows. A run repeats the batches until no eligible row is left. | Issue #341; `sso-session.service.ts:16` | service | implemented |
| BR7 | Each run writes the deleted count to the worker log. It writes no activity log entry. | User Q7 (Session 2026-11-16) | worker | implemented |
| BR8 | Login, refresh, logout, and reuse detection give the same results as before the change. | Issue #341; `apps/api/src/test/auth/`, `apps/api/src/test/oidc/` | auth service | implemented |

## Acceptance criteria

The examples use a run at 2026-12-31 04:00 WIB with `REFRESH_TOKEN_RETENTION_DAYS=30`. The
cutoff is 2026-12-01 04:00 WIB.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given a revoked row with `expires_at` 2026-11-30 03:59 WIB, when the job runs, then the row is gone. | - | `refresh-token-cleanup.service.test.ts` |
| AC2 | BR1 | Given a row with `expires_at` 2026-12-01 04:01 WIB, when the job runs, then the row stays. | - | `refresh-token-cleanup.service.test.ts` |
| AC3 | BR1 | Given a row with `expires_at` exactly 2026-12-01 04:00 WIB (the cutoff), when the job runs, then the row stays. | - | `refresh-token-cleanup.service.test.ts` |
| AC4 | BR1 | Given a live row (`revoked_at` null, `replaced_by_id` null) with `expires_at` 2027-01-15, when the job runs, then the row stays. | - | `refresh-token-cleanup.service.test.ts` |
| AC5 | BR2 | Given a rotated row (`revoked_at` and `replaced_by_id` set) with `expires_at` 2026-12-20 (expired, but inside the retention period), when the job runs, then the row stays. | - | `refresh-token-cleanup.service.test.ts` |
| AC6 | BR2, BR8 | Given a rotated row whose token has not expired (`expires_at` 2027-01-10), when the job runs and then that refresh token is sent to `POST /api/auth/refresh`, then the reply is 401 "Refresh token reuse detected" and every row of its family has `revoked_at` set. | - | `refresh-token-cleanup.route.test.ts` |
| AC7 | BR3 | Given `REFRESH_TOKEN_RETENTION_DAYS` is not set, when the job runs, then the cutoff is 30 days before the run. | - | `refresh-token-retention.env.test.ts` |
| AC8 | BR3 | Given `REFRESH_TOKEN_RETENTION_DAYS=0`, or `-5`, or `abc`, when the API or the worker starts, then it stops with an env validation error. | - | `refresh-token-retention.env.test.ts` |
| AC9 | BR4 | Given the worker starts, when the cleanup bootstrap runs, then one repeatable job exists with the pattern `0 4 * * *`, `tz` `Asia/Jakarta`, and a fixed job id. A second bootstrap adds no second job. | - | `refresh-token-cleanup.queue.test.ts` |
| AC10 | BR5 | Given another run holds the lock, when a run starts, then it deletes 0 rows, returns `skipped: true`, and the lock value of the other run is unchanged. | - | `refresh-token-cleanup.worker.test.ts` |
| AC11 | BR5 | Given the delete throws an error, when the run ends, then the lock key is gone. | - | `refresh-token-cleanup.worker.test.ts` |
| AC12 | BR6 | Given 2,500 eligible rows and 3 rows that are not eligible, when the job runs, then 3 delete batches run, `deleted` is 2,500, and the 3 rows stay. | - | `refresh-token-cleanup.service.test.ts` |
| AC13 | BR7 | Given a run deleted 2,500 rows, when it completes, then the worker log has one entry with the count 2,500, and `logging_activities` has no new row. | - | `refresh-token-cleanup.worker.test.ts` |
| AC14 | BR8 | Given the change is built, when the auth and OIDC suites run, then every test passes, `oidc/session-lock.race.test.ts` included. | - | existing suites |

QA scope: `QA report: n/a — solo mode, and the change adds no endpoint, screen, or form` (`docs/qa/README.md:12`).
The automated tests cover AC1–AC14; the user signs the result at the end stop.

## Abuse cases

The change touches session data. Each row becomes one test (T11).

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Replay of a deleted token | A stolen refresh token, expired and deleted by the job, is sent to `POST /api/auth/refresh` | 401; no 500, no new token | BR1, BR8 | `refresh-token-cleanup.route.test.ts` | implemented |
| AB2 | Replay of a rotated token in the retention window | A stolen rotated token that has not expired is sent after a cleanup run | 401 reuse detected; the family is revoked (AC6) | BR2 | `refresh-token-cleanup.route.test.ts` | implemented |
| AB3 | Parallel runs | Two workers start the job at the same time | One run deletes; the other ends as skipped (AC10) | BR5 | `refresh-token-cleanup.worker.test.ts` | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Hard delete after the retention period, in batches | The row has no use after `expires_at` + 30 days, and UU 27/2022 Article 9(h) asks for deletion after retention |
| J01–J03 | River periodic job in `cmd/worker` with a unique job (ADR 0034); a retry deletes nothing twice. Built from the first design (BullMQ, Redis `SET NX` lock; ADR 0003, superseded) | ADR 0034; `modules/auth/jobs.go` |
| J06 | The processor parses the empty payload, then makes one service call | BSEC005 |
| J07 | New queue name `REFRESH_TOKEN_CLEANUP` in `QUEUES` | Queue names live in one place |
| J09 | Fixed `jobId` `refresh-token-cleanup-cron`, pattern `0 4 * * *`, `tz: Asia/Jakarta` | One schedule across worker restarts (BR4) |
| C05 | Batches of at most 1,000 ids, run one after another; worker `concurrency` 1 | Bounded work on a large first run |
| A02 | No cross-feature service import: the job touches only `refresh_tokens` | [flow.md](flow.md#jobs-and-cross-module-calls) |
| D14 | (2026-11-24, implemented) Each revocation writes `accounts.sessions_revoked_at` under the account lock in its own transaction; `authenticate` reads it with the family state in one statement | ADR 0010; L168; plan `docs/plans/2026-11-24-auth-credential-hardening.md` BR3–BR5 |
| S25 | (2026-11-24, implemented) No Redis entry for access-token revocation; `lib/auth-revocation.ts` is removed | ADR 0010; one authority, no gap between commit and Redis write |
| S03, S26 | (2026-11-24, implemented) Credential endpoints never log a body; the redaction matches sensitive words of a key | Plan BR1, BR2; OWASP Logging Cheat Sheet |
| D01 | (2026-11-24, implemented) One migration with two additive nullable columns (`accounts.sessions_revoked_at`, `roles.sso_revoked_at`), no backfill; production runs only `migrate deploy` | Data-preserving migration |
| D13 | (2026-11-24, implemented) "The revocation time only grows": a `BEFORE UPDATE` trigger keeps `GREATEST(OLD, NEW)` on `accounts.sessions_revoked_at` and `roles.sso_revoked_at`; the service write uses `GREATEST` too | A CHECK cannot read the old row; DESIGN r1 F5 |
| D14 | (2026-11-24, implemented) Revocation times, SSO session `created_at`, and token `iat` all come from the Postgres clock; `iat` is at least revocation time + 1 ms | DESIGN r1 F1, F2; plan BR4b |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Issue #341; `Problem and impact` |
| C2 | Actors, permissions, scope | Clear | System job only; no endpoint, no permission key (`Actors and permissions`) |
| C3 | Scope and non-goals | Clear | `Scope`; user Q (branch split, Session 2026-11-16) |
| C4 | Rules and examples | Clear | BR1–BR8, AC1–AC14 |
| C5 | Data, lifecycle, delete strategy | Clear | User Q1 (30 days); `schema.prisma:271-288`; SOP D11 |
| C6 | States and transitions | Clear | Live → rotated or revoked → expired → deleted; only `expires_at` gates the delete (BR1, BR2) |
| C7 | UX flow and list mode | N/A | No screen |
| C8 | Edge, failure, and abuse cases | Clear | AC3 (boundary), AC10–AC11 (lock), AB1–AB3 |
| C9 | Integrations and background work | Clear | BR4–BR7; ADR 0003; `sso-cleanup.worker.ts` |
| C10 | Non-functional, privacy, compliance | Clear | UU 27/2022 Art. 9(h); volume estimate in issue #341; audit: worker log only (user Q7) |
| C11 | Impact on modules and the contract | Clear | No `@hris/shared` change; `worker.ts`, `queue.ts`, `env.ts`, `.env.example` (§6.3 single-writer files) |
| C12 | Terminology | Clear | Code terms only (`RefreshToken`, family, rotation, reuse detection); no new product term |
| C13 | Completion signal | Clear | AC1–AC14 as automated tests; QA black box |

## Clarifications

### Session 2026-11-16

- Q: How do the two issues of milestone 23 split into branches? → A: Two branches; #341 first on
  `feature/refresh-token-retention` (this Orca worktree, renamed); #340 later on
  `bugfix/login-limiter-atomic-ttl` in its own worktree (user).
- Q: Run shape? → A: Inline was chosen, then the be executor `claude:sonnet` made it a pipeline:
  Sonnet as a CLI worker, this session as the orchestrator (user).
- Q: Reviewer for the docs and the code? → A: `agy`, model Flash 3.8, effort high (user).
- Q1: How long does a row stay after `expires_at`? → A: 30 days (user). The IP and user agent
  of a login stay for about 60 days after the login.
- Q: Finish? → A: Stop before push (user).
- Q: Where do discovery and design go? → A: A new `docs/modules/auth/` folder (user).
- Q: Tier? → A: Full, because a hard delete is a destructive data operation
  (`docs/ai-development-flow.md` §2, Tier table) (user).
- Q6: When does the job run? → A: Every day at 04:00 WIB, after the 03:00 and 03:30 jobs (user).
- Q7: How is each run recorded? → A: The worker log only (user). Correction (2026-11-16, before the
  plan): the question said the count reaches winston through `attachWorkerLogging`, as for the SSO
  cleanup. That was wrong: `attachWorkerLogging` logs only errors and failed jobs
  (`apps/api/src/worker.ts:38-53`), and the SSO cleanup logs nothing on success. The rule stands;
  the new processor writes the count with `logger.info` itself.
- GitHub tracking: yes. Milestone 23 and issue #341 exist; progress comments go to the issue.

## Ready

Ready: 2026-11-16, user — the Definition of Ready holds (`feature-discovery` step 7).

SA hand-off (no screens, so it follows the Ready stop):

- Self-review: every BR row passes the qualities of `feature-discovery/references/coverage.md` §2.
  Every number in AC1–AC14 is checked against the run 2026-12-31 04:00 WIB and the cutoff
  2026-12-01 04:00 WIB (AC6 was corrected before Ready: its row must not be expired at the run).
- Open for `ARC`: the queue and worker file placement inside `apps/api/src/modules/auth/`
  (the module has no `queue/` folder yet); the job id and lock key names; how the worker
  log carries the count (BR7); the env test shape for AC8.
- Next: ARC.

## Open questions

- Claude `--max-budget-usd` cap for the `claude:sonnet` be worker — owner: user, blocks: the
  first worker launch (`orchestrator` O0).

---

# Change 2026-12-23: session persistence (long-lived and secure)

Status: **Ready 2026-12-23** (user answers Q1, Q2, Q3, Q5; ARC decisions Q4 and O1; see `SP Clarifications`). Design written; `ui.md` written.
**Built and merged into `staging` (PR #104, merge commit `4677f705`). Records done 2026-12-24 (T15); QA (T16–T19) is open.**
Branch `feature/session-persistence`. Tier: **Full** (goose migration, contract change, auth and
security change, API and web tracks; `AGENTS.md` → Fast path triggers). A security review runs in the
building session (flow §7). Plan: [2026-12-23-session-persistence](../../plans/2026-12-23-session-persistence.md).
Design: [flow.md](flow.md) → Session persistence, [data.md](data.md) → Device sessions, [api.md](api.md), [ui.md](ui.md).
Row IDs of this change carry the prefix `SP-` so they do not clash with BR1–BR8 above.

The sections above describe the refresh token retention change. Its code paths (Prisma, BullMQ)
are the old TypeScript API. The Go API replaced them (ADR 0031, ADR 0034). The cleanup job is now a River periodic job
(`apps/api/internal/modules/auth/jobs.go`, kind `KindRefreshTokenCleanup`, daily 04:00 Asia/Jakarta). This change cites the Go code.

## SP Problem and impact

- Request (user, 2026-12-23): "pastikan refresh token kalau bisa user jangan sampai terlogout ya tapi
  pastikan tetap aman dan tidak ada celah sesuaikan standar production grades".
- Who has it: every employee. Employees use the installed PWA on a phone (employee shell) every day
  for attendance. A forced sign-in on a phone costs time and, at shift start, can make a person late.
- Outcome: a person who uses the app stays signed in until a defined absolute maximum. The session
  ends earlier only for a security reason, and the person sees why.
- Success signal: no forced sign-in in the audited paths of `SP Codebase findings` → "Where a user is logged out today"
  that are not a security event (L1–L3); every security event ends the right sessions (AC rows).
- Non-goals: MFA (open PRD row; step-up here is a password entry, as in the settings module Q7);
  a "remember me" checkbox; SSO or OIDC sessions (that module is removed); an admin "end all sessions of user X"
  screen (suspend and password reset already end every session); new-device sign-in alerts (later);
  offline attendance queue behavior (attendance module not built; see AB14).
- Affected: `auth` (login, refresh, logout), `me` (change password, new session routes), `user`
  and `rbac` (revocation sites), `settings` (two keys), `notification` (one event), web BFF
  (`session*.server.ts`, shell, one profile screen), contract (`packages/contract/openapi/`).

## SP Codebase findings

Facts first. Each line has its source. Labels: **[Certain]** read in code, **[Likely]** inferred.

### Lifetimes today

| Item | Value | Where |
|---|---|---|
| Access token (PASETO v3.local) | 900 s, env `ACCESS_TOKEN_TTL_SEC` | `apps/api/internal/platform/config/config.go:68` |
| Refresh token | 2,592,000 s = 30 days, env `REFRESH_TOKEN_TTL_SEC`; a rotation sets a new 30 days | `config.go:69`, `modules/auth/service.go:refreshExpiry` |
| BFF session key (Redis) | TTL = refresh expiry; every refresh writes it again, so the TTL slides | `apps/web/src/lib/session.server.ts` → `write` |
| Session cookie `__Host-hris_session` | `Max-Age` = refresh lifetime at **sign-in**; refresh never writes the cookie again | `features/auth/auth-session.server.ts:53`; `session.server.ts` → `withFreshTokens` has no cookie access **[Certain]** |
| Act-as token | at most 60 minutes, never refreshed | `docs/architecture/0007-act-as-session-token.md` |
| Refresh row retention | 30 days after `expires_at` | README BR1 |

### Where a user is logged out today

| # | Case | Cause in code | Security event? |
|---|---|---|---|
| L1 | Day 30 after sign-in, although the user is active | The cookie `Max-Age` is fixed at sign-in. The server side slides, so the browser is the only absolute limit **[Certain]**. The limit is accidental and not configured | No |
| L2 | A refresh succeeds at the API, but the BFF never stores the answer | The API rotates in its transaction (`service.go` → `Refresh`). A lost response, a BFF crash, a Redis write error, or a restart before `write` leaves the old refresh token in Redis. The next refresh presents a rotated token. `RevokeCurrentRefreshToken` returns 0 rows and the code revokes the whole family. There is no grace time **[Certain]** | No (a false positive) |
| L3 | Redis loses the session key | The session exists only in Redis. A restart without persistence, a flush, or an eviction logs out every user at once. Production Redis settings are not in the repo **[Likely]** | No |
| L4 | The user changes the password | `changePassword` revokes every refresh row and stamps the account (`modules/me/profile.go:171-177`). It ends the current device too **[Certain]** | Yes, but the current device does not need to end |
| L5 | A role change or an assignment | Revokes refresh rows and stamps the account (`flow.md` → Access token check) **[Certain]** | Yes; only the access token must end (see BR SP-BR12) |
| L6 | Suspend, delete, admin password reset | Same revocation, correct | Yes |
| L7 | Reuse of a rotated token | Family revoked, 401 "Refresh token reuse detected" (`service.go` → `Refresh`) | Yes, if it is a real theft |
| L8 | An API 401 on any call | `settleFailure` ends the session at once, with no refresh-and-retry (`session-call.server.ts` → `settleFailure`) **[Certain]** | Depends |

L1, L2, L3 are the "surprise" logouts. L4 and L5 end more than needed.

### Idle, absolute, rotation, reuse, revoke

- Idle timeout: none as a rule. The effect is "30 days without a refresh". Refresh happens at most
  every 15 minutes of use, so idle is measured in refresh steps **[Certain]**.
- Absolute maximum: none on the server. A stolen family that refreshes at least once every 30 days lives
  forever **[Certain]** (OWASP ASVS requires an absolute maximum; see Practice).
- Rotation: every refresh rotates (`RevokeCurrentRefreshToken` + new row + `replaced_by_id`), atomic under the
  account lock (`LockAccountSessions`, D14) **[Certain]**.
- Reuse detection: yes; no grace time; the whole family is revoked in the same transaction, but there is no event
  for the user: no activity entry and no notification **[Certain]**.
- Revoke paths and where they write: ADR 0010 and `flow.md` → Access token check table
  (password change, password reset, role change, suspend, role assignment, logout, reuse, OIDC logout).
  `authenticate` reads `accounts.sessions_revoked_at` and the family state on every request.
- Device data: `refresh_tokens` has `user_agent` and `ip` per row and `family_id` per login. It has no
  session table, no `last_seen_at`, no label, no way to list or end one device **[Certain]**
  (`apps/api/migrations/00001_hris_init.sql:115`).
- **The BFF forwards no browser user agent.** `apps/web/src/lib/api.server.ts` sets no `User-Agent`; the API stores the
  request user agent (`modules/auth/handler.go` → `device`), which is the BFF's HTTP client. So all stored user agents describe the server,
  not the phone **[Certain]**. A "Perangkat aktif" list needs a forwarded header (api.md → OI3).
- Rate limits: login 10 per email+IP and 30 per IP per 15 minutes (`service.go:29-32`); refresh 60 per minute per
  identity with a 120 s block in production (`routes.go`). The approval password check has its own limiter
  (settings module AB9).
- CSRF and cookie: `__Host-`, `Secure`, `HttpOnly`, `Path=/`, `SameSite=Lax`; CSRF middleware checks `Sec-Fetch-Site`
  then `Origin` for every non-safe request (`apps/web/src/start.ts`, `lib/csrf.ts`, ADR 0033 §2, §4) **[Certain]**.
- Sign-in and act-as start rotate the session ID (`session.server.ts` → `rotate`) **[Certain]**.
- Existing step-up: the settings approval asks the checker for the password (settings BR16); change password asks the
  current password. There is no generic "recent authentication" mechanism **[Certain]**.
- PWA: `apps/web/public/manifest.json` has `display: standalone`; `sw.js` exists for Web Push **[Certain]**.
- Stale docs: this README, `flow.md`, and `data.md` cite Prisma and BullMQ files. The Go code replaced them.

### Practice (sourced)

- **Rotation and reuse.** For public clients, RFC 9700 asks for sender-constrained refresh tokens or
  rotation with reuse detection. The RFC accepts that revocation on reuse can force the honest client to sign in again.
  Source: [RFC 9700 §4.14.2](https://www.rfc-editor.org/rfc/rfc9700#section-4.14.2). ARC read the RFC text on 2026-12-23
  **[Certain]**: the server MUST use sender-constrained tokens or rotation to detect replay for public clients; on a replay
  it "will revoke the active refresh token", at the cost of forcing the honest client to sign in again. The RFC has no grace time.
  The 60 s grace (SP-BR6) is an accepted deviation (R1) that the ADR records.
- **Grace time.** Auth0 and Okta offer a short leeway for the previous token, because a network failure, a crash, or a
  failed store look like reuse. Okta allows 0–60 s; Auth0 documents that only the previous token gets the leeway.
  Sources: [Auth0 configure refresh token rotation](https://auth0.com/docs/secure/tokens/refresh-tokens/configure-refresh-token-rotation.md),
  [IETF OAuth WG thread on grace periods](https://mailarchive.ietf.org/arch/msg/oauth/X2S1otBruLSligdwp6vPs_WyZzo/),
  [Auth0 support: reuse causes](https://support.auth0.com/center/s/article/troubleshoot-refresh-token-unknown-or-invalid-before-expiry-403-unknown-or-invalid-refresh-token).
- **BFF.** The browser holds only a session cookie; tokens stay on the server (RFC 10017 §6.1, ADR 0033). XSS can
  still act through the BFF (RFC 10017 §5.1.4). CSP and short access tokens stay required.
- **Timeouts.** NIST SP 800-63B-4: an overall reauthentication timeout SHOULD be at most 30 days at AAL1 and 24 hours
  at AAL2; an inactivity timeout is optional at AAL1 and SHOULD be at most 1 hour at AAL2; either timeout ends the session;
  reauthentication resets both. Source: [NIST SP 800-63B-4 session](https://pages.nist.gov/800-63-4/sp800-63b/session),
  [AAL](https://pages.nist.gov/800-63-4/sp800-63b/aal) (AAL2 numbers from a secondary summary **[Likely]**).
  HRIS uses password only, so it is AAL1. A 90-day maximum **deviates** from the SHOULD. ASVS V7.1.1 asks to document
  the timeouts and any deviation (this section is that record).
- **ASVS.** ASVS 5.0 V7 (ARC read the text of `0x16-V7-Session-Management.md` on 2026-12-23 **[Certain]**): document the idle
  and absolute timeouts and any deviation from NIST (7.1.1), enforce an inactivity timeout (7.3.1) and an absolute maximum (7.3.2),
  disallow any use of an ended session (7.4.1), end every session of a disabled account (7.4.2), offer to end other sessions after a
  credential change (7.4.3; SP-BR10 ends them with no choice, which is stricter), let the user view and end any session after
  authenticating again (7.5.2, SP-BR9), and ask for further authentication before a highly sensitive operation (7.5.3, SP-BR13: act-as).
  A new session token at authentication, including reauthentication, is 7.2.4.
  ([OWASP ASVS](https://github.com/OWASP/ASVS), [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)).
- **iOS PWA.** WebKit ITP caps script-writable storage and runs in Safari; Home Screen web apps are exempt from the
  7-day removal, and a WebKit engineer stated that server-set first-party cookies have no expiry cap
  ([WebKit CNAME cloaking post](https://webkit.org/blog/11338/cname-cloaking-and-web-privacy/),
  [WebKit bug 237350](https://bugs.webkit.org/show_bug.cgi?id=237350)). No source names HttpOnly cookies of a Home Screen app
  explicitly. **[Likely]** the cookie survives; QA must test it on a real iPhone (AC SP-AC20). The Home Screen app has its
  own cookie jar, so the person signs in once inside the installed app.
- **Android Chrome.** Chrome caps `Expires` and `Max-Age` at 400 days
  ([Chrome blog](https://developer.chrome.com/blog/cookie-max-age-expires)). Our maximum is far below it.
- **HR apps.** Mekari Account lets the company set a login session timeout
  ([Mekari help](https://help-center.mekari.com/hc/en-us/articles/56332821943833)). No source states the exact Talenta
  lifetimes or its refresh design. Treat any Talenta number as **[Guessing]**; this design does not copy one.

### Weak points of the request

1. **"Never log out" conflicts with an absolute maximum.** A session that never ends is a vulnerability (ASVS 7.3.2,
   NIST). The design keeps a long maximum and removes only the surprise logouts. Say so to the user in the Ready question.
2. **A longer life raises the value of a stolen phone or cookie.** Compensation: rotation with reuse detection, a device list,
   remote logout, step-up for dangerous actions, revoke on credential events.
3. **Device binding is weak on the web.** A browser cannot prove a hardware key without Device Bound Session Credentials,
   which are not in iOS Safari **[Likely]**. "Device-bound" here means one session row per device, not a cryptographic bind.
4. **Redis is a single point of loss for sessions** (L3). Without an ops answer, the "never logged out" goal can fail at a Redis restart.
5. The grace time (SP-BR6) lets a thief who copied the token within 60 s obtain the replacement. The window is short
   and equal to the thief's gain from holding the old token; accepted risk R1.
6. No weak point found in the idea of a sliding session with an absolute maximum itself.

## SP Actors and permissions

| Actor | Can | Permission key | Scope (S05) |
|---|---|---|---|
| Any signed-in account (self) | List own sessions, end another own session, end all other own sessions, re-enter password (step-up) | none: self-service route of `internal/modules/me/` (S01, S05) | Own `account_id` only; a session of another account answers 404 |
| Account under act-as | Nothing of these routes (`ForbidActAs`) | - | - |
| Administrator with `settings:manage` | Change the two session Settings keys (a sensitive change, maker–checker) | `settings:manage` | Global scope only |
| System | End sessions on idle, absolute, reuse, and revoke events; delete ended session rows after 30 days | none | all rows |

## SP Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| SP-BR1 | A session ends when no refresh happens for `auth.session_idle_days` (default **7**). A person who uses the app at least once a week stays signed in. | NIST 800-63B-4 inactivity; user answer Q2 (7 days) | API | implemented |
| SP-BR2 | A session ends `auth.session_absolute_days` after the password sign-in that created it (default 90), whatever the activity. Only a new password sign-in starts a new session. | ASVS V7.3.2; NIST overall timeout; user answer Q1 (90 days) | API | implemented |
| SP-BR3 | Both values are Settings keys with hard limits in code: absolute 7–90 days (90 days is the user's maximum, Q1; a higher value needs a code change and an ADR), idle 1 day up to the **current** absolute value. A save that breaks either rule answers 422, also when it comes from the pending-change approval. A change applies at the next refresh of each session. Both keys are sensitive (maker–checker). | `docs/modules/settings/README.md` BR16; keep Settings small | Settings catalog + API | implemented |
| SP-BR4 | Each refresh rotates the refresh token. The new token expires at the earlier of now + idle and the session absolute end. An access token never outlives the absolute end. | RFC 9700; BR4 above | API | implemented |
| SP-BR5 | A rotated token presented after the grace time revokes the whole session (family), records `end_reason = REUSE`, writes an activity entry, and sends one notification to the account. The answer is 401. | RFC 9700 §4.14.2; today's reuse rule | API | implemented |
| SP-BR6 | Grace, bound to the retry. The BFF makes a random `attemptId` (128 bits) for each refresh and keeps it in the session record in Redis **before** it calls the API. The API stores `sha256(attemptId)` on the replacement row. The previous token T1 gets grace only when all three hold: (a) `now - revoked_at <= 60 s` (inclusive; Postgres clock); (b) the replacement row is live and not rotated; (c) the request carries an `attemptId` whose hash equals the one stored on the replacement. Then the answer is 200 with a fresh access token and the same replacement refresh token. No new rotation, no revoke. Every other presentation of T1 is reuse: reuse ends the whole session and the request answers 401 with `SESSION_REUSE`, with no replacement token and no cookie. The grace is decided after the session read, so it serves only a live session that has not passed its absolute end. 60 s is a code invariant. A thief who holds only the old refresh token does not know `attemptId`, so he gets no grace. | Okta 0–60 s; Auth0 leeway; L2 | API | implemented (ARC decision O1) |
| SP-BR7 | One password sign-in creates one device session row. The row holds the family, start time, `last_seen_at`, absolute end, device label, IP, and user agent. | ASVS session list | API | implemented |
| SP-BR8 | An account lists only its own live sessions. The list marks the current one. A session of another account answers 404 (no ID oracle). | S05; IDOR | API | implemented |
| SP-BR9 | Ending another own session, or all other own sessions, needs a password entry in the last 5 minutes (step-up). Ending the current session is logout and needs none. | ASVS 7.5.2; AB11 | API | implemented |
| SP-BR10 | A password change ends every other session of the account and keeps the device that changed it: the same call returns a new session for it. The first-login change (BR23 of `me`) does the same. In one transaction under the account lock the call ends **every** session row of the account, the current one included (`end_reason PASSWORD_CHANGED`), revokes every refresh row, stamps the account, and then inserts one new session row with a new family for the caller. The new session counts as a reauthentication: its absolute end starts now (NIST: reauthentication resets the timers). No old session of any device stays live. | ASVS credential change; L4; Q5 | API | implemented |
| SP-BR11 | Admin password reset, suspend, delete, and deactivate end every session of the account. | Today's rule; ADR 0010 | API | implemented, adds `end_reason` |
| SP-BR12 | A role (Jabatan) change or role assignment keeps the sessions and ends only the access tokens of the account. The new permissions apply on the **next request**: the API answers 401 for the old token, the BFF refreshes once, retries the same call, and the new token carries the new role. | L5; user answer Q3 | API + BFF | implemented |
| SP-BR13 | A step-up route needs `reauth_at` of the session within 5 minutes, else 403 `REAUTH_REQUIRED`. The password entry route is rate limited. First step-up routes: end other sessions, start act-as. | ASVS 7.5.2 (end sessions), 7.5.3 (act-as); Q4 | API | implemented |
| SP-BR14 | Attendance and all other self-service read and write routes never need step-up. | The user's goal | API | implemented |
| SP-BR15 | The cookie keeps its flags (`__Host-`, `Secure`, `HttpOnly`, `Path=/`, no `Domain`, `SameSite=Lax`). Its `Max-Age` is the time to the absolute end at sign-in. The BFF rotates the session ID at sign-in, act-as start, and act-as end. | ADR 0033 §2; L1 | BFF | implemented |
| SP-BR16 | A refresh answer 401 ends the BFF session. A network error, timeout, or 5xx from the API keeps the session and answers 503 (retry). The BFF never destroys a session on a transient error. All refreshes of one session, the timed one and the one after a 401, run under the same per-session Redis lock and re-read the session after the lock (SP-BR24). | L2; today's `isRejection` | BFF | implemented |
| SP-BR24 | One refresh at a time per BFF session. A call that gets 401 refreshes only after it takes the per-session lock and re-reads the session. If the stored access token is no longer the one that got 401, another call refreshed already: the call skips the refresh and retries with the stored token. A waiter waits at most 10 s. If the first refresher ends the session (401), the waiters read no session and answer 401 with the reason. If it fails on a transient error, the lock is released and the next waiter tries with the same stored `attemptId` and refresh token. | dq1-F2; ADR 0033 §6 | BFF | implemented |
| SP-BR17 | When a session ends, the next screen is the sign-in page with a reason notice: expired, ended from another device, password changed, security stop. | User request | API reason code + BFF + FE | implemented |
| SP-BR18 | **Deployment requirement (ARC decision O1).** The Redis that holds the BFF session runs with AOF `appendonly yes`, `appendfsync everysec`, and `maxmemory-policy noeviction`. A release checklist item verifies both with `CONFIG GET`. Worst-case loss: the last second of writes, which the grace rule of SP-BR6 absorbs. | L3; ARC decision O1 | Ops, documented in [`docs/testing/session-persistence-release.md`](../../testing/session-persistence-release.md) and [ADR 0040](../../architecture/0040-device-sessions.md) | implemented (docs and the startup warning; the production check is a release item) |
| SP-BR23 | **The BFF fails closed when Redis is unavailable.** A server function that cannot read the session answers 503 `SESSION_UNAVAILABLE`, makes no API call, keeps the cookie, and never falls back to a cookie-only or in-memory session. The sign-in route also answers 503 (it cannot store the session). | ARC decision O1; OWASP fail-secure | BFF | implemented |
| SP-BR19 | Rate limits: step-up entry 5 per 5 minutes per session; end-session routes 10 per minute per account; refresh and login stay as today. | ASVS; settings AB9 | API | implemented |
| SP-BR20 | The activity log records: sign-in, logout, session ended by reason, reuse, remote end, step-up success and failure. It never records a token, a password, or a cookie value. | S02, S26 | API | implemented |
| SP-BR21 | Ended session rows are deleted 30 days after they end, by the existing cleanup job. | D11; BR1 above | worker | implemented |
| SP-BR22 | All session lists and end routes use the own token. Under act-as they answer 403 `ACT_AS_BLOCKED`. | act-as BR7 | API | implemented |

## SP Acceptance criteria

Examples use a sign-in at day 0 12:00 WIB, idle 7 days, absolute 90 days, grace 60 s.

| ID | Rule | Given / when / then | Covered by |
|---|---|---|---|
| SP-AC1 | BR2 | Given a session that signed in at day 0, when a refresh happens at day 85, then the new refresh token expires at day 90 12:00 (earlier of day 92 = 85 + 7 and day 90) and its access token expires at day 85 + 15 min. | service test |
| SP-AC2 | BR2 | Given the same session, when a refresh happens at day 89 23:50, then the access token expires at day 90 12:00, not at day 89 23:50 + 15 min. | service test |
| SP-AC3 | BR2 | Given the same session, when a refresh happens at day 90 12:00:00.001, then the reply is 401 `SESSION_ABSOLUTE_EXPIRED`, the session has `end_reason ABSOLUTE`, and no new row exists. | service test |
| SP-AC4 | BR1 | Given the last refresh at day 10 12:00, when the next refresh happens at day 17 12:00:00.001, then the reply is 401 `SESSION_IDLE_EXPIRED`. At day 16 it is 200 and the new refresh token expires at day 23 12:00. Given no Settings value, the idle limit is 7 days. | service test |
| SP-AC5 | BR3 | Given a Settings change of idle to 120 days, then the change is refused with 422. A change of absolute to 91 days (or 120) is refused with 422. A change of absolute to 30 with idle 45 is refused with 422. A change of absolute to 90 with idle 7 is accepted. The 422 body is `VALIDATION_ERROR` with the issue `session_idle_exceeds_absolute` (idle above absolute) or `session_absolute_below_idle` (absolute below idle) on field `value`. The pair is checked at save and at approval (T8b). | settings test (`apps/api/internal/modules/settings/session_limits_test.go`) |
| SP-AC6 | BR6 | Given token T1 rotated to T2 at 12:00:00 by the request with `attemptId` X, when T1 is presented with X at 12:00:59, then the reply is 200, the replacement refresh token is the row of T2, and `refresh_tokens` has no new row. | service test |
| SP-AC7 | BR6 | Given the same rotation, when T1 is presented with X at 12:01:00.001, then the reply is 401, the whole session is revoked, `end_reason REUSE`, one activity entry and one notification exist. | service test |
| SP-AC7a | BR6 | **Boundary.** Given the same rotation, when T1 is presented with X at exactly 12:01:00.000, then the reply is 200 (the rule is `<= 60 s`, inclusive). | service test |
| SP-AC26 | BR6 | Given the same rotation, when T1 is presented at 12:00:10 with no `attemptId`, or with an `attemptId` Y other than X, then the reply is 401 `SESSION_REUSE` and the session is revoked: a holder of only the old token gets no grace. | service test |
| SP-AC8 | BR5, BR6 | Given T1 rotated to T2 and T2 rotated to T3, when T1 is presented 10 s after the first rotation, then it is reuse: the session is revoked (T1 is not the previous token). | service test |
| SP-AC9 | BR16 | Given the API answers 503 or times out on a BFF refresh, then the BFF keeps the Redis key and the cookie and answers 503 `SESSION_BUSY`; the retry within 60 s succeeds through the grace rule. | BFF test + service test |
| SP-AC10 | BR10 | Given sessions A, B, C of one account, when A changes the password, then in one transaction the sessions A, B, and C are ended with `end_reason PASSWORD_CHANGED`, every old refresh row is revoked, and one new session row with a new family is live for A. After the call the account has exactly **1** live session (the new A), A's old refresh token answers 401, and the replaced code path `RevokeAccountRefreshTokens` is covered by this test (a test fails if A's old family stays live). The reply carries the new session. | service test (named test `TestChangePasswordKeepsCurrentDevice`) |
| SP-AC25 | BR16, BR24 | Given two browser tabs of one session whose access token is expired, when both send a call at the same time, then exactly **one** refresh reaches the API, both calls end with 200, and the session has one rotation. Given the first refresher fails with a network error, then the second waiter refreshes with the same `attemptId` and the same refresh token, and succeeds through SP-BR6. Given the first refresher gets 401, then both calls answer 401 with the reason and the cookie is cleared. | BFF test (fake Redis, fake API) |
| SP-AC11 | BR11 | Given an account with 3 sessions, when an administrator suspends it, then all 3 end with `end_reason ACCOUNT_INACTIVE` and each answers 401 within the request. | service test |
| SP-AC12 | BR12 | Given a live session and an administrator who changes the role of the account, when the person sends the next request, then the API answers 401 for the old access token, the BFF refreshes once and retries it, the person gets 200 without a sign-in, and `/me` shows the new role and permissions. The session row keeps `ended_at` null. | service test + BFF test |
| SP-AC13 | BR7, BR8 | Given account X with 3 live sessions and 1 ended, and account Y with 1 live session, when X lists, then X gets 3 rows, exactly one with `current: true`, and no row of Y. | route test |
| SP-AC14 | BR8 | Given the ID of a session of Y, when X ends it, then the reply is 404 and Y's session stays live. | route test |
| SP-AC15 | BR9, BR13 | Given a session with no step-up, when it ends another session, then the reply is 403 `REAUTH_REQUIRED`. After a correct password entry at 10:00:00, ending at 10:05:00 gives 200 and at 10:05:01 gives 403. | route test |
| SP-AC16 | BR13, BR19 | Given 5 wrong password entries in 5 minutes, then the 6th answers 429 even with the right password; the session stays live. | QA black box (limiter off in test, L190) |
| SP-AC17 | BR14 | Given a session older than 5 minutes with no step-up, when it calls a self-service read or an attendance route, then the reply is not `REAUTH_REQUIRED`. | route test |
| SP-AC18 | BR22 | Given an act-as session, when it calls the list, end, or step-up route, then the reply is 403 `ACT_AS_BLOCKED`. | route test |
| SP-AC19 | BR15, BR17 | Given a session ended by idle, when the user opens the app, then the sign-in page shows "Sesi Anda berakhir karena lama tidak dipakai. Masuk lagi untuk melanjutkan." (no number of days, [ui.md](ui.md)) and the cookie is cleared. | FE test + QA |
| SP-AC20 | BR15 | Given a phone with the installed PWA (iOS 17 or later and Android Chrome), when the user signs in, closes the app, and opens it again after 6 days with one use on day 3, then the user is still signed in (idle limit 7 days). Opened after 8 days with no use in between, the sign-in page shows the `idle` notice. | QA black box on real devices |
| SP-AC21 | BR18 | Given a Redis restart (AOF everysec, noeviction), when the user sends a request, then the session still exists. Given `CONFIG GET` of the production Redis, then `appendonly` is `yes`, `appendfsync` is `everysec`, and `maxmemory-policy` is `noeviction`. | QA black box (release checklist) |
| SP-AC23 | BR23 | Given Redis is unreachable, when the browser calls a server function, then the answer is 503 `SESSION_UNAVAILABLE`, the API gets no call, and the cookie is not cleared. When Redis returns, the same cookie works. | BFF test + QA |
| SP-AC24 | BR6 | Given a refresh whose answer the BFF lost, when the BFF retries with the same token at 4 s, then it gets 200 and the session stays live. Given a second device that presents the same token 90 s later, then it is reuse and the session ends. | service test + BFF test |
| SP-AC22 | BR21 | Given an ended session row 30 days and 1 s old, when the cleanup runs, then the row is gone; a row 29 days old stays. | cleanup test |

## SP Abuse cases

Each row becomes a test (T11).

| ID | Case | Attack | Expected result | Rule | Test |
|---|---|---|---|---|---|
| SP-AB1 | Replay of an old refresh token | Thief uses a token rotated more than 60 s ago | 401; session revoked; the user sees the security notice | SP-BR5 | SP-AC7 |
| SP-AB2 | Replay inside the grace time | Thief holds only the old refresh token and uses it within 60 s | 401 reuse and the session ends: no `attemptId`, no grace. Only a thief who also read the Redis session record (the pending `attemptId`) gets the replacement; that attacker already holds the live tokens (accepted risk R1) | SP-BR6 | SP-AC26 |
| SP-AB3 | Forced logout by a thief | Thief with an old token replays it to log the victim out | Possible by design (reuse rule). The victim signs in again; the attacker gains nothing | SP-BR5 | SP-AC7 |
| SP-AB4 | Stolen session cookie | Thief holds the cookie of a phone | Works until the user ends the session in "Perangkat aktif", or the idle or absolute end. The thief cannot end other sessions or start act-as without the password | SP-BR9, SP-BR13 | SP-AC15 |
| SP-AB5 | Session fixation | Attacker plants a session ID before sign-in | Sign-in creates a new ID and destroys the old key (no grace) | SP-BR15 | existing `auth-session` test |
| SP-AB6 | IDOR on session end | Account X sends the ID of a session of Y | 404, nothing ends | SP-BR8 | SP-AC14 |
| SP-AB7 | CSRF on end-session | A cross-site page posts the delete | Refused by the CSRF middleware (403); the route is not a GET | SP-BR15 | existing CSRF test + new route |
| SP-AB8 | Step-up brute force | A cookie thief guesses the password at the step-up route | Limited to 5 per 5 minutes; failures logged | SP-BR19 | SP-AC16 |
| SP-AB9 | Step-up bypass by act-as | An actor under act-as asks to end the target's sessions | 403 `ACT_AS_BLOCKED` | SP-BR22 | SP-AC18 |
| SP-AB10 | Absolute maximum bypass | A session refreshes forever | Refused at day 90; the access token never outlives the absolute end | SP-BR2, SP-BR4 | SP-AC2, SP-AC3 |
| SP-AB11 | Lock the owner out | A cookie thief ends the owner's other devices | Needs a password entry (step-up); without it 403 | SP-BR9 | SP-AC15 |
| SP-AB12 | Two parallel refreshes | Two BFF requests refresh at once | The Redis lock and the account lock give one rotation; the second request reads the new tokens or retries with the same `attemptId` and gets the grace answer; no fork | SP-BR6, SP-BR24 | SP-AC25, race test |
| SP-AB13 | Token or password in logs | A request body or error logs a secret | Never logged (S26; the credential paths omit bodies) | SP-BR20 | existing log test + new routes |
| SP-AB14 | Silent loss of offline data | The PWA queues attendance offline; the session ended | Out of scope until the attendance module exists. The attendance design must keep queued records and ask for sign-in, not drop them | non-goal | attendance design |
| SP-AB15 | Role downgrade stays active | A user keeps old permissions after a role change | The old access token answers 401 at once; the new token has the new role | SP-BR12 | SP-AC12 |
| SP-AB16 | Stale session after reset | An admin resets a password; the old device keeps working | All sessions end (SP-BR11) | SP-BR11 | SP-AC11 |
| SP-AB17 | Redis outage as a bypass | Redis is down; the BFF might skip the session check or fall back to the cookie | 503, no API call, no session guessed (fail closed) | SP-BR23 | SP-AC23 |
| SP-AB18 | Grace used as a replay oracle | A thief replays the previous token many times inside 60 s to keep a copy alive | Without the `attemptId` the first replay is reuse and ends the session. Even with it, a replay returns the same replacement token and opens no row; after 60 s every replay is reuse. The attacker gains no new lifetime. **Accepted risk:** a caller that holds both the old token and the `attemptId` can replay inside the window and receive the replacement token, because the grace does not need proof that the replacement was presented. The `attemptId` never reaches the browser (it stays in the Redis record of the BFF), so the risk needs a breach of the BFF. The grace serves only a live session: an ended session answers its reason (`TestS39_GraceNeverServesAnEndedSession`, `TestS39_GraceReplayGivesTheSameReplacementAndOpensNoRow`) | SP-BR6 | SP-AC26, SP-AC7, SP-AC24 |

Accepted risk R1: the grace time of 60 s, usable only with the `attemptId` of the lost retry (SP-AB2). It matters only to an attacker who can read the Redis session record. Accepted risk R2: a thief with a live cookie reads data until the
user ends the session (SP-AB4); the idle, absolute, and device list controls bound it.

## SP Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `SP Problem and impact` |
| C2 | Actors, permissions, scope | Clear | `SP Actors and permissions`; self-service route, no key (S01, S05) |
| C3 | Scope and non-goals | Clear | `SP Problem and impact` |
| C4 | Rules and examples | Clear | SP-BR1–23, SP-AC1–24; numbers checked against idle 7 days, absolute 90 days, grace 60 s (Q1, Q2) |
| C5 | Data, lifecycle, delete strategy | Clear | [data.md](data.md) → Device sessions; SP-BR21 |
| C6 | States and transitions | Clear | [flow.md](flow.md) → Session lifecycle |
| C7 | UX flow and list mode | Clear | [ui.md](ui.md): card "Perangkat Aktif" in Profil Saya, no paging (a handful of rows), confirm dialog, login notices |
| C8 | Edge, failure, and abuse cases | Clear | SP-AB1–18 |
| C9 | Integrations and background work | Clear | Cleanup job extended; one notification event; Redis durability and fail-closed (SP-BR18, SP-BR23) |
| C10 | Non-functional, privacy, compliance | Clear | IP and user agent are personal data (UU 27/2022), retention 30 days after end (SP-BR21); Redis requirement recorded as a deployment requirement (ARC decision O1) |
| C11 | Impact on modules and the contract | Clear | `SP Problem and impact` → Affected; [api.md](api.md) |
| C12 | Terminology | Clear | "Perangkat aktif" is the user's own wording; "Sesi", "Perangkat", "Akhiri Sesi" are added to the glossary in plan T12 ([ui.md](ui.md) → Glossary additions) |
| C13 | Completion signal | Clear | SP-AC1–24 |

## SP Clarifications

### Session 2026-12-23

- Request → "pastikan refresh token kalau bisa user jangan sampai terlogout ya tapi pastikan tetap aman dan tidak ada celah
  sesuaikan standar production grades" (user). Context: installed PWA, daily attendance.
- Coordinator brief → Tier Full with a security review; docs only; no push (coordinator).

### Session 2026-12-23 (answers)

- Q1: Absolute maximum? → A: 90 days (user). SP-BR2.
- Q2: Idle timeout? → A: **7 days**, not the recommended 30 (user). SP-BR1. Effect: a person who does not open the app for 7 days signs in
  again (for example after a leave). A daily user never sees it. The recommendation was 30 days; the user chose the stricter value, so the stolen-cookie
  and idle exposure is smaller. Risk of this choice: more sign-ins after leave and after a long weekend off. The Settings key lets ARC and the checker
  change it later without code (limits 1–90).
- Q3: Role (Jabatan) change? → A: the session stays; new permissions apply on the next request (user). SP-BR12.
- Q4: Step-up actions? → A: **ARC decision**: the recommended option. Ending another session, ending all other sessions, and starting act-as need the
  password within 5 minutes. SP-BR9, SP-BR13.
- Q5: Password change? → A: the current device stays signed in; every other session is revoked (user). SP-BR10.
- O1: Redis? → A: **ARC decision**: record a deployment requirement (AOF `everysec`, `maxmemory-policy noeviction`), and the BFF fails closed when Redis is
  unavailable (SP-BR18, SP-BR23). The lost-refresh grace is the design of SP-BR6 and does not weaken reuse detection (`flow.md` → Why reuse detection stays whole).
- O2 (web server instances) is a QA check of SP-AB12, not a design question.

## SP Ready

Ready: 2026-12-23, approved by the user answers Q1, Q2, Q3, Q5 and the ARC decisions Q4 and O1 (`feature-discovery` step 7; the Definition of Ready holds).
Every category of `SP Coverage` is Clear. `ASSUMPTION` rows: none open.

SA hand-off note (screens exist, so `ui.md` was written before this hand-off):
- Self-review: every SP-BR has an SP-AC (BR5 → AC7, AC8; BR6 → AC6, AC7, AC8, AC24; BR7–BR8 → AC13, AC14; BR9, BR13 → AC15, AC16; BR10 → AC10; BR11 → AC11;
  BR12 → AC12; BR14 → AC17; BR15, BR17 → AC19, AC20; BR16 → AC9; BR18 → AC21; BR21 → AC22; BR22 → AC18; BR23 → AC23). SP-BR19 and SP-BR20 are covered by SP-AC16 and the activity checks of the plan T7.
  Every AC number was recomputed for idle 7 days (AC1: day 85 + 7 = day 92, capped at day 90; AC4: day 10 + 7 = day 17).
- ARC decisions at the contract lock (2026-12-23): RFC 9700 §4.14.2 and ASVS 5.0 V7 re-read, wording fixed (Practice). The browser user agent header is
  `X-Client-User-Agent` (api.md → OI3). `step_up_valid_until` is part of the list answer. The guard name is `step-up` (always together with `forbid-act-as` or
  `act-as-capability`). Still open: the cap of live sessions (OI1, not in the first build) and the exact shortening of the IP in the list (BE rule, shown in `ui.md`).
- Next: ARC.

---

# Change 2026-12-24: account activation and reset by link

Status: **implemented** (plan `docs/plans/2026-12-24-account-activation.md`; Ready 2026-12-24 by the user, SA, solo mode; built and reviewed on the tracks `feature/account-activation-be` and `-fe`, 2026-12-25; QA black box and white box follow). Branch `feature/account-activation`. Tier: **Full** (goose migration, contract
change, auth and security change, retirement of shipped import code). PRD rows: "Account activation by invite link", "Bulk account creation by invite
link", and "Unique random initial password and the initial-password lock" (all three in `docs/prd/README.md`). Row IDs carry the prefix `AA-`.
Roster: `docs/plans/` records it later (doc author claude:claude-sonnet-5-5; doc reviewer cli codex gpt-6.2-astra high; executors PENDING; code reviewer cli codex gpt-6.2-astra high; finish push + draft PR + CI; verification CI only).
Discovery writes requirements only: no table, endpoint, or screen layout. `feature-design` does that after Ready.

## AA Problem and impact

- Problem: every new account starts with a secret that HR knows or can read. The employee form gives every account one shared default password
  (`NEW_ACCOUNT_DEFAULT_PASSWORD`, `employee/create.go:53-63`). The import gives each account a random password, in an encrypted CSV that the uploader
  downloads once (`employee/import_credentials.go`). The User menu create and reset take a password that an administrator types, and set no
  "must change" flag (`user/service.go:424`, `:592`). A person can be found by employee number, so a known or guessable first secret is an account
  takeover path (employee AB34, R1b).
- Who has it: every new employee and every account that an administrator resets; HR, who must hand over a secret and keep it safe.
- Outcome: a new account made by the employee form or import has no usable password. HR makes a link and hands it over by hand (copy, or a WhatsApp message). The person opens the link and
  sets a password. HR never sees or types a password. The same mechanism resets a forgotten password. The one exception is the User-menu create (AA-BR17 a): the administrator types the password, the account gets the flag, and the owner must change it at the first login (aa-s0-F13).
- Success signal: no code path of the employee form or the import creates an account with a password that a second person knows (the User-menu create is the stated exception); every AA-AC row passes; a black-box run shows that a
  used, expired, voided, or wrong link gets one uniform answer.
- Non-goals: email delivery and any mail platform (user decision Q2, 2026-12-24); self-service "forgot password" with no HR (needs a verified channel,
  open decision); MFA and step-up (removed legacy rows ID-08 to ID-10); changing the login rate limit; SSO; a new permission key.
- Affected modules and data: `auth` (public redeem route, link issue), `user` (create and reset routes), `employee` (form create, import publish,
  credential download retired, bulk action, status column), `me` (change-password lock stays), `settings` (three keys), `notification` (one in-app event),
  `apps/web` (public activation page, link dialog, bulk result, wa.me button, BFF), contract, one migration (link table, activation marker).

## AA Codebase findings

Labels: **[Certain]** read in code or doc in this session; **[Likely]** inferred; **[Guessing]** a gap fill.

Exists:
- Login takes one identifier (email, employee number, or username), uses a dummy hash for an unknown identifier, answers one generic 401, and limits
  10 tries per identifier and IP and 30 per IP in 15 minutes (`apps/api/internal/modules/auth/service.go:143-166`, `:35-37`) **[Certain]**.
- The lock exists: `RequireActive` answers 403 `PASSWORD_CHANGE_REQUIRED` for a flagged account on every route except `MustChangeAllowlist`
  (`PATCH /api/app/me/password`, `GET /api/app/me`). The flag clears only in the change-password route (`platform/httpx/middleware/guard.go:239-287`;
  employee BR23, BR54) **[Certain]**.
- Columns: `accounts.must_change_password`, `default_password_since`, `locked_for_default_password_at` (`migrations/00006_employee.sql:15`,
  `00035_employee_import.sql:58-68`); the daily job of employee BR37 suspends a flagged account 30 days after it became ACTIVE **[Certain]**.
- Form create: ACTIVE or PENDING account, flag true, the shared default password (`employee/create.go:179-204`). A future join date makes the employee
  PRE_ONBOARDING and the account PENDING; a login is refused until ACTIVE (employee BR10, AC39) **[Certain]**.
- Import: `generateImportPassword` (14 characters, `crypto/rand`), argon2id before the transaction, AES-256-GCM credential file, one download by the
  uploader, key `IMPORT_CREDENTIAL_KEY` (`employee/import_password.go`, `import_credentials.go`, `import_credential_download.go`) **[Certain]**.
  A resign row gets a hash of random bytes that nobody holds (`unusableHash`): the pattern for "no usable password" **[Certain]**.
- User menu: `createUser` makes an ACTIVE account with the typed password and no flag; `resetPassword` writes the typed hash, ends every session
  (`ADMIN_RESET`), sets no flag (`user/service.go:386-430`, `:592-627`) **[Certain]**.
- Device sessions: password change keeps the current device and ends the rest (SP-BR10); a redeem must end every session of the account **[Certain]**.
- The web has one public route, `(auth)/login.tsx`. The BFF owns the origin: `APP_ORIGIN` in `apps/web/.env.example:17`. The API has no public-origin
  setting, so the BFF (not the API) must build the link text **[Certain]**.
- The phone: `employees.phone` (nullable, 1 to 20 characters, `08…` or `+62…`, employee BR48) is copied to `users.phone` at create
  (`employee/create.go:206-209`). The Settings list `employee.required_fields` seeds "personal phone" as required, but a resign row and a
  non-employee account can have none **[Certain]**.
- `platform/push` is the only outbound channel. The API has no mail sender, no SMTP setting, and the notification module lists email as a non-goal
  (`docs/modules/notification/README.md:22`, `:40`) **[Certain]**. This is why the user dropped email (Q2).
- `accounts.password` is `NOT NULL`; the password policy is one function, `auth.PasswordPolicyViolations` (min 8, max 128, needs a special
  character) (`platform/auth/password.go:25-41`). The legacy minimum of 8 characters is met; the stricter repo rule stands (`docs/product-context.md`
  → Legacy HRIS Reference) **[Certain]**.

Not found:
- Any table of one-time tokens. Any public API route except login, refresh, and logout. Any link or URL builder.
- A rule for who may see a phone number for a non-employee account; this design reads the phone only to build the button, for a holder of the issue key.

Legacy input (read-only; `PRD.md` and `DIBUANG.md` of the legacy HRIS, copied under `/private/tmp/next/legacy/`):
- Legacy PRD §4.1: one account per employee; HR makes an invite link valid 7 days and copies and sends it; the person sets a password of at least 8
  characters; an expired or used link is refused; a new link voids the old one; login by employee number or email; HR can make a reset link valid 1
  hour for any employee, and the action goes to the audit log. Five failed logins lock 15 minutes (the repo rate limit replaces it, kept as is).
- Legacy PRD §18.3: bulk run for selected employees, at most 200, over the cap is refused before anything is made; each employee runs alone;
  skip reasons: account already active, account disabled, resign date set, live link not expired (so a sent link is not voided), employee number
  clashes with another username; result table plus an XLSX of links, available only on the result screen, because links are stored in a form that cannot
  be read again. Legacy decision (2026-12-16): the last column is "Status email"; an over-limit upload keeps the button and is refused with the limit.
- Legacy decisions LIF-02 and ID-05 (`DIBUANG.md`): the one-time activation code for staff with no company email is dropped; every employee gets an
  invite link and logs in with number or email. Followed (`docs/prd/legacy-alignment.md:43`).
- Conflicts with this repo, decided by the user: the legacy sends email when the employee has one (user Q2: no email); the legacy has no PENDING
  state for a future join date (user Q3: PENDING stays, the link works).

### Practice (sourced)

Sources are secondary where the label says so. The official text of each item needs a re-read at design review.

- **Initial secrets.** OWASP ASVS 5.0 **V6.4.1**: a system-generated initial password or activation code is random, follows the password policy,
  is short-lived or single-use, and does not become the long-term password. Source: [ASVS 5.0 V6.4.1 summary](https://www.safeguard.sh/resources/blog/asvs-5-v6-4-1-initial-passwords-codes)
  (secondary; official text at [OWASP ASVS](https://github.com/OWASP/ASVS)); it carries over ASVS 4.0 **2.3.1** ([annotated](https://owasp-aasvs4.readthedocs.io/en/latest/2.3.1.html)) **[Likely]**.
  Effect: an activation link must be single-use and expire; no shared default password.
- **Not in clear text.** ASVS 4.0 **2.5.1**: a system-generated activation or recovery secret is not sent in clear text to the user
  ([annotated](https://owasp-aasvs4.readthedocs.io/en/latest/2.5.1.html)). The 5.0 successor number is not confirmed **[Guessing]**. Effect: the link travels over a
  chat that HR chooses by hand; this is a gap against the control and an accepted risk (R3 below).
- **Reset tokens.** OWASP Forgot Password Cheat Sheet: a reset token is long, random, single-use, expires after a stated period, is stored in a secure
  form (see the Password Storage Cheat Sheet), and the answer for a bad token does not tell why. The sheet names no length and no lifetime; 128 bits and
  15 to 60 minutes are common practice only **[Likely]**. Source: [Forgot Password Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html).
  Effect: 256-bit token, hash stored, single use, uniform answer, reset lifetime 1 hour (legacy §4.1).
- **Authentication.** [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html): a generic answer for
  every failure, and a rate limit on every credential endpoint. Effect: AA-BR5, AA-BR6.
- **NIST SP 800-63B-4.** Section 3.1.1.2 sets the password rules (length; no composition rules); §4.1.2 covers binding an authenticator, in which a
  one-time binding code reaches an authenticated or verified endpoint; the lifetime numbers of that section are not confirmed here **[Guessing]**.
  Source: [SP 800-63B-4 authenticators](https://pages.nist.gov/800-63-4/sp800-63b/authenticators), [changelog](https://pages.nist.gov/800-63-4/sp800-63b/changelog).
  The repo policy (min 8, a special character) already deviates from the NIST "no composition rules" text; this job does not change it (non-goal).
- **Token in the URL.** A path or query token leaks through server logs, the `Referer` header, and browser history. A URL fragment is never sent to
  the server (RFC 3986 §3.5). Source: [RFC 3986 §3.5](https://www.rfc-editor.org/rfc/rfc3986#section-3.5) **[Certain]**. Effect: AA-BR9.
- **wa.me.** The WhatsApp click-to-chat link takes the full number with country code, digits only, no `+`, no leading zeros, and an optional URL-encoded
  `text` parameter. Source: [WhatsApp FAQ: click to chat](https://faq.whatsapp.com/5913398998672934) **[Likely]** (page not re-read in this session).
  Effect: AA-BR13; the message passes through WhatsApp servers (end-to-end encrypted in transit) and stays in chat history, linked devices, and backups.

### Weak points of the request

1. **A link sent by WhatsApp is a bearer secret in a place HRIS does not control.** Anyone who sees the chat before the owner opens it can set the
   password. Single use, 7 days, and "a new link voids the old one" bound it; they do not close it. Accepted risk R3 (user round 1: manual delivery).
2. **HR holds the same link, so HR could activate or reset an account and act as that person.** Today an administrator who types a reset password has the
   same power (`user/service.go:592`), so the change does not add a power. The controls are the audit line (who issued, which account, never the token),
   the in-app notice to the owner, and the end of every session when a link is used (AA-BR11, AA-BR12). Accepted risk R4.
3. **Retiring the import password code removes a security feature that was built two days ago** (employee BR53, BR55, merged 2026-12-23). The retirement
   is a deliberate replacement (user Q1). Risk: a batch published before the release still has a credential file. See ASSUMPTION A9.
4. **Row 87 caps a run at 200, the import creates up to 2,000 accounts.** An import then needs up to 10 bulk runs. The cap is a legacy rule; it stays, and
   the cost is HR time, not security.
5. **The create response cannot carry a link.** The create call is replay-safe by an idempotency key and a replay returns the stored view
   (`employee/create.go:70-77`); a stored view must never hold a secret. So "create the account and the link in one call" fails. The link is its own call.
6. **A link for a PENDING account sets a password for an account that cannot log in yet.** The person needs a clear message (user Q3) and must not
   get a session from activation. AA-BR8.
7. **No weak point found** in the choice to drop email: HRIS has no mail platform and the deployment has no provider (Certain, see findings).

## AA Actors and permissions

| Actor | Can | Permission key | Scope (S05) |
|---|---|---|---|
| Employee account, not yet activated, or with a live reset link | Open the public activation page, set a password | none: public route; the secret is the link | the link's own account only |
| HR (employee) | Make, view the state of, and void the link of an employee account; bulk run | `employee:manage` (existing) | companies in the access list; outside answers 404 (employee BR14) |
| Administrator (User menu) | Same for an account with no employee | `user:update` (existing) | the user scope of `user` BR1; outside answers 404 |
| Any actor | Make a link for the own account | refused: 403 | - |
| Act-as session | Nothing here | `ForbidActAs` | - |
| System job | Delete used, voided, and expired rows 30 days after they end. It never voids a row: expiry is read from `expires_at` | none | all rows |

A system or developer account follows the protected-target rules of `accountadmin` (only a system actor may touch it). No new permission key (A6).

## AA Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| AA-BR1 | **No secret for a person to hand over.** An account that the employee form, the employee import, or a link-capable account create makes has a password hash of random bytes that nobody holds (the `unusableHash` pattern). No code path creates an account with a password that a second person knows, except the User-menu create of AA-BR17. | User Q1; ASVS 5.0 V6.4.1; employee AB34 | service | proposed |
| AA-BR2 | **The token.** A link holds a token of 256 bits from `crypto/rand`, URL-safe. The database stores only its SHA-256 hash. The plaintext exists in the memory of the issue call, in its one answer, and in the bulk CSV of the same run (built in the browser). It is never in the database, a log, the activity log, a notification, a job argument, an error, or a cache. | ASVS 5.0 V6.4.1; Forgot Password Cheat Sheet; legacy §18.3 ("cannot be read again") | service | proposed |
| AA-BR3 | **Two purposes, chosen by the server.** The link of an account whose flag `must_change_password` is true (nobody has set a password of their own: a new account, or an old account with the shared default password) has the purpose ACTIVATE. The link of an account whose flag is false has the purpose RESET. The caller never picks the purpose. *(Design refinement D-1, 2026-12-24: one derivation from one column; the first draft sent old flagged accounts to RESET.)* | Legacy §4.1; user Q4 and round 2 | service | proposed |
| AA-BR4 | **Lifetime.** An ACTIVATE link lives 7 days; a RESET link lives 1 hour. Both come from Settings keys with hard limits in code (A5). The expiry is fixed at issue time; a later change of the key does not move a live link. | Row "Account activation by invite link"; legacy §4.1 | service + Settings | proposed |
| AA-BR5 | **Single use and one live link.** A link works once. An account has at most one live link: a new link voids the live one in the same transaction, under the account session lock. The redeem is one atomic statement that marks the link used only when it is unused, unexpired, and unvoided (D03: no check-then-act). Two parallel redeems: one wins, the other gets the uniform answer. | Cheat Sheet "single use"; D03; legacy §4.1 | service + SQL | proposed |
| AA-BR6 | **Uniform answer and a limit.** An unknown, used, expired, voided, or wrong-account link gets one status code and one body, and one Indonesian message that says only that the link does not apply and that HR can make a new one. The redeem route has a rate limit per client IP (Redis, fixed window, default 20 per 15 minutes) and answers 429 beyond it. When Redis is down it answers 503 and leaves the link usable (fail closed). A SUSPENDED account gets the uniform 404 before the password policy runs. The lookup is by the indexed hash, so the time does not depend on which case holds. The three issue routes, the void routes, and the bulk route have an actor limit (60 per 900 s per actor, Redis, a bulk call counts 1, fail closed with 503; data.md → Rate limit, issue; aa-s1-F7). | Authentication Cheat Sheet; AB4 of this change | API (public route behind the BFF credential) | proposed |
| AA-BR7 | **The redeem sets a password, nothing more.** Body: the token and a new password. The password must pass `auth.PasswordPolicyViolations`. In one transaction under the account session lock: the link is marked used; the password hash is written; the flag `must_change_password` and the password period are cleared; the activation marker is set (ACTIVATE); every session and refresh row of the account ends (`end_reason ADMIN_RESET`, the existing value written by `accountadmin.ResetSessions`; no new value and no migration of `auth_sessions`); one activity line is written. The atomic update also requires that the purpose still matches the flag (ACTIVATE only while the flag is true, RESET only while it is false), and the first password change by the owner voids a live ACTIVATE link (data.md → Data rules). The time of every decision is taken after the account lock. | ASVS 5.0 V6.4.1 ("does not become the long-term password"); SP-BR10, SP-BR11 | service | proposed |
| AA-BR8 | **No session from a redeem.** The answer holds no token and no cookie. The page then opens the sign-in page with a notice. For an account whose status is PENDING (employee PRE_ONBOARDING) the page says "Akun aktif pada tanggal masuk"; the account status does not change (the start job of employee BR10 does it). | User Q3; ASVS session rule 7.2.4 (a new session at authentication) | service + BFF | proposed |
| AA-BR9 | **The token never reaches a server log or a `Referer`.** The link puts the token in the URL fragment (never sent to the server). The activation page sends the token only in the POST body, sets `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, loads no third-party resource, and the BFF and the API log no body of this route (S03, S26). The exact link shape is a design choice that keeps this rule (A10). | RFC 3986 §3.5; OWASP Logging Cheat Sheet | web + BFF + API | proposed |
| AA-BR10 | **Who may issue.** The link of an employee account needs `employee:manage` in the company scope of the employee (404 outside). The link of an account with no employee needs `user:update` in the user scope. Own account: 403 (in a bulk run a skip `OWN_ACCOUNT`). Act-as: 403 `ACT_AS_BLOCKED`. A target that is SUSPENDED by the password deadline or by a manager, or whose employee is INACTIVE or has a resign date, gets no link (409; in a bulk run a skip with a reason). The scope, the account relation, the employee state, the own-account rule, and the target protection are all read **again after the employee row lock and the account lock**, in the single, the bulk (per item), and the User-menu route; a check before the lock is only an early refusal. | `employee` BR14; `user` BR1, BR2; legacy §18.3 skip reasons | service | proposed |
| AA-BR11 | **Audit and notice.** Issue, void, and redeem each write one audit event in the same transaction (the redeem with `LogAsTx`, never `LogFor`, which writes outside it). The event is one row, or one row per company of the target when the target has several companies; every row of an event holds the same link id so a reader can tell they are one event. The row holds the actor, the employee number or account id, the purpose, and the expiry; never the token or a password. A RESET issue for an activated account, and every redeem of a RESET link, sends one in-app notification to the account owner (no email, no phone, no link in it). | Legacy §4.1 (audit); S02, S26 | service + `notify` | proposed |
| AA-BR12 | **A redeem of a RESET link ends every session** of the account and the old password stops working at once. An issue of a RESET link changes nothing else: the old password and the sessions stay valid until the link is used, so HR cannot lock a person out by issuing a link. | SP-BR11; legacy §4.1 | service | proposed |
| AA-BR13 | **Hand-over by hand.** The issue answer gives the plaintext token once; the BFF builds the link text from `APP_ORIGIN` and shows it with a copy button. A "Kirim lewat WhatsApp" button opens `https://wa.me/<digits>?text=<encoded>`. The digits come from the phone of the employee (`employees.phone`; `users.phone` for an account with no employee): digits only, a leading `+` dropped, a leading `0` replaced by the default country code, which is a Settings value (seed 62) and not code. No usable number means no button; copy stays. The message is fixed Indonesian wording that gives the link and its expiry and says not to forward it. The link text lives only in browser memory: it is not a TanStack Query cache entry, and it is gone when the dialog closes. | User Q2 words; user round 2 (A3); no-hardcode rule | web + Settings | proposed |
| AA-BR14 | **Bulk run.** HR selects employees and starts one run of at most 200 (a larger selection is refused with 422 before anything is made). Each employee runs in its own transaction: one failure does not stop the others. A target with a live link is skipped (a sent link is not voided); to replace it HR uses the single action, which asks for a confirmation that says the old link stops working. Skip reasons: outside scope, no account, own account, resign date set, employee inactive, account suspended, account active and activated, live link exists (that priority). The result shows one row per employee ("tautan dibuat" or "dilewati: <reason>"). | Legacy §18.3; row "Bulk account creation by invite link" | service | proposed |
| AA-BR15 | **The link list file.** The run answer holds the links once. The browser builds a CSV (UTF-8 with BOM, CRLF; user decision 2026-12-24, no new dependency) of one row per created link: employee number, name, division, phone, link, valid until. The file exists only on the result screen; leaving the route by any way (sidebar, back button, a new session, a reload) loses it, one result starts one download only, and HR makes new links. The API stores no file. A text cell that starts with `=`, `+`, `-`, `@`, tab, or CR gets a leading `'` (the `export-csv` rule; a link starts with `https`). The file holds live links, so it is a one-time client-side download with the sensitivity of the links. | Legacy §18.3; export-csv rules | web | proposed |
| AA-BR16 | **The form and the import stop making secrets.** The employee form makes the account with the unusable hash of AA-BR1 and the flag. The password period (`default_password_since`) starts when the flagged account is ACTIVE, at create for an ACTIVE employee and at the start job for PRE_ONBOARDING, so the deadline of A8 counts the wait for activation. The import publish does the same, makes no password, no credential file, and no worker secret. The shared default password is no longer needed. `IMPORT_CREDENTIAL_KEY` is no longer needed to **publish**, and stays configured to **download** a file made before the release, until step 2 of A9. HR makes links after the create or the publish (single action or bulk). The create and the publish answers never hold a token (replay safety, weak point 5). | User Q1; employee BR10, BR53, BR55 | `employee` | proposed (retires implemented code) |
| AA-BR17 | **The lock shrinks, it does not go.** The flag `must_change_password` with the allowlist and the 30-day deadline of employee BR37 stay for: (a) the User-menu create, which keeps the typed password and now sets the flag; (b) an account that already holds the shared default password or an import password; (c) an account that waits for activation (it cannot log in; the deadline of A8 suspends it when nobody activates it). The deadline job selects an account with no employee too (A11). The User-menu reset-password that takes a typed password is replaced by the RESET link of AA-BR3 (A1). | User Q4 and round 1 Q1; employee BR23, BR54 | `user`, middleware | proposed |
| AA-BR18 | **State shown to HR.** The employee detail and the user detail show one state of the account: "Belum diaktivasi", "Tautan berlaku sampai <date>", "Tautan kedaluwarsa", or "Aktif sejak <date>". The state holds no token. The list filter and column for it are a design choice. | Legacy §4.1 ("belum aktif") | web + API | proposed |
| AA-BR19 | **Cleanup.** A used, voided, or expired link row is deleted 30 days after it ends, by the existing cleanup worker. A row that is live is never deleted. | D11; BR1 above | worker | proposed |
| AA-BR20 | **Login stays as it is.** Login by employee number or email, the generic 401, the rate limits, and the device session rules do not change. An account with an unusable hash fails login like a wrong password. | employee BR43; `auth/service.go:143-166` | auth | implemented, unchanged |

## AA Acceptance criteria

Examples use an issue at 2026-12-24 10:00 WIB. ACTIVATE lifetime 7 days, so it ends 2026-12-31 10:00. RESET lifetime 1 hour, so it ends 2026-12-24 11:00.
Redeem rate limit 20 per 15 minutes per IP.

| ID | Rule | Given / when / then | Covered by |
|---|---|---|---|
| AA-AC1 | AA-BR1, BR16 | Given HR creates an employee by the form with no email, then the account holds an unusable hash, a login by number with any password answers 401 `Invalid credentials`, and the create answer holds no token. | service + route test |
| AA-AC2 | AA-BR2 | Given a link issue, when the row is read from the database, then it holds a 32-byte hash and no plaintext, and the answer holds a token of 43 URL-safe characters (256 bits). | service test |
| AA-AC3 | AA-BR3, BR4 | Given an account that nobody activated, when HR issues a link at 10:00 on 2026-12-24, then the purpose is ACTIVATE and it ends 2026-12-31 10:00. Given an activated account, then the purpose is RESET and it ends 2026-12-24 11:00. | service test |
| AA-AC4 | AA-BR7, BR8 | Given a live ACTIVATE link of an ACTIVE account, when the person sends a password that passes the policy at 2026-12-26, then the reply is 200 with no token, the password works at login, the link is used, and the account has the activation marker. | route test |
| AA-AC5 | AA-BR8 | Given a link of an employee PRE_ONBOARDING (join date 2027-01-05, account PENDING), when the person redeems it, then the password is set, the status stays PENDING, a login answers 401 until 2027-01-05, and the page text is "Akun aktif pada tanggal masuk". | route test |
| AA-AC6 | AA-BR5, BR6 | Given a used link, when it is sent again, then the answer is the uniform one and no row changes. | route test |
| AA-AC7 | AA-BR4, BR6 | Given an ACTIVATE link, when it is sent at exactly 2026-12-31 10:00:00.000, then it is refused (the end is exclusive); at 09:59:59.999 it is accepted. Given a RESET link, the same boundary holds at 2026-12-24 11:00. | service test (fixed clock) |
| AA-AC8 | AA-BR5 | Given a live link L1, when HR issues a new link L2 for the same account, then L1 is voided in the same transaction and L1 gets the uniform answer; L2 works. | service test |
| AA-AC9 | AA-BR5 | Given a live link, when two redeems with two valid passwords run at the same time, then exactly one answers 200 and the other answers the uniform answer; the stored hash matches the winner. | race test |
| AA-AC10 | AA-BR6 | Given the answer bodies of an unknown token, a used link, an expired link, and a voided link, then status, code, and message are equal byte for byte. | route test |
| AA-AC11 | AA-BR6 | Given 20 redeem attempts from one IP in 15 minutes, then the 21st answers 429, also with a valid token. | QA black box (limiter off under test, L190) |
| AA-AC12 | AA-BR7 | Given a new password that fails the policy, then the reply is 422, the link stays live, and the password does not change. | route test |
| AA-AC13 | AA-BR7, BR12 | Given an activated account with 2 live sessions and a RESET link, when the link is redeemed, then both sessions end with `ADMIN_RESET` (a value the CHECK of `auth_sessions` accepts; the transaction commits), the old password gives 401, and the new password works. | service test against the migrated schema |
| AA-AC14 | AA-BR12 | Given a live RESET link that is not redeemed, then the old password and the sessions stay valid. | service test |
| AA-AC15 | AA-BR10 | Given HR of company A and an employee of company B, when HR issues a link, then the reply is 404 `NOT_FOUND` with the body of an unknown id. Given HR issues a link for the own account, then the reply is 403. Given an act-as session, then 403 `ACT_AS_BLOCKED`. | route test |
| AA-AC16 | AA-BR10 | Given an account suspended by the password deadline, or an employee INACTIVE, when HR issues a link, then the reply is 409 and no row is made. Given a live link that was issued **before** the account was suspended, when the person redeems it, then the reply is the uniform 404, the password is unchanged, and `used_at` stays null. | route test |
| AA-AC17 | AA-BR11 | Given a link issue, redeem, and void, then each writes one audit event with the actor, the target account id, the employee number (or null), the purpose, the link id, and `expires_at`; the events hold no token and no password. A single-company target gives one row per event. A target with companies A and B gives two rows with the same link id (`LogTxCompanies`): a reader with company A sees 1 row, a reader with B sees 1, a reader with A and B sees 2, and each list `total` equals that count (aa2-s2-F3). The redeem follows the same rule: its companies come from the **target account** (`account_companies`), not from an employee row. Given a User-menu account with no employee and companies A and B, when its link is redeemed, then the redeem writes 2 rows with the same link id, and readers A, B, and A+B see 1, 1, and 2 (aa3-s0-F1). Given a RESET issue for an activated account, then exactly one in-app notification reaches the owner and it holds no link. Given that RESET link is redeemed, then exactly one more notification reaches the owner (two in all), and a second redeem attempt adds none. | service test |
| AA-AC18 | AA-BR13 | Given a phone `08123456789` and default country code 62, then the button opens `https://wa.me/628123456789?text=…`. Given `+628123456789`, the same. Given `+62 812 345 6789` (spaces), the same digits. Given an empty or non-digit phone, then no button shows and copy works. Given the Settings value 60, `0123456789` gives `60123456789`. | web logic test |
| AA-AC19 | AA-BR14 | Given a selection of 201 employees, then the reply is 422 naming the limit of 200 and nothing is made. Given 200, then the run proceeds. | route test |
| AA-AC20 | AA-BR14 | Given a run of 5 employees: 2 with no link, 1 with a live link, 1 activated, 1 resign date set, then the result has 2 "tautan dibuat" and 3 skips with the reasons "tautan masih berlaku", "sudah aktif", "tanggal keluar terisi"; the live link of the third is unchanged. A run that holds the actor's own employee and one eligible employee gives 1 "tautan dibuat" and 1 skip "Akun Anda sendiri". | service test |
| AA-AC21 | AA-BR14 | Given one employee of a bulk run fails with a server error, then the other 4 still get links and the failed row reads "gagal diproses server, coba buat lagi". | service test |
| AA-AC22 | AA-BR15 | Given a run result with a name cell `=HYPERLINK("x")`, then the CSV cell starts with `'` and no spreadsheet reads it as a formula, the file starts with the BOM bytes and uses CRLF; given the page is left, then no API route returns the links again. | web logic test + route test |
| AA-AC23 | AA-BR16 | Given an import publish of 3 rows, then 3 accounts hold unusable hashes, no row exists in the credential table, the batch needs no `IMPORT_CREDENTIAL_KEY`, and the batch answer holds no token. | service test |
| AA-AC24 | AA-BR17 | Given the User-menu create with a typed password, then the account has the flag, a login works, and every route but the allowlist answers 403 `PASSWORD_CHANGE_REQUIRED`. | route test |
| AA-AC25 | AA-BR17 | Given an account with the old shared default password and the flag, when HR issues a link, then the purpose is ACTIVATE (7 days); when the person redeems it, then the flag clears, the period clears, `activated_at` is set, and the old password stops working. | service test |
| AA-AC26 | AA-BR9 | Given the activation page, then its response has `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and no access log line of the BFF or the API holds the token. | web test + QA |
| AA-AC27 | AA-BR19 | Given a used link 30 days and 1 s old, when the cleanup runs, then the row is gone; at 29 days it stays; a live link stays whatever its age. | cleanup test |
| AA-AC28 | AA-BR18 | Given states: no link, a live link until 2026-12-31, an expired link, an activated account, then the employee detail shows "Belum diaktivasi", "Tautan berlaku sampai 31 Desember 2026", "Tautan kedaluwarsa", "Aktif sejak <date>". The list row shows a badge from the flat enum `account_state` with no date: "Belum diaktivasi", "Tautan berlaku", "Tautan kedaluwarsa", "Aktif". The detail shows the dates. Given an activated account with a live RESET link, then the list badge is "Aktif" and the detail shows "Aktif sejak <date>" and a second line "Tautan berlaku sampai <date>". The text does not name the purpose (ui.md → State lines). | UI test |
| AA-AC29 | AA-BR3, AA-BR7 | Given a live ACTIVATE link of an account with the old shared password, when the owner changes the password at `/me/password` first, then the link is voided (`PASSWORD_SET`) in that transaction. When the old link is redeemed later, then the reply is the uniform 404 and the owner's password is unchanged. | service + route test |
| AA-AC30 | AA-BR5, AA-BR7 | Given the same account, when `/me/password` (new password P1) and the redeem of the ACTIVATE link (new password P2, P1 different from P2) run at the same time, then in both orders exactly one write wins and the stored hash is the winner's. If the redeem wins, `/me/password` answers 401 because its old-password check runs after the lock (`me/profile.go:182`) and the old password no longer matches. If `/me/password` wins, the redeem answers the uniform 404. No RESET notification is sent in either order. | race test |
| AA-AC31 | AA-BR6 | Given Redis is down, when a person redeems a live link, then the reply is 503, the link stays unused, and after Redis returns the same link works. Given Redis is down, when HR issues a link, then the reply is 503 and no row is made. | route test |
| AA-AC32 | AA-BR5, AA-BR6 | Given the redeem answer is lost after the password was stored, when the page sends again and gets 404, then the page shows "belum dapat dipastikan" with "Coba Masuk", and the password stays the first one. | UI test |
| AA-AC33 | AA-BR6, AA-BR10 | Given a SUSPENDED account with a live link, when a person sends a weak password, then the reply is 404 `LINK_INVALID` (not 422). Given a strong password, then 404 too, the link stays unused. Given the account is enabled again within the lifetime, then the same link works. | route test |
| AA-AC34 | AA-BR4 | Given a redeem transaction that waits for the account lock past `expires_at`, when it gets the lock, then it answers the uniform 404 and `used_at` stays null. | race test |
| AA-AC35 | AA-BR10 | Given the scope of the actor changes (company removed) or the employee moves to another company or becomes INACTIVE while an issue waits for the locks, then the issue answers 404 or 409 and no row is made; the same in a bulk run gives a skip for that id only. | race test |
| AA-AC36 | AA-BR5 | Given a live link L1 and HR A holds a lost answer, when HR B replaces it with L2 and then HR A retries with the id of L1, then the reply is 409 `LINK_CHANGED` and L2 stays live. Given L2 was made **before** HR A pressed "Buat Tautan Baru", then the page loads the state, shows the confirm with L2 and its expiry, and sends no request until HR A confirms; HR A cancels and L2 stays live (UI test). Given an expired unused row and no id, when HR issues, then the row is voided and the issue succeeds. Run the same through the `/user` row menu with two administrators. | route test + UI test |
| AA-AC37 | AA-BR6 | Given 61 issue calls from one actor in 900 s, then the 61st answers 429 and makes no link. | route test (limiter on) |
| AA-AC38 | AA-BR14 | Given a selection of 200 ids with 60 eligible, when HR opens "Pilih semua hasil filter", then the dialog calls `POST .../account-links/preview` with the exact ids and shows "60 dari 200 dapat dibuatkan tautan" from `eligible`; given 0 eligible, then "Buat Tautan" is disabled. The same holds for a manual selection across pages: given 3 rows ticked on page 1 and 2 on page 2 (the page change keeps them), then the preview request holds those 5 ids and the dialog counts 5; a 201st tick is refused. Given a selection that holds only the own employee, then `eligible` is 0 although `account_state` is `NOT_ACTIVATED`. | UI test + route test |
| AA-AC39 | AA-BR5, AA-BR11 | Given a RESET link issued for an activated account with 2 live sessions. The issue wrote 1 audit event and 1 notification. The test records both counts after the issue. A redeem then fails after the password write, by a fault injected at the notification insert. Then both counts equal the recorded ones. The old password still works and the 2 sessions are still live. The link is unused. After the fault is removed, the same link redeems (aa3-s0-F4, aa4-s0-F1). Given the void route with `link_id` L1 while L2 is live, then the reply is 409 `LINK_CHANGED` and L2 stays live. Given L1 expired and no live link, then the reply is 409 `LINK_NOT_LIVE`, on the employee and the user route. | service test + route test |
| AA-AC40 | AA-BR7, AA-BR17 | Given an old account that holds the import password with the flag and 2 live sessions, when its ACTIVATE link is redeemed, then both sessions end with `ADMIN_RESET`. Given a link whose purpose does not match the flag and a weak password, then the reply is 404, not 422. | service + route test |

Screen per AC (design 2026-12-24; [ui.md](ui.md) → "Change 2026-12-24"):

| Screen | ACs |
|---|---|
| Public page `/aktivasi` and `/login` notices | AA-AC4, AA-AC5, AA-AC6, AA-AC10, AA-AC11, AA-AC12, AA-AC26, AA-AC31, AA-AC32 |
| Dialog "Tautan Akun" and its confirms (`/employee/$id`, `/user`) | AA-AC2, AA-AC3, AA-AC8, AA-AC15, AA-AC16, AA-AC18, AA-AC36 |
| `/employee` list (selection, "Aksi", filter "Status Akun") and the bulk result page | AA-AC19, AA-AC20, AA-AC21, AA-AC22, AA-AC28, AA-AC38 |
| `/employee/$id` group "Akun" | AA-AC28 |
| No screen (service, route, job) | AA-AC1, AA-AC7, AA-AC9, AA-AC13, AA-AC14, AA-AC17, AA-AC23, AA-AC24, AA-AC25, AA-AC27, AA-AC29, AA-AC30, AA-AC33, AA-AC34, AA-AC35, AA-AC37, AA-AC39, AA-AC40 |

QA scope: black box per AC, with AA-AC11 (429) and AA-AC26 (headers, logs) as manual rows; white box per BR; the QA report goes in `docs/qa/`.

## AA Abuse cases

Each row becomes a test (T11).

| ID | Case | Attack | Expected result | Rule | Test |
|---|---|---|---|---|---|
| AA-AB1 | Guess a token | Attacker tries tokens against the public route | 256 bits cannot be guessed; the IP limit answers 429 after 20; every miss gets the uniform answer | AA-BR2, BR6 | AA-AC10, AA-AC11 |
| AA-AB2 | Learn which links exist | Attacker compares answers for unknown, used, and expired tokens | Equal status, code, message, and no timing signal | AA-BR6 | AA-AC10 |
| AA-AB3 | Replay a used link | A link from an old chat is sent again | Uniform refusal; the password is not changed | AA-BR5 | AA-AC6 |
| AA-AB4 | Race the redeem | Two clients redeem at once | One wins; the stored hash is the winner's | AA-BR5 | AA-AC9 |
| AA-AB5 | Link read in a chat | A colleague reads the WhatsApp chat before the owner | Accepted risk R3: single use and 7 days bound it. The owner who finds the link used sees "tidak berlaku", tells HR, and HR makes a new link; the intruder's account use is in the activity log | AA-BR4, BR5, BR11 | AA-AC8 |
| AA-AB6 | HR takes over an account | HR issues a RESET link, redeems it, and acts as the person | Accepted risk R4: the same power as today's typed reset. Controls: audit line of the actor, in-app notice to the owner, all sessions end (the owner sees it) | AA-BR11, BR12 | AA-AC17 |
| AA-AB7 | Lock a person out | HR or an attacker issues links again and again to break the owner | An issued RESET link changes nothing until used; the old password stays valid | AA-BR12 | AA-AC14 |
| AA-AB8 | Token leak through the browser | The token goes to a log, the `Referer`, or a cache | Fragment link, no-referrer, no-store, no body logging | AA-BR9 | AA-AC26 |
| AA-AB9 | IDOR on issue | HR of company A issues a link for company B | 404 as for an unknown id | AA-BR10 | AA-AC15 |
| AA-AB10 | Link for the own account | HR issues a link for self to bypass a password rule | 403 | AA-BR10 | AA-AC15 |
| AA-AB11 | Link for a suspended or resigned account | HR re-opens a locked account through a link | 409; re-enable stays the job of employee BR39 | AA-BR10 | AA-AC16 |
| AA-AB12 | Secret in the create answer | A replayed create returns a stored token | The create and publish answers never hold a token | AA-BR16 | AA-AC1, AA-AC23 |
| AA-AB13 | Formula in the CSV | A name cell starts with `=` | Written as text | AA-BR15 | AA-AC22 |
| AA-AB14 | Mass issue | A client sends 5,000 ids | 422 before any row | AA-BR14 | AA-AC19 |
| AA-AB15 | Token in a log or job | A worker argument, error, or log line holds the token | None exists: no job carries it | AA-BR2 | AA-AC17 + code review |
| AA-AB16 | Weak new password | The person sets `12345678` | 422 by the policy | AA-BR7 | AA-AC12 |
| AA-AB17 | A link survives a suspend | An account is suspended after the link is issued; the link is redeemed | The redeem sets no state; login still refuses a SUSPENDED account; the uniform answer is given when the account is SUSPENDED at redeem | AA-BR6, BR10 | AA-AC16 |
| AA-AB18 | Residual shared password | An attacker walks employee numbers against an old shared default password | Closed for new accounts (no shared secret). Old flagged accounts keep the lock and the 30-day deadline; HR can issue an ACTIVATE link (7 days, by D-1) to close them early | AA-BR17 | AA-AC25 |
| AA-AB19 | Stale ACTIVATE link after the owner set a password | A link in an old chat is redeemed after the owner changed the password at `/me/password` | Uniform 404; the password is not replaced | AA-BR3, BR5, BR7 | AA-AC29, AA-AC30 |
| AA-AB20 | Scope changes during the issue | The company access of HR changes while the issue waits for the locks | The facts are read again after the locks; 404 or 409, no link | AA-BR10 | AA-AC35 |

Accepted risk R3: the link passes through WhatsApp or another chat that HRIS does not control (user decision, round 1 Q2). Accepted risk R4: HR can take
over an account through a RESET link, as it can today through a typed reset.

## AA Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `AA Problem and impact` |
| C2 | Actors, permissions, scope | Clear | `AA Actors and permissions`; no new key (A6) |
| C3 | Scope and non-goals | Clear | `AA Problem and impact`; user Q2 (no email) |
| C4 | Rules and examples | Clear | AA-BR1 to AA-BR20, AA-AC1 to AA-AC28 |
| C5 | Data, lifecycle, delete strategy | Clear | AA-BR2, BR5, BR19; the table shape is a design choice |
| C6 | States and transitions | Clear | AA-BR3, BR5, BR8, BR18: not activated, link live, link expired, activated; PENDING stays PENDING |
| C7 | UX flow and list mode | Partial | Screens exist (link dialog, bulk result, public page, state column); the list filter and the paged or infinite choice of the bulk selection belong to `ui.md` and the list screen of employee (open to design; the user decides each list mode) |
| C8 | Edge, failure, and abuse cases | Clear | AA-AB1 to AA-AB18; AA-AC7, AA-AC9 |
| C9 | Integrations and background work | Clear | Cleanup job only (AA-BR19); no mail, no queue per link |
| C10 | Non-functional, privacy, compliance | Clear | Secrets never stored; phone read only to build the button; UU 27/2022 retention of used rows 30 days (D11); `data-protection` row stays separate |
| C11 | Impact on modules and the contract | Clear | `AA Problem and impact` → Affected; the plan lists every call site of the retired code with `codegraph callers` (L167) |
| C12 | Terminology | Clear | "Tautan" for the link (legacy glossary "Tautan Undangan"); "Belum diaktivasi"; the Indonesian message wording is fixed in `ui.md` (DS-W) |
| C13 | Completion signal | Clear | AA-AC1 to AA-AC28 |

## AA Clarifications

### Session 2026-12-24

- Q1 (key): Does the invite link replace the initial password for new accounts? → A: **Yes, replace** (user, round 1). Form and import make accounts with an
  unusable hash and a link; the credential CSV, `IMPORT_CREDENTIAL_KEY`, and `NEW_ACCOUNT_DEFAULT_PASSWORD` are retired; the lock stays for old and
  admin-typed accounts. AA-BR1, BR16, BR17.
- Q2: Email of the link? → A: **No** (user, round 1; user words: "Tidak perlu, jadi nanti ada metode sendiri dimana link reset password akan dikirim manual via wa
  atau dengan wa me no wa yang sudah diisi saat create"). No mail platform. HR copies the link or uses a wa.me link built from the phone number entered at create.
  This also covers the reset link. The email part of row 85 is dropped. AA-BR13.
- Q3: Employee in PRE_ONBOARDING? → A: **A link works**; activation sets only the password; the status stays PENDING until the start job; the page says "Akun aktif pada tanggal masuk" (user, round 1). AA-BR8.
- Q4: Accounts whose password an administrator types? → A: **Flag plus lock** for the User-menu create and reset (user, round 1). AA-BR17. Round 2 A1 refines the reset part.
- Round 2 Q1: Reset link in this job? → A: **Yes** (user, round 2). One token mechanism, two purposes: ACTIVATE 7 days, RESET 1 hour. HR no longer types a reset password. The old password stays valid until the link is used. The owner gets an in-app notice when a reset link is issued and when the password changes. A1 confirmed. New PRD row added (auth, after the initial-password row).
- Round 2 Q2: Import and links? → A: **Accounts only** (user, round 2). Publish creates accounts and no link. HR makes links in bulk (200 per run, XLSX once). No secret in the worker. The encrypted credential file is removed. A2 confirmed; A9 (when the old download route and table go) stays open for the Ready stop.
- Round 2 Q3: wa.me button? → A: **Yes, in this job** (user, round 2): on the link dialog and the bulk result list; `employees.phone`, or `users.phone` for an account with no employee; default country code is a Settings parameter (seed 62); no number means copy only; fixed Indonesian message with "jangan teruskan tautan ini". A3 confirmed.
- Round 2 Q4: Extra check on the page? → A: **Link only** (user, round 2; legacy §4.1). Accepted risk: whoever holds the link first can activate. A4 confirmed.
- The Ready stop confirms A5 to A10; A1 to A4 are user answers, not assumptions any more.

### ASSUMPTION rows (the Ready stop shows them)

A1 to A4 became user answers in round 2 (see Clarifications). They stay in the table as the record of the rule and of its fallback. Only A5 to A10 are open assumptions.

| ID | Assumption (default that applies) | Why | If wrong |
|---|---|---|---|
| A1 (answered) | The RESET link is in this job: one mechanism, two purposes; the User-menu reset with a typed password is retired (AA-BR17). The orchestrator adds a PRD row for the reset link. | User words: the reset link goes by the same manual method | Keep the typed reset with flag + lock (round 1 Q4); drop the RESET purpose from AA-BR3 and AA-AC13, AC14, AC25 |
| A2 | The import creates accounts only; HR makes links afterward (single or bulk, 200 per run). No worker secret, no encrypted file (AA-BR16). | Removes the encrypted-file code and its key; matches legacy §18.2 and §18.3 | Publish makes links and keeps a one-time encrypted link file: AA-BR16 changes and the key stays |
| A3 | The wa.me button is in this job, with the country code from Settings (seed 62). | Small client-side code; matches the user words | Copy only now; wa.me becomes a later row; AA-BR13 and AA-AC18 shrink |
| A4 | The link is the only proof. No second factor on the page. | Legacy §4.1; a second factor on a semi-public value adds little | Add the typed employee number or the birth date to AA-BR7 and its ACs |
| A5 | Settings keys `auth.link.activate_days` (seed 7, limits 1 to 14), `auth.link.reset_minutes` (seed 60, limits 15 to 1,440), `auth.link.default_country_code` (seed 62). The first two are sensitive (maker-checker, as settings BR16); limits live in code. [Guessing on the limits] | No hardcoded business values (`docs/product-context.md`) | Fixed values in code; needs a user waiver |
| A6 | No new permission key: `employee:manage` and `user:update` gate the issue (AA-BR10). | Simplified RBAC; no per-module keys | A new key `auth:link:issue` plus a seed and a Jabatan grant step |
| A7 | A redeem opens no session; the person signs in on the next screen. | A new session at authentication (ASVS 7.2.4); smaller change | The redeem answer carries an `AuthSession` and the BFF stores it |
| A8 | The 30-day deadline of employee BR37 counts accounts that wait for activation, so an unclaimed account is suspended and HR can re-enable it. | A stale unclaimed account is attack surface | The deadline skips unactivated accounts |
| A9 | Retirement of the credential download is two steps: this job stops making new files; the download route, the table, **and the key `IMPORT_CREDENTIAL_KEY`** stay until no row is left (the key decrypts the old files), then a later chore removes them all. | A batch published before release may still hold a file; deleting it would lose the passwords | The route and table go in this job; the operator downloads every open file before release |
| A10 | The token lives in the URL fragment (`/aktivasi#t=<token>`); the page posts it in a body. | RFC 3986 §3.5 keeps it out of logs and `Referer` | A path token with log redaction and the same headers |
| A11 (DESIGN review r1) | The password deadline job also selects an account with no employee (`LEFT JOIN employees`) and suspends it, so UA-BR1 ("the deadline counts the User-menu account") is true. The job locks the account sessions directly when there is no employee row (the code of `password_deadline.go:148` changes). Its BR38 notice goes to the active holders of `user:update` for whom the account is visible by user BR1: all-scope holders (`company:access:all`) always, and holders of an access list only when the target holds no `company:access:all`, is not system or developer, and its list shares a company with theirs. An account with an empty list, or that holds `company:access:all`, goes to the all-scope holders only. The User-menu status change to ACTIVE clears the mark. [Guessing on the recipients] | The user decided in Q4 that the deadline counts these accounts; the job query does not select them today (`employee/queries.sql:262`) | Drop the deadline for accounts with no employee and keep only the lock: UA-BR1 and AA-BR17 (a) lose the deadline |
| A12 (DESIGN review r1) | Redeem ends sessions with `ADMIN_RESET` (existing value). No migration of `auth_sessions`. | `accountadmin.go:79`; `00034_auth_sessions.sql:30` | Add `PASSWORD_RESET` to the CHECK in a migration and a new `accountadmin` function |
| A13 (DESIGN review r1) | The issue and void routes have an actor limit of 60 per 900 s in Redis, fail closed 503. [Guessing on the numbers] | S15; the redeem limit pattern | A higher or lower limit, or fail open |

### Design session 2026-12-24 (feature-design, ARC and SA, solo)

- Design batch 1, Q1: XLSX writer? → A: **No new dependency**; a UTF-8 CSV with BOM and CRLF, formula-escaped, built in the browser (user). PRD row 87 now says CSV. No ADR. The CSV holds live links: one-time client-side download, in the threat model (AA-BR15, AA-AB13).
- Q2: List mode of the bulk result? → A: full list, no paging, bounded by 200 (user).
- Q3: How does HR pick employees? → A: on the existing paged `/employee` list: checkbox column, selection menu "Aksi" with "Buat Tautan Akun", "Pilih semua hasil filter" capped at 200, new filter "Status Akun" (user).
- Q4: Contract of the User-menu reset? → A: new route `POST /api/app/users/{id}/access-link`; the old `reset-password` route is deleted in the same release (user). H06 breaking, recorded in `api.md`.
- Design refinement D-1 (ARC, no user question): the purpose of a link comes from the flag `must_change_password` alone (see AA-BR3). Old accounts with the shared default password get ACTIVATE (7 days), because their owner never set a password.
  AA-AC25 changed to match. No other rule or example changed. The DESIGN review checks it.
- Design refinement D-2 (ARC): the public page has one neutral title "Atur Kata Sandi" for both purposes, and the redeem answer carries `purpose` and `account_active`. A pre-check call would be an oracle (AA-BR6).
- Design refinement D-3 (ARC, revised after DESIGN review r1): the issue routes have no idempotency key; the retry sends `replace_link_id`, the id of the link the caller saw, and a mismatch answers 409 `LINK_CHANGED` (flow.md → Why an issue is not replay-safe). A bulk `OUT_OF_SCOPE` row is a skip, never a 404 for the whole run (S09).
- Design refinement D-4 (ARC): `activated_at` is filled by a database trigger when the flag is false, so an old API instance keeps working during the rollout (data.md → Data rules).

## AA Ready

Ready: 2026-12-24, user (answer "1 = Ready" through the orchestrator). A1 to A4 are user decisions of round 2. A5 to A10 are accepted as written.
Accepted risks R3 (link passes through a chat) and R4 (HR can take over an account by a RESET link) are accepted. Every category of `AA Coverage` is Clear
except C7 (Partial: the list mode of the bulk selection and the state column are `ui.md` choices; the user decides each list mode).

SA hand-off (screens exist, so `ui.md` comes first and `Next` stays `SA`):
- Self-review: every AA-BR has an AA-AC (BR1 → AC1; BR2 → AC2; BR3, BR4 → AC3, AC7; BR5 → AC6, AC8, AC9; BR6 → AC10, AC11; BR7 → AC4, AC12, AC13; BR8 → AC5;
  BR9 → AC26; BR10 → AC15, AC16; BR11 → AC17; BR12 → AC13, AC14; BR13 → AC18; BR14 → AC19 to AC21; BR15 → AC22; BR16 → AC1, AC23; BR17 → AC24, AC25;
  BR18 → AC28; BR19 → AC27; BR20 unchanged, covered by the existing login tests). Times were recomputed: 2026-12-24 10:00 + 7 days = 2026-12-31 10:00; + 1 hour = 11:00;
  43 characters = ceil(256 / 6).
- Open for `ui.md` (SA): the link dialog, the public activation page and its notices, the bulk result screen, the state column and its filter, and the list mode of the bulk selection.
- Open for `ARC`: the link table and the activation marker; whether the flag stays true while an account waits for activation; the contract change of the User-menu reset route
  (breaking); the XLSX writer dependency; the fragment link shape (A10); the two-step retirement of the credential download (A9); the call sites of the retired code
  (`codegraph callers`, L167): `NEW_ACCOUNT_DEFAULT_PASSWORD` and `IMPORT_CREDENTIAL_KEY` config, `employee.Create`, import publish, `import_credential_download.go`.
- Re-read at design review (marked Guessing above): NIST SP 800-63B-4 §3.1.1.2 and §4.1.2 numbers, the ASVS 5.0 requirement for "not sent in clear text", and the official WhatsApp click-to-chat page.
- PRD rows: "Account activation by invite link" is now "no email" (user Q2); its email wording is superseded here. The row "initial password" is superseded in part: the random password and the
  encrypted download are replaced by the link; its lock stays (AA-BR17).
- Next: SA (`ui.md` first), then ARC.

## AA Open questions for design (not for the user)

- Table shape: one link table with purpose, hash, expiry, used, voided, issuer; the activation marker on `accounts` or derived from the link table. `ARC`.
- Whether `accounts.must_change_password` stays true for an account that waits for activation (it cannot log in anyway) or a separate marker is clearer. `ARC`.
- Bulk selection UI on the employee list: paged or infinite (the user decides each list mode, `AGENTS.md` → Open decisions). `SA` in `ui.md`.
- (Closed by design batch 1 Q1: no XLSX writer, no dependency; the browser builds a CSV. The plan adds `apps/web/src/lib/csv-file.ts` with unit tests.)

## DESIGN review r1 dispositions

Review of commit `1aba85da` by codex, round 1: REVISE in four slices (12 high, 38 medium, 7 low; raw replies in `/tmp/design-aa/aa-s0*.out`). ID = `aa-s<slice>-F<n>`. Every finding is accepted: none was disproved by the code or a recorded user decision.
Root causes were fixed once and the other rows point to the fix. Choices made without the user are ASSUMPTIONS A11 to A13 above (labelled Guessing where the number is a guess).

| ID | Disposition |
|---|---|
| aa-s0-F1, aa-s3-F4 | Fixed. Redeem uses `ADMIN_RESET` through `accountadmin.ResetSessions` (`accountadmin.go:79`; CHECK at `00034_auth_sessions.sql:30`). No migration. AA-BR7, AA-AC13, auth flow.md, data.md → Migration, user flow.md. A12 |
| aa-s0-F2, aa-s1-F3 | Fixed. `/me/password` voids the live ACTIVATE link in its transaction (`PASSWORD_SET`); the redeem `UPDATE` joins `accounts` and requires the purpose to match the flag. data.md → Data rules, flow.md → Redeem, AA-BR7, AA-AC29, AA-AC30, AA-AB19 |
| aa-s0-F3, aa-s1-F10, aa-s2-F3 | Fixed. AA-BR16 now says the period starts when the flagged account is ACTIVE (create or start job). employee data.md, flow.md, EA-AC5 |
| aa-s0-F4, aa-s1-F2 | Fixed. Decision time is `clock_timestamp()` after the lock (`now()` is the transaction start). data.md → Clock, flow.md, AA-AC34 |
| aa-s0-F5 | Fixed. `replace: boolean` becomes `replace_link_id`; mismatch gives 409 `LINK_CHANGED`. api.md, flow.md, ui.md, D-3, AA-AC36 |
| aa-s0-F6, aa-s3-F5 | Fixed. UA-BR2 and UA-AC2 rewritten (old route 404). New UA-AC5. user README.md |
| aa-s0-F7, aa-s3-F8 | Fixed. The user detail carries `link_expires_at`, `link_id`, `link_purpose`; the state line is on the user detail. user api.md, ui.md, UA-AC6 |
| aa-s0-F8, aa-s1-F5, aa-s2-F6 | Fixed. New skip reason `OWN_ACCOUNT`; priority order of reasons. api.md, flow.md → Bulk run, AA-BR10, AA-BR14, AA-AC20, ui.md |
| aa-s0-F9 | Fixed. The key is not needed to publish but is needed to download an old file; it stays until A9 step 2. AA-BR16, employee data.md |
| aa-s0-F10 | Fixed. AA-AC16 gains the issue, suspend, redeem order (uniform 404, password and `used_at` unchanged) |
| aa-s0-F11 | Fixed. AA-AC17 checks one notification at issue and one more at redeem, none on retry |
| aa-s0-F12 | Fixed. The job only deletes; expiry is read from `expires_at`. Actors table, data.md → Live link |
| aa-s0-F13 | Fixed. Problem, Outcome, and Success signal name the User-menu exception |
| aa-s0-F14 | Fixed. AA-BR2 says CSV |
| aa-s0-F15 | Fixed. AA-AB18 says ACTIVATE |
| aa-s1-F1, aa-s3-F1 | Fixed. Scope, account relation, employee eligibility, own-account, and target protection are read again after both locks in the single, bulk (per item), and User-menu routes; AA-BR10, flow.md → Issue, user flow.md, AA-AC35, AA-AB20, UA-BR5, UA-AC8 |
| aa-s1-F4 | Fixed. The unlocked pre-read carries the account status; a SUSPENDED account gets 404 before the policy runs. flow.md, AA-AC33 |
| aa-s1-F6, aa-s2-F10 | Fixed. New skip reason `RESIGN_DATE_SET` before `EMPLOYEE_INACTIVE`; the 409 code for the single route; ui.md wording |
| aa-s1-F7 | Fixed. Actor limit 60 per 900 s, Redis, fail closed 503; a 429 or 503 makes no link. data.md, api.md, AA-BR6, AA-AC37, A13 |
| aa-s1-F8 | Fixed. 503 added to the redeem contract and to the public page states; link stays usable. api.md, ui.md, AA-AC31 |
| aa-s1-F9 | Fixed. Audit columns per event (actor, target account id, employee number, purpose, link id, `expires_at`, `void_reason`). api.md → Activity log |
| aa-s1-F11 | Fixed. History index `(account_id, created_at DESC)` is required; the filter predicate goes before `LIMIT`. data.md |
| aa-s1-F12 | Fixed. The contract change is the job behind `/approve`, not a new route. api.md, employee api.md |
| aa-s1-F13 | Fixed. The issue voids an expired unused row before the insert even without a replace id. data.md, flow.md, AA-AC36 |
| aa-s2-F1 | Fixed. The result atom clears on every unmount of the route and on a session change. ui.md, AA-BR15 |
| aa-s2-F2 | Fixed. One result starts one download; the button disables. ui.md, AA-BR15 |
| aa-s2-F4, aa-s3-F14 | Fixed. `selection` also returns `eligible`; the dialog shows it and disables at 0; the "Aksi" menu is disabled with 0 selected. api.md, ui.md, AA-AC38 |
| aa-s2-F5 | Fixed. The list uses the flat `account_state` field. ui.md, api.md |
| aa-s2-F7 | Fixed. Unknown outcome of a bulk call gets its own warning without "coba lagi". ui.md → States, flow.md |
| aa-s2-F8 | Fixed. The public page has an unknown-outcome state with "Coba Masuk". ui.md, AA-AC32 |
| aa-s2-F9, aa-s3-F12, aa-s3-F13 | Fixed. Permission matrices split `employee:read`/`employee:import` and `user:read`/`user:create`/`user:update`. ui.md (auth, employee, user) |
| aa-s2-F11 | Fixed. Employee README lists old accounts with a random import password; EA-AC6 |
| aa-s2-F12 | Fixed. `credentials_available` keeps the expiry condition. employee data.md |
| aa-s2-F13 | Fixed. One outcome for a 404: hide the form, show the Alert and "Ke Halaman Masuk". ui.md |
| aa-s2-F14 | Fixed. Status strings no longer name the purpose; AA-AC28 uses them. ui.md |
| aa-s3-F2 | Fixed. The job query uses `LEFT JOIN employees` (`employee/queries.sql:262` has `JOIN` today); UA-AC7; A11. Recipients of the notice are a guess (A11) |
| aa-s3-F3 | Fixed. The job does not void a link; the redeem refuses while SUSPENDED; only a manager suspend or a resign voids (`ACCOUNT_ENDED`). employee flow.md, auth flow.md |
| aa-s3-F6 | Fixed. One logical audit line per action, tagged with every company of the target. user flow.md |
| aa-s3-F7 | Fixed. The redeem writes the hash through a platform function; the `user` query is deleted with its last caller. auth api.md, user data.md |
| aa-s3-F9 | Fixed. Both link row actions follow the target rules; "Batalkan Tautan" needs a live link. user ui.md, UA-BR5 |
| aa-s3-F10 | Fixed. The summary uses `activation_pending_count` of the batch detail. employee ui.md, api.md |
| aa-s3-F11 | Fixed. The approve dialog text is replaced; the old advice about the reset route is changed. employee ui.md |
| aa-s3-F15 | Fixed. UA-AC4 names the scopes and compares bodies; screen `-`. user README.md |

Open for round 2: the A11 notice recipients, the numbers of A13, and the `user` status route clearing the deadline mark (UA-BR1; the plan verifies it). The rows aa-s2-F4 and aa-s3-F10 are changed by round 2 (below): `selection` no longer returns `eligible` (the `preview` route does) and `activation_pending_count` is gone.

### DESIGN review r2 dispositions

Review of `1aba85da..c0960fee`, round 2: REVISE (2 high, 18 medium, 2 low; raw replies `/tmp/design-aa/r2/aa2-s0*.out`). ID = `aa2-s<slice>-F<n>`. All accepted; none rejected. No user decision was needed.

| ID | Disposition |
|---|---|
| aa2-s0-F1 | Fixed. The job branches on a null `employee_id`: no employee lock, direct `LockSessions`, then the same conditional update, revoke, activity (account id, no email), and notice. auth flow.md → Cross-module calls (Password deadline), A11, UA-AC7 runs through the job code |
| aa2-s0-F2 | Fixed. The redeem audit uses `LogAsTx` or `LogAsTxCompanies` inside the transaction, never `LogFor` (`activity.go:194`, `:168`, `:210`). Rollback test AA-AC39. flow.md, api.md |
| aa2-s0-F3, aa2-s1-F1, aa2-s2-F1 | Fixed. The id sent is the id shown in a confirm that the HR clicked; the "Buat Tautan Baru" button only loads the state and opens the confirm. The `/user` row loads the detail first. ui.md (auth, user), flow.md → Replace check, AA-AC36 |
| aa2-s0-F4 | Fixed. AA-AC30 uses two different new passwords: a losing `/me/password` answers 401 (old-password check after the lock, `profile.go:182`), a losing redeem answers 404 |
| aa2-s0-F5, aa2-s1-F5 | Fixed. The unlocked pre-read carries the flag and the purpose; a mismatch gives 404 before the policy. flow.md, api.md, AA-AC40 |
| aa2-s0-F6, aa2-s1-F2 | Fixed. One source for every selection: `POST .../account-links/preview` applies the bulk rules to the exact ids (own account, scope, state). `selection` drops `eligible`. api.md, data.md, ui.md, AA-AC38 |
| aa2-s0-F7 | Fixed. The list badge is the four-value enum with no date; the second RESET line is on the detail only. AA-AC28, ui.md, data.md |
| aa2-s0-F8, aa2-s1-F6 | Fixed. The failure table points to data.md → Clock: `clock_timestamp()` after the lock for every decision under the lock |
| aa2-s1-F3, aa2-s1-F4 | Fixed. The batch summary uses the existing `created_count`, a fixed fact: the batch has no permanent employee relation, and it reveals no live state outside the reader's scope. employee ui.md, api.md, EA-AC4 |
| aa2-s1-F7 | Fixed. A9 says step 1 stops new files only; the key stays until step 2 |
| aa2-s1-F8 | Fixed. The "no sessions for ACTIVATE" claim is removed; AA-AC40 revokes sessions of an old account with the import password |
| aa2-s2-F2 | Fixed. DELETE carries `link_id`; another live link gives 409 `LINK_CHANGED`. api.md (auth, user), ui.md, AA-AC39 |
| aa2-s2-F3 | Fixed. One event is one row per company of the target with the same link id; counts for readers A, B, and A+B are 1, 1, and 2. user flow.md, AA-BR11, AA-AC17 |
| aa2-s2-F4 | Fixed. UA-AC8 holds the account lock in a second transaction, revokes the scope during the wait, then releases; POST and DELETE must answer 404. user flow.md, README.md |
| aa2-s2-F5 | Fixed. Recipients follow user BR1 visibility: a target with `company:access:all` or an empty list reaches all-scope holders only. A11, user flow.md → Deadline notice, UA-AC7 |
| aa2-s2-F6 | Fixed. The act-as cell needs `user:read` and the scope of the acted-as account. user ui.md |

### DESIGN review r3 dispositions

Review of `c0960fee..d1b92eb0`, round 3: REVISE (4 medium; raw reply `/tmp/design-aa/r3/aa3-s00.out`). ID = `aa3-s0-F<n>`. All accepted. No user decision needed.

| ID | Disposition |
|---|---|
| aa3-s0-F1 | Fixed. The redeem audit takes its companies from the target account (`account_companies`), for accounts with and without an employee, and uses `LogAsTxCompanies`. AA-AC17 gains the no-employee A+B case. flow.md → Activity actor and transaction |
| aa3-s0-F2 | Fixed. DELETE gives 409 `LINK_NOT_LIVE` when no live link exists (an expired one included) and `LINK_CHANGED` when the live id differs, on the employee and the user route. flow.md → Void check, api.md (auth, user), AA-AC39 |
| aa3-s0-F3 | Fixed. The selection of ids survives a page change, is capped at 200 (a 201st tick is refused), and clears on a filter or sort change and on leaving the list. ui.md, AA-AC38 (5 ids from two pages) |
| aa3-s0-F4 | Fixed (wording split again in r4). AA-AC39 records the audit and notification counts after the issue and asserts they stay equal after the failed redeem, the sessions stay live, the old password works, and the link redeems after the fault is removed |

### DESIGN review r4 dispositions

Round 4: APPROVED with one low finding. ID = `aa4-s0-F<n>`.

| ID | Disposition |
|---|---|
| aa4-s0-F1 | Fixed. AA-AC39 first Given is split into short sentences. The count after the issue and the redeem of the same link after the fault clears stay |

## LF Login form (bugfix, issues #122 and #133, 2026-12-25)

Frontend only. The API, the contract, and the login rules of the employee module (BR42, BR43, BR57, BR58) do not change.

### LF Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| LF-BR1 | The sign-in form refuses white space **inside** the identifier (space, tab, no-break space). The field shows the message "Email, nomor karyawan, atau username tidak boleh berisi spasi". The form sends no request. White space at the edges is trimmed first and stays valid (employee BR57). No valid identifier holds white space: the email format, the employee number (BR42), and the username (BR58). The check is on the format only and does not show whether an account exists (BR43). The form does not remove the space for the user. | Issue #122; employee BR42, BR43, BR57, BR58 | `RequestLoginSchema` (`packages/shared/src/auth/auth.schema.ts`) | implemented |
| LF-BR2 | Before the page script runs, the sign-in form must not put a typed value in the URL. The form has `method="post"`, and its submit button is disabled in the server HTML until the page is ready (this also blocks the Enter key). After hydration the button is enabled, and the form sends through the existing mutation. | Issue #133 | `login-form.tsx`, `Form` (`method` prop) | implemented |

### LF Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| LF-AC1 | LF-BR1 | Given the identifier `staff. name@example.com` (or a tab or a no-break space inside), when the user submits, then the field shows the LF-BR1 message and no request leaves the browser. | `/login` | `packages/shared/src/auth/auth.schema.test.ts`, `apps/web/src/test/auth/login-identifier.test.tsx` |
| LF-AC2 | LF-BR1 | Given an identifier with white space only at the edges, then it is trimmed and sent. Given an email, an employee number, or a username without a space, then it passes. | `/login` | `packages/shared/src/auth/auth.schema.test.ts`, `apps/web/src/test/auth/login-identifier.test.tsx` |
| LF-AC3 | LF-BR2 | Given the server HTML of `/login` (before hydration), then the form has `method="post"` and the submit button is disabled. | `/login` | `apps/web/src/test/auth/login-prehydration.test.tsx` |
| LF-AC4 | LF-BR2 | Given the page is ready, then the submit button is enabled and a valid submit sends the request. | `/login` | `apps/web/src/test/auth/login-prehydration.test.tsx`, `apps/web/src/test/auth/login-identifier.test.tsx` |

User action (not code, issue #133): check the server access logs for old `/login?...` entries that hold a typed value, and change each password that a log shows.

# Change 2026-12-26: session persistence retro defects (refresh core)

Status: implemented (2026-12-26; be track merged after CODE review r3 APPROVED; QA open). Branch `bugfix/session-persistence-retro-defects`, tier Full (escalated bugfix: API in three modules and a
contract change). Plan: [2026-12-26-session-persistence-retro-defects](../../plans/2026-12-26-session-persistence-retro-defects.md).
Row IDs carry the prefix `SR-`. This change completes rules of the session persistence change above (SP-BR5, SP-BR6, SP-BR17,
SP-BR20, D14); it adds no new feature.

## SR Problem and impact

- Problem: the retroactive CODE review of session persistence (PR #104) left defects that the review-fixes branch deferred
  ([`2026-12-24-session-persistence-review-fixes`](../../plans/2026-12-24-session-persistence-review-fixes.md) → Follow-up rows).
  The QA run of 2026-12-26 found them still open at `staging` `f88b809e`.
- Who has it: every account with a session. H3 lets an old token survive a revocation; M7 can lose the security notice of a
  token theft; M34 shows no reason after a long absence; M24 shows "Kata sandi salah" for a correct password after a role change.
- Outcome: the five rules below hold, each with a test. The session persistence QA report can then pass.
- Success signal: the SR-AC rows pass as tests; the session persistence QA report has no open high or medium finding of this scope.
- Non-goals: the cleanup audit (M2, M4: branch B), the web items (M19, M22, M31, M35, the act-as toast, the BFF part of M24:
  branch C), M17 (no defect, user answer Q4), M13 (user decision Q2 of 2026-12-24), F8.
- Modules: `auth` (refresh, revocation), `me` (step-up, password change), `settings` (approval password), the shared SQL of
  `platform/devicesession` and `rbac`, the OpenAPI spec.

## SR Codebase findings

Checked at `staging` `f88b809e` (QA run 2026-12-26; draft `.design-board/qa/session-persistence/discovery-draft.md`, gitignored).

- H3: `apps/api/internal/platform/devicesession/queries.sql:36` issues `iat = GREATEST(clock_timestamp(), sessions_revoked_at + 1 ms)`.
  The stamps at `devicesession/queries.sql:83` and `apps/api/internal/modules/rbac/queries.sql:394` set
  `GREATEST(sessions_revoked_at, clock_timestamp())`. A stamp in the same millisecond as an `iat` of stamp + 1 ms stays below that
  `iat`, so the check `apps/api/internal/platform/db/queries.sql:13` (`issued_at <= sessions_revoked_at`) keeps the token. The
  column is `TIMESTAMPTZ(3)`.
- M6: `apps/api/internal/modules/auth/service.go:316` takes `now := s.now()` (API host clock); `:385` compares the grace window
  with it, and `:438` writes `revoked_at` from it. SP-BR6(a) and `flow.md:203-204` name the Postgres clock.
- M7: `service.go:303` calls `afterEnd` after the commit; `:491` says "best effort". `notify` `InsertAndPush`
  (`apps/api/internal/platform/notify/push.go:102`) and `activity` `LogAsTx` (`apps/api/internal/platform/activity/activity.go:194`)
  already take the caller's transaction.
- M34: refresh 401s without a session code at `service.go:274`, `:280`, `:284`, `:320`. The contract promises a code
  (`packages/contract/openapi/components/responses.yaml:5-8`, `paths/auth.yaml:117`). The web maps `SESSION_ENDED` to the notice
  `expired` (`apps/web/src/lib/session-notice.ts:14`), whose text is "Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk
  melanjutkan." (`apps/web/src/features/auth/login-notice.ts:42-45`).
- M24: wrong-password answers with the default code `UNAUTHORIZED`: `apps/api/internal/modules/me/sessions.go:221`,
  `me/profile.go:209`, `apps/api/internal/modules/settings/service_change_decide.go:341`. A stale access token gets the same code.

### Practice (sourced)

- Practice: invalidate sessions after a privilege change (OWASP Session Management Cheat Sheet,
  <https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html>); repo decision D14 (above).
- Practice: one clock for ordering decisions across instances; PostgreSQL `clock_timestamp()` is the current time inside a
  transaction (<https://www.postgresql.org/docs/current/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT>).
- Practice: commit a follow-up write with its data (transactional outbox,
  <https://microservices.io/patterns/data/transactional-outbox.html>; ADR 0034: `InsertTx`; rule J02).
- Practice: a distinct error code for a bad token versus other refusals (RFC 6750 §3.1, <https://www.rfc-editor.org/rfc/rfc6750#section-3.1>).
- Practice: the spec is the single wire contract, so its text matches the behavior (ADR 0032).

### Weak points of the request

- SR-BR2, SR-BR3, and SR-BR4 change the refresh path of `auth/service.go`; SR-BR1 changes the two stamp writers in SQL
  (`platform/devicesession`, `rbac`); SR-BR5 changes three password checks (`me/sessions.go`, `me/profile.go`,
  `settings/service_change_decide.go`). The user split the retro scope in three branches (Q1) so this branch stays
  reviewable. The highest risk is SR-BR2 (clock source) in the refresh path.
- SR-BR5 helps the user only when the BFF uses the new code (branch C). Until then the API sends it and the BFF keeps today's
  behavior (`keepSessionOn401`). No regression: the status stays 401.

## SR Business rules

Times are compared and stored at millisecond precision (`TIMESTAMPTZ(3)` and `TIMESTAMP(3)` round to the millisecond).

| ID | Rule | Source | Layer | Status |
|---|---|---|---|---|
| SR-BR1 | Each of the two stamp writers (`platform/devicesession` and `rbac`) sets the account revocation stamp to at least the previous stamp + 1 ms and at least the Postgres clock (both at stored precision). So, while the Postgres clock does not step backwards (A3), a token issued before the stamp has `iat <= stamp`, and a token issued after it has `iat > stamp`. The writers are the password change, the admin password reset, suspend, delete, and deactivate, and the role change and assignment. A remote end and a reuse end revoke one family and write no stamp. | H3; D13; D14 | API, SQL | implemented |
| SR-BR2 | After the account lock, a refresh reads the Postgres clock once, rounded to the millisecond: the decision time. Every refresh compare and write uses it: the grace window, the rotation `revoked_at`, the idle end, the absolute end, `last_seen_at`, the new refresh row `created_at` and expiry, and the `iat` of the new or reissued access token (`max(decision time, stamp + 1 ms)`). A login keeps its own clock read. | M6; SP-BR6(a); D14; user Q2 | API, SQL | implemented |
| SR-BR3 | A session end that a refresh makes (`REUSE`, `IDLE`, `ABSOLUTE`, `ACCOUNT_INACTIVE`, or another reason found at the refresh), its activity entry, and (for `REUSE`) its in-app notification row commit in one transaction. The push job of that notification goes in with the same transaction when push is on for the type. None of them exists without the others. Other session ends (logout, remote end, password change, admin events) keep the S02 handler pattern. | M7; SP-BR5; SP-BR20; J02; user Q7, Q9 | API | implemented |
| SR-BR4 | A refresh 401 names the reason when the API can tell it. A readable token whose refresh row or session no longer exists answers `SESSION_ENDED`. An ended session answers its stored reason (unchanged). These answer 401 with no session code: no token in the body and no token in the cookie, a token that does not decrypt, a row whose account or family differs from the token claims (that row and its session stay as they are), and a missing or inactive account. A refused BFF credential answers 401 before any token check. The contract text lists these cases. | M34; SP-BR17; ADR 0032; user Q5 | API, contract | implemented |
| SR-BR5 | A wrong password on `POST /api/app/me/reauth`, `PATCH /api/app/me/password`, and the settings approval answers 401 `PASSWORD_INCORRECT`. A stale access token on these routes keeps 401 `UNAUTHORIZED`. A session that ended during the reauth keeps 401 `SESSION_ENDED`. | M24; SP-BR12; user Q6, Q8 | API, contract | implemented |

## SR Acceptance criteria

| ID | BR | Example | Test |
|---|---|---|---|
| SR-AC1 | SR-BR1 | Given a stamp R set 1 minute ahead of the Postgres clock and an access token with `iat` = R + 1 ms (issued after R), when the `devicesession` stamp writer runs, and in a second case the `rbac` writer, then each stores R + 1 ms (the clock is still below R), and the token answers 401 (`iat` = stamp). Today each stores R and the token answers 200. | service test |
| SR-AC2 | SR-BR1 | Negative: given the stamp S = R + 1 ms of SR-AC1, when a login runs while the Postgres clock is still below R, then its `iat` = S + 1 ms, and the new token answers 200 (`iat` > stamp). | service test |
| SR-AC3 | SR-BR2 | Given an API host clock 2 s behind Postgres and T1 rotated by attempt X at decision time 12:00:00.000, when T1 is presented with X at 12:00:59.500, then the answer is 200 with the same replacement (59.5 s ≤ 60 s). Today the stored `revoked_at` is 11:59:58.000, and a correct-clock host answers 401 `SESSION_REUSE` (61.5 s). | service test |
| SR-AC4 | SR-BR2 | Negative: the same rotation, presented at 12:01:00.001, answers 401 `SESSION_REUSE` (60.001 s > 60 s), whatever the host clock. | service test |
| SR-AC4a | SR-BR2 | Boundary at stored precision. Given T1 rotated to T2 by attempt X at clock 12:00:00.0004, the decision time and the stored `revoked_at` are 12:00:00.000. T2 is live and not rotated. When T1 is presented with X at clock 12:01:00.0004, the decision time is 12:01:00.000. Then the gap is 60.000 s, and the answer is 200. At clock 12:01:00.0006 the decision time is 12:01:00.001, and the answer is 401 `SESSION_REUSE`. | service test |
| SR-AC5 | SR-BR2 | Given `auth.session_idle_days` = 7, a session with `last_seen_at` and a live refresh row created at day 10 12:00 (refresh expiry day 17 12:00, absolute end day 90), all written from the Postgres clock, and an API host clock 25 hours ahead for this refresh only, when the refresh runs at Postgres day 16 12:00, then the answer is 200 (6 days < 7). Today the host sees day 17 13:00 and answers 401 `SESSION_IDLE_EXPIRED`. | service test |
| SR-AC6 | SR-BR3 | Given a refresh with a token rotated more than 60 s ago, when the transaction commits, then the session has `end_reason REUSE`, and exactly 1 activity entry and 1 notification row exist in the same commit. No write runs after the commit. | service test |
| SR-AC7 | SR-BR3 | Negative: given the same refresh and a failing notification insert, then the transaction rolls back, the answer is 500, the session and its family stay live, and 0 activity entries and 0 notification rows exist. The next presentation ends it with 1 entry and 1 notification. | service test |
| SR-AC7a | SR-BR3 | Given a refresh that ends the session with `IDLE`, `ABSOLUTE`, or `ACCOUNT_INACTIVE`, when the activity insert fails, then the transaction rolls back, the answer is 500, and the session and its family stay as before. When it succeeds, exactly 1 activity entry names the reason. | service test |
| SR-AC8 | SR-BR4 | Given a session whose refresh and session rows the cleanup deleted, when its readable refresh token is presented, then the API answers 401 `SESSION_ENDED`. QA black box: a BFF session record that still holds that token (rows deleted in a database copy) leads to the sign-in page with the `expired` notice. | service test; QA black box |
| SR-AC9 | SR-BR4 | Negative: given no token in the body and none in the cookie, or a token that does not decrypt, or a readable token whose row belongs to another family, then the API answers 401 with no session code, and the row of the other family stays live. The BFF maps no code to no notice (existing BFF test). | service test; route test |
| SR-AC10 | SR-BR5 | Given a fresh access token, when a wrong password is sent to the reauth, the password change, or the settings approval, then each answers 401 `PASSWORD_INCORRECT`, and the session stays live. | route test |
| SR-AC11 | SR-BR5 | Negative: given an access token issued before the account stamp, when the correct password is sent to the reauth, then the answer is 401 `UNAUTHORIZED`, not `PASSWORD_INCORRECT`. | route test |

## SR Abuse cases

| ID | Abuse | Actor and method | Expected | Rule | Example |
|---|---|---|---|---|---|
| SR-AB1 | Token survives a revocation | A token issued in the millisecond of a stamp is replayed after a role change or a password change | 401 | SR-BR1 | SR-AC1 |
| SR-AB2 | Clock skew as a replay window | A host with a slow clock widens the grace window for a stolen token | The window is 60 s of the Postgres clock | SR-BR2 | SR-AC3, SR-AC4 |
| SR-AB3 | Silent theft | A crash after the reuse end drops the security notice | The end and the notice commit together | SR-BR3 | SR-AC6 |
| SR-AB4 | Password oracle | The new code tells a wrong password from a right one | No new information: the message already says "Kata sandi salah"; the step-up limit (SP-BR19) stays | SR-BR5 | SR-AC10 |

## SR Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | SR Problem and impact |
| C2 | Actors, permissions, scope | Clear | No permission change; every account; SP actors above |
| C3 | Scope and non-goals | Clear | User Q1, Q4 |
| C4 | Rules and examples | Clear | SR-BR1–SR-BR5, SR-AC1–SR-AC11 with SR-AC4a and SR-AC7a |
| C5 | Data, lifecycle, delete strategy | N/A | No table change; M17 dropped (Q4) |
| C6 | States and transitions | Clear | SP session states unchanged; SR-BR3 binds the end transition |
| C7 | UX flow and list mode | N/A | No screen change in this branch (branch C) |
| C8 | Edge, failure, and abuse cases | Clear | SR-AC7, SR-AC9, SR-AC11, SR Abuse cases |
| C9 | Integrations and background work | Clear | No new River job (SR-BR3 writes in the transaction) |
| C10 | Non-functional, privacy, compliance | Clear | SP-BR20 log rules unchanged; no secret in the new code |
| C11 | Impact on modules and the contract | Clear | `auth`, `me`, `settings`, `platform/devicesession`, `rbac`, OpenAPI (SR-BR4, SR-BR5) |
| C12 | Terminology | Clear | Terms of the SP section; no new product term |
| C13 | Completion signal | Clear | SR-AC rows as tests; QA black box SR-AC8 |

## SR Clarifications

### Session 2026-12-26

- Q1 → split the retro scope: A (this branch) refresh core and contract; B cleanup audit (M2, M4); C web, after the contract of A merges.
- Q2 → the Postgres clock for every refresh decision (SR-BR2).
- Q3 → the cleanup writes one activity entry per ended session (branch B).
- Q4 → M17 is out of scope (no defect found).
- Q5 → a token whose session is gone answers `SESSION_ENDED`; the sign-in page shows the `expired` notice (SR-BR4).
- Q6 → a wrong password answers 401 with its own code (SR-BR5).

### Design session 2026-12-26 (feature-design, ARC, solo)

- Q7 → SR-BR3 covers only the ends that a refresh makes; other ends keep the S02 handler pattern. The user chose the narrower rule
  explicitly ("Aturan diubah lewat jalur discovery"): this answer re-confirms Ready for the changed row.
- Q8 → the wrong-password code is `PASSWORD_INCORRECT` (SR-BR5).
- Q9 → SR-BR3 writes the activity entry (`LogAsTx`) and the in-app notification row (`InsertAndPush`) in the refresh
  transaction; `InsertAndPush` adds the push job with `InsertManyTx` in the same transaction when push is on for the type. No new
  River job kind.
- Q10 → a backward step of the Postgres clock stays out of scope: ASSUMPTION A3 and a release checklist line; no migration.

### ASSUMPTION rows (the Ready stop shows them)

- A1: the `expired` notice keeps its current text "Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk melanjutkan."
  (`login-notice.ts:42-45`). A new text is a web change for branch C.
- A2: under SR-BR3, a failing notification insert rolls back the reuse end (SR-AC7); the session stays live until the next
  presentation of the old token ends it.
- A3: the Postgres clock does not step backwards (NTP slews it; a step back or a VM restore to an earlier time is an
  operations incident). D14 already relies on it; SR-BR1 holds under it (user answer Q10). The plan adds the line to the
  release checklist (`docs/testing/session-persistence-release.md`).

## SR SOP decisions

| Choice | Rule |
|---|---|
| One Postgres clock read after the account lock for every refresh decision | D14 (SR-BR2) |
| The revocation stamp moves at least 1 ms; no schema change | D13, D14 (SR-BR1) |
| The refresh end follow-ups commit in the refresh transaction; no new job kind | J02, ADR 0034 `InsertTx` (SR-BR3) |
| Other session ends keep the activity in the handler after the commit | S02 (SR-BR3, user Q7) |
| New 401 codes are additive; status codes stay | H06, ADR 0032 (SR-BR4, SR-BR5) |

## SR Ready

Ready: 2026-12-26, user (Ready stop; A1 and A2 shown and accepted). No screen in this branch: SA hand-off now.
SA hand-off (solo, SA = ARC = Mikael): self-review against `feature-discovery/references/coverage.md` §4 passed. Open items for
ARC at the hand-off (all decided in design): the code name (Q8), the clock seam (`flow.md` → Change 2026-12-26), and the
contract text of SR-BR4 (`api.md` → Session persistence retro defects).
