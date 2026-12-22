# Plan: settings-category-direction

Date: 2026-12-22 · Branch: `docs/settings-category-direction` (flow §2.0) · Tier: Fast · Job: docs
Modules: [settings](../modules/settings/README.md)

## Brief

- Goal: Record the user decision on how Settings shows parameters to HR users.
- Expected result: the Settings README and the PRD name the category view as a planned item, built with the first feature module that registers real parameters.
- Non-goals: no code, contract, or UI change now; no category list is fixed now.

## Design

- Problem: the parameter list shows every parameter of every module in one flat table. Its first column is the technical key, for example `demo.annual_leave_days` (screenshot review, 2026-12-22).
- User decision (2026-12-22): keep one Settings engine (versions, scopes, approval, history). Show parameters per category (for example Kehadiran & Jam Kerja, Cuti, Lembur, Penggajian) with readable names. Keep the flat list as "Semua Parameter".
- Timing: build the category view with the first feature module that registers real parameters. Today no real parameter exists, so a category page now would be a guess.
- Records with their own list and life cycle (work schedules, leave types) live in their feature modules. A parameter holds one value per scope. The PRD row `schedule` already owns work schedules.
- Files: `docs/modules/settings/README.md` (Non-goals and Clarifications), `docs/prd/README.md` (one `idea` row under Platform).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/modules/settings/README.md`, `docs/prd/README.md` | `module-documentation` | `rg -n -e "category view" docs/modules/settings/README.md docs/prd/README.md` finds the README note and the PRD row; positive control: `rg -n -e "Settings module" docs/prd/README.md` finds the existing row | – |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet (Orca worker)
- Code reviewer: none (docs job outside the agent docs, flow §2.0)
- Review cap: -
- Finish: stop before push
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| plan stop | – | claude:opus-5-5 | df0b9c1 → db59319 | user approval (AskUserQuestion) | 0 | approved; executor sonnet |
| T1 | T1 | claude:sonnet (Orca run_e0ba6c793162, ctx_29f89686f266) | db59319 → 7f18574 | `rg -n -e "category view"`; positive control `rg -n -e "Settings module"`; `git diff --stat` | 0; 0; 0 | README line 40 and Clarifications U1; PRD row 150; 2 files, 6 insertions |
| self-review ARC | T1 | claude:opus-5-5 | 7f18574 | `module-documentation` checklist; grep of company names in the diff | 0 | terms match the README; no deployment name |

## Record

QA report: n/a — documentation-only change

Lessons: none — a recorded product decision; no mistake or failed step
