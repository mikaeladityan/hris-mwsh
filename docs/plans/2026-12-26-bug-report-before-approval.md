# Plan: bug report before approval

Date: 2026-12-26 · Branch: `docs/bug-report-before-approval` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: `bug-fix` §8 writes the bug report, with `Review: <file and verdict>` and `Lessons:`, into `## Record` after the CODE approval.
  `POLICY.md` → Manual merge rule, item 3 refuses any plan edit above `## Ledger` after the approval.
- Expected result: the bug report is complete before the final CODE round. After the `APPROVED`, only ledger rows and review files change.
- Non-goals: no change of `POLICY.md` item 3. No change of the Fast finish (flow §2.1). No edit of existing plans.

## Design

`.agents/skills/bug-fix/SKILL.md` §7 item 2 already sends "the bug report (§8 format, written now)" to the reviewer.
Only the `Review:` verdict and the `Lessons:` line depend on the result. Flow §7 already puts each verdict in a `review-CODE` ledger row.

1. §8: write and commit the report before the first CODE round. Before a later round, commit the fix, run the checks, then commit the updated report.
   After the final `APPROVED`, never edit `## Record`. A lesson after the `APPROVED` needs a new CODE round.
2. §8 template: `Review:` names the `review-CODE` ledger rows, not a verdict; `none (user decision)` stays.
3. §8 close-out: run it once, before the first report. A later round records its lesson in its fix commit.
4. Review r1: the fix commit comes before the report update; hotfix and reviewer-`none` paths; a `Repro:` line.

Follow-up, out of scope: flow §2.1 puts the Fast verify output in `## Record`, and the full verify runs after the approval.

Coverage: `bug-fix` §7 and §8, `branch-finish` §1 and §3, `POLICY.md` items 3 and 4, flow §7, `review-loop.md` → Ledger row per round, `prompt-review.md` → Bug report.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/bug-fix/SKILL.md` | `bug-fix`, `lessons-learned` | ``rg -n -e 'file and verdict' .agents/skills/bug-fix/SKILL.md`` exits 1; positive control ``rg -c -e 'review-CODE' .agents/skills/bug-fix/SKILL.md`` prints 1 or more; ``rg -n -e 'Commit it before the first CODE round' -e 'commit the fix first' -e 'do not edit `## Record`' .agents/skills/bug-fix/SKILL.md`` prints 3 lines (the order steps); manual trace of one `REVISE` in §8 step 2: the HEAD sent to the next round holds the updated report; `bun run check:skills`; `bun run check:workflow` | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-bug-report-before-approval-design-r<n>.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer answers APPROVED on the last commit that changes a reviewed file; later commits add only review files and ledger rows (`POLICY.md` item 3) | T1 |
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

Verify output of T1 on `dfaa851a`:
- ``rg -n -e 'file and verdict' .agents/skills/bug-fix/SKILL.md``: exit 1 (no match)
- ``rg -c -e 'review-CODE' .agents/skills/bug-fix/SKILL.md``: 2
- the order-step grep: 3 lines (193, 194, 198)
- manual trace of one `REVISE`: §8 step 2 commits the fix, runs the checks, commits the report, then sends that HEAD
- `bun run check:skills`: 39 skills, 0 error · `bun run check:workflow`: 0 error

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: none — the conflict is fixed at the source in `bug-fix` §8; a lesson would repeat it.

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| task | T1 | claude:opus-5.5 | `7e272ee7` → `ab329550` | the T1 Verification commands | 0 | no match; positive control 2; `check:skills` 0 error; `check:workflow` 0 error |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `99970271` → `a83f4f53` | `codex exec -s read-only` | REVISE on `99970271`; 0 high, 5 medium | [r1](../reviews/2026-12-26-bug-report-before-approval-design-r1.md) |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `a83f4f53` → this commit | `codex exec -s read-only` | REVISE on `a83f4f53`; 0 high, 3 medium | [r2](../reviews/2026-12-26-bug-report-before-approval-design-r2.md) |
| review-DESIGN | r3 | codex:gpt-6.2-astra high | `4833e99b` | `codex exec -s read-only` | APPROVED on `4833e99b`; 0 high, 0 medium | [r3](../reviews/2026-12-26-bug-report-before-approval-design-r3.md); the r2 fix commit is `4833e99b` |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | no long sentence; `branch-finish` §1 and §3, `POLICY.md` items 3 and 4, flow §7, `prompt-review` agree |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; PR; merge when `ci-ok` is green | – | – |
