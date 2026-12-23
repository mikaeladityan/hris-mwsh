# Plan: flaky API tests

Date: 2026-12-23 · Branch: `bugfix/flaky-api-tests` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: `-`

## Brief

- Goal: two API tests fail in whole-suite runs under load: `TestExplainRecipientListPlans` and the `employee` package (go test timeout).
- Expected result: both pass in a whole-suite run. The plan check of ADR 0026 stays meaningful.
- Non-goals: production code, migrations, a refactor of the `employee` test setup.

## Design

Bug 1. Symptom: "Seq Scan on announcement_recipients r (cost=0.00..3069.00 rows=19920 ...) (actual rows=20000)".
Cause: the test relies on `VACUUM` to complete the visibility map. Then an index-only scan costs 2145 and wins.
When the map is incomplete, an index-only scan costs as much as a plain index scan. A sequential scan (cost 3069 for 5 x 20,000 rows) then wins.
Probe: `ANALYZE` without `VACUUM` gives the same cost 3069.00 and fails the test (`/tmp/next/flaky/explain_novac.txt`).
The index is not missing: the production plan is an index scan when the table is large enough.
Fix: 16 other announcements instead of 4 (340,000 rows). A sequential scan now costs more than a bitmap heap scan. The same probe passes (`explain_novac16.txt`).
The check still fails on any `Seq Scan on announcement_recipients`.

Bug 2. Symptom: a whole-suite run on 2026-12-23 (local) ended with `FAIL` of the `employee` package at 622.8s and `panic: test timed out after 10m0s`. It also happened once on CI.
Measure alone: `go test -race -count=1 -json` takes 116.7s for 277 tests. The slowest test takes 5.05s (`TestImportPublishMeasure`).
Evidence: `/tmp/next/flaky/employee.json`. About 0.42s per test goes to `newEnv` (`TRUNCATE ... CASCADE` and reseed in `helpers_test.go:131`).
Cause: the package is heavy by design (no single slow test). In a whole-suite run the packages share one Postgres, and the package runs about 5 times slower, which passes the default 10 minutes.
Fix: an explicit `-timeout 30m` in `apps/api/package.json` "test" and in `.github/workflows/sop-gate.yml` (same value). `t.Parallel` is not allowed: the tests share one clone database.
The package alone takes 117s. A limit of 30m gives 15 times headroom, so the explicit timeout is enough. The package run confirms that the tests finish. The whole-suite run checks the shared-load case under the 30m limit.
A smaller `newEnv` is a possible later refactor, not part of this bug fix.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | test | `apps/api/internal/modules/announcement/explain_test.go` | `backend-testing` | RED: with `otherAnnouncements = 4` and `ANALYZE` only (no `VACUUM`), `go test -race -count=1 -run TestExplainRecipientListPlans ./internal/modules/announcement/` fails: the plan reads `announcement_recipients` with a seq scan, beyond the version's 20,000-row boundary. The reproduction failed before the fix (RED). The fixed test passed after it (GREEN): `go test -race -count=1 ./internal/modules/announcement/` | – |
| T2 | be | BE | ci | `apps/api/package.json`, `.github/workflows/sop-gate.yml` | `backend-testing` | The `test` script text of `apps/api/package.json` and the CI `go test` line both contain `-timeout 30m`; `go test -race -count=1 ./internal/modules/employee/` passes; a whole-suite run `bun run --cwd apps/api test` passes (exit code and duration in the Ledger) | – |

## Execution Context

- Plan approved: coordinator task `task_dc9cb8d1266f`, 2026-12-23
- Execution mode: 1
- Transport: inline
- Main executor: claude:sonnet
- Code reviewer: none (coordinator task: no reviewer launch)
- Review cap: 5
- Finish: push, no PR
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=all; FE=n/a; QA=n/a

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| verify | T1, T2 | claude:sonnet | 2d1455cd | `bun run --cwd apps/api test` (whole suite, `-timeout 30m`) | 0 | 440s; `employee` ok in 248.9s, `announcement` ok in 223.6s; output `/tmp/next/flaky/suite2.txt` |

## Record

Bug: see Design.
Root cause: see Design.
Test: `TestExplainRecipientListPlans` fails with `ANALYZE` only before the fix and passes after.
Review: r1 gpt-6-luna medium REVISE (4 accepted, fixed in 2d1455cd); r2 gpt-6-luna medium REVISE (F1 rejected with evidence: EXPLAIN text prints a node on one line; F2-F4 fixed in 94299792); r3 gpt-6.2-astra high REVISE (3 accepted, fixed in the commit after ae0f5a2c, see `git log`).
Security: no production source changed (tests, CI timeout, docs); Fast security check n/a; check:security runs in CI.
Lessons: none — fixture assumption, no rule change.

QA report: n/a — test and CI only

Lessons: none — fixture assumption, no rule change
