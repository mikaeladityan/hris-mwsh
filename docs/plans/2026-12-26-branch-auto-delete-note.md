# Plan: branch auto-delete note

Date: 2026-12-26 · Branch: `docs/branch-auto-delete-note` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: two skills say that `POLICY.md` records the repo setting `delete_branch_on_merge` as off.
  `POLICY.md` does not record it, and GitHub has it on.
- Expected result: `POLICY.md` records the real setting. `branch-finish` §6 and `github-tracking` →
  Branch cleanup follow it, and a post-merge check catches a drift.
- Non-goals: no change of the GitHub setting. No change of `gh.ts`. No new cleanup flow for jobs without GitHub tracking.

## Design

Evidence (2026-12-26): `gh api repos/mikaeladityan/hris-mwsh --jq .delete_branch_on_merge` printed `true`.
After the merge of PR #146, `git push origin --delete docs/qa-records-tidy feature/time-off` failed:
"remote ref does not exist". GitHub had already deleted both branches.

1. `POLICY.md:41-42`: replace "The user decides whether to delete the head branch after a merge" with the setting
   (`delete_branch_on_merge` on, checked 2026-12-26) and what it does.
2. `.agents/skills/branch-finish/SKILL.md:240-253`: remove "records that setting as off, so today this step is skipped".
   Say the setting is on. Keep the off path as the fallback when `POLICY.md` changes. Add one post-merge step:
   `git ls-remote --heads origin <branch>` shows if GitHub deleted the branch; a result that differs from `POLICY.md`
   means `POLICY.md` is stale. Delete the local branch only on the user's go-ahead.
3. `.agents/skills/github-tracking/SKILL.md:84`: say "on (checked 2026-12-26)" instead of "off".
4. Lesson L616: the command failed because a record was wrong (`lessons-learned`).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `POLICY.md`, `.agents/skills/branch-finish/SKILL.md`, `.agents/skills/github-tracking/SKILL.md`, `docs/lessons/` | `lessons-learned` | `rg -n -e 'that setting as off' -e 'on_merge` as off' .agents/skills/branch-finish/SKILL.md .agents/skills/github-tracking/SKILL.md` exits 1 (the fallback line "records the setting as off" stays); positive control `rg -c -e 'delete_branch_on_merge' POLICY.md` prints 1 or more; `bun run check:skills`; `bun run check:workflow`; `lessons.ts check` | – |
| T2 | docs | ARC | docs | `docs/reviews/2026-12-26-branch-auto-delete-note-review.md` | `none (cross-model DESIGN review, .agents/prompt-review.md)` | the reviewer of another model family answers APPROVED on the final commit | T1 |
| T3 | docs | ARC | hand-off | – | `none (hand-off)` | `branch-finish`; end stop to the user | T2 |

## Execution Context

- Plan approved: user, 2026-12-26 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:opus-5.5 (this session, user answer 2026-12-26)
- Code reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high; DESIGN stage (flow §2.0, user answer 2026-12-26)
- Review cap: 3
- Finish: push + PR after the user's go-ahead
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: PENDING
