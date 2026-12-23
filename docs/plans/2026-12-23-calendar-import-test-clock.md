# Plan: calendar import test clock

Date: 2026-12-23 · Branch: `bugfix/calendar-import-test-clock` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [calendar](../modules/calendar/README.md)

## Brief

- Goal: Three calendar import tests fail on staging CI since 2026-12-23 10:02 UTC.
- Expected result: The tests pass at any real time.
- Non-goals: No production code change.

## Design

- Symptom: `IMPORT_PREVIEW_EXPIRED` is not returned. The run is not expired. Tests: `handler_import_test.go:234`, `import_execute_test.go:120`, `source_import_job_test.go:167`.
- Trigger: the fixtures fix the service clock at 2026-12-23 10:00 UTC (`jobs_test.go` `day23`, `handler_helpers_test.go:49`).
- The tests set `expires_at = now() - interval '1 minute'` with the database clock. After 10:01 UTC that value is later than the fixed service clock.
- Root cause: a time bomb in the tests. The test mixes the database clock with the fixed service clock.
- Fix: new helper `expireImportRun` sets `expires_at` to `day23` minus one minute as a parameter. The three tests call it.
- Scan: other `now()` uses in the calendar tests are `updated_at` or `created_at` seeds. The service does not compare them with its clock.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | test | `apps/api/internal/modules/calendar/*_test.go` | `backend-testing` | `go test -race -count=1 ./internal/modules/calendar/...` | – |

## Execution Context

- Plan approved: user, 2026-12-23 (coordinator task, urgent CI fix)
- Execution mode: 1
- Transport: inline
- Main executor: agent:sonnet
- Code reviewer: none (coordinator decision: no reviewer launch)
- Review cap: 5
- Finish: push the branch
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=n/a; FE=n/a; QA=n/a

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Bug: three import tests expect IMPORT_PREVIEW_EXPIRED but get no expiry after 10:01 UTC.
Root cause: tests expire the run with the database `now()`, and the service uses a fixed clock of 2026-12-23 10:00 UTC.
Fix: helper `expireImportRun` uses the fixture clock.

QA report: n/a — test-only fix

Lessons: none — a one-step slip in tests
