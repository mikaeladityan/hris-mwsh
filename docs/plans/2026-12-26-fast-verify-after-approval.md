# Plan: Fast verify after approval

Date: 2026-12-26 · Branch: `docs/fast-verify-after-approval` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: flow §2.1 puts the Fast verify output in the plan mini's `## Record`. The full verify of `branch-finish` §2 runs on the final commit, after the review approval.
  `POLICY.md` → Manual merge rule, item 3 refuses a plan edit above `## Ledger` after the approval.
- Expected result: `## Record` is complete before the final review round. The final verify goes in a `verify` ledger row and the PR.
- Non-goals: no change of `POLICY.md`. No edit of existing plans. No change of the Bug flow (PR #150).

## Design

Flow §7 already lists `verify` as a ledger `Stage`. `branch-finish` §1 already puts the Fast verify output in the PR body.

1. Flow §2.1: `## Record` holds the task Verification output of the implementation tasks.
   With a reviewer, commit it before the first round. After a `REVISE`, update the affected lines.
   With reviewer `none`, write it after the task checks. The full verify output goes in a `verify` ledger row and the PR.
2. Template `plan-mini.md` → `## Record` note: the same rule for Fast; Bug points to `bug-fix` §8.
3. `branch-finish` §1 Fast line: add the `verify` ledger row. §2, Fast only: a commit that only adds ledger rows keeps the verify result.

Coverage: flow §2.1 and §7, the plan mini template, `branch-finish` §1 and §2, `bug-fix` §8, `import-pipeline` cross-track note, `POLICY.md` item 3.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/ai-development-flow.md`, `.agents/skills/feature-plan/templates/plan-mini.md`, `.agents/skills/branch-finish/SKILL.md` | `feature-plan`, `branch-finish` | ``rg -n -e 'verify output goes in the plan mini' -e 'goes here at the end' docs/ai-development-flow.md .agents/skills/feature-plan/templates/plan-mini.md`` exits 1; positive control ``rg -c -e 'verify. ledger row' docs/ai-development-flow.md .agents/skills/feature-plan/templates/plan-mini.md .agents/skills/branch-finish/SKILL.md`` prints a count for each of the 3 files; `bun run check:skills`; `bun run check:workflow` | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-fast-verify-after-approval-design-r<n>.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer answers APPROVED on the last commit that changes a reviewed file; later commits add only review files and ledger rows (`POLICY.md` item 3) | T1 |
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

Task Verification output of T1 on `a1e41a5b`:
- the no-match grep: exit 1
- the positive control: `docs/ai-development-flow.md` 1, `plan-mini.md` 1, `branch-finish/SKILL.md` 2
- `bun run check:skills`: 39 skills, 0 error · `bun run check:workflow`: 0 error

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: none — the conflict is fixed at the source in flow §2.1; a lesson would repeat it.

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| task | T1 | claude:opus-5.5 | `c24371f9` → `08b19afe` | the T1 Verification commands | 0 | no match; 1 hit per file; `check:skills` 0 error; `check:workflow` 0 error |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `004e993c` → `6bb2b3c1` | `codex exec -s read-only` | REVISE on `004e993c`; 0 high, 4 medium | [r1](../reviews/2026-12-26-fast-verify-after-approval-design-r1.md); no lesson: wording and scope findings, fixed at the source |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `6bb2b3c1` → `74d2f9c5` | `codex exec -s read-only` | REVISE on `6bb2b3c1`; 0 high, 1 medium | [r2](../reviews/2026-12-26-fast-verify-after-approval-design-r2.md); no lesson: scope finding, fixed at the source |
| review-DESIGN | r3 | codex:gpt-6.2-astra high | `74d2f9c5` → this commit | `codex exec -s read-only` | APPROVED on `74d2f9c5`; 0 high, 0 medium; 1 low (F8) fixed | [r3](../reviews/2026-12-26-fast-verify-after-approval-design-r3.md); no lesson: wording |
| review-DESIGN | r4 | codex:gpt-6.2-astra high | `aaa258c4` | `codex exec -s read-only` (scope-limited, review-loop step 7) | APPROVED on `aaa258c4`; 0 high, 0 medium | [r4](../reviews/2026-12-26-fast-verify-after-approval-design-r4.md); the r3 fix commit is `aaa258c4` |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | no long sentence; flow §2.1, the template, `branch-finish` §1 and §2, `bug-fix` §8 agree |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; PR; merge when `ci-ok` is green | – | – |
