# Auth — login, token refresh, logout

Status: implemented (login, refresh, logout, refresh token retention)
([2026-11-16-refresh-token-retention](../../plans/2026-11-16-refresh-token-retention.md), branch `feature/refresh-token-retention`)
Owner modules: backend `apps/api/src/modules/auth/` (cleanup job: `apps/api/src/modules/auth/cleanup/`); contract `packages/shared/src/auth/`
Base path: `/api/auth`
Legacy docs: `apps/api/docs/auth/`, `apps/api/docs/AUTH.md` (behavior before this folder)
Design: [data.md](data.md), [flow.md](flow.md) (no `api.md`, no `ui.md`: the change adds no endpoint and no screen)
Plans: [2026-11-16-refresh-token-retention](../../plans/2026-11-16-refresh-token-retention.md)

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
- Recommendation: one repeatable BullMQ job in the auth module that deletes rows with
  `expires_at` older than `REFRESH_TOKEN_RETENTION_DAYS`, in batches, under a Redis lock.
  Copy the SSO session cleanup. ADR 0003 (Redis + BullMQ) covers it; no new ADR.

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
| J01–J03 | Repeatable BullMQ job in the worker process, with a Redis `SET NX` lock released in `finally`; a retry deletes nothing twice | ADR 0003; the SSO session cleanup pattern |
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
