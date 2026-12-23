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

## Record

Bug only: the `bug-fix` report goes here at the end.

QA report: n/a — a test fixture change; no endpoint, screen, or form changes.

Lessons: PENDING
