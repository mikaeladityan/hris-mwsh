# Plan: policy ruleset record

Date: 2026-12-26 · Branch: `docs/policy-ruleset` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: on 2026-12-26 the user created the ruleset `protect-long-lived-branches` on GitHub. `POLICY.md` and the flow still say there is no protection.
- Expected result: `POLICY.md` → Repository settings and flow §2.0.1 item 8 record the ruleset and what it blocks.
- Non-goals: no other GitHub setting change. No required check and no required PR.

## Design

Evidence (GitHub API, 2026-12-26): ruleset id 30540719, `enforcement: active`, include `refs/heads/staging` and
`refs/heads/main`, rules `deletion` and `non_fast_forward`, no bypass actor. `rules/branches/staging` and
`rules/branches/main` both list `deletion,non_fast_forward`. Classic branch protection stays off.

1. `POLICY.md:42-52`: record the ruleset. Say what it blocks and what it does not block. Replace the release PR advice.
2. `POLICY.md:109-111`: say that the ruleset blocks deletion and non-fast-forward updates. GitHub requires neither `ci-ok` nor an up-to-date branch.
3. `docs/ai-development-flow.md:149`: replace "GitHub Free has no branch protection" with the ruleset line.
4. Review r1 adds `docs/testing/ci.md`, `branch-finish` §6, and `github-tracking` → Branch cleanup.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `POLICY.md`, `docs/ai-development-flow.md`, `docs/testing/ci.md`, `.agents/skills/branch-finish/SKILL.md`, `.agents/skills/github-tracking/SKILL.md` | `none (records; .agents/prompt-review.md → Workflow docs self-check)` | ``rg -n -e 'not protected' -e '0 rulesets' -e 'has no branch protection' POLICY.md docs/ai-development-flow.md`` exits 1; positive control ``rg -c -e 'protect-long-lived-branches' POLICY.md`` prints 1 or more; `bun run check:workflow` | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-policy-ruleset-design-r<n>.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer answers APPROVED on the final commit | T1 |
| T3 | docs | ARC | hand-off | – | `none (hand-off)` | `branch-finish`; PR; merge when `ci-ok` is green | T2 |

## Execution Context

- Plan approved: user, 2026-12-26 (answer to the `POLICY.md` question: branch, plan mini, codex high review, PR, merge when green)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:opus-5.5 (this session)
- Code reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high; DESIGN stage (flow §2.0, user answer 2026-12-26)
- Review cap: 3
- Finish: push + PR + merge when `ci-ok` is green and the review is APPROVED (user answer 2026-12-26)
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Record

QA report: n/a — records change; no endpoint, screen, or form.

Lessons: none — no incident; the GitHub change followed the user's choice.

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| task | T1 | claude:opus-5.5 | `ba7621c6` → `9b58902b` | the T1 Verification commands | 0 | grep exits 1; positive control 2; `check:workflow` 0 error |
| review-DESIGN | r1 | codex:gpt-6.2-astra high | `9b58902b` → `183ed1b9` | `codex exec -s read-only` | REVISE on `9b58902b`; 0 high, 3 medium | [r1](../reviews/2026-12-26-policy-ruleset-design-r1.md) |
| review-DESIGN | r2 | codex:gpt-6.2-astra high | `183ed1b9` → `dbccf2a8` | `codex exec -s read-only` | REVISE on `183ed1b9`; 0 high, 2 medium | [r2](../reviews/2026-12-26-policy-ruleset-design-r2.md) |
| review-DESIGN | r3 | codex:gpt-6.2-astra high | `dbccf2a8` → this commit | `codex exec -s read-only` | REVISE on `dbccf2a8`; 0 high, 2 medium | [r3](../reviews/2026-12-26-policy-ruleset-design-r3.md) |
| review-DESIGN | r4 | codex:gpt-6.2-astra high | `d9f9f958` | `codex exec -s read-only` (scope-limited, review-loop step 7) | APPROVED on `d9f9f958`; 0 high, 0 medium | [r4](../reviews/2026-12-26-policy-ruleset-design-r4.md) |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | no long prose sentence; twins in `docs/testing/ci.md`, flow §2.0.1, `branch-finish` §6, `github-tracking` agree |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; PR; merge when `ci-ok` is green | – | – |
