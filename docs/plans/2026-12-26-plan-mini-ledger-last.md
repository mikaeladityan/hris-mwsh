# Plan: plan mini ledger last

Date: 2026-12-26 · Branch: `docs/plan-mini-ledger-last` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: `.agents/skills/feature-plan/templates/plan-mini.md` puts `## Record` after `## Ledger`.
  Flow §7 says "Keep the ledger at the end of the plan".
- Expected result: the template puts `## Record` above `## Ledger`, so the ledger is the last section.
- Non-goals: no edit of the 42 existing plans (approved historical records). No change of the Bug flow.

## Design

Found in design review r2 of `docs/plans/2026-12-26-policy-ruleset.md` (F3).
`POLICY.md` → Manual merge rule, item 3 compares the plan text up to `## Ledger`. With `## Record` below
the ledger, a Record edit after the approval escapes that check when its lines start with `|`.

1. `.agents/skills/feature-plan/templates/plan-mini.md:42-60`: move `## Record` above `## Ledger`.
2. Readers: `scripts/team-queue.ts:110` cuts the ledger at the next `## ` heading or the end, so it works in both orders.
   `bug-fix` §8, `branch-finish` §1 and §3, and `feature-execute` name `## Record` by name, not by position.

Follow-up, out of scope: `bug-fix` §8 writes `Review:` and `Lessons:` into `## Record` after the CODE approval.
That edit fails `POLICY.md` item 3 in either order.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/feature-plan/templates/plan-mini.md` | `feature-plan` | ``awk '/^## /{print $2}' .agents/skills/feature-plan/templates/plan-mini.md`` prints `Ledger` last; `bun run check:skills`; `bun run check:workflow`; `bun run test:scripts` (team-queue reads the ledger) | – |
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

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: none — the template itself now states the order; a lesson would repeat it.

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
