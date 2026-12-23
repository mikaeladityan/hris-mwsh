# Plan: announcement test template date

Date: 2026-12-24 · Branch: `bugfix/announcement-test-template-date` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [announcement](../modules/announcement/README.md)

## Brief

- Goal: the `backend-integration` CI job on `staging` fails since 2026-12-23 17:00Z (00:00 WIB).
- Expected result: the announcement tests pass on every migrate date of the test template database.
- Non-goals: production code. `SyncCatalog` seeds a template version from the migrate day, which is correct.

## Design

- Symptom: `TestNotifyWritesOneNotificationForEachRecipientInChunks` fails with "notify jobs: 1 in total, 0 in state completed; want 4".
  The River log shows "announcement: the template announcement.published_notice has no version" (`jobs_notify.go:41`).
  Push runs 51393106976 (`b6f35660`), 51395695513 (`f2e455a0`), and 51402305884 (`825c714d`) fail. Run 51380916555 (`228f75e2`, 16:23Z) passed.
- Trigger: CI migrates the test template with `cmd/migrate`. `cmd/migrate/main.go:99` calls `SyncCatalog` with the local date in WIB.
  `syncTemplates` seeds each template version with `effective_from` = that date (`internal/app/catalog.go:363`).
- Root cause: `newSEnv` (`service_draft_test.go:32`) deletes and re-seeds only the parameter versions at 2026-12-01.
  `syncTemplates` skips a template that has a version (`catalog.go:359`), so the template versions keep the migrate date.
  The test clock is 2026-12-23 10:00Z (`service_draft_test.go:54`). `GetEffectiveTemplate` needs `effective_from <= 2026-12-23` (`queries.sql:177`).
  A migrate on 2026-12-24 WIB or later gives no version. The test is a time bomb on a fixed clock.
- Expected result source: the fixture comment at `service_draft_test.go:29` says that `newSEnv` syncs the first values of the real catalog for its clock.
- Fix: `clean` in `newSEnv` also deletes the template versions of `announcement.%`. The sync at 2026-12-01 then seeds them before the clock.
- Regression test: shift the announcement template versions to 2026-12-24, call `newSEnv`, and expect a version on 2026-12-23 for each announcement template.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | tests | `apps/api/internal/modules/announcement/service_draft_test.go` | `backend-testing` | `bun run --cwd apps/api typecheck`; CI `backend-integration` on the PR head runs `go test -race ./internal/modules/announcement/...` green, new test included (RED evidence: the three staging push runs in Design) | – |
| T2 | be | BE | self-review | – | `backend-testing` | ledger row `self-review BE`, then `self-review ARC`; hand-off to the end stop | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet
- Code reviewer: codex:gpt-6.1-sol high
- GitHub tracking: tidak
- Review cap: 5
- Finish: stop before push
- Team mode: solo
- Positions: SA=Mikael Aditya N; ARC=Mikael Aditya N; BE=Mikael Aditya N; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| fix | T1 | claude:sonnet (Agent subagent) | `5d3b39c4` → `5199a7d4` | `gofmt -l`; `go vet ./internal/modules/announcement/...`; `bun run --cwd apps/api typecheck` | 0 | gofmt empty, vet clean, build ok. No local `go test`: no `apps/api/.env.test` (CI-only sprint); CI `backend-integration` on the PR head is the test evidence |
| lessons | T1 | claude:opus-5-5 | `5199a7d4` → this commit | `lessons.ts new` ×2; `lessons.ts check` | 0 | L602 (fixture time bomb), L603 (user correction: push runs on `staging` not read). `new` stamped 2026-12-23 (UTC bug, fixed in PR #114); dates set to 2026-12-24 by hand |
| self-review BE | T2 | claude:opus-5-5 | `5199a7d4` | diff read against Design | 0 | Fix at the fixture that owns the dates; the regression test fails on the old `clean` (UPDATE survives, `syncTemplates` skips, no version on 2026-12-23); no `t.Parallel` in the package, so the DELETE races no test |
| review CODE r1 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `fcc2a557` | `codex exec -s read-only`, 48 diff lines | 0 | APPROVED, F1 low; `docs/reviews/2026-12-24-announcement-test-template-date-code-branch-r1.md` |
| fix F1 | T1 | claude:opus-5-5 | `fcc2a557` → `94dfcc0b` | `gofmt -l`; `go vet ./internal/modules/announcement/...`; `bun run --cwd apps/api typecheck` | 0 | The regression test seeds its own future versions with `SyncCatalog` on 2026-12-24 and asserts them; lesson L604 |
| review CODE r2 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `9a2a31ed` | `codex exec -s read-only`, delta of 27 lines | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-announcement-test-template-date-code-branch-r2.md` |
| self-review ARC | T2 | claude:opus-5-5 | `9a2a31ed` → this commit | diff read against the bug report | 0 | Test-only fix at the fixture that owns the dates; regression test owns its precondition; production code unchanged |

## Record

Bug: `backend-integration` on `staging` fails since 2026-12-23 17:00Z: `TestNotifyWritesOneNotificationForEachRecipientInChunks`, "the template announcement.published_notice has no version".
Root cause: `cmd/migrate/main.go:99` seeds template versions with the WIB migrate day (`internal/app/catalog.go:363`); `newSEnv` re-seeds only parameter versions, and `syncTemplates` skips a template with a version (`catalog.go:359`). A migrate on or after 2026-12-24 WIB gives no version on the clock date 2026-12-23 (`queries.sql:177`) — evidence: push runs 51393106976, 51395695513, 51402305884; last pass 51380916555 at 16:23Z (23:23 WIB).
Fix: `clean` in `newSEnv` also deletes the `announcement.%` template versions, so the sync at 2026-12-01 seeds them (`5199a7d4`). Review F1: the regression test seeds its own future versions (`94dfcc0b`).
Test: `TestNewSEnvSeedsTheTemplateVersionsBeforeTheClock` — it seeds the versions on 2026-12-24 and asserts them; on the old fixture `syncTemplates` skips them, so it fails; it passes after. RED evidence is the three staging push runs; GREEN evidence is CI on the PR head.
Verification: gofmt, `go vet`, and `bun run --cwd apps/api typecheck` exit 0 on `5199a7d4` and on `94dfcc0b`. `go test` not run locally (no `.env.test`); CI `backend-integration` on the PR head is PENDING.
Security: none — checked: the diff touches only a `_test.go` fixture; no production source, route, query, or permission. No evidence file needed (`check:security` scope excludes `*_test.go`).
Review: `docs/reviews/2026-12-24-announcement-test-template-date-code-branch-r1.md` (APPROVED, F1 low fixed), `docs/reviews/2026-12-24-announcement-test-template-date-code-branch-r2.md` (APPROVED at `9a2a31ed`)
Related risks: other modules whose fixtures pin a clock and read migrate-dated catalog rows; the CI runs show no other failure today.

QA report: n/a — a test fixture change; no endpoint, screen, or form changes.

Lessons: L602, L603, L604. These ids collide with L602 of open PR #114; whichever PR merges second renumbers its lessons.
