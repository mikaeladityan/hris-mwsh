# Plan: PRD rows aligned with the codebase

Date: 2026-12-24 · Branch: `docs/prd-align-codebase` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-` (only `docs/prd/README.md` → Features)

## Brief

- Goal: `docs/prd/README.md` → Features has rows whose `Status` or `Next` does not match the code on `origin/staging` (`228f75e2`).
- Expected result: every row tells the true state. `bun run team:queue --mine` lists only real waiting work.
- Non-goals: no code change. No change to module docs, plans, or QA reports. No new rows.

## Design

Edit only the rows below in `docs/prd/README.md`. Evidence per row:

1. Activity log bounded count (#441): `qa`/`QA` → `implemented`/`-`. Code: `apps/api/internal/platform/httpx/listwindow.go:5`. Module status: `docs/modules/activity-log/README.md:3` says implemented. The linked plan `docs/plans/2026-11-25-activity-log-bounded-count.md` never existed in this repo (import commit `40f88c54`). The Plan cell links the module README instead.
2. The 11 attendance rows: `Next` `ARC` → `-`. QA report PASS and the user's black box sign-off: `docs/qa/2026-12-23-attendance.md` → Sign-off.
3. CSV import of Data Master lists: `implemented`/`ARC` → `qa`/`QA` (user answer at the Plan stop, 2026-12-24). The records task T28 is done; QA tasks T30–T33 are deferred and have no QA report.
4. Shared CSV import platform: `Next` `USER` → `-`. Merged in PR #95; the plan has no QA report (T21, T22).
5. Employee exit date (`employees.resign_date`): `idea`/`SA` → `implemented`/`-`. Code: `apps/api/migrations/00035_employee_import.sql:41` and `:50` (CHECK inside the employment period); reader `apps/api/internal/platform/plannedwork/employment.go`. Plan cell: `2026-12-22-employee-import`.
6. Simplified RBAC: stays `idea`/`SA`. The text names the done part (`/lookups/*` without a key in `organization` and `settings`) and the remaining part (`master:user:read` in `apps/api/internal/modules/master/routes.go:19`, data scope, data classes, delegation, manage-key read of divisions and positions).

Session persistence stays `built`/`ARC`: its records task T15 and QA tasks T16–T19 are open.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/prd/README.md` | `module-documentation` | `bun run team:queue --mine`: ARC lists only session persistence, QA lists only the Data Master import, USER lists nothing, SA lists 37 rows; an awk check over Features finds no `implemented` row with `Next` other than `-` | – |
| T2 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; `branch-finish` with `stop before push`; end stop to the user | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: none (docs job; `docs/prd/README.md` is not an agent doc, flow §2.0)
- Review cap: 1
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| docs | T1 | claude:sonnet (Agent subagent) | `3ac4a568` → `91f06e22` | `bun run team:queue --mine`; awk check of `implemented` rows with `Next` other than `-` (positive control: 39 rows with `-`) | 0 | Queue: SA 37, ARC 1, BE 0, FE 0, QA 1, USER 0; awk printed no row; diff touches only `docs/prd/README.md` (16 rows) |
| self-review ARC | T2 | claude:opus-5-5 | `91f06e22` → this commit | row-by-row diff read against the plan Design items 1–6; `bun run check:skills` | 0 | Every changed row matches its Design item; no other row or file changed; no build or test runs for a docs-only change |

## Record

QA report: n/a — documentation-only change, no endpoint, screen, or form

Lessons: none — no mistake, blocked command, or correction in this job
