# Plan: plan mini Coverage line

Date: 2026-12-26 · Branch: `docs/plan-mini-coverage` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: flow §2 (Fast row) asks for a `Coverage:` line in the plan mini `## Design`. `feature-discovery` points to it.
  The template has no placeholder, and no file defines its format.
- Expected result: the template has the `Coverage:` placeholder with its format; `feature-plan` → Plan mini step 2 names it.
- Non-goals: no edit of existing plans. Three plans of 2026-12-26 used `Coverage:` as a list of checked files, and three had none; they stay as records.

## Design

The categories are C1–C13 of `.agents/skills/feature-discovery/references/coverage.md` §1, with the statuses `Clear`, `Partial`, `Missing`, and `N/A`.

1. Template `plan-mini.md` → `## Design`: add a `Coverage:` line that groups the categories by status. A `Clear` category
   names its source; `N/A` gives a reason. If any category is Missing, ask about all of them in one round (`feature-discovery`).
2. `feature-plan` → Plan mini step 2: say that a Fast Design ends with that line.

Coverage: Clear — C1 (flow §2 Fast row), C3 (Non-goals), C11 (`feature-plan`, `feature-discovery`), C13 (T1); Partial — none; Missing — none; N/A — C2, C4–C10, C12 (workflow text only: no product behavior and no product term).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/feature-plan/templates/plan-mini.md`, `.agents/skills/feature-plan/SKILL.md`, `docs/lessons/L617-plan-mini-coverage-categories.md`, `docs/lessons/README.md` | `feature-plan`, `feature-discovery` | ``rg -c -e '^Coverage: ' .agents/skills/feature-plan/templates/plan-mini.md`` prints 1; ``rg -c -e 'Coverage:' .agents/skills/feature-plan/SKILL.md`` prints 1 or more; `bun run check:skills`; `bun run check:workflow` | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-plan-mini-coverage-design-r<n>.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer answers APPROVED on the last commit that changes a reviewed file; later commits add only review files and ledger rows (`POLICY.md` item 3) | T1 |
| T3 | docs | ARC | hand-off | – | `none (hand-off)` | `branch-finish`; end stop to the user | T2 |

## Execution Context

- Plan approved: user, 2026-12-26 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:opus-5.5 (this session, user answer 2026-12-26)
- Code reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high; DESIGN stage (user answer 2026-12-26)
- Review cap: 3
- Finish: push + PR + merge when `ci-ok` is green and the review is APPROVED (user answer 2026-12-26)
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Record

Task Verification output of T1 on `31a45785`:
- ``rg -c -e '^Coverage: ' .agents/skills/feature-plan/templates/plan-mini.md``: 1
- ``rg -c -e 'Coverage:' .agents/skills/feature-plan/SKILL.md``: 1
- `bun run check:skills`: 39 skills, 0 error · `bun run check:workflow`: 0 error · `lessons.ts check`: ok

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: L617 (plan minis used `Coverage:` as a file list, or left it out)

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| task | T1 | claude:opus-5.5 | `51df2ddb` → `73226af1` | the T1 Verification commands | 0 | 1; 1; `check:skills` 0 error; `check:workflow` 0 error; L617 |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `fa84d1b4` → this commit | `codex exec -s read-only` | REVISE on `fa84d1b4`; 0 high, 4 medium | [r1](../reviews/2026-12-26-plan-mini-coverage-design-r1.md); no lesson: wording and scope findings, fixed at the source |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `243d62a4` | `codex exec -s read-only` | APPROVED on `243d62a4`; 0 high, 0 medium | [r2](../reviews/2026-12-26-plan-mini-coverage-design-r2.md); the r1 fix commit is `243d62a4` |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | no long sentence; flow §2, `feature-discovery`, `coverage.md`, `feature-plan`, the template agree |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; PR; merge when `ci-ok` is green | – | – |
