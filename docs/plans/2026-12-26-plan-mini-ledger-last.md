# Plan: plan mini ledger last

Date: 2026-12-26 · Branch: `docs/plan-mini-ledger-last` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: `.agents/skills/feature-plan/templates/plan-mini.md` puts `## Record` after `## Ledger`.
  Flow §7 says "Keep the ledger at the end of the plan".
- Expected result: the template puts `## Record` above `## Ledger`, so the ledger is the last section.
- Non-goals: no edit of the 42 existing plans (approved historical records). No change of the Bug flow.

## Design

Source: design review r2 of `docs/plans/2026-12-26-policy-ruleset.md` (F3). `POLICY.md` item 3 compares the plan text up to
`## Ledger`. With the old order, both checks pass when someone appends a table row under `## Record`.
1. Template `plan-mini.md`: move the `## Record` section above the `## Ledger` section.
2. `scripts/team-queue.ts:110` cuts the ledger at the next `## ` heading or the end: both orders work.
   `bug-fix` §8, `branch-finish` §1 and §3, and `feature-execute` find `## Record` by name.

Follow-up: `bug-fix` §8 writes `Review:` and `Lessons:` into `## Record` after the CODE approval; that fails item 3 in either order.

Coverage: template headings, the team-queue ledger reader, every skill that names `## Record`, and `POLICY.md` item 3.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/feature-plan/templates/plan-mini.md` | `feature-plan` | ``grep -e '^## ' .agents/skills/feature-plan/templates/plan-mini.md``: the last two lines are `## Record`, then `## Ledger`; `bun run check:skills`; `bun run check:workflow`; `bun run test:scripts` (team-queue reads the ledger) | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-plan-mini-ledger-last-design-r<n>.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer answers APPROVED on the final commit | T1 |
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

Verify output of T1 on `c32a2e26`:
- `grep -e '^## ' .agents/skills/feature-plan/templates/plan-mini.md`: the last two lines are `## Record`, then `## Ledger`
- `bun run check:skills`: 39 skills, 0 error · `bun run check:workflow`: 0 error
- `bun run test:scripts`: 375 pass, 0 fail

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: none — the template itself now states the order; a lesson would repeat it.

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| task | T1 | claude:opus-5.5 | `26fd7439` → `c32a2e26` | the T1 Verification commands | 0 | headings end `## Record`, `## Ledger`; `check:skills` 0 error; `check:workflow` 0 error; `test:scripts` 375 pass |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `c32a2e26` → `a914e625` | `codex exec -s read-only` | REVISE on `c32a2e26`; 0 high, 1 medium | [r1](../reviews/2026-12-26-plan-mini-ledger-last-design-r1.md) |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `368ab8ca` → this commit | `codex exec -s read-only` | APPROVED on `368ab8ca`; 0 high, 0 medium; 1 low (F6) fixed | [r2](../reviews/2026-12-26-plan-mini-ledger-last-design-r2.md) |
| review-DESIGN | r3 | codex:gpt-6.2-astra high | `b9a36aac` | `codex exec -s read-only` | APPROVED on `b9a36aac`; 0 high, 0 medium | [r3](../reviews/2026-12-26-plan-mini-ledger-last-design-r3.md) |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | template headings end `## Record`, `## Ledger`; readers find `## Record` by name; no other template names the order |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; PR; merge when `ci-ok` is green | – | – |
