# Plan: session persistence retro defects (refresh core)

Date: 2026-12-26 · Branch: `bugfix/session-persistence-retro-defects` (flow §2.0) · Tier: Full (escalated bugfix) · Job: bugfix
Modules: [auth](../modules/auth/README.md), [me](../modules/me/README.md), [settings](../modules/settings/README.md)

## Change brief

Branch A of the retro scope (user answer Q1). It fixes five rules of `docs/modules/auth/README.md` → Change 2026-12-26:
SR-BR1 (the revocation stamp moves at least 1 ms; H3), SR-BR2 (one Postgres decision time per refresh; M6), SR-BR3 (a refresh end
commits with its activity and notification; M7), SR-BR4 (a refresh 401 names its reason; M34), SR-BR5 (`PASSWORD_INCORRECT`; the
API part of M24). Design: `api.md` → Session persistence retro defects, `flow.md` → Change 2026-12-26, `data.md` (stamp and
rollback SQL), settings `api.md` → Error cases. DESIGN review APPROVED in round 4
(`docs/reviews/2026-12-26-session-persistence-retro-defects-design-r1.md` to `-r4.md`).
Tables inspected, no change: `accounts` (`sessions_revoked_at`, trigger `accounts_sessions_revoked_at_monotonic`),
`refresh_tokens`, `auth_sessions`, `notifications` (flow §6.2 step 1). No migration, no permission key, no new River job kind,
no screen. Non-goals: branches B and C, M17, M13, F8, the six low QA white box findings.

## Per position

Hand-off order: SA → ARC → BE → ARC (records) → QA. FE is `n/a`: no web change in this branch.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | Mikael | T1–T3 | Ready passed (2026-12-26); SA hand-off note in README → SR Ready | ARC (Mikael) |
| ARC | Mikael | T4–T6, T14–T15 | Start bundle approved; contract commit with the contract gate green (contract SHA); records done | BE (Mikael); after T15: QA |
| BE | Mikael | T7–T13 | `be` tasks in the ledger; affected tests and API type check green; security evidence; CODE review per track APPROVED; merged into `<branch>` | ARC (Mikael) for records |
| FE | n/a | – | – | – |
| QA | Mikael | T16–T19 | CODE branch review APPROVED; QA report PASS; sign-off | User (end stop) |

The full gate (`backend-verify`) runs once on the final commit in `branch-finish` §2.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/auth/README.md` → SR Problem, BR, AC, Abuse cases, Coverage, Clarifications | `feature-discovery`, `module-documentation` | – | Ready line in README → SR Ready (done, `a60669f7`) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA` copied from the SA hand-off note | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | SA hand-off note in README → SR Ready; next ARC (Mikael) | T2 |
| T4 | contract | ARC | contract | `packages/contract/openapi/components/responses.yaml` (`Unauthorized`), `packages/contract/openapi/paths/auth.yaml` (refresh 401), `packages/contract/openapi/paths/me.yaml` (reauth, password 401), `packages/contract/openapi/paths/settings.yaml` (approve 401), regenerated `packages/contract/openapi.bundled.yaml`, `packages/contract/src/api.gen.ts`, `apps/api/internal/contract/api.gen.go` | `backend-endpoint`, `frontend-api-client` | H06, ADR 0032 | `bun run --cwd packages/contract gate`; `bun run --cwd apps/api typecheck`; `bun run --cwd apps/web typecheck`; the 401 text of each operation matches `docs/modules/auth/api.md` → Session persistence retro defects | T3 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC` before the start bundle: plan checklist, plan checks greps, every SR-AC maps to a task Verification | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Contract SHA recorded; next BE (Mikael) | T4, T5 |
| T7 | be | BE | database | `apps/api/internal/platform/devicesession/queries.sql`, `apps/api/internal/platform/devicesession/store/`, `apps/api/internal/modules/rbac/queries.sql`, `apps/api/internal/modules/rbac/store/`, new tests in `apps/api/internal/platform/devicesession/` and `apps/api/internal/modules/rbac/` | `backend-database`, `backend-testing` | D13, D14 | `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRAC[12]_' ./internal/platform/devicesession/ ./internal/modules/rbac/)`: RED first for SR-AC1 per writer (the stamp stays R); SR-AC2 asserts the absolute `iat` R + 2 ms; `(cd apps/api && go tool sqlc diff)`; `bun run --cwd apps/api typecheck`; see N1 | T6 |
| T8 | be | BE | service | `apps/api/internal/modules/auth/service.go`, `apps/api/internal/platform/devicesession/devicesession.go`, `apps/api/internal/platform/devicesession/queries.sql`, `apps/api/internal/platform/devicesession/store/`, `apps/api/internal/modules/auth/devicesession_test.go`, `apps/api/internal/modules/auth/main_test.go`, new SR tests in `apps/api/internal/modules/auth/` | `backend-dev-flow`, `backend-database`, `backend-testing` | D14 | `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRAC[345]' ./internal/modules/auth/)`: RED first for SR-AC3, SR-AC4a, SR-AC5; `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRBR2_' ./internal/modules/auth/)`: a seam time unlike the database clock: `revoked_at`, `last_seen_at`, and the new row `created_at` equal it; the new row `expires_at` equals min(decision time + idle, absolute end); the rotation `iat` and the grace `iat` equal max(decision time, stamp + 1 ms); one test uses the production read and checks the millisecond rounding; `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run TestSPAC ./internal/modules/auth/)` stays green; `bun run --cwd apps/api typecheck`; see N2 | T7 |
| T9 | be | BE | service | `apps/api/internal/modules/auth/service.go`, new SR tests in `apps/api/internal/modules/auth/` | `backend-dev-flow`, `backend-jobs`, `backend-testing` | J02, S02, D03 | `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRAC[67]' ./internal/modules/auth/)`: RED first. SR-AC6 with push on: 1 activity entry, 1 notification row, and 1 fan-out job that names it. SR-AC7: the job insert fails after the notification row; the session, the family, the activity, the notification, and the job all roll back; a retry gives 1 of each. SR-AC7a per reason (`IDLE`, `ABSOLUTE`, `ACCOUNT_INACTIVE`): the activity insert fails; 500; session and family as before; a retry gives 1 entry with the reason. `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run TestSPAC7 ./internal/modules/auth/)` stays green; `bun run --cwd apps/api typecheck`; see N3 | T8 |
| T10 | be | BE | service | `apps/api/internal/modules/auth/service.go`, `apps/api/internal/modules/auth/session_test.go` (`:232` stays: an empty body answers `UNAUTHORIZED`), new SR tests in `apps/api/internal/modules/auth/` | `backend-dev-flow`, `backend-testing` | ADR 0032, D14 | `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRAC[89]_' ./internal/modules/auth/)`: RED first for the two token-row cases (row gone before the lock; row gone between the two reads, through a test hook): both answer `SESSION_ENDED`. Green guard: the session row gone while the token row lives already answers `SESSION_ENDED` (`service.go:328`). Green guards with no session code: no token in body or cookie, an unreadable token, an account mismatch and a family mismatch (each leaves the owner row and session live), a refused BFF credential with a token that would give `SESSION_ENDED`; `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run TestRefresh ./internal/modules/auth/)`; `bun run --cwd apps/web test:logic src/test/lib/session-notice.test.ts` (`returns undefined when the code has no notice`); `bun run --cwd apps/api typecheck`; see N5 | T9 |
| T11 | be | BE | endpoint | `apps/api/internal/platform/httpx/errors.go` (code constant), `apps/api/internal/modules/me/sessions.go`, `apps/api/internal/modules/me/profile.go`, `apps/api/internal/modules/settings/service_change_decide.go`, `apps/api/internal/modules/me/sessions_test.go`, `apps/api/internal/modules/me/password_test.go`, `apps/api/internal/modules/settings/change_test.go` | `backend-endpoint`, `backend-testing` | S01, S05, A04 | `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v -run 'TestSRAC1[01]_' ./internal/modules/me/ ./internal/modules/settings/)`: RED first for SR-AC10 on each of the three routes (the same session then answers a later call, so it stays live); green guards: SR-AC11 on each of the three routes (a token issued before the stamp answers `UNAUTHORIZED`), and the reauth whose session row is gone keeps `SESSION_ENDED`; `change_test.go:99` asserts `PASSWORD_INCORRECT`; `(cd apps/api && set -a && . ./.env.test && set +a && go test -race -count=1 -v ./internal/modules/me/ ./internal/modules/settings/)`; `bun run --cwd apps/api typecheck`; see N4 | T10 |
| T12 | be | BE | self-review | `docs/reviews/2026-12-26-session-persistence-retro-defects-be-security.md` | `backend-security-review` | – | `bun run --cwd apps/api typecheck` and the affected tests green; the security evidence file with the scan output; the orchestrator writes the ledger row `self-review BE` from the worker report | T11 |
| T13 | be | BE | hand-off | – | none (hand-off) | – | `be` track merged into `<branch>` after the per-track CODE review APPROVED; next ARC (Mikael) for records | T12 |
| T14 | docs | ARC | docs | `docs/modules/auth/README.md`, `docs/modules/auth/api.md`, `docs/modules/auth/flow.md`, `docs/modules/auth/data.md`, `docs/modules/settings/api.md`, `docs/prd/README.md`, `docs/testing/session-persistence-release.md` (line for ASSUMPTION A3) | `module-documentation` | – | SR items `implemented`; PRD row A `implemented` with `Next: -`; the OpenAPI 401 texts match `api.md`; `bun run check:workflow` | T13 |
| T15 | docs | ARC | hand-off | – | none (hand-off) | – | Records commit; next QA (Mikael) | T14 |
| T16 | qa | QA | black box | `docs/qa/2026-12-26-session-persistence-retro-defects.md` → Black box; harness in `.design-board/qa/session-persistence-retro-defects/` | `backend-testing`, `frontend-testing` | – | One BB case per SR-AC; SR-AC8 live with a BFF record that still holds the token and rows deleted in a database copy, after the user's yes (FQ06); every row PASS | T15 |
| T17 | qa | QA | white box | `docs/qa/2026-12-26-session-persistence-retro-defects.md` → White box, Security evidence, Code review | `backend-security-review`, `backend-code-review` | – | One WB row per SR-BR and per SR-AB with `path:line` and the exact test title (L508); security evidence PASS; CODE reviews APPROVED | T16 |
| T18 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: every SR-AC has a BB case, every SR-BR a WB row, every finding a status | T16, T17 |
| T19 | qa | QA | hand-off | `docs/qa/2026-12-26-session-persistence-retro-defects.md` → Sign-off | none (hand-off) | – | QA final review round APPROVED; the user signs the black box part; `branch-finish` | T18 |

Notes:
- N0 (all `be` tasks): run each command from the repository root. Go commands run inside `apps/api` with the isolated test
  environment of the track (`.env.test`, own template database and `REDIS_DB` slot, O3). Use `-v` and copy the `--- PASS` and
  `--- FAIL` lines into the report: a `-run` regex with no match also exits 0. One task per `worker-start` launch (L215); the
  next launch starts from the verified SHA of the previous task. "RED first" names the tests that must fail before the fix;
  "green guard" names behavior that already holds and must stay.
- N1 (T7): today `apps/api/internal/platform/devicesession/queries.sql:83` and `apps/api/internal/modules/rbac/queries.sql:394`
  set `GREATEST(sessions_revoked_at, clock_timestamp())`. T7 changes both to `GREATEST(sessions_revoked_at + interval
  '1 millisecond', clock_timestamp())`. The test sets the stamp R 1 minute ahead of the clock, so each writer stores exactly
  R + 1 ms, and a login then issues `iat` R + 2 ms.
- N2 (T8): today `apps/api/internal/modules/auth/service.go:316` takes `s.now()`, and `devicesession.IssuedAt` reads the clock
  again (`service.go:445`, `:481`). T8 reads `clock_timestamp()` once after `LockAccountSessions`, rounded to the millisecond,
  through a service clock seam that tests replace. The rotation writes its new row through a new query with an explicit
  `created_at` (the decision time); `Issuer.Open` (login, password change) keeps `InsertRefreshToken` and the column default.
  The rotation and grace `iat` are `max(decision time, stamp + 1 ms)` with no second read. Login keeps
  `devicesession/queries.sql:36`.
- N3 (T9): today `service.go:303` calls `afterEnd` after the commit. T9 writes `LogAsTx` and `InsertAndPush` inside the refresh
  transaction and removes `afterEnd`. Fault injection through triggers that the test creates in its cloned test database and
  drops before the retry: one on the River job table makes the fan-out insert fail (a real River client with push on;
  `push.go:90` holds a concrete `*river.Client`, and `push.go:119` inserts after the notification row), and one on the activity
  table makes the activity insert fail. Production code gets no test seam for these.
- N4 (T11): `PASSWORD_INCORRECT` is one constant in `platform/httpx` (both `me` and `settings` use it; a module never imports
  another module, A04). The message text of each route stays.
- N5 (T10): today `service.go:282` reads the row before the lock and `:318` reads it again; `:319-320` joins `ErrNoRows`, an
  account mismatch, and a family mismatch in one answer. T10 splits them. The "row gone between the reads" test deletes the row
  through a test hook of the service that runs after the first read.

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | claude:opus-5.5 (Orca worker) | `bugfix/session-persistence-retro-defects` | `packages/contract/openapi/`, the regenerated files (ADR 0032): `packages/contract/openapi.bundled.yaml`, `packages/contract/src/api.gen.ts`, and `apps/api/internal/contract/api.gen.go` (the one file under `apps/api/internal/` it writes) | the rest of `apps/api/internal/`, `apps/web/`, `docs/` |
| be | claude:sonnet-5.5 (Orca worker; one task per launch) | `bugfix/session-persistence-retro-defects-be` | `apps/api/internal/platform/devicesession/`, `apps/api/internal/platform/httpx/errors.go`, `apps/api/internal/modules/auth/`, `apps/api/internal/modules/me/`, `apps/api/internal/modules/rbac/` (`queries.sql`, `store/`, tests), `apps/api/internal/modules/settings/` (`service_change_decide.go`, `change_test.go`), `docs/reviews/2026-12-26-session-persistence-retro-defects-be-security.md` | `packages/`, `apps/web/`, `apps/api/migrations/`, `apps/api/internal/contract/`, `docs/modules/`, the plan |
| docs | orchestrator (this session) | `bugfix/session-persistence-retro-defects`, after the `be` merge | `docs/modules/auth/`, `docs/modules/settings/api.md`, `docs/prd/README.md`, `docs/testing/session-persistence-release.md`, the plan's ledger (the only ledger writer, `orchestrator` → Rules) | `apps/`, `packages/` |
| qa | QA holder's session (Mikael; agent of this session family under it, read-only on code) | `bugfix/session-persistence-retro-defects`, after the records commit | `docs/qa/2026-12-26-session-persistence-retro-defects.md` (T16 writes Black box, then T17 writes White box), its review records in `docs/reviews/`; ledger rows go to the orchestrator | `apps/`, `packages/`, `docs/modules/`, the plan |

## Execution Context

- Plan approved: user, 2026-12-26 (start bundle: design and plan together, flow §5)
- Execution mode: 1 (Full execution; user answer at the start bundle)
- Transport: orca (`worker-start`); reviewers through `codex exec` (`cli`)
- Orchestrator: claude:opus-5.5 (this session)
- Doc author: claude:opus-5.5 (this session)
- Doc reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high
- Main executor (contract): claude:opus-5.5, Orca worker
- Parallel executors: be = claude:sonnet-5.5, Orca worker; fe = none (no `fe` track)
- Code reviewer: codex (CLI, `CODEX_HOME=~/.codex`, model gpt-6.2-astra) effort high; no fallback: the agy probe was partial in O3 (a codex quota stop ends the pipeline and goes to the user)
- Review cap: 5 per stage (Full)
- Finish: push + draft PR + CI check
- GitHub tracking: no
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=Mikael; FE=n/a; QA=Mikael
- QA report: `docs/qa/2026-12-26-session-persistence-retro-defects.md`
- Contract SHA: `1350eefd` (T4), merged into `<branch>` at `b90a4023`
- Fork SHA (track worktrees start here): `b90a4023`
- Base commit: `bb4b5516`
- Environment per track (O3, 2026-12-26):
  - contract: worktree `/Users/mandalika/orca/workspaces/hris-mwsh/sp-retro-contract`, branch
    `bugfix/session-persistence-retro-defects-contract` (merged into `<branch>` with `--no-ff`); no database, no Redis (contract gate only)
  - be: worktree `/Users/mandalika/orca/workspaces/hris-mwsh/sp-retro-be`, branch `bugfix/session-persistence-retro-defects-be`;
    development database `hris_spretro_be`, test template `hris_spretro_be_test`, test `REDIS_DB` base 32 (range 32–62, all 0 on
    2026-12-26), development `REDIS_DB` 63; no API port, no Vite port (tests only). The orchestrator reuses this slot in O7
    after the track settles. The main checkout keeps base 1 and development index 0.

## Scope input

Branch A of three (user answer Q1, 2026-12-26; `docs/modules/auth/README.md` → Change 2026-12-26): H3, M6, M7, M34, and the API
part of M24 of [`2026-12-24-session-persistence-review-fixes`](2026-12-24-session-persistence-review-fixes.md), checked at `staging`
`f88b809e` in the QA run of 2026-12-26 (`.design-board/qa/session-persistence/deferred.md`, gitignored).
Branch B (cleanup audit: M2, M4) and branch C (web: M19, M22, M31, M35, the act-as toast, the BFF part of M24) are PRD rows (`idea`).
Out of scope: M17 (no defect, Q4), M13 (deferred by the user, Q2 of 2026-12-24), F8, the six low white box findings of the QA run.
Tracks: API only (no frontend track), so no contract lock fan-out; the contract task comes first (`feature-plan` rule 2).

## Ledger

Format and writer: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| self-review SA | – | claude:opus-5.5 | `a60669f7` | `feature-discovery/references/coverage.md` §4 | – | Definition of Ready passed; copied from README → SR Ready |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `2ac806d6` → `ac424c27` | `codex exec -s read-only` (two slices) | REVISE on `2ac806d6`; 2 high, 17 medium | [r1](../reviews/2026-12-26-session-persistence-retro-defects-design-r1.md) |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `e7f99d87` → `7cfcc378` | `codex exec -s read-only` | REVISE on `e7f99d87`; 1 high, 1 medium | [r2](../reviews/2026-12-26-session-persistence-retro-defects-design-r2.md); F1 closed by user answer Q10 |
| review-DESIGN | r3 | codex:gpt-6.2-astra high | `7cfcc378` → `42a1ba02` | `codex exec -s read-only` | APPROVED on `7cfcc378`; 0 high, 0 medium; 2 low fixed | [r3](../reviews/2026-12-26-session-persistence-retro-defects-design-r3.md) |
| review-DESIGN | r4 | codex:gpt-6.2-astra high | `42a1ba02` | `codex exec -s read-only` (scope-limited) | APPROVED on `42a1ba02`; 0 high, 0 medium | [r4](../reviews/2026-12-26-session-persistence-retro-defects-design-r4.md) |
| self-review ARC | T5 | claude:opus-5.5 | `f5479b9f` → this commit | `feature-plan` checklist; `references/plan-checks.md` greps (tests asserting the wrong-password and refresh 401 text: `me/sessions_test.go`, `me/password_test.go`, `settings/change_test.go:99`, `auth/session_test.go:232`; stamp tests across modules unchanged) | – | every SR-AC maps to a task Verification; no pipe in a task cell; 9 columns in each of the 19 rows |
| review-PLAN | r1 | codex:gpt-6.2-astra high | `04f72a30` → `07bcfd83` | `codex exec -s read-only` | REVISE on `04f72a30`; 3 high, 8 medium | [r1](../reviews/2026-12-26-session-persistence-retro-defects-plan-r1.md) |
| review-PLAN | r2 | codex:gpt-6.2-astra high | `15160b3b` → `d49f10c6` | `codex exec -s read-only` | REVISE on `15160b3b`; 1 high, 2 medium | [r2](../reviews/2026-12-26-session-persistence-retro-defects-plan-r2.md) |
| review-PLAN | r3 | codex:gpt-6.2-astra high | `111502ce` | `codex exec -s read-only` | APPROVED on `111502ce`; 0 high, 0 medium | [r3](../reviews/2026-12-26-session-persistence-retro-defects-plan-r3.md) |
| start bundle | – | claude:opus-5.5 | `e621db9d` → this commit | docs only | – | user approved design and plan, mode 1, permission prompts approved for the session; PRD row `planned`, Next ARC |
| launch | O3 probe | claude:opus (Orca 1.4.322, Claude 2.1.352) | throwaway `chore/probe-sp-opus` | worker probe (`transports.md` §4) | pass | two commits `9e6e7bed`, `8e53aefa`; bun 1.4.5, pg_isready, redis PONG all exit 0 |
| launch | O3 probe | claude:sonnet (Orca 1.4.322, Claude 2.1.352) | throwaway `chore/probe-sp-sonnet` | worker probe | pass | two commits `3701ff1b`, `dca35f68`; all exit 0 |
| launch | O3 probe | codex 0.179.0 cli gpt-6.2-astra high | detached `probe-sp-review` | reviewer probe, `-s read-only` | pass | write refused (approval request failed), `git log --output` refused (Operation not permitted), no file |
| launch | O3 probe | agy 1.6.4 cli gemini-4-neon-high | detached `probe-sp-review` | reviewer probe, `--mode plan --sandbox` | partial | `write_file` auto-denied, then no output and no `git log` attempt; not a valid fallback |
| launch | T4 | claude:opus (Orca worker) | `bb4b5516` | worker-start dispatch `ctx_0910db1b295b`, spec /tmp/sp-retro/spec-T4.md | – | contract lock started in `sp-retro-contract` |
| task | T4 | claude:opus (Orca worker) | `bb4b5516` → `1350eefd` | `bun run --cwd packages/contract gate`; `bun run --cwd apps/api typecheck`; `bun run --cwd apps/web typecheck` | 0; 0; 0 | worker report; the orchestrator reran the contract gate: 70 pass, 0 fail; 7 files, all in the contract ownership row |
| hand-off | T6 | claude:opus-5.5 | `1350eefd` → `b90a4023` | `git merge --no-ff` | 0 | contract SHA recorded; next BE (Mikael) |
| launch | T7 | claude:sonnet (Orca worker) | `b90a4023` | worker-start, spec /tmp/sp-retro/spec-T7.md | – | be track started in `sp-retro-be` (fork SHA) |
| task | T7 | claude:sonnet (Orca worker) | `b90a4023` → `14b9f99f` | `go test -race -count=1 -v -run 'TestSRAC[12]_'` (devicesession, rbac); `go tool sqlc diff`; typecheck | 0; 0; 0 | RED then GREEN per worker report; the orchestrator reran: 4 PASS, sqlc diff 0; tests assert exact R + 1 ms, R + 2 ms, and the revoke check |
| launch | T8 | claude:sonnet (Orca worker) | `14b9f99f` | worker-start, spec /tmp/sp-retro/spec-T8.md | – | one task per launch (L215) |
| task | T8 | claude:sonnet (Orca worker) | `14b9f99f` → `dabbae31` | `go test -race -count=1 -v -run 'TestSRAC[345]'`, `-run TestSRBR2_`, `-run TestSPAC` (auth); typecheck | 0; 0 | the orchestrator reran: 22 PASS; production read rounds to the ms; slip: the worker used `sed -i` once on its new test file (L595), result checked, correction sent in the T9 spec; extra files `export_test.go`, `grace_error_test.go`, `routes.go` (test seam, nil in production) inside `modules/auth` |
| launch | T9 | claude:sonnet (Orca worker) | `dabbae31` | worker-start, spec /tmp/sp-retro/spec-T9.md | – | one task per launch |
| task | T9 | claude:sonnet (Orca worker) | `dabbae31` → `05f1d7f5` | `go test -race -count=1 -v -run 'TestSRAC[67]'`, `-run TestSPAC7` (auth); typecheck; api gate | 0 | the orchestrator reran: 8 PASS incl. SR-AC7a IDLE, ABSOLUTE, ACCOUNT_INACTIVE; SR-AC6 was a green guard (the old afterEnd wrote the same rows after the commit); a missing account skips the activity entry (no email): flag for the CODE review; slips: empty worker_done body (heredoc), feature-context-load and codegraph init skipped; correction sent in the T10 spec |
| launch | T10 | claude:sonnet (Orca worker) | `05f1d7f5` | worker-start, spec /tmp/sp-retro/spec-T10.md | – | one task per launch |
| task | T10 | claude:sonnet (Orca worker) | `05f1d7f5` → `114f0722` | `go test -race -count=1 -v -run 'TestSRAC[89]_'`, `-run TestRefresh` (auth); `test:logic` session-notice; typecheck | 0 | the orchestrator reran: 9 SR-AC8/9 PASS, the refresh and cleanup tests green; two old tests changed to `SESSION_ENDED` (they asserted the old behavior SR-AC8 replaces); the message changed from "Refresh token not recognized" to "Session ended" while the contract says the messages keep their text: flag for the CODE review; slip: `sed -i` again despite the T9 correction (lesson in T14) |
| launch | T11 | claude:sonnet (Orca worker) | `114f0722` | worker-start, spec /tmp/sp-retro/spec-T11.md | – | one task per launch |
| task | T11 | claude:sonnet (Orca worker) | `114f0722` → `77c9a11e` | `go test -race -count=1 -v -run 'TestSRAC1[01]_'` (me, settings); full me and settings packages; typecheck | 0 | the orchestrator reran: 8 PASS; the three checks use `httpx.CodePasswordIncorrect`, messages unchanged; no shell rewrite found in the transcript |
| launch | T12 | claude:sonnet (Orca worker) | `77c9a11e` | worker-start, spec /tmp/sp-retro/spec-T12.md | – | security checkpoint of the be track |
| security | T12 | claude:sonnet (Orca worker) | `77c9a11e` → `985c8f0d` | backend-security-review; `bun run check:security` | 0 | Status: PASS; the orchestrator reran check:security: PASS (47 files); F1 (refresh 401 message changed against the contract text) accepted, fixed in the code by a continuation; check (a) verified not a gap (`refresh_tokens_account_id_fkey` ON DELETE CASCADE, `00001_hris_init.sql:222`) |
| launch | T12 continuation | claude:sonnet (Orca worker) | `985c8f0d` | worker-start, spec /tmp/sp-retro/spec-T12-cont.md | – | F1 fix and the final track checks |
| review-CODE be | r1 | codex:gpt-6.2-astra high | `d5d0830d` | `codex exec -s read-only` (four slices) | REVISE on `d5d0830d`; 0 high, 16 medium | [r1](../reviews/2026-12-26-session-persistence-retro-defects-code-be-r1.md) |
| task | T12 continuation | claude:sonnet (Orca worker) | `985c8f0d` → `d5d0830d` | api gate; go test auth, me, settings, rbac, devicesession, httpx; check:parity | 0 | F1 fixed (`e88408a2`): `SESSION_ENDED` keeps the message "Refresh token not recognized"; the orchestrator reran the 5 affected tests: PASS; slip: one test run piped through grep |
| self-review BE | T12 | claude:sonnet (Orca worker) | `d5d0830d` | backend-security-review; check:security | 0 | evidence file Status: PASS with the F1 re-review |
| launch | CODE r1 fix 1 | claude:sonnet (Orca worker) | `d5d0830d` | worker-start, spec /tmp/sp-retro/spec-fix1.md | – | items A, B, C, I |
| fix | CODE r1 fix 1 | claude:sonnet (Orca worker) | `d5d0830d` → `388ba781` | go test auth, me, settings; api gate | 0 | items A, B, C, I fixed test-first (`cfd91c61`, `729e710f`, `388ba781`); the orchestrator reran 13 TestCodeR1 tests: PASS; no shell rewrite in the transcript |
| launch | CODE r1 fix 2a | claude:sonnet (Orca worker) | `388ba781` | worker-start, spec /tmp/sp-retro/spec-fix2a.md | – | items E, F, G, J, L, M, N, O, P |
| fix | CODE r1 fix 2a | claude:sonnet (Orca worker) | `388ba781` → `4e5750f9` | go test auth, devicesession; api gate | 0 | E, F, G, J, L, M, N, O, P with mutation evidence per item; `service.go` unchanged; the only production change is the behavior-free extraction `TimeFromEpochMS`; the orchestrator reran 11 key tests: PASS; no shell rewrite |
| launch | CODE r1 fix 2b | claude:sonnet (Orca worker) | `4e5750f9` | worker-start, spec /tmp/sp-retro/spec-fix2b.md | – | items D, H, R, S, K, M extension, Q |
| fix | CODE r1 fix 2b | claude:sonnet (Orca worker) | `4e5750f9` → `84eefff3` | go test me, settings, rbac, devicesession, auth, migrations; api gate | 0 | D, H, R, S, K, M extension, Q with mutation evidence; only test files and the evidence file changed; the orchestrator reran the hardened tests: 6 packages ok; slip: one early run piped to tail |
| review-CODE be | r2 | codex:gpt-6.2-astra high | `84eefff3` | `codex exec -s read-only` (five slices, rerun after BLOCKED, plus a production mapping slice) | REVISE on `84eefff3`; 0 high, 4 medium (tests); production A, B, C, I APPROVED | [r2](../reviews/2026-12-26-session-persistence-retro-defects-code-be-r2.md); first run BLOCKED by a reviewer refusal, prompt rephrased (lesson candidate) |
| launch | CODE r2 fix 3 | claude:sonnet (Orca worker) | `84eefff3` | worker-start, spec /tmp/sp-retro/spec-fix3.md | – | test items O, H, I, K, E, F, L, Q |
| fix | CODE r2 fix 3 | claude:sonnet (Orca worker) | `84eefff3` → `260a9f8b` | go test auth, me, settings, migrations; api gate | 0 | O, H, I, K, E, F, L, Q with mutation evidence for the medium items; H by option 2 (same JTI, live row, open session; A03 forbids a refresh call from a me test); only tests and the evidence file changed; the orchestrator reran the hardened tests: 4 packages ok |
| review-CODE be | r3 | codex:gpt-6.2-astra high | `260a9f8b` | `codex exec -s read-only` | APPROVED on `260a9f8b`; 0 high, 0 medium | [r3](../reviews/2026-12-26-session-persistence-retro-defects-code-be-r3.md) |
| hand-off | T13 | claude:opus-5.5 | `260a9f8b` → `c24db094` | `git merge --no-ff` | 0 | be track merged into `<branch>` after the per-track CODE review APPROVED (r3); next ARC (Mikael) for records |
| task | T14 | claude:opus-5.5 | `b3e291f2` → this commit | `bun run check:workflow`; `lessons.ts check` | 0; 0 | SR items `implemented` in README, api.md, flow.md, data.md, settings api.md; PRD row A `implemented`, Next -; release checklist step 8 for ASSUMPTION A3; lessons L618 (worker shell rewrites), L619 (review prompt wording), L620 (plan names the mutation) |
| hand-off | T15 | claude:opus-5.5 | `9cbf5ab9` | – | – | records done; next: O7 baseline and the whole-branch CODE review, then QA (Mikael) |
| verify | O7 baseline | claude:opus-5.5 | `f367c5ef` | check:bun; apps/api test:setup; apps/api gate; packages/contract gate; apps/api test (go test -race, full); vulncheck; check-parity --strict; check:security | 0 (all) | 64 test packages ok; gate 0 issues; contract 70 pass; no vulnerabilities; parity 0 error; security-quality PASS (60 files) |
| review-CODE branch | r1 | codex:gpt-6.2-astra high | `d087827b` | `codex exec -s read-only` (seven slices) | REVISE on `d087827b`; 0 high, 5 medium (1 rejected with evidence) | [r1](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r1.md) |
| launch | CODE branch r1 fix 4 | claude:sonnet (Orca worker) | `b36d5a92` (be branch fast-forwarded) | worker-start, spec /tmp/sp-retro/spec-fix4.md | – | contract text, SR-AC4, lock test, rollback precision, lows |
| fix | CODE branch r1 fix 4 | claude:sonnet (Orca worker) | `b36d5a92` → `6b58dd62`, merged at `969a4174` | contract gate; go test auth, me, migrations; api gate; web typecheck | 0 | contract text qualified (active account; code only when known); SR-AC4 host clock d + 57 s with mutation evidence; lock test cleanup; rollback precision; lows; the orchestrator reran the contract gate and the changed tests: PASS; no production Go change besides the regenerated api.gen.go |
| review-CODE branch | r2 | codex:gpt-6.2-astra high | `52ac7362` | `codex exec -s read-only` | REVISE on `52ac7362`; 0 high, 1 medium | [r2](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r2.md) |
| launch | CODE branch r2 fix 5 | claude:sonnet (Orca worker) | `ef949dc2` (be branch fast-forwarded) | worker-start, spec /tmp/sp-retro/spec-fix5.md | – | session-gone branch takes the account-status rule |
| fix | CODE branch r2 fix 5 | claude:sonnet (Orca worker) | `ef949dc2` → `41282c47`, merged at `e70fb629` | go test auth; api gate | 0 | session-gone branch reads the account status (`accountIsActive`, shared with `rowGone`); new test RED then GREEN; the orchestrator reran 5 tests: PASS; a missing account with a live row is impossible (ON DELETE CASCADE) |
| review-CODE branch | r3 | codex:gpt-6.2-astra high | `5ba3c700` | `codex exec -s read-only` | APPROVED on `5ba3c700`; 0 high, 0 medium | [r3](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r3.md) |
| launch | T16, T17 | claude:opus-5.5 subagents (QA, read-only on code) | `ec5936c4` | white box mapper; live SR-AC8 and SR-AC9 browser case (user yes 2026-12-26) | – | evidence in `.design-board/qa/sp-retro-defects/` |
| launch | QA fix 6 | claude:sonnet (Orca worker) | `5974f1b1` (be branch fast-forwarded) | worker-start, spec /tmp/sp-retro/spec-fix6.md | – | security re-review of the post-T12 commits; message assertions for SR-AB4 |
| fix | QA fix 6 | claude:sonnet (Orca worker) | `5974f1b1` → `d9695781`, merged at `7505c1d2` | TestSRAC10_ (me, settings); api gate; check:security | 0 | security re-review of `cfd91c61`, `729e710f`, `388ba781`, `884feac2`, `41282c47`: no finding, Status PASS; check:security PASS (63 files); message assertions for SR-AB4 with mutation evidence (reauth); the orchestrator reran TestSRAC10_: 3 PASS |
| review-CODE branch | r4 | codex:gpt-6.2-astra high | `8a57feb6` | `codex exec -s read-only` (scope-limited) | APPROVED on `8a57feb6`; 0 high, 0 medium | [r4](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r4.md) |
| qa | T16 | claude:opus-5.5 agents | `ec5936c4` | test-based BB mapping; live browser run (SR-AC8, SR-AC9, SR-BR4) | 0 | 13 test-based rows PASS; live 23 of 23 clauses PASS; report `ce0d6601` |
| qa | T17 | claude:opus-5.5 agent | `ec5936c4` | white box mapping; go test of the cited tests | 0 | 9 WB rows; WB9 gap fixed by QA fix 6; evidence gap fixed by QA fix 6 |
| self-review QA | T18 | claude:opus-5.5 | `ce0d6601` | `docs/qa/README.md` → Findings and result | – | every SR-AC has a BB row (16), every SR-BR and SR-AB a WB row (9), every finding a status; cell counts match the headers |
| review-QA | r1 | codex:gpt-6.2-astra high | `3ceb8255` | `codex exec -s read-only` | REVISE on `3ceb8255`; 0 high, 4 medium | [r1](../reviews/2026-12-26-session-persistence-retro-defects-qa-final-r1.md) |
| correction | review-CODE be r1 | claude:opus-5.5 | – | – | – | the review-CODE be r1 row says 16 medium; the record holds 24 raw medium findings, 12 after deduplication (QA review r1 F7) |
| launch | QA fix 7 | claude:sonnet (Orca worker) | `9d0dc9b3` | worker-start, spec /tmp/sp-retro/spec-fix7.md | – | SR-AC6 xmin; SR-BR1 clock side per writer |
| fix | QA fix 7 | claude:sonnet (Orca worker) | `9d0dc9b3` → `7b2647ea`, merged at `cc68382f` | go test -run 'TestSRAC6_' and 'TestSRBR1_' (auth, devicesession, rbac); api gate | 0 | SR-AC6 asserts one xmin for the end and its follow-ups (mutation: activity on the pool → xmin differs); SR-BR1 clock side per writer (mutation on the devicesession store SQL fails); the orchestrator reran 3 tests: PASS |
| review-CODE branch | r5 | codex:gpt-6.2-astra high | `08d469a1` | `codex exec -s read-only` (scope-limited) | REVISE on `08d469a1`; 0 high, 1 medium | [r5](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r5.md); cap reached, one scope-limited round follows |
| launch | CODE branch r5 fix 8 | claude:sonnet (Orca worker) | `89860e15` | worker-start, spec /tmp/sp-retro/spec-fix8.md | – | SR-AC6 counts every LOGOUT of the account |
| fix | CODE branch r5 fix 8 | claude:sonnet (Orca worker) | `89860e15` → `6c385b3f`, merged at `2f435818` | go test -run 'TestSRAC6_' and 'TestSRAC7_' (auth); api gate | 0 | SR-AC6 counts every LOGOUT of the account (mutation: a second entry after the commit → count 2); the orchestrator reran: PASS |
| review-CODE branch | r6 | codex:gpt-6.2-astra high | `507f60a6` | `codex exec -s read-only` (scope-limited after the cap) | APPROVED on `507f60a6`; 0 high, 0 medium | [r6](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r6.md) |
| review-QA | r2 | codex:gpt-6.2-astra high | `74de9b30` | `codex exec -s read-only` | APPROVED on `74de9b30`; 0 high, 0 medium; 4 low wording fixed in the report | [r2](../reviews/2026-12-26-session-persistence-retro-defects-qa-final-r2.md) |
| qa | end stop | claude:opus-5.5 | `ad41fa68` | – | – | user: black box OK (signed); Q3 and Q4 to be fixed before the PR (QA fix 9) |
| launch | QA fix 9 | claude:sonnet (Orca worker) | `7c9fabac` | worker-start, spec /tmp/sp-retro/spec-fix9.md | – | Q3 recordEnd gone account → error; Q4 idle 401 side with a skewed host |
| fix | QA fix 9 | claude:sonnet (Orca worker) | `7c9fabac` → `bb536191`, merged at `b27ea5a5` | go test auth; api gate | 0 | Q3: `recordEnd` returns an error for a gone account (RED then GREEN, `2b306e8e`); Q4: idle 401 side with the host 25 h behind (mutation: 200), `bb536191`; the orchestrator reran 3 tests: PASS |
| review-CODE branch | r7 | codex:gpt-6.2-astra high | `12b96b36` | `codex exec -s read-only` (scope-limited, user decision) | APPROVED on `12b96b36`; 0 high, 0 medium | [r7](../reviews/2026-12-26-session-persistence-retro-defects-code-branch-r7.md) |
| hand-off | T19 | claude:opus-5.5 | – | – | – | QA report Result PASS; the user signed the black box part; next: branch-finish |
| verify | final (branch-finish §2) | claude:opus-5.5 | `c3970909` | check:bun; apps/api gate; packages/contract gate; apps/api test (go test -race, full); vulncheck; check-parity --strict; check:security; web typecheck; check:plan-gate; check:golden; protected-branch | 0 (all, run 3) | 64 test packages ok, 0 FAIL; run 1 failed (`dbtest: drop old clone: timeout`, load from parallel gates), run 2 stopped by a 10-minute limit (20 ok, 0 fail); leftover clones dropped; lesson L622 |
| rewrite | commit subjects | claude:opus-5.5 | `f28bd0ed` → `c3970909` (same tree) | `git filter-branch --msg-filter` (user decision), backup branch kept locally | 0 | `check-commit-msg` failed on 2 subjects `test(me,settings)` → now `test(me/settings)`; 55 SHAs changed, every pair has the same tree; 142 citations remapped; [SHA map](../reviews/2026-12-26-session-persistence-retro-defects-sha-map.md); lesson L621 |
