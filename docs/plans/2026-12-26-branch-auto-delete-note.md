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

1. `POLICY.md:36-42`: add `### Repository settings`. Record `delete_branch_on_merge` as on (checked 2026-12-26).
   Review round 1 added: protection and rulesets (none), default branch (`staging`, not `main`), and the release PR risk.
2. `.agents/skills/branch-finish/SKILL.md` §6: remove "records that setting as off, so today this step is skipped".
   Point to `POLICY.md` → Repository settings, with both paths. Add post-merge steps: `git ls-remote --exit-code`
   on the exact ref, a fit check against `POLICY.md`, and a branch action per exit code.
3. `.agents/skills/github-tracking/SKILL.md` → Branch cleanup: point to `POLICY.md` → Repository settings instead of "off".
4. Lesson L616: the command failed because a record was wrong (`lessons-learned`).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `POLICY.md`, `.agents/skills/branch-finish/SKILL.md`, `.agents/skills/github-tracking/SKILL.md`, `docs/lessons/` | `lessons-learned` | ``rg -n -e 'that setting as off' -e 'on_merge` as off' .agents/skills/branch-finish/SKILL.md .agents/skills/github-tracking/SKILL.md`` exits 1; positive control ``rg -c -e '`delete_branch_on_merge`: on' POLICY.md`` prints 1; `bun run check:skills`; `bun run check:workflow`; `lessons.ts check` | – |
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
| execute | T1 | claude:opus-5.5 | `67d23a48` → `14ab787a` | the T1 Verification commands | 0 | grep exits 1; positive control 1; `check:skills` 0 error; `check:workflow` 0 error; lessons ok; L616 |
| review DESIGN r1 | T2 | codex:gpt-6.2-astra high | `14ab787a` → `d82c0f60` | `codex exec -s read-only` | 0 | REVISE, F1–F10 accepted ([r1](../reviews/2026-12-26-branch-auto-delete-note-design-r1.md)) |
| review DESIGN r2 | T2 | codex:gpt-6.2-astra high | `2730bd33` → `d249750c` | `codex exec -s read-only` | 0 | REVISE; 7 accepted, F12 rejected; a probe denied by the agent permissions (force push rule) changed F3 ([r2](../reviews/2026-12-26-branch-auto-delete-note-design-r2.md)) |
| review DESIGN r3 | T2 | codex:gpt-6.2-astra high | `70a6d1ea` → `0aa1c0ad` | `codex exec -s read-only` | 0 | REVISE, cap 3 reached; F3, F15, F9, F16 accepted ([r3](../reviews/2026-12-26-branch-auto-delete-note-design-r3.md)) |
| review DESIGN r4 | T2 | codex:gpt-6.2-astra high | `222bfa3e` → `68e3bd00` | `codex exec -s read-only` (scope-limited, review-loop step 7) | 0 | REVISE, F17 accepted ([r4](../reviews/2026-12-26-branch-auto-delete-note-design-r4.md)) |
| review DESIGN r5 | T2 | codex:gpt-6.2-astra high | `8ccfdabf` | `codex exec -s read-only` (scope-limited) | 0 | APPROVED ([r5](../reviews/2026-12-26-branch-auto-delete-note-design-r5.md)) |
| self-review ARC | T3 | claude:opus-5.5 | – | workflow docs self-check (`.agents/prompt-review.md`): sentence length, twin files | – | no long sentence; `hapus branch` and `delete_branch_on_merge` twins agree |
| hand-off | T3 | claude:opus-5.5 | – | `branch-finish`; end stop to the user | – | – |

## Record

QA report: n/a — agent-doc change; no endpoint, screen, or form.

Lessons: L616 (a recorded repo setting was wrong; a command failed on it)
