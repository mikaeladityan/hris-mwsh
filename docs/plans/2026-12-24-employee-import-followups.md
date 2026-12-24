# Plan: Employee import follow-up rows in the backlog

Date: 2026-12-24 · Branch: `docs/employee-import-followups` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-` (only `docs/prd/README.md` → Features)

## Brief

- Goal: the open low items of the employee import adoption QA report have no backlog row.
- Expected result: `docs/prd/README.md` → Features has one `idea` row per follow-up, with `Next` `SA`.
- Non-goals: no code, test, module doc, plan, or QA report change. No fix of the items themselves.

## Design

Source: `docs/qa/2026-12-24-employee-import-platform.md` → Findings Q1, Q2, Q4. Add two `Platform`
rows after the Data Master English text row (`docs/prd/README.md:74`):

1. Q1 and Q2 in one row: limit boundaries of the employee import. A test passes exactly 100 columns
   (`apps/api/internal/platform/csvimport/limits.go:20`, `MaxColumns`). A run at the Settings maximum
   2,000 of `employee.import.max_rows` stages 2,000 rows and answers 413 `IMPORT_ROW_LIMIT` for 2,001.
2. Q4: step 2 shows "Mode Kerja: Pola kerja tidak ditemukan". The column label and the message of
   `WORK_ARRANGEMENT_NOT_FOUND` use two terms (`docs/modules/employee/ui.md:409`,
   `apps/web/src/features/employee/import/import.labels.ts:138`).

L609 gets no PRD row. Features is the product feature list. L609 is an `active` process lesson in
`docs/lessons/README.md:649`; `lessons-learned` → Fold gives it its guard.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/prd/README.md` | `module-documentation` | `git diff --stat` shows only `docs/prd/README.md` with 2 added lines; `bun run team:queue --mine` lists the 2 new rows under SA | – |
| T2 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; `branch-finish` with the Finish below; end stop to the user | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet-5-5 (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: none (docs job; `docs/prd/README.md` is not an agent doc, flow §2.0)
- Review cap: 1
- Finish: push + PR + CI check (user, Plan stop)
- GitHub tracking: no
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| docs | T1 | claude:sonnet-5-5 (Agent subagent) | `d4173f1a` → `826f3e1d` | `git diff --stat`; `bun run team:queue --mine` | 0 | Diff: only `docs/prd/README.md`, 2 insertions after line 74; queue: SA 39 (37 + 2 new rows), ARC 1, BE 0, FE 0, QA 1, USER 0 |
| self-review ARC | T2 | claude:opus-5-5 | `826f3e1d` → this commit | row-by-row diff read against Design items 1 and 2 | 0 | Both rows match the Design and QA report Q1, Q2, Q4; status `idea`, Next `SA`; no other row or file changed; no build or test runs for a docs-only change |

## Record

QA report: n/a — documentation-only change, no endpoint, screen, or form

Lessons: none — no mistake, blocked command, or correction in this job
