# Plan: session persistence review fixes

Date: 2026-12-24 · Branch: `bugfix/session-persistence-review-fixes` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [auth](../modules/auth/README.md), [me](../modules/me/README.md)

## Brief

- Goal: A retroactive CODE review of Session persistence (PR #104) reported 140 findings. Fix the ones that are real defects.
- Expected result: Each confirmed defect has a failing test first and a fix at its root cause. Other items have a recorded disposition.
- Non-goals: Migrations, `packages/contract`, `cmd/`, River jobs, and weak-test hardening that has no code change (see Follow-up rows).

## Design

Input: `/tmp/retro/findings-session-persistence.md`. IDs below drop the `sp-` prefix (`s5-F1` = `sp-s5-F1`).
Dedupe: 140 raw findings (8 high, 82 medium, 50 low) → 6 high items, 65 medium items (35 code rows and 30 test gaps),
and 50 low items. Every high and medium code item was read against the code of this branch (`origin/staging` 6c0943cb), the
module docs BR/AC rows, and the tests.
Result for the 41 high and medium code items: 19 CONFIRMED and fixed in T1–T8, 13 CONFIRMED and deferred (follow-up rows),
7 REJECTED, 2 NEEDS-USER rows (Q1, Q2). The 30 medium test gaps are CONFIRMED weak tests: one follow-up row (F7).
Ownership assumption: `apps/web/src/features/auth/`, `features/me/sessions/`, and `apps/web/src/lib/session*.ts` belong to this
track (no other track claims them). Plan stop question Q3 confirms it.

Root causes of the fixed items:

| Task | Root cause | Evidence |
|---|---|---|
| T1 | `endSession` and `endOtherSessions` take the account lock but never re-read the caller session or the step-up time | `apps/api/internal/modules/me/sessions.go:124-178` |
| T2 | The idle check reads only the row expiry, which a lowered limit does not change (SP-BR3: applies at the next refresh); `graceApplies` turns every read error into reuse | `auth/service.go:342`, `:361-368` |
| T3 | Cleanup passes the token retention (env, default 30) to the session delete; the session delete has no batch limit | `auth/cleanup.go:39,71`, `auth/queries.sql:128-131` |
| T4 | The refresh lock lives 10 s but two 5 s attempts can run 10 s plus Redis time; release is an unconditional `DEL`; the wait deadline is checked only after a failed `SET NX` | `lib/session.server.ts:13,279-294` |
| T5 | `rotate` copies the session data of the request start to a new ID; both IDs then refresh the same token with different `attemptId`; `write` after `destroy` recreates the key; the cookie `Max-Age` after rotate uses the idle expiry | `lib/session.server.ts:178,255-260`, `lib/session-call.server.ts:92,266` |
| T6 | A password change deletes the old key at once, so a parallel request with the old ID answers 401 and clears the new cookie; act-as start never refreshes on 401; the reason read is outside the error conversion | `lib/session-call.server.ts:99,131,258-264,324` |
| T7 | `signIn` calls the API before it knows Redis works; a stale `/me` 401 still returns a redirect; no-reason code `UNAUTHORIZED` has no notice; `needsStepUp` is true at the boundary | `features/auth/auth-session.server.ts:48`, `auth.shell.ts:97-100`, `lib/session.server.ts:333`, `features/me/sessions/sessions.format.ts` |
| T8 | `accessTokenExpiresIn` counts from `IssuedAt` (Postgres clock) not from `Now`; JSON `null` decodes to 0 | `platform/devicesession/devicesession.go:140`, `platform/authsettings/limits.go:64` |

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 [high] s7-F1, s7-F2, s7-F4 | be | BE | service + sql | `apps/api/internal/modules/me/sessions.go`, `me/queries.sql`, `me/store/` (sqlc), `me/sessions_test.go`, `me/password_test.go` | `backend-endpoint`, `backend-database`, `backend-testing`, `backend-auth` | Tests first (CI only, need Postgres): `TestEndOthersAfterPasswordChangeKeepsNewSession` (A holds the lock-wait, password change commits first, stale end-others must end 0 sessions and answer 401), `TestEndSessionRechecksCallerUnderLock`, `TestEndSessionRechecksStepUpUnderLock`, `TestReauthRejectsSessionWithNoLiveRefreshRow`. Fix: in both transactions, after `LockAccountSessions`, read the caller session (live, refresh row live) and `reauth_at` inside the window; else 401 `SESSION_ENDED` or 403 `REAUTH_REQUIRED`. Add the live-refresh predicate to `SetSessionReauth`. Log the `n == 0` step-up branch. `go vet ./internal/modules/me/`, `go build ./...` | – |
| T2 [high] s5-F1, s5-F4 | be | BE | service | `apps/api/internal/modules/auth/service.go`, `auth/devicesession_test.go` | `backend-endpoint`, `backend-database`, `backend-testing` | Tests first (CI only): `TestRefreshEndsIdleSessionAfterIdleLimitLowered` (idle 7→1, last seen 2 days ago, row expiry day 5: answer 401 `SESSION_IDLE_EXPIRED`, `end_reason IDLE`), `TestRefreshGraceReadErrorRollsBack` (a T2 read error answers 500 and the session stays live, not `REUSE`). Fix: idle end = earlier of `cur.ExpiresAt` and `sess.LastSeenAt + limits.Idle()`; `graceApplies` returns `(bool, error)` and separates `pgx.ErrNoRows`. `go vet ./internal/modules/auth/` | – |
| T3 [medium] s0-F1, s3-F3, s3-F6 | be | BE | worker + sql | `apps/api/internal/modules/auth/cleanup.go`, `auth/queries.sql`, `auth/store/` (sqlc), `auth/cleanup_test.go` | `backend-database`, `backend-jobs`, `backend-testing` | Tests first (CI only): `TestCleanupKeepsSessionEndedEightDaysAgoWithTokenRetention7` (retention 7: session ended 8 days ago stays, 31 days ago goes), `TestCleanupDeletesEndedSessionsInBatches` (2,500 rows go in three deletes). Fix: constant `SessionRetentionDays = 30` (SP-BR21 invariant); batched delete like `DeleteExpiredRefreshTokens`. `go vet ./internal/modules/auth/` | – |
| T4 [high] s21-F1, s21-F5 | fe | FE | BFF lib | `apps/web/src/lib/session.server.ts`, `apps/web/src/test/lib/session-refresh.server.test.ts`, `session.fixtures.ts` | `frontend-auth`, `frontend-testing` | Tests first (RED, `bun run --cwd apps/web test:logic apps/web/src/test/lib/session-refresh.server.test.ts`): `refresh lock outlives two attempts`, `release deletes only its own lock value` (A expires, B takes it, A releases: B's lock stays), `waiter past its deadline answers 503 SESSION_BUSY and does not take a free lock`. Fix: unique owner value; TTL above 2 × refresh timeout plus Redis margin; compare-and-delete in one Redis call (`eval`); deadline check before `SET NX`. `bun run --cwd apps/web typecheck:heap` | – |
| T5 [high] s19-F4, s21-F2, s21-F3, s19-F5 | fe | FE | BFF lib | `apps/web/src/lib/session.server.ts`, `apps/web/src/lib/session-call.server.ts` (`rotate`), tests of T4 plus `session-call.refresh.server.test.ts` | `frontend-auth`, `frontend-testing` | Tests first (RED): `rotate carries the tokens of the stored session, not of the request start`, `old ID after rotate never refreshes a token the new ID holds` (one refresh, one `attemptId`), `refresh result does not recreate a destroyed key` (`SET ... XX`), `rotate keeps the absolute end for the cookie Max-Age`. Fix: `rotate` takes the data under the refresh lock from the stored record and replaces only `actAs`; the old key becomes a pointer to the new ID for 15 s; refresh writes use `XX`; `SessionData` keeps `sessionExpiresAt` (optional) for the cookie. `typecheck:heap` | T4 |
| T6 [high] s19-F3, s19-F1, s19-F6 | fe | FE | BFF lib | `apps/web/src/lib/session-call.server.ts`, `apps/web/src/lib/session.server.ts`, `apps/web/src/test/lib/session-call.password.server.test.ts`, `session-call.refresh.server.test.ts` | `frontend-auth`, `frontend-testing` | Tests first (RED): `a parallel request with the replaced ID answers 401 and does not clear the new cookie`, `act-as start with a role-stale token refreshes once and retries`, `a failed reason read answers 503 SESSION_UNAVAILABLE and keeps the cookie`. Fix: password change leaves a 15 s `replaced` marker on the old ID; the guard answers 401 without a cookie clear for it; `openActAs` runs through `withRefreshOnce`; the reason read joins the error conversion. `typecheck:heap` | T5 |
| T7 [medium] s16-F1, s16-F2, s20-F1, s28-F1 | fe | FE | BFF + logic | `apps/web/src/features/auth/auth-session.server.ts`, `features/auth/auth.shell.ts`, `apps/web/src/lib/session.server.ts` (`sessionEndedError`, `assertAvailable`), `features/me/sessions/sessions.format.ts`, tests in `apps/web/src/test/auth/`, `test/lib/`, `test/me/sessions/` | `frontend-auth`, `frontend-testing` | Tests first (RED): `signIn with Redis down answers 503 SESSION_UNAVAILABLE and makes no API call` (SP-AC23, right and wrong password), `a stale /me 401 after a newer sign-in returns ready`, `sessionEndedError falls back to SESSION_ENDED (notice expired)`, `needsStepUp is false at valid_until and true after it`. `typecheck:heap` | T4 |
| T8 [medium] s13-F1, s12-F2 | be | BE | platform | `apps/api/internal/platform/devicesession/devicesession.go`, `devicesession_test.go`, `apps/api/internal/platform/authsettings/limits.go`, `authsettings_test.go` | `backend-endpoint`, `backend-testing` | Tests first (RED, pure Go): `TestIssueAccessExpiresInCountsFromNow` (IssuedAt 11:59, Now 12:00, TTL 15 min → 840), `TestReadDaysRejectsNull` (stored `null` returns an error, no clamp). Fix: `seconds(accessEnd.Sub(t.Now))`; decode to `*int` and reject nil. `go test ./internal/platform/devicesession/ ./internal/platform/authsettings/` is a pure test only if it needs no Postgres; else CI only. `go vet`, `go build ./...` | – |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5). Answers: Q1 = 1 (T1 also removes `LIMIT 100` of the session list: s6-F1, s7-F3), Q2 = 1 (settings pair items deferred, clamp stays the safety net), Q3 = 1 (`features/auth/` and `features/me/sessions/` belong to this track)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. The Orca worker of this session runs the plan; no `orchestrator` run
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra high, run by the orchestrator
- Review cap: 5
- Finish: stop before push; the orchestrator pushes and opens the draft PR
- Team mode: solo
- Positions: SA=michael; ARC=michael; BE=michael; FE=michael; QA=michael

## Disposition (all deduped items)

Status: CONFIRMED-fix (task), CONFIRMED-defer (follow-up row), REJECTED (evidence), NEEDS-USER (question at the Plan stop), TEST-GAP (weak test, no code defect).

### High

| Item | IDs | Status | Failing scenario or evidence |
|---|---|---|---|
| H1 | s5-F1 | CONFIRMED-fix T2 | Idle limit 7→1; session idle 2 days; row expiry is `rotation + 7d`; `service.go:342` checks only that: new token issued, SP-BR3 ("applies at the next refresh") broken |
| H2 | s7-F1 | CONFIRMED-fix T1 | Password change commits first; stale end-others holds the old `currentFamily`; `EndOtherLiveSessions` (`me/queries.sql:101`) ends the new session. `endSession` has the same gap |
| H3 | s14-F1 | CONFIRMED-defer F1 | Token `iat = T+1 ms`, then a stamp inside the same ms keeps `iat > revoked_at`. Window is sub-millisecond under the account lock; fix changes the shared SQL of `StampAccountRevocation` and `AccountTokenIssuedAt` |
| H4 | s19-F3 | CONFIRMED-fix T6 | Password change destroys the old key (`session-call.server.ts:324`); a parallel request with the old ID reads null, `guardSession` clears the cookie (`session-guard.server.ts:43`) and removes the new cookie |
| H5 | s19-F4, s21-F2, s21-F3 | CONFIRMED-fix T5 | `rotate` copies `ctx.session` (`:266`); parallel refresh already moved the token: new ID holds T1 with no `attemptId`; next refresh = API reuse. Old ID and new ID both hold T1 for 15 s: two `attemptId` for one token. `write` (`session.server.ts:178`) recreates a destroyed key and replaces the 15 s limit |
| H6 | s21-F1 | CONFIRMED-fix T4 | `LOCK_TTL_MS` 10 s; 2 × 5 s attempts; `DEL` without owner check (`:293`) removes lock of B |

### Medium: code and behavior

| Item | IDs | Status | Failing scenario or evidence |
|---|---|---|---|
| M1 | s0-F1, s3-F3 | CONFIRMED-fix T3 | `REFRESH_TOKEN_RETENTION_DAYS=7` also sets session retention; SP-BR21 says 30 (default hides it) |
| M2 | s0-F2, s3-F5 | CONFIRMED-defer F2 | Cleanup runs a transaction and two queries per account (D09). Daily job, only accounts with expired sessions; needs a batch lock query |
| M3 | s3-F2 | REJECTED | `ended_at` is the detection time by design. The job runs daily; a 33-day delay is no supported state. SP-BR21 counts from the end the system records |
| M4 | s3-F4 | CONFIRMED-defer F2 | Cleanup ends sessions with no per-session activity row (SP-BR20). No AC covers it |
| M5 | s3-F6 | CONFIRMED-fix T3 | `DeleteEndedAuthSessions` has no `LIMIT` (`auth/queries.sql:128`) |
| M6 | s3-F1, s4-F1, s5-F2, s14-F4 | CONFIRMED-defer F3 | SP-BR6(a) names the Postgres clock; code compares `s.now()` of one instance. Needs a clock seam: tests inject the service clock |
| M7 | s4-F2, s5-F3 | CONFIRMED-defer F4 | Crash after commit loses the activity and notification. Fix needs a River job: `cmd/worker` is a shared area |
| M8 | s4-F3 | REJECTED | `flow.md:296-305` lists no code for `ADMIN_RESET`; "no reason" maps to `expired` |
| M9 | s5-F4 | CONFIRMED-fix T2 | Any read error of T2 returns false → `endSession(REUSE)` revokes a live session on a transient DB error (`service.go:364-366`) |
| M10 | s5-F5 | REJECTED | SP-BR11: suspend ends all sessions under the account lock (`accountadmin_test.go` `TestSessionEndReasons`). A live session of an inactive account is not reachable |
| M11 | s6-F1, s7-F3 | NEEDS-USER Q1 | `LIMIT 100` hides the current session at row 101. OI1 (cap) is open in `README.md:538` |
| M12 | s7-F2 | CONFIRMED-fix T1 | Idle-ended session with `ended_at NULL` still gets `reauth_at` and 200 (`SetSessionReauth`) |
| M13 | s9-F1, s9-F2, s10-F1 | NEEDS-USER Q2 | Pair rule for future-dated versions and concurrent approvals; SP-BR3 says "current absolute value" |
| M14 | s12-F1 | REJECTED | `reader == nil` is a unit-test shape; `app.go:154` wires the reader. `ReadLimits` callers: `service.go:191,330`, `me/profile.go:212` |
| M15 | s12-F2 | CONFIRMED-fix T8 | JSON `null` decodes to 0; `clamp` gives 7 days for the absolute limit without an error |
| M16 | s13-F1 | CONFIRMED-fix T8 | `IssuedAt` 11:59, `Now` 12:00 → 900 s, token has 840 s left; BFF keeps an expired token |
| M17 | s14-F2, s14-F3, s14-F5, s15-F1, s15-F2 | CONFIRMED-defer F5 | All in migration 00034 or its test. An applied migration stays as it is (L214); a fix needs a new migration: shared area |
| M18 | s14-F6 | REJECTED | `refresh_tokens.created_at` is read only by the one-off backfill of 00034, which ran |
| M19 | s15-F3 | CONFIRMED-defer F6 | `/login?notice=idle` with a live cookie shows a banner only; the form works |
| M20 | s16-F1 | CONFIRMED-fix T7 | `signIn` calls `/api/auth/login` first (`auth-session.server.ts:48`); SP-AC23 needs 503 and no API call |
| M21 | s16-F2 | CONFIRMED-fix T7 | `applyMeUnauthorizedAtom` drops a stale ticket, but `resolveShell` still returns `session-ended:…` (`auth.shell.ts:100`) |
| M22 | s17-F1, s18-F1, s18-F2, s18-F3, s18-F4 | CONFIRMED-defer F6 | UI items in `features/me/sessions/` (resend after a lost reply, password in `mutation.variables`, local time zone, stale count, stale list action) |
| M23 | s19-F1 | CONFIRMED-fix T6 | `openActAs` uses `deps.api.call`; a 401 of a role-stale token goes to `settleFailure` and ends a valid session |
| M24 | s19-F2 | CONFIRMED-defer F6 | `keepSessionOn401` cannot tell a wrong password from a stale token; the API sends no distinct code |
| M25 | s19-F5 | CONFIRMED-fix T5 | `rotate` sets `Max-Age` from `refreshExpiresAt` (idle) not from the absolute end (SP-BR15) |
| M26 | s19-F6 | CONFIRMED-fix T6 | `sessionEndedError` read sits outside the conversion block (`session-call.server.ts:131`) |
| M27 | s20-F1 | CONFIRMED-fix T7 | `sessionEndedError` returns `UNAUTHORIZED`; no notice; `flow.md:303` demands `expired` |
| M28 | s21-F4 | REJECTED | A second rotation after the first is a valid sequential rotation (`service.go:rotate`), no reuse; only in the last 30 s before the absolute end |
| M29 | s21-F5 | CONFIRMED-fix T4 | Waiter that wakes after the deadline takes a free lock (`session.server.ts:279-284`); SP-BR24 says 10 s at most |
| M30 | s21-F6 | REJECTED | An ended API session answers its reason for every token (`service.go:326-328`); a repeat refresh ends the BFF record again |
| M31 | s21-F7 | CONFIRMED-defer F6 | No `AbortSignal` in `RefreshFn`; the call is in `api.server.ts` |
| M32 | s26-F2 | CONFIRMED-defer F6 | English toast for `ACT_AS_NOT_ELIGIBLE` |
| M33 | s28-F1 | CONFIRMED-fix T7 | `needsStepUp(valid_until, now)` is true at the boundary; AC15 says 10:05:00 still valid |
| M34 | s30-F1 | CONFIRMED-defer F5 | Contract text `paths/auth.yaml:63`: `packages/contract` is a shared area; ARC change |
| M35 | s30-F2 | CONFIRMED-defer F6 | Password max length counts UTF-16 units; `packages/shared` is outside the paths of this track |

### Medium: weak tests (TEST-GAP, follow-up F7)

s0-F3, s1-F1, s1-F2, s1-F3, s1-F4, s2-F1, s2-F2, s2-F3, s3-F7, s6-F2, s8-F1, s8-F2, s9-F3, s10-F2, s10-F3, s10-F4, s10-F5,
s22-F1, s22-F2, s22-F3, s24-F1, s24-F2, s25-F1, s25-F2, s26-F1, s27-F1, s27-F2, s27-F3, s28-F2, s29-F1.
Each one names a test that still passes with a wrong implementation. T1–T8 write their own new tests strictly; the old ones stay.

### Low (grouped)

- Fixed inside a changed file: s7-F4 (T1).
- Test-only: s0-F4, s1-F5, s1-F6, s1-F7, s2-F4, s6-F3, s8-F3, s8-F4, s11-F2, s12-F5, s15-F4, s15-F5, s22-F4–F7, s23-F1, s23-F2,
  s24-F3–F5, s25-F3, s25-F4, s26-F3, s26-F4, s27-F4–F9, s28-F3, s28-F4, s29-F2.
- Code or doc, not in a changed file: s7-F5 (IPv6 shorten), s11-F1 (REJECTED: tokens are authenticated PASETO with `exp` set by `EncryptRefresh`), s12-F3, s12-F4, s13-F2, s13-F3, s14-F7,
  s16-F3 (comment), s17-F2, s17-F3, s18-F5, s20-F2, s21-F8, s23-F3 (doc `POST` → `PATCH`), s29-F3 (contract text).

## Follow-up rows

| Row | Items | Why not here |
|---|---|---|
| F1 | s14-F1 (high) | Shared SQL (`StampAccountRevocation`); sub-millisecond window; needs its own test of the clock order |
| F2 | s0-F2, s3-F5, s3-F4 | Batch lock query and cleanup activity rows |
| F3 | s3-F1, s4-F1, s5-F2, s14-F4 | Clock seam design (service clock vs Postgres clock) |
| F4 | s4-F2, s5-F3 | River job in `cmd/worker` (shared area) |
| F5 | s14-F2, s14-F3, s14-F5, s14-F7, s15-F1, s15-F2, s30-F1, s29-F3 | Migration or contract: shared area, ARC |
| F6 | s15-F3, s17-F1, s17-F2, s17-F3, s18-F1–F5, s19-F2, s21-F7, s26-F2, s30-F2, s7-F5, s12-F3, s12-F4, s13-F2, s13-F3, s20-F2, s21-F8, s23-F3 | Lower severity after the 8-task cap |
| F7 | All TEST-GAP items above | Test hardening with no defect |
| F8 | Real-Redis test of the Lua scripts in `session.server.ts` (retro s5-F2) | The fake Redis runs a JS mirror of each script, so a Lua typo is not caught. `apps/web` has no real-Redis test, and the CI frontend jobs start no Redis (only `backend-integration` does). User decision 2026-12-24: no CI change in this branch. Needs a Redis service in the frontend logic job, then one test file that runs the four scripts |

## Decisions (CODE review round 1)

| Id | Decision | Why |
|---|---|---|
| D-R1 | A 401 for an ID that is gone, replaced, ended by `SESSION_PASSWORD_CHANGED`, or ended for an unknown reason (`SESSION_ENDED`) never clears the cookie. This holds in `guardSession` and in `settleFailure`. A reason that proves the session dead (idle, absolute, remote, reuse) and a missing or malformed cookie (`UNAUTHORIZED`) still clear it. Only an explicit logout of the current ID clears it by itself | The browser may already hold the cookie of a new session. A late 401 for the old ID would delete it. A dead server-side session makes the stale cookie harmless, and the next sign-in sets a new cookie. This replaces the narrower H4 rule that only `SESSION_REPLACED` keeps the cookie (the marker lives 15 s, so a 16 s old request hit the clear path) |
| D-R2 | Rotation, replace, and destroy are three Lua scripts (`ROTATE_SESSION_SCRIPT`, `REPLACE_SESSION_SCRIPT`, `DESTROY_SESSION_SCRIPT`). Rotation rewrites every key of the chain it walked (asked ID to owner), not every alias of the owner: an alias that was not walked still reaches the new owner through the owner pointer. The walk limit is 8 pointers | Redis keeps no index of the aliases of a session. One owner of the tokens stays true because the owner key itself becomes the pointer. A longer chain fails closed as an ended session |
| D-R4 | The refresh write-back and the `attemptId` write are one script (`REFRESH_WRITE_SCRIPT`): it writes only while the lock still holds this call's owner value AND the session key still holds the raw value that was read. A failed compare answers 503 `SESSION_BUSY` when the key still exists, and "ended" when the key is gone. `destroy` and `replace` walk the chain without a write first; a chain over the walk limit answers -1 and changes nothing (`replace` then throws 401 `SESSION_ENDED`, so a password change on such a chain stores no session and the new API session is logged out best effort) | A refresh that outlived its lock must not overwrite a pointer that a rotation made, and no script may delete or replace only a part of a chain that `resolve` reads as ended |
| D-R3 | The fake Redis in `session.fixtures.ts` runs one JS function per script, chosen by the exported script constant | User decision 2026-12-24 (option 3). Gap recorded as F8 |

## Open questions (user decision)

- Q1: Session list with more than 100 live sessions (`s6-F1`, `s7-F3`).
- Q2: Pair rule of idle and absolute limits for future-dated Settings versions and concurrent approvals (`s9-F1`, `s9-F2`, `s10-F1`).
- Q3: Ownership of `features/auth/`, `features/me/sessions/`, and `settings/` session-limit files (outside the listed paths).

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| plan | – | claude:claude-sonnet-5-5 | edba91a0~1 → 119db8b7 | plan mini commit, then approval commit `edba91a0` | 0 | plan stop approved by the user 2026-12-24 |
| build | T1 | claude:claude-sonnet-5-5 | edba91a0 → 3c37201c | `go -C apps/api vet ./internal/modules/me/`; `go -C apps/api build ./...` | 0 | tests are CI only (Postgres): `sessions_recheck_test.go` |
| build | T2 | claude:claude-sonnet-5-5 | 3c37201c → dd17186b | `go -C apps/api vet ./internal/modules/auth/`; `go build ./...` | 0 | CI only: `TestRefreshEndsIdleSessionAfterIdleLimitLowered`. The M9 read-error scenario is tested through the decision path: `TestDecideRefreshReturnsTheT2ReadErrorWithoutEndingTheSession` in `grace_error_test.go` runs `decideRefresh` on a scripted transaction, expects the read error, and expects zero writes (no `REUSE` end). `TestGraceApplies*` tests only the helper (retro s6-F2) |
| build | T3 | claude:claude-sonnet-5-5 | dd17186b → ce2fae69 | `go -C apps/api vet ./internal/modules/auth/`; `go build ./...` | 0 | CI only: `TestSessionRetentionIgnoresTheTokenRetention`, `TestCleanupDeletesEndedSessionsInBatches` |
| build | T4 | claude:claude-sonnet-5-5 | ce2fae69 → c1fd0031 | `bun run --cwd apps/web test:logic src/test/lib/session-refresh-lock.server.test.ts` | 1 → 0 | RED on the old source (3 of 4 failed), GREEN after; `typecheck:heap` exit 0 |
| build | T5 | claude:claude-sonnet-5-5 | c1fd0031 → 3976fe8e | `bun run --cwd apps/web test:logic src/test/lib src/test/auth src/test/me`; `typecheck:heap` | 0 | 8 new tests in `session-rotate.server.test.ts`; RED is structural (`rotateSession` did not exist) |
| build | T6 | claude:claude-sonnet-5-5 | 3976fe8e → 3b4b9080 | same | 0 | first commit `307b7da7` used a pointer for the old password-change ID; self-review found that a thief with the old cookie reaches the new session; `3b4b9080` deletes the old key and keeps only `SESSION_REPLACED` |
| build | T7 | claude:claude-sonnet-5-5 | 3b4b9080~1 → 71850d76 | same | 0 | tests in `session-ended-notices.server.test.ts`, `auth-session.persistence.server.test.ts`, `sessions.format.test.ts` |
| build | T8 | claude:claude-sonnet-5-5 | 71850d76 → 3cc69d20 | `go -C apps/api test ./internal/platform/authsettings/ ./internal/platform/devicesession/ -run 'TestDecodeDays|TestIssueAccess'`; `go build ./...` | 0 | pure tests, no database |
| self-review | BE | claude:claude-sonnet-5-5 | – | `docs/reviews/2026-12-24-session-persistence-review-fixes-be-security.md` | – | Status PASS |
| self-review | FE | claude:claude-sonnet-5-5 | – | `docs/reviews/2026-12-24-session-persistence-review-fixes-fe-security.md` | – | Status PASS, one should-fix found and fixed (F1) |
| review-fix | sp-r1-r1-s0-F1 | claude:claude-sonnet-5-5 | 5ccd6836 → a0f91a49 | `go -C apps/api vet ./internal/modules/auth/`; `go build ./...` | 0 | idle end counts from the later of `last_seen_at` and the live row `created_at`. Test `TestRefreshUsesTheLiveRowTimeWhenLastSeenIsStale` (CI only; fails on the old rule: idle end day 7, refresh on day 8) |
| review-fix | sp-r1-r1-s0-F2 | claude:claude-sonnet-5-5 | a0f91a49 | same | 0 | `TestCleanupDeletesEndedSessionsInBatches` calls `DeleteEndedAuthSessions` once with batch 1,000 and expects 1,500 left, then runs `Cleanup` for the rest. A single `DELETE` without `LIMIT` leaves 0 (CI only) |
| review-fix | sp-r1-r1-s0-F3 | claude:claude-sonnet-5-5 | a0f91a49 | `go vet` of `auth` | 0 | `TestDecideRefreshReturnsTheT2ReadErrorWithoutEndingTheSession`: no DB, scripted `pgx.Tx`. A `decideRefresh` that ignores the T2 error calls `RevokeRefreshFamily` and the test sees a write. Not run locally: the `auth` package has a DB `TestMain` (CI) |
| review-fix | sp-r1-r1-s1-F1 | claude:claude-sonnet-5-5 | a0f91a49 | `go vet` of `me` | 0 | `TestEndOthersWaitingOnTheLockSeesAPasswordChangeThatCommitsFirst`: the request waits on the account lock while the caller is live; the password change commits first; expects 401 and a live replacement (CI only) |
| review-fix | sp-r1-r1-s1-F2 | claude:claude-sonnet-5-5 | a0f91a49 | same | 0 | the one `current` row must carry the id of `famA` (CI only) |
| review-fix | sp-r1-r1-s2-F1 | claude:claude-sonnet-5-5 | 5ccd6836 → 7ebf2cb6 | `bun run --cwd apps/web test:logic src/test/lib src/test/auth src/test/me` | 1 → 0 | D-R1. `session-call.password-race.server.test.ts` holds the API 401 `SESSION_PASSWORD_CHANGED` until the cookie jar has the new ID; mutation back to the old rule fails it |
| review-fix | sp-r1-r1-s2-F2 | claude:claude-sonnet-5-5 | 7ebf2cb6 | same | 1 → 0 | `rotateAfterApiSuccess` answers a `SessionError` as a value; `session-call.rotate-race.server.test.ts` replaces the session between API success and rotation; the old code threw |
| review-fix | sp-r1-r1-s2-F3 | claude:claude-sonnet-5-5 | 7ebf2cb6 | same | 1 → 0 | the clock is read after `rotateSession`; test advances 5 s during the lock wait and expects `Max-Age` 95, the old code gave 100 |
| review-fix | sp-r1-r1-s3-F1 | claude:claude-sonnet-5-5 | 5ccd6836 → c7efd2c1 | same | 1 → 0 | D-R2. A logout between the read and the rotation script aborts the rotation: `session-atomic.server.test.ts`; run on the old store: 8 of 8 failed |
| review-fix | sp-r1-r1-s3-F2 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | `replace` walks the chain and marks every ID `SESSION_REPLACED`; the new ID of an earlier rotation answers the marker and has no session |
| review-fix | sp-r1-r1-s3-F3 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | one script rewrites the chain A → B to C; the test fails the second pointer write of the old code and counts one owner |
| review-fix | sp-r1-r1-s3-F4 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | `refreshLocked` returns `null` when the conditional write fails; a logout during the refresh gives `null` and no tokens |
| review-fix | sp-r1-r1-s3-F5 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | `endedReason` walks pointers up to the walk limit: A → B → C answers the reason of C |
| review-fix | sp-r1-r1-s3-F6 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | an alias keeps its remaining TTL (1 s left at second 14); the active ID gets the 15 s grace |
| review-fix | sp-r1-r1-s4-F1 | claude:claude-sonnet-5-5 | 7ebf2cb6 | same | 1 → 0 | D-R1. The test moves the clock 16 s past the marker, then runs the guard: 401 `SESSION_ENDED`, `clearCookie` not called |
| review-fix | sp-r1-r1-s5-F1 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 1 → 0 | call B takes the expired lock through the store; call A finishes; B's lock stays. Mutation to a constant owner value fails the test |
| review-fix | sp-r1-r1-s5-F2 | claude:claude-sonnet-5-5 | c7efd2c1 | same | 0 | user decision option 3: no real Redis. The release script runs through the fake by its exported constant: matching owner returns 1 and deletes, other owner returns 0 and keeps. Gap F8 |
| review-fix | sp-r1-r1-s5-F3 | claude:claude-sonnet-5-5 | 7ebf2cb6 | same | 1 → 0 | `openActAs` runs through a context that holds `refresh-1`; a parallel refresh stores `refresh-2`; the new ID must hold `refresh-2` and the act-as state. A `rotate` that copies `ctx.session` fails it |
| review-fix | sp-r1-r1-s6-F1 | claude:claude-sonnet-5-5 | 7ebf2cb6 | same | 1 → 0 | same test and decision as s4-F1 (D-R1) |
| review-fix | sp-r1-r1-s6-F2 | claude:claude-sonnet-5-5 | e9dd0c0f | – | – | the M9 ledger row names the decision-path test (see the T2 row) |
| review-fix | sp-r2-r2-s0-F1 | claude:claude-sonnet-5-5 | e9dd0c0f → 2926f1c5 | `go -C apps/api vet ./internal/modules/me/` | 0 | the test waits on `pg_blocking_pids` of the holder PID (`pg_backend_pid()`), not on any advisory wait of the cluster. CI only; no local RED (needs Postgres) |
| review-fix | sp-r2-r2-s2-F1 | claude:claude-sonnet-5-5 | 2926f1c5 → 63524fe9 | `bun run --cwd apps/web test:logic src/test/lib src/test/auth src/test/me`; `typecheck:heap` | 1 → 0 | D-R4: `REFRESH_WRITE_SCRIPT` for the attemptId and answer writes. `session-atomic.server.test.ts` rotates after the lock expired, then continues the old refresh: 503 `SESSION_BUSY`, A stays a pointer, one owner. RED: the old `SET ... XX` write made the test fail |
| review-fix | sp-r2-r2-s2-F2 | claude:claude-sonnet-5-5 | 63524fe9 | same | 0 | alias pointers use `SET ... KEEPTTL`, no PTTL read. The fake cannot model the PTTL 0 instant, so a text test asserts `KEEPTTL` and no `"pttl"` call; the TTL test of s3-F6 stays |
| review-fix | sp-r2-r2-s2-F3 | claude:claude-sonnet-5-5 | 63524fe9 | same | 1 → 0 | `WALK_CHECK` in destroy and replace: a chain of 10 IDs (nine pointers) changes nothing, `replace` throws 401 `SESSION_ENDED` and issues no session. RED: with the walk limit raised in the fake, both tests failed |
| review-fix | sp-r2-r2-s3-F1 | claude:claude-sonnet-5-5 | 63524fe9 | same | 0 | the pointer-write counter arms after B exists; the second pointer write of the rotation through A fails. No RED run on the pre-atomic store (it was replaced in `c7efd2c1`); the old flow by reading: A → C written, B write throws, two owners |
| code-review | r1 | codex:gpt-6.2-astra (high, read-only) | 5ccd6836 | `docs/reviews/2026-12-24-session-persistence-review-fixes-code-r1.md` | – | REVISE: 4 high, 14 medium, 2 low; all fixed in `a0f91a49`, `c7efd2c1`, `7ebf2cb6`, `e9dd0c0f` |
| code-review | r2 | codex:gpt-6.2-astra (high, read-only) | 5ccd6836..e9dd0c0f | `docs/reviews/2026-12-24-session-persistence-review-fixes-code-r2.md` | – | REVISE: 1 high, 3 medium, 2 low; all fixed in `2926f1c5`, `63524fe9` |
| code-review | r3 | codex:gpt-6.2-astra (high, read-only) | e9dd0c0f..8a0d1c38 | `docs/reviews/2026-12-24-session-persistence-review-fixes-code-r3.md` | – | APPROVED, 0 findings. Lint fix before push: `7fdf63b6` (gofmt, S1016) |
| review-fix | sp-r2-r2-s3-F2 | claude:claude-sonnet-5-5 | 63524fe9 | same | 1 → 0 | asserts `movedTo` of A and B equals the hash of C. RED: a mutant that rewrites only the last chain key failed it |
| review-fix | ci125-1 | claude:claude-sonnet-5-5 | e1fd7c50 | `bun run --cwd packages/contract` lint, bundle, generate, typecheck, test (gate `git diff` step runs after the commit) | 1 → 0 | CI `TestListKeepsEveryLiveSession`: spec `ResponseMeSessionList.items` had `maxItems: 100`, but Q1 = 1 says no cap. Removed the cap; regenerated bundle and `api.gen.go`; `docs/modules/auth/api.md` row aligned. No product code or test change |
| review-fix | ci125-2 | claude:claude-sonnet-5-5 | e1fd7c50 | `gofmt -l`, `go vet ./internal/modules/me/`, `go build ./...`, `golangci-lint ./internal/modules/me/...`; the test itself is CI only | 1 → 0 | CI `TestReauthWithTheRightPasswordOpensTheWindow`: root cause is the fixture, not the product. `seedSession` seeds a refresh row that lives 1 h; the test set the clock to now + 1 h, so `SetSessionReauth` (live refresh row, s7-F2) matched 0 rows → 401 `SESSION_ENDED`. The clock is now now + 30 min; assertions unchanged. Other clock moves in the me package stay inside the refresh row life or need no live row (`sessions_test.go:285` ≤ 5 min; `:408` +24 h reads only, asserts "not 403"; `sessions_expired_test.go` +1 min) |

## Record

Verification: CI only (user decision 2026-12-23, temporary deviation, re-confirmed by the user on 2026-12-24).
Cheap local checks only: web `test:logic`, `typecheck:heap`, `go vet`, `go build ./...`. Last local run (after review round 1): web `test:logic src/test/lib src/test/auth src/test/me` 97 files, 871 tests passed; `typecheck:heap` exit 0; `go vet` and `go build ./...` exit 0. The Go tests of T1 to T3 need Postgres and Redis: CI only. `check:security` not run: CI.

Design notes of the build (differences from the plan text):
- T5: the old key of a session rotation (act-as start and end, flag change) holds a pointer record `{movedTo: <hash of the new ID>, actAs?}` for 15 s. Old and new ID share one lock, one token owner, and one `attemptId`.
- T6: the password change deletes the old key at once (a thief with the old cookie must get nothing). The old ID keeps the reason `SESSION_REPLACED` for 15 s. The guard and `settleFailure` keep the cookie for that code. Review round 1 widened this to D-R1 and moved the write into one script (D-R2).
- T4: `RedisLike` has a new `eval` and an `XX` form of `set`. The fake Redis of the tests implements both.
- Existing tests changed: `auth-session.push-logout.server.test.ts` (lock release op), `session-call.password.server.test.ts` (old key), `auth-session.persistence.server.test.ts` (Redis write fails after a read), `sessions.format.test.ts` (step-up boundary, AC15).
- Not touched: the doc rows of `docs/modules/auth/` that mention the old ID of a password change; they hold ("deletes the old key at once").

QA report: n/a — retroactive fix job; the orchestrator runs the CODE review.

Lessons: none yet.
