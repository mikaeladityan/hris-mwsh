# Plan: session persistence (long-lived, secure sessions)

Date: 2026-12-23 · Branch: `feature/session-persistence` (flow §2.0, base `staging`) · Tier: Full
Modules: [auth](../modules/auth/README.md) (also touches `me`, `user`, `rbac`, `settings`, `notification`, web BFF)

Status: **start bundle recorded 2026-12-23 (mode 1); contract tasks T4 and T5 in progress.** Decisions: absolute 90 days (user Q1),
idle **7 days** (user Q2), a role change keeps the session and new permissions apply on the next request (user Q3), step-up for ending other sessions and starting
act-as (ARC Q4), a password change keeps the current device and revokes every other session (user Q5), Redis AOF everysec + `noeviction` as a deployment requirement and
the BFF fails closed (ARC O1). `ui.md` is written.

## Change brief

Employees use the installed PWA every day. Today they can be signed out without a security reason: the cookie ends 30 days after sign-in
(L1), a lost refresh answer revokes the family (L2), Redis loss ends every session (L3), and a password or role change ends the device in use
(L4, L5). The server also has **no absolute limit**: a stolen family that refreshes lives forever.

This change:
1. Adds `auth_sessions` (one row per sign-in) with an absolute end, a refresh with an idle limit, and a 60 s grace for the previous refresh token.
2. Adds the list "Perangkat aktif", remote end, and a step-up password entry (5 min) for dangerous actions.
3. Keeps the current device signed in on a password change and on a role change; ends other sessions only for a real security event.
4. Fixes the BFF: no session loss on a transient error, one refresh-and-retry on 401, the cookie `Max-Age` from the absolute end, a forwarded browser user agent, reason notices at sign-in.
5. Writes the Redis durability requirement (ops).

Design: [README SP-BR1–22](../modules/auth/README.md), [flow.md](../modules/auth/flow.md) → Session persistence, [data.md](../modules/auth/data.md) → Device sessions, [api.md](../modules/auth/api.md).
Codebase findings: README → `SP Codebase findings`.

Non-goals: MFA, remember-me, new-device alerts, admin "end all sessions of user X", offline attendance queue, device-bound keys (DBSC), a Postgres copy of the BFF session.

## Per position

Solo mode: one developer holds every position. Each boundary is still a hand-off row.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | PENDING | T1–T3 | **Done:** Ready stop passed 2026-12-23; `ui.md` written; SA hand-off note in the README `SP Ready` | ARC |
| ARC | PENDING | T4–T6, T14–T15 | Start bundle approved; contract commit with `packages/contract gate` green; hand-off SHA. Records | BE, FE; then QA |
| BE | PENDING | T7–T10 | `be` tasks in the ledger; Go tests green; security checklist | ARC |
| FE | PENDING | T11–T13 | `fe` tasks in the ledger; web tests green; security checklist | ARC |
| QA | PENDING | T16–T19 | CODE review `APPROVED` by another model family; QA report PASS; real-device checks | User |

The full gate runs once on the final commit in `branch-finish` §2.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/auth/README.md` (SP-BR, SP-AC, SP-AB) | `feature-discovery`, `module-documentation` | – | **Done.** Ready stop recorded 2026-12-23 (`SP Ready`) | – |
| T1b | docs | SA | ui | `docs/modules/auth/ui.md`: card "Perangkat Aktif" in Profil Saya (phone and desktop), the confirm dialogs with the step-up field, the login notices | `frontend-design`, `module-documentation` | DS-F, DS-G, DS-M | **Done.** `ui.md` committed `f1862d10`; wording in Indonesian per DS-W | T1 |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`: every SP-BR has an SP-AC, every SP-AC with a boundary or negative case | T1b |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off note; SA stops | T2 |
| T4 | contract | ARC | migration, contract | `apps/api/migrations/<NNNNN>_auth_sessions.sql` (re-runnable: `IF NOT EXISTS`, backfill `ON CONFLICT (family_id) DO NOTHING`, then the reconcile statements; no `DROP` in the down step while sessions exist; table, indexes, CHECKs per data.md); `packages/contract/openapi/paths/auth.yaml` (`sessionExpiresIn`, 401 codes); `paths/me.yaml` (sessions list, delete, delete-all, reauth; password answers `AuthSession`; `x-guards: step-up`); `components/*.yaml`; the settings catalog entries `auth.session_idle_days` (default 7, limits 1–90) and `auth.session_absolute_days` (default 90, limits 7–90; idle is validated against the current absolute value and a pending change again at approval); `refresh_tokens.rotation_attempt_hash` (nullable) in the migration and its rollback; the optional `attemptId` in the refresh request body; `step_up_valid_until` in the list answer; the `end_reason` CHECK without `ROLE_CHANGED`; the BFF header `X-Client-User-Agent` (api.md → OI3); regenerated Go and TS types (ADR 0032); `packages/shared` form schema for the step-up password | `backend-endpoint`, `backend-database`, `backend-auth` | S01, S05, D01, D11, ADR 0032 | `bun run --cwd packages/contract gate`; `bun run --cwd apps/api gate` (`sqlc diff`); `bun scripts/check-parity.ts --strict`; migration runs forward on a clone and `DROP TABLE` rolls back | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | **Runs before T4** (T4 depends on T5; the contract lock starts only after this ledger row exists). Ledger row `self-review ARC` before the start bundle: every endpoint has a consumer; ARC re-reads RFC 9700 §4.14.2 and ASVS 5.0 V7 text (marked secondary in the README) and fixes the wording | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Hand-off: contract SHA to BE and FE | T4, T5 |
| T7 | be | BE | service | `apps/api/internal/modules/auth/{queries.sql,store/,service.go}`: session row at login; idle, absolute, grace, reuse in `Refresh`; `end_reason` at every revoke; cleanup extension; `apps/api/internal/platform/auth/tokens.go` (`EncryptRefresh` takes the expiry); `modules/me/profile.go` (`changePassword`: end others, new session); `modules/user/`, `modules/rbac/account` (revoke sites write `end_reason`; role change stamps only, Q3); settings reader call; reuse notification producer; `device()` reads the forwarded user agent; device label function; tests next to each | `backend-module`, `backend-database`, `backend-testing`, `backend-auth`, `backend-jobs` | A01–A05, D03, D14, S02, S26, J01 | `go test -race` for `modules/auth`, `modules/me`, `modules/user`, `modules/rbac`; SP-AC1–SP-AC4, SP-AC6–SP-AC8, SP-AC7a, SP-AC10–SP-AC12, SP-AC22, SP-AC24, SP-AC26 each a named test. **Grace table (flow.md → Why reuse detection stays whole), one test per row:** (1) T1 + matching `attemptId` at 59 s and at exactly 60.000 s → 200, same T2, no new row; (2) T1 + matching `attemptId` at 60.001 s → 401, session revoked `REUSE`; (3) T1 with no `attemptId` or another one at 10 s → 401, revoked; (4) T1 after T2 was rotated to T3 → 401, revoked; (5) any token of an ended session → 401 with the end reason; (6) a **race test**: two parallel refreshes with T1 and the same `attemptId` give one rotation and the same replacement, and two parallel refreshes with T1 and **different** `attemptId` values give one rotation and a revoked session. **Password change (review dq2-F1):** `TestChangePasswordKeepsCurrentDevice` — the old `RevokeAccountRefreshTokens` path is replaced; after the call exactly one live session exists (the caller's new one), every other session and every old family is revoked, and the caller's old refresh token answers 401 (SP-AC10). | T6 |
| T8 | be | BE | endpoint | `apps/api/internal/modules/me/{routes,handler}*.go` (sessions list, end one, end all others, reauth); `RequireRecentAuth` middleware in `platform/httpx/middleware/`; `ForbidActAs` on the new routes and on act-as start; rate limiters `auth-reauth`, `auth-session-end`; `apps/api/internal/app/app.go` | `backend-endpoint`, `backend-auth`, `backend-testing` | S01, S05, S02 | Each route: 401, 403 (`REAUTH_REQUIRED`, `ACT_AS_BLOCKED`), 404 (IDOR), 422, own-row scope; SP-AC13–SP-AC18; the 429 case (SP-AC16) is a QA black-box case because the limiter is off in test (L190) | T7 |
| T9 | be | BE | self-review | – | `backend-security-review` | – | Ledger row `self-review BE` with the checklist; evidence `docs/reviews/*-security.md`; `bun run check:security` | T8 |
| T10 | be | BE | hand-off | – | none (hand-off) | – | Track PR `<branch>-be` → `<branch>`, peer CODE review; merged | T9 |
| T11 | fe | FE | api-client, BFF | `apps/web/src/lib/session.server.ts`, `session-call.server.ts`, `session-context.server.ts`, `session-guard.server.ts`, `api.server.ts` (forward browser user agent), `features/auth/auth-session.server.ts` (cookie `Max-Age` from `sessionExpiresIn`; store the session of the password answer; transient error keeps the session; Redis down → 503 `SESSION_UNAVAILABLE`, no API call, cookie kept, also at sign-in (SP-BR23); 5 s refresh timeout, one retry with the same token **and the same `attemptId`** (the BFF writes `attemptId` into the Redis session record under the lock before the call, SP-BR6); one per-session lock for the timed refresh and the refresh after a 401, re-read after the lock (SP-BR24); 401 → refresh once → retry once; reason code → notice); `features/me/sessions/` (service, queries, hooks, server functions, `reauth`); the startup Redis policy log line; tests in `apps/web/src/test/` | `frontend-api-client`, `frontend-auth`, `frontend-testing` | FA02, FT02, ADR 0033 | `bun run --cwd apps/web test:logic` for SP-AC9, SP-AC12 (BFF side), SP-AC23, SP-AC24 (BFF side), SP-AC25 (two tabs, three outcomes), SP-AB5, SP-AB17; one test per BFF rule of SP-BR16 and SP-BR23 (fake Redis that throws) | T6 |
| T12 | fe | FE | ui | `apps/web/src/app/(application)/me/sessions/` (thin route), `features/me/sessions/components/`, the step-up dialog, `/login?notice=` texts, the five new `notice` enum values in `app/(auth)/login.tsx`; the card hidden under act-as; `docs/DESIGN.md` + `docs/design.rules.json` in one commit: glossary rows Sesi, Perangkat, Perangkat Aktif, Akhiri Sesi, Masuk/Keluar and the verb "Akhiri" in DS-W01 (`ui.md` → Glossary additions; `frontend-design` → Change a rule) | `frontend-design`, `frontend-ui`, `frontend-forms`, `frontend-route` | DS-N01–N04, DS-W | `test:ui` for the list, the dialog, and the notices; SP-AC19; before-and-after screenshots only if a redesign track | T1b, T11 |
| T13 | fe | FE | self-review | – | `frontend-security-review` | – | Ledger row `self-review FE`; evidence file; no token in browser code, no user text in the `notice` URL, redirect list fixed | T12 |
| T14 | fe | FE | hand-off | – | none (hand-off) | – | Track PR `<branch>-fe` → `<branch>`; merged | T13 |
| T15 | docs | ARC | records | `docs/modules/auth/` (status `implemented`; fix the stale Prisma and BullMQ wording that this change touches), `docs/prd/README.md` row to `implemented`, `docs/architecture/0039-device-sessions.md` (ADR: device sessions, grace rule, absolute limit, supersedes the session lifetime of ADR 0033 §3), `docs/testing/` Redis durability note, `apps/api/.env.example` if a variable is added, the release checklist with the N1 rollout steps, the N1 rollback steps R1–R5 (with the fixed security-rollback SQL), and the Redis `CONFIG GET` check, the OpenAPI check | `module-documentation` | – | links resolve; `bun run --cwd packages/contract gate`; committed before the CODE branch review | T10, T14 |
| T16 | qa | QA | black box | `docs/qa/2026-12-23-session-persistence.md` → Black box: one case per SP-AC; **real iPhone (iOS 17+) and Android Chrome PWA: return after 6 days with one use on day 3 stays signed in, return after 8 days shows the `idle` notice (SP-AC20)**; Redis restart and the `CONFIG GET` values (SP-AC21); Redis down (SP-AC23); the 429 case (SP-AC16); two BFF instances (SP-AB12) | `frontend-testing`, `backend-testing` | – | Every row PASS or a recorded finding | T15 |
| T17 | qa | QA | white box | `docs/qa/2026-12-23-session-persistence.md` → White box, Security review | `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | One row per SP-BR; no open high or medium finding | T16 |
| T18 | qa | QA | self-review | – | none (QA checklist) | – | Ledger row `self-review QA`; CODE review by another model family `APPROVED` | T17 |
| T19 | qa | QA | hand-off | `docs/qa/2026-12-23-session-persistence.md` → Sign-off | none (hand-off) | – | QA sign-off; `branch-finish`; end stop to the user | T18 |

Notes:
- N1 (rollout order, review d2-F1). Steps, in this order, recorded as the release checklist in T15:
  1. Run `migrate deploy` (additive: table, nullable column, backfill). The running old API keeps working.
  2. Replace **every** API instance with the new build in one step (stop the old instances, start the new ones; no rolling mix for `/api/auth/refresh`). A mixed window would let an old instance rotate without
     `rotation_attempt_hash`: a refresh answer lost in that window has no grace and ends the session (today's behavior). A short single-step cut-over keeps that window to seconds.
  3. Check the new API (`/api/auth/login` returns `sessionExpiresIn`; one refresh writes a hash).
  4. Only then deploy the BFF. The BFF sends `attemptId` and a new refresh body field that an old API may refuse (the request validator is strict, [Likely]); the BFF falls back to
     `refreshTokenExpiresIn` when `sessionExpiresIn` is absent, and sends `attemptId` only after step 3.
  5. The password route answer change needs both sides in one release: BE and FE merge together (contract lock, flow §6.2), and steps 2 and 4 run back to back.
  **Rollback (review round 3; data.md → Rollback).** The schema stays; a rollback never drops `auth_sessions` or `rotation_attempt_hash`. Steps: (R1) deploy the old **BFF** first (a new BFF on an old API
  may get 422 for `attemptId` on every refresh and sign everyone out); (R2) within minutes deploy the old **API**, or take both down together and bring both back; (R3) check one login and one refresh on the old build.
  Surviving sessions: every live family whose refresh answer was not lost in the window; sessions already ended stay ended (the refresh rows are the authority and every end writes both sides in one transaction);
  the absolute end holds because the refresh token expiry is inside the token. Not enforced while rolled back: the list, the step-up, and the 7-day idle (the old 30-day refresh applies).
  (R4, only for a security bug in the new build, the user decides) the fixed SQL step of data.md → Rollback revokes every family created or rotated since the release and stamps those accounts. **It runs between R1 and R2 and needs a drain:**
  stop and confirm down every new API instance, run the SQL, run the two zero-count checks, and only then start the old API (R2). Without the drain the step gives no guarantee (review d4-F1). The runbook marks the drain as mandatory.
  (R5, much later, only after 30 or more days on the old build) a **new** migration drops the column and the table. Roll-forward after a rollback is safe: the migration is re-runnable and a reconcile statement follows the backfill.
- N2 (existing sessions): the backfill gives every live family a row with `absolute_expires_at` = `started_at` + the current limit. A family older than the limit ends at its next refresh.
  Announce this to the employees of the first deployment: sessions older than 90 days sign in once.
- N3 (deployment requirement, ARC decision O1): the session Redis runs with AOF `everysec` and `maxmemory-policy noeviction` (SP-BR18). T15 writes it into
  `docs/testing/` and the ADR, with a release-checklist item that runs `CONFIG GET` for the three values (SP-AC21). T11 adds the fail-closed rule and the startup warning (SP-BR23).
  A production Redis that does not match blocks the release, not the build.
- N6 (idle 7 days): the Settings default is 7. The first release after the deploy signs in once every person who did not open the app for 7 days; the backfill
  (data.md → Migration) gives each live family the new limits. Announce it with N2.
- N7 (grace and reuse): T7 writes the table of `flow.md` → Why reuse detection stays whole as six test cases (SP-AC6, SP-AC7, SP-AC7a, SP-AC8, SP-AC24, SP-AC26, SP-AB18). The grace is bound to the retry by `attemptId`;
  a builder must not implement it as "accept the previous token" (review dq1-F1, dq2-F3).
- N8 (review round 1, `/tmp/next/f-sess.md`): all findings fixed in the docs; none rejected (ledger).
- N4 (security): the grace time is accepted risk R1. The ADR records it. Lowering the 60 s needs no migration.
- N5: T4 must not edit a `*.gen.*` file by hand. The BFF header name is an ARC decision.

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | PENDING | `feature/session-persistence` | `apps/api/migrations/`, `packages/contract/openapi/`, the generated files, `packages/shared/src/auth/` or `me/` (form schema) | `apps/api/internal/modules/`, `apps/web/` |
| be | PENDING | `feature/session-persistence-be` | `apps/api/internal/modules/{auth,me,user,rbac}/`, `apps/api/internal/platform/{auth,httpx/middleware}/`, `apps/api/internal/app/app.go` | `apps/web/`, `packages/` |
| fe | PENDING | `feature/session-persistence-fe` | `apps/web/src/lib/`, `apps/web/src/features/{auth,me}/`, `apps/web/src/app/(application)/me/`, `apps/web/src/test/`, `apps/web/src/routeTree.gen.ts` | `apps/api/`, `packages/` |
| docs | plan owner | `feature/session-persistence` | `docs/modules/auth/`, `docs/prd/README.md`, `docs/architecture/`, the plan ledger | `apps/`, `packages/` |
| qa | PENDING | `feature/session-persistence` | `docs/qa/2026-12-23-session-persistence.md`, `docs/reviews/` | `apps/`, `packages/`, `docs/modules/` |

## Execution Context

- Execution mode: `1 = Full execution` (start bundle 2026-12-23: user standing instruction "build everything, merge when CI is green")
- Transport: `Orca` (workers dispatched by the coordinator; import rules `/tmp/next/import-common.md`)
- Orchestrator: `orca_session_id:e1805c75-6c1a-462e-9602-94b262d30517`
- Doc author: `claude:claude-sonnet-5-5` (Orca worker, this draft)
- Doc reviewer: `codex` (another model family): DESIGN+PLAN rounds 1–5, inline slices, round 5 `APPROVED`
- Main executor: `claude:claude-sonnet-5-5` (Orca worker)
- Parallel executors: `be = PENDING; fe = PENDING` (set by the coordinator at the track dispatch)
- Code reviewer: `codex` (another model family; the auth change needs this review and a security review)
- Review cap: `PENDING`
- Finish: `PR into staging; merge when CI is green (user standing instruction 2026-12-23)`
- GitHub tracking: `PENDING`
- Team mode: `solo` (`bun run team:whoami`, 2026-12-23)
- Positions: `SA=solo developer; ARC=solo developer; BE=solo developer; FE=solo developer; QA=solo developer` (solo: the one developer)
- QA report: `docs/qa/2026-12-23-session-persistence.md`
- Contract SHA: `5f95fde2` (`feat(auth): lock the session persistence contract`)
- Fork SHA: `5f95fde2` (equals the Contract SHA: the plan has contract tasks, flow §6.1; `be` and `fe` fork from it)
- Base commit: `staging` merged at the start of this track (`git merge --no-ff origin/staging`, shared import platform PR #95 included)
- Environment per track: `contract = database hris_sess_contract(_test), Redis 6402 (apps/api/.env, .env.test); be and fe = PENDING`

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| contract lock | T4 | claude:sonnet-5-5 | `038707d6` → `5f95fde2` | `bun run --cwd packages/contract gate`; `bun run --cwd packages/shared gate`; `bun run --cwd apps/api gate`; `bun scripts/check-parity.ts --strict`; `bunx turbo run typecheck --filter=@hris/web`; `bun run --cwd apps/api typecheck` (`go build ./...`); `go test ./migrations/...` on a database clone (4 tests: backfill and reconcile and second run, constraints, guarded Down and roll-forward, security-rollback SQL with both zero-count checks) | 0 each | Migration `00034_auth_sessions.sql` (applied on `hris_sess_contract` and `hris_sess_contract_test`); spec, generated Go, TypeScript, and sqlc files; `platform/authsettings` (two sensitive keys, code default 7 and 90); header constant `HeaderClientUserAgent`; `RequestMeReauthSchema`; web `api-paths.ts` and `contract-types.ts` (L593). **Expected red until T8:** `internal/parity` (`TestTheMuxHasNoRouteThatTheContractLacks`, `TestEveryOperationAnswers401WithoutAToken`, `TestGuards`) fails only for the four new `me` routes that BE registers (`GET/DELETE /api/app/me/sessions`, `DELETE /api/app/me/sessions/{id}`, `POST /api/app/me/reauth`) |
| self-review ARC | T5 | claude:sonnet-5-5 | `ac59dcc2` → this commit | RFC 9700 and ASVS 5.0 V7 re-read from the official text (`curl` of `rfc9700.txt` and `0x16-V7-Session-Management.md`, `grep`) | 0 | README Practice fixed (RFC wording; ASVS 7.5.2 for ending sessions, 7.5.3 for act-as; 7.4.3, 7.3.1, 7.2.4 added). Consumers: `login`, `refresh`, `logout` = BFF `auth-session.server.ts` (T11); `me/password` answer `AuthSession` = BFF password server function (T11); `me/reauth`, `me/sessions` (list, end one, end all), act-as start = `features/me/sessions/` and the step-up dialog (T11, T12). Every new endpoint has a consumer |
| start bundle | – | claude:sonnet-5-5 | `ac59dcc2` → this commit | docs only | – | Mode 1 (Full execution), user standing instruction 2026-12-23. DESIGN+PLAN reviewed by codex rounds 1–5, round 5 `APPROVED`. User answers: 90-day maximum, 7-day idle, role change keeps the session, password change keeps the current device. Execution Context filled. PRD row `ready` → `planned` |
| discovery | T1 | claude:sonnet-5-5 | `b7bc70d9` → `c5e2c147` | docs only | – | README `SP` sections |
| design | – (flow, data, api) | claude:sonnet-5-5 | `c5e2c147` → `4f96e59e` | docs only | – | flow.md, data.md, api.md |
| design | T1b (ui.md) | claude:sonnet-5-5 | `62d3bc1b` → `f1862d10` | docs only | – | ui.md |
| review | DESIGN+PLAN round 4 | codex (reviewer); fix by claude:sonnet-5-5 | `e37d6038` → this commit | d4-F1 (high) | – | fixed (mandatory drain, two zero-count checks; data.md, N1 R4) |
| review | DESIGN+PLAN round 3 | codex (reviewer); fix by claude:sonnet-5-5 | `09534d77` → this commit | rollback order (high) | – | fixed (data.md Rollback, N1 R1–R5, T15) |
| review | DESIGN+PLAN round 2 | codex (reviewer); fix by claude:sonnet-5-5 | `76cdd8a7` → this commit | `/tmp/next/f5-sess.md`: d2-F1 | – | fixed (N1, data.md Migration) |
| review | DESIGN+PLAN round 1 | codex (reviewer); fixes by claude:sonnet-5-5 | `11c67df6` → this commit | `/tmp/next/f-sess.md`: dq0-F1, dq1-F1–F4, dq2-F1–F3 | – | all 8 fixed |
| discovery | T1 (Ready) | claude:sonnet-5-5 | `f1862d10` → this commit | docs only | – | README `SP Ready`, answers Q1–Q5, O1 |
| build fe | T11 | claude:sonnet-5-5 (fe worker) | `da6a6e38` → this commit | RED: `bun run --cwd apps/web test:logic` on 3 new lib test files (15+8 failed, notice suite missing module); GREEN: `bun run --cwd apps/web test:logic src/test/lib src/test/auth src/test/me`; `bun run --cwd apps/web typecheck:heap`; `bun run --cwd apps/web check:conventions`; `bun run --cwd apps/web check:arch` | 0 each | Tests: `lib/session-refresh.server` (SP-BR6 attemptId before call, same token and attemptId on retry and timeout, SP-AC9, SP-AC24, SP-AC25 outcomes 1–3, SP-BR24 stale token, SP-AC23, SP-AB17), `lib/session-call.refresh.server` (SP-AC12 BFF side, 401 → refresh once → retry once, no third call, 401 reason, 503 keeps session), `lib/session-call.password.server` (SP-BR10), `lib/session-guard.reasons.server`, `lib/session-notice`, `lib/session-redis-policy.server`, `lib/api.client-user-agent.server`, `auth/auth-session.persistence.server` (cookie Max-Age, fail-closed sign-in, attemptId in the refresh body), `auth/auth.handlers.session-reason`, `me/sessions/*`. Changed old tests for changed rules: `session.server.test` (refresh gets attemptId; transient failure is 503 `SESSION_BUSY`), `auth-session.push-logout.server.test` (attemptId in the body; the refresh after a 401 takes the lock). No lesson. Deviation: shell redirect with notice (`resolveShell`/`shellRedirect`) moves to T12 with the login enum |
| build fe | T12 | claude:sonnet-5-5 (fe worker) | `6124d809` → this commit | `bun run --cwd apps/web test:ui src/test/me src/test/auth` (15 files, 176 tests); `bun run --cwd apps/web test:logic src/test/lib src/test/auth src/test/me src/test/employee-shell src/test/layout` (98 files, 925 tests); `bun run --cwd apps/web typecheck:heap`; `check:conventions`; `check:arch`; verify-greps on the new files (no native control, no `title=`, no hex, no `z.coerce`) | 0 each | Skills loaded: `frontend-design`, `frontend-ui`, `frontend-forms`, `frontend-route`. Tests written before the code; the first run of the T12 tests came after the code (no separate RED output for T12, stated here). Tests: `me/sessions/sessions-card` (SP-AC13, SP-BR22, states), `sessions-dialogs` (SP-AC14, SP-AC15, SP-AB11; field only when `step_up_valid_until` is null or past; 401, 429, 403 `REAUTH_REQUIRED`, 404, DS-M07 lost answer), `sessions.format`, `profile.password-keeps-session` (SP-BR10, no logout after the change), `use.me.password-sessions`, `auth/login-notices` (SP-AC19, five notices, no number of days), `auth/shell.session-notice`. Docs: `docs/DESIGN.md` and `docs/design.rules.json` in one commit (glossary rows Sesi, Perangkat, Perangkat Aktif, Akhiri Sesi, Masuk/Keluar; verb Akhiri in DS-W01; Akhiri → diakhiri in DS-W11). Deviations: no separate route `app/(application)/me/sessions/`: `ui.md` puts the card on `/me` and `/account` (`MeProfilePage`), so the plan file list is superseded by `ui.md`; the profile page no longer calls `logout` after a password change; the act-as start dialog with a step-up field is not part of this task (`ui.md` has no screen for it; the BFF and `isReauthRequired` are ready). No lesson |
| security | T13 | claude:sonnet-5-5 (fe worker) | `43efd139` → this commit | `frontend-security-review` by hand (checklist 1–10); RED of F1: `bun run --cwd apps/web test:logic` on `auth-session.persistence.server` and `session-call.password.server` (2 failed); GREEN: `test:logic` `src/test/lib src/test/auth src/test/me` (87 files, 809 tests), `test:ui` `src/test/me src/test/auth`, `typecheck:heap` | 0 each | `docs/reviews/2026-12-23-session-persistence-fe-security.md`: 2 findings. F1 (should fix, fixed): an API session that no BFF session holds after a Redis write failure at sign-in and at the password change now gets a best-effort logout. F2 (nit, accepted): logout with Redis down fails loudly (fail closed). No token in browser code, no user text in the `notice` URL, redirect list fixed. Route-side items "verify after merge" (`RequireRecentAuth`, `ForbidActAs` in `modules/me`) go to the whole-branch CODE review |
| self-review FE | T13 | claude:sonnet-5-5 (fe worker) | `43efd139` → this commit | checklist of `frontend-security-review`; `bun run check:security -- --base 5f95fde2 --head HEAD` (the contract SHA, fe scope: 55 changed files) | 0: `security-quality: PASS (55 changed files, 1 security scope(s))`. Against the merge base with `origin/staging` (`c5337ded`) the scan exits 1 with only `Evidence is missing backend-security-review`: the branch holds the T4 contract commit that changes `apps/api`, and that evidence belongs to the `be` track (T9). Not an fe finding | Every AC and AB of T11 and T12 has a named test (see the T11 and T12 rows). FE hand-off needs the `be` track merged for the route-side checks; the track PR `feature/session-persistence-fe` → `feature/session-persistence` is T14 and waits for ARC (no push in this run) |
| build fe | T12 (gap, act-as step-up) | claude:sonnet-5-5 (fe worker) | `bf6d6d0b` → this commit | RED: `bun run --cwd apps/web test:ui src/test/me/act-as/act-as-start-step-up.test.tsx` (6 of 7 failed, exit 1); GREEN: `test:ui src/test/me/act-as src/test/me/sessions src/test/user/user-act-as-views.test.tsx` (7 files, 61 tests); `test:logic src/test/me src/test/user src/test/auth` (58 files, 475 tests); `typecheck:heap`; `check:conventions`; verify-greps (the only `title=` hit is the existing `ConfirmDialog` prop) | 0 except the RED run | Design Q4 (step-up before act-as start, SP-BR13, SP-AB9). New `features/me/sessions/use.step-up.ts` and `components/step-up-field.tsx`, shared by `EndSessionsDialog` and `ActAsStartConfirm`. The start dialog shows no field first; the API answers 403 `REAUTH_REQUIRED` with no side effect, the field appears, the next confirm calls `POST /me/reauth` and repeats the start once. Wrong password (401), 429, empty password, and other start failures are tested. The API `RequireRecentAuth` on `POST /me/act-as/session` is the authority (BE T8; verify after merge). No lesson |
| build be | T7 | BE worker | → `5f5fc23d` | `feat(auth): T7 device sessions in the service layer` | – | Session row at login, idle and absolute limits, refresh rotation with grace time |
| build be | T8 | BE worker | `5f5fc23d` → `a2b071e0` | `feat(auth): T8 device session routes and the step-up guard` | – | Sessions list, end one, end others, reauth; `RequireRecentAuth(5 min)` on both end routes and on act-as start (403 `REAUTH_REQUIRED`) |
| build be | T8b | BE worker | `a2b071e0` → `4b284bcc` | `feat(settings): T8b check the pair of session limits at save and at approval` | – | SP-AC5: 422 `VALIDATION_ERROR` with the issue `session_idle_exceeds_absolute` or `session_absolute_below_idle` |
| self-review BE | T9 | BE worker | `4b284bcc` → `25e2c437` | `backend-security-review`; evidence `docs/reviews/2026-12-23-session-persistence-be-security.md` (F1 fixed, scan PASS) | – | Scan output recorded in `25e2c437` |
| hand-off | T10 | ARC | `25e2c437` → `d9b65cc7` | merge of `feature/session-persistence-be` into `feature/session-persistence` | – | BE track merged |
| hand-off | T14 | ARC | `bf6d6d0b` → `17880a3f` | merge of `feature/session-persistence-fe` into `feature/session-persistence` (fe tasks T11–T13 in the rows above) | – | FE track merged |
| integration | O7 | ARC | `17880a3f` → `ef908737` | merge of `origin/staging` (PR 101 master data import); conflicts in `catalog_test.go`, `api.gen.go`, settings `queries.sql.go`; sqlc and the contract generators re-run | – | Migration `00034` stays above the staging maximum `00029`; no renumber |
