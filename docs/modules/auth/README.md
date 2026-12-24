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
| SP-BR18 | **Deployment requirement (ARC decision O1).** The Redis that holds the BFF session runs with AOF `appendonly yes`, `appendfsync everysec`, and `maxmemory-policy noeviction`. A release checklist item verifies both with `CONFIG GET`. Worst-case loss: the last second of writes, which the grace rule of SP-BR6 absorbs. | L3; ARC decision O1 | Ops, documented in [`docs/testing/session-persistence-release.md`](../../testing/session-persistence-release.md) and [ADR 0039](../../architecture/0039-device-sessions.md) | implemented (docs and the startup warning; the production check is a release item) |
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
