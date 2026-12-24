# Plan: notification quiet hours

Date: 2026-12-24 · Branch: `feature/notification-quiet-hours` (flow §2.0) · Tier: Standard
Modules: [notification](../modules/notification/README.md) (delta: [quiet-hours](../modules/notification/quiet-hours.md)), [settings](../modules/settings/README.md)

## Change brief

- What: a daily quiet window for Web Push. One global Settings parameter `notification.quiet_hours` (`enabled`, `start`, `end`, `time_zone`). The send worker defers a push that falls inside the window to the window end. It suppresses the push when the end is at or after the TTL deadline. The in-app row never changes (BR49 to BR58).
- Settings platform change: an optional hook `Parameter.Check` for rules that a JSON Schema cannot state (`start` differs from `end`, a loadable IANA zone). Design: [`quiet-hours.md`](../modules/notification/quiet-hours.md) → Design.
- One new screen: the tab "Jam Tenang" in the Settings shell, route `/system-settings/quiet-hours` ([`ui.md`](../modules/notification/ui.md) → Quiet hours page). It saves through the existing version route of Settings.
- Why: an approver should not get a device push at night (PRD row "Quiet hours for Web Push", Ready 2026-12-24).
- Non-goals: zone per recipient, bypass types, windows per weekday (three PRD follow-up rows); a new table, route, or contract field.
- Contract: none. The version request carries the value in its open `value` field (`api.md` → Contract changes (quiet hours)). No migration. No contract lock.
- Codebase findings (Standard tier): the worker already snoozes after a 429 (`apps/api/internal/modules/me/jobs.go:191-199`) and cancels at the deadline (`jobs.go:142-145`). `validateValue` has two callers (`apps/api/internal/modules/settings/service_version.go:601,717`). `newPushSendWorker` has two callers (`apps/api/internal/modules/me/jobs.go:276`, `jobs_test.go:110`). Push keys appear in `platform/notify/push.go`, `modules/me/catalog.go`, and three test files. `SETTINGS_TABS` has one user (`settings-shell.tsx:15`) and no test that counts the tabs.
- Checks run (`feature-plan` → plan-checks): callers of `validateValue` and `newPushSendWorker` listed above; push key users listed above; no file is in two ownership rows.

## Per position

Solo mode: one developer holds every position, so no boundary stop is asked.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | solo | T1–T3 | Ready stop passed (2026-12-24); self-review of the requirements | ARC |
| ARC | solo | T4–T6 | Start bundle approved; `self-review ARC`; the shared form schema committed | BE, FE |
| BE | solo | T7–T12 | `be` tasks in the ledger; affected checks and `go build ./...` green; security self-review | FE |
| FE | solo | T13–T16 | `fe` tasks in the ledger; affected tests and web type check green; security self-review | ARC (records) |
| ARC (records) | solo | T17–T18 | Module docs `implemented`; PRD row `implemented` | QA |
| QA | solo | T19–T22 | CODE branch review `APPROVED`; QA report; sign-off | User (end stop) |

The full gate runs once on the final commit in CI (user decision 2026-12-23, temporary deviation).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/notification/quiet-hours.md` (BR49–BR58, AC78–AC94, AB13–AB16), `docs/modules/notification/ui.md` | `feature-discovery`, `module-documentation` | – | Ready stop recorded 2026-12-24 (done before this plan) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`: every BR has an AC, every AC names a test kind, every screen element names its source. Done in the design commit | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Solo: no stop. The note is the `## Ready` section | T2 |
| T4 | contract | ARC | form schema | `packages/shared/src/settings/quiet-hours.schema.ts`, `packages/shared/src/settings/quiet-hours.schema.test.ts`, `packages/shared/src/settings/index.ts` (export, only when the folder has one) | `frontend-forms`, `frontend-testing` | FF01, FF02, FT01 | `bun test packages/shared/src/settings/quiet-hours.schema.test.ts` (fails first; cases: AC88 values, equal `start` and `end`, `24:00`, `6:5`, empty reason). No contract lock: no OpenAPI, permission, or migration change (N1) | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC`: plan checklist, every screen element has a source, no endpoint is new. Runs before T4 | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Solo: no stop. The approval commit is the hand-off SHA (no contract tasks, no lock) | T4, T5 |
| T7 | be | BE | platform | `apps/api/internal/platform/settings/catalog.go`, `apps/api/internal/platform/settings/catalog_test.go`, `apps/api/internal/modules/settings/service_version.go`, `apps/api/internal/modules/settings/service_version_check_test.go` | `backend-module`, `backend-testing` | A08, S03, BR3, BR14 | Tests first (fail first): a `Check` error on a new version answers 422 `invalid_value` on `value` (AC88); a `Check` error on a correction answers 422; `AddParameter` refuses a `FirstValue` that fails `Check`; a key with no hook behaves as before; a sensitive key with `FirstValue` is still refused. `go vet ./internal/platform/settings/ ./internal/modules/settings/`; `go build ./...` from `apps/api`; the `go test` runs are CI only (Postgres) | T6 |
| T8 | be | BE | rules | `apps/api/internal/platform/notify/quiethours.go`, `apps/api/internal/platform/notify/quiethours_test.go`, `apps/api/internal/platform/notify/push.go` (the key `KeyQuietHours`) | `backend-module`, `backend-testing` | A08, S03, D13 | Tests first (fail first), table-driven with the numbers of the AC rows: AC80 (13:00–15:00, boundaries 12:59, 13:00:00, 14:00, 15:00:00), AC81 (22:00–06:00, 21:59, 05:59), AC82 (Asia/Jayapura, 14:00 UTC → end 21:00 UTC), AC88 (equal times, `Mars/Base`, `Local`, `24:00`), AC78 (end after 23:30 WIB is 06:00 WIB next day), a zone with daylight saving time (A17: `America/New_York`, the spring-forward day). The package may use `dbtest` in its `TestMain`; if so, the pure cases stay in the same file and run in CI. `go vet ./internal/platform/notify/`; `go build ./...` | T7 |
| T9 | be | BE | catalog | `apps/api/internal/modules/me/catalog.go`, `apps/api/internal/modules/me/catalog_test.go`, `apps/api/internal/app/catalog_test.go` | `backend-module`, `backend-testing` | BR2, BR35, A08 | Tests first: the catalog holds `notification.quiet_hours` with scope `global`, not sensitive, first value `enabled` false that passes the schema and `Check` (AC85); a version at the company scope is refused (AC87); the BR35 archtest sees the key literal in a `Parameter` literal. `go vet ./internal/modules/me/`; `go build ./...` | T8 |
| T10 | be | BE | jobs | `apps/api/internal/modules/me/jobs.go`, `apps/api/internal/modules/me/jobs_quiet_test.go` | `backend-jobs`, `backend-testing` | J03, J05, J06, S02, S03 | Tests first (fail first), fake clock `w.now` and fake push service, rows AC78, AC79, AC83, AC84, AC89, AC90, AC91, AC92: a defer sends no request and returns a snooze to the window end; TTL 3600 s cancels with no request; a wake runs the owner and key checks again; `enabled` false and no version send at once; Saturday defers; a 410 after the wake deletes the subscription; the row and unread count stay; no activity row and no endpoint in the log. `go vet ./internal/modules/me/`; `go build ./...`; `go test` is CI only. Step before the code: read the River source in the module cache and record in N2 whether `JobSnooze` uses up an attempt | T9 |
| T11 | be | BE | self-review | – | `backend-security-review` | – | Ledger row `self-review BE` with the security checklist; `go build ./...`; no security scan run locally (CI only) | T10 |
| T12 | be | BE | hand-off | – | none (hand-off) | – | Solo: the next track starts in the same branch. No track PR | T11 |
| T13 | fe | FE | api-client | `apps/web/src/features/settings/quiet-hours/quiet-hours.service.ts`, `quiet-hours.queries.ts`, `quiet-hours.labels.ts`, `use.quiet-hours.ts`, `apps/web/src/test/settings/quiet-hours.service.test.ts` | `frontend-api-client`, `frontend-testing` | FA02, FT02 | `bun run --cwd apps/web test:logic src/test/settings/quiet-hours.service.test.ts` (fails first): the service calls the existing parameter functions with the key `notification.quiet_hours`, scope `global`, and an `idempotency_key`; the summary reads the active and the scheduled version (AC84, AC94); a 422 on `value` maps to the field; `bun run --cwd apps/web typecheck:heap`. No new server function: the parameter functions already exist (`apps/web/src/features/settings/parameter/parameter.functions.ts`) | T6, T4 |
| T14 | fe | FE | route, form, ui | `apps/web/src/app/(application)/system-settings/quiet-hours/index.tsx`, `apps/web/src/features/settings/quiet-hours/components/quiet-hours-page.tsx`, `quiet-hours-form.tsx`, `quiet-hours-summary.tsx`, `apps/web/src/features/settings/settings-access.ts` (tab and save permission helper), `apps/web/src/routeTree.gen.ts`, `apps/web/src/test/settings/quiet-hours-page.test.tsx`, `apps/web/src/test/settings/settings-tabs.test.ts` | `frontend-design`, `frontend-ui`, `frontend-forms`, `frontend-route`, `frontend-auth` | F-rules, DS-F01–F04, DS-B01, DS-M07, DS-W, FF01, FF02 | `bun run --cwd apps/web test:ui src/test/settings` (fails first). Cases name each `Elements` row of `ui.md` → Quiet hours page: summary text for "Aktif, 22.00 sampai 06.00 (Asia/Jakarta)", "Tidak aktif", "Belum diatur"; the next-version line (AC94); the `Alert` text; the form shows only with `settings:manage` and `company:access:all` and the read-only view otherwise (AC93); the 422 field errors (AC88); "Setel Ulang" asks before it drops changes; a lost answer shows "Kirim Ulang" with the same key. `bun run --cwd apps/web test:logic src/test/settings/settings-tabs.test.ts`: the tab "Jam Tenang" shows for `settings:read`. `bun run --cwd apps/web typecheck:heap`. Browser check after the user says yes (A21: the time input gives 24-hour `HH:MM`). Route tree regenerated by the Vite plugin, not edited | T13 |
| T15 | fe | FE | self-review | – | `frontend-security-review` | – | Ledger row `self-review FE` with the security checklist; the API stays the authority for the permission (`<Can>` and the guard are UX only); web gate run in CI only | T14 |
| T16 | fe | FE | hand-off | – | none (hand-off) | – | Solo: no track PR. The next task is the records task | T15 |
| T17 | docs | ARC | docs | `docs/modules/notification/` (`quiet-hours.md`, `ui.md`, `data.md`, `flow.md`, `api.md`, `README.md`), `docs/modules/settings/README.md`, `docs/modules/settings/ui.md`, `docs/prd/README.md` (row of this plan), `docs/product-context.md` (the term "Jam tenang", A18, only here per L366) | `module-documentation` | – | Links resolve; every `planned (...)` of this job becomes `implemented`; the PRD row is `implemented`; the OpenAPI check is "no path change"; committed before the CODE branch review | T12, T16 |
| T18 | docs | ARC | hand-off | – | none (hand-off) | – | Solo: records commit named; next QA | T17 |
| T19 | qa | QA | black box | `docs/qa/2026-12-24-notification-quiet-hours.md` → Black box | `frontend-testing`, `backend-testing` | – | One case per AC row AC78–AC94 with negative and boundary cases. A case that needs a running app waits for the user's yes (browser and E2E rule of `AGENTS.md` → Testing policy); the other cases cite the CI test that proves them | T18 |
| T20 | qa | QA | white box | `docs/qa/2026-12-24-notification-quiet-hours.md` → White box, Security review | `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | One row per BR49–BR58 with `path:line` and its test; CODE branch review `APPROVED` | T18 |
| T21 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: every AC has a case, every BR a row, every finding a status | T19, T20 |
| T22 | qa | QA | hand-off | `docs/qa/2026-12-24-notification-quiet-hours.md` → Sign-off | none (hand-off) | – | QA sign-off, then `branch-finish` (push, draft PR, CI by the orchestrator), end stop to the user | T21 |

Notes:
- N1: no contract lock. `quiet-hours.schema.ts` is a form-only Zod schema that holds the same bounds as the catalog schema. It `satisfies` the request type of the version route. The two schemas must agree on the time pattern and the equal-time rule; T8 and T4 test the same values.
- N2: T10 reads River `JobSnooze`. If a snooze uses up an attempt, T10 raises `sendMaxAttempts` (`jobs.go`, `platform/notify/push.go:39`) to cover one defer per window crossing, and records it in the ledger.
- N3: the worker reads the value with `Reader.Resolve` and `w.today()` (`jobs.go:223`). The defer and the suppress go in a small method `quietDecision` so `Work` stays one responsibility per branch.
- N4: T7 changes `validateValue` to take the `Parameter` hook. Its two callers (`service_version.go:601,717`) change in the same task. No other caller exists.
- N5: the settings tab test (`settings-tabs.test.ts`) is new; no current test counts the tabs.

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | claude:claude-sonnet-5-5 (solo: ARC) | `feature/notification-quiet-hours` | `packages/shared/src/settings/quiet-hours.schema.ts` and its test (no OpenAPI, permission, migration, or generated file) | `apps/` |
| be | claude:claude-sonnet-5-5 (solo: BE) | `feature/notification-quiet-hours` | `apps/api/internal/platform/settings/`, `apps/api/internal/platform/notify/`, `apps/api/internal/modules/settings/service_version.go` and its new test, `apps/api/internal/modules/me/` (`catalog*.go`, `jobs*.go`), `apps/api/internal/app/catalog_test.go` | `apps/web/`, `packages/` |
| fe | claude:claude-sonnet-5-5 (solo: FE) | `feature/notification-quiet-hours` | `apps/web/src/features/settings/quiet-hours/`, `apps/web/src/features/settings/settings-access.ts`, `apps/web/src/app/(application)/system-settings/quiet-hours/`, `apps/web/src/test/settings/quiet-hours*`, `apps/web/src/test/settings/settings-tabs.test.ts`, `apps/web/src/routeTree.gen.ts` | `apps/api/`, `packages/` |
| docs | plan owner (solo: ARC) | `feature/notification-quiet-hours`, after the tracks | `docs/modules/notification/`, `docs/modules/settings/`, `docs/prd/README.md`, `docs/product-context.md`, the ledger | `apps/`, `packages/` |
| qa | claude:claude-sonnet-5-5 (solo: QA) | `feature/notification-quiet-hours`, after the records commit | `docs/qa/2026-12-24-notification-quiet-hours.md`, `docs/reviews/`, the ledger | `apps/`, `packages/`, `docs/modules/` |

The tracks run one after the other in one branch (solo, one executor), so no track worktree and no track PR exist.

## Execution Context

- Execution mode: `PENDING`
- Transport: `orca`
- Orchestrator: orca coordinator session (the orchestrator runs every review and the push)
- Doc author: claude:claude-sonnet-5-5
- Doc reviewer: cli codex gpt-6.2-astra, effort high (one combined DESIGN+PLAN review, Standard)
- Main executor (contract, or the only track; solo: may also run `be`): claude:claude-sonnet-5-5
- Parallel executors: `be = claude:claude-sonnet-5-5; fe = claude:claude-sonnet-5-5` (the tracks run one after the other in this branch)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator, once for the whole branch)
- Review cap: until APPROVED
- Finish: push + draft PR + CI (the orchestrator pushes and opens the draft PR)
- GitHub tracking: no
- Team mode: solo
- Positions: SA=solo; ARC=solo; BE=solo; FE=solo; QA=solo (the one developer in every position)
- QA report: `docs/qa/2026-12-24-notification-quiet-hours.md` (copies the AC rows AC78–AC94 of the module delta)
- Verification: CI only (user decision 2026-12-23, temporary deviation, re-confirmed by the user on 2026-12-24). Executors run only cheap targeted checks that need no database: `bun test <file>`, `bun run --cwd apps/web test:logic <path>`, `bun run --cwd apps/web test:ui <path>`, `bun run --cwd apps/web typecheck:heap`, `go vet ./internal/modules/<module>/`, `go build ./...`. Full gates, `go test` against Postgres, `backend-verify`, `frontend-verify`, and `check:security` run in CI.
- Contract SHA: `n/a` (no contract lock)
- Fork SHA: `n/a` (no track worktrees)
- Base commit: `PENDING` (`feature-execute` §2 fills it; origin/staging was `6c0943cb` at the start)
- Environment per track: `n/a` (no database, Redis, or port is started in this run)

## Ledger

Format and writer: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| self-review SA | – | claude:claude-sonnet-5-5 | `5a7fd65f` → `5d5541c6` | read of `quiet-hours.md` against `feature-discovery` Definition of Ready | 0 | Every BR49–BR58 has an AC; every AC names a test kind; every `ui.md` element names its source |
| self-review ARC | – | claude:claude-sonnet-5-5 | `5d5541c6` → this commit | plan checklist and `plan-checks.md` greps (callers of `validateValue`, `newPushSendWorker`, the push keys, `SETTINGS_TABS`) | 0 | No file in two ownership rows; each AC maps to a task Verification: AC78–AC84, AC89–AC92 to T10; AC80–AC82 and AC88 also to T8; AC85, AC87 to T9; AC86, AC88 to T7 and T14; AC93–AC94 to T14 |
