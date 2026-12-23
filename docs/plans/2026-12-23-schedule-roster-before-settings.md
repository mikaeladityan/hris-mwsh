# Plan: schedule roster before Settings effective date

Date: 2026-12-23 · Branch: `bugfix/schedule-roster-before-settings` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [schedule](../modules/schedule/README.md)

## Brief

- Goal: creating a roster answers HTTP 500 when the period start is before the effective date of the Settings that the schedule reads (attendance QA finding Q8).
- Expected result: a 422 `VALIDATION_ERROR` with a field error on `period_start`. No 500. No new error code.
- Non-goals: no change to Settings, to the contract, or to the other Settings readers of the module.

## Design

- Symptom: `POST /rosters` with a Monday `period_start` that no Settings version covers answers 500.
- Expected result: a 4xx field error. Source: the task of the coordinator; Settings BR7 says the reader has no value for that date.
- Root cause: `Settings.Resolve` returns `ErrNoValue` when no version covers the date (`apps/api/internal/platform/settings/reader.go:121`). `settingInt` wraps it as a plain error (`roster_create.go`). `httpx.WriteError` maps a plain error to 500.
- Fix: `rosterPeriod` maps `ErrNoValue` of the date-dependent keys to `invalid("period_start", ...)`, the existing 422 `VALIDATION_ERROR`. The board read and the bulk fill use `rosterPeriod` too, so they answer 422 as well.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | service | `apps/api/internal/modules/schedule/roster_create.go`, `apps/api/internal/modules/schedule/roster_before_settings_test.go` | `backend-endpoint` | `go test -race -count=1 -run TestCreateRosterBeforeSettingsEffectiveDate ./internal/modules/schedule/` (fails first) | – |

## Execution Context

- Plan approved: coordinator task `task_25d5d7eb1cab`, 2026-12-23
- Execution mode: 1
- Transport: inline
- Main executor: claude:sonnet
- Code reviewer: none launched by this worker (coordinator decides)
- Review cap: 5
- Finish: stop before push
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=holder; FE=n/a; QA=n/a

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| red | T1 | claude:sonnet | a6bf29f1 → a6bf29f1 | `go test -race -count=1 -run TestCreateRosterBeforeSettingsEffectiveDate ./internal/modules/schedule/` | 1 | `/tmp/next/bug-sched/red.txt` |

## Record

Bug: roster create answers 500 when the period start is before the Settings effective date.
Root cause: `ErrNoValue` from `Settings.Resolve` reaches `httpx.WriteError` as a plain error — evidence: `platform/settings/reader.go:121`, `roster_create.go` `settingInt`, red test output.
Fix: `rosterPeriod` maps `ErrNoValue` to 422 `VALIDATION_ERROR` on `period_start`.
Test: `TestCreateRosterBeforeSettingsEffectiveDate` — failed before (`settings: no value: schedule.roster.start_weekday`), passes after.
Related risks: other `settingInt` callers use today or a fixed date, so a missing global value is a deployment fault, not an input fault.

QA report: n/a — bug fix inside one module, the QA of the attendance branch found it.

Lessons: none — a missing mapping of a documented Settings error
