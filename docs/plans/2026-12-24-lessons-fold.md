# Plan: lessons fold 2026-12-24

Date: 2026-12-24 · Branch: `docs/lessons-fold-2026-12-24` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: `lessons.ts check` warns: 20 active lessons, fold threshold 15.
- Expected result: each lesson rule sits in the owner file that the next agent reads at the moment of the mistake. Active lessons drop to 0.
- Non-goals: no new rule. No rewrite of historical plans or reviews. No code change.

## Design

`lessons-learned` → Fold. `git fetch origin --prune`: the only open PR (#110) changes no lesson file, so no lesson is kept. Fold table:

| Lesson | Decision | Owner file → section | New or changed line |
|---|---|---|---|
| L581 | Retire | – | Wrong now: CODE slices run at effort `high` (L557) as pasted excerpts, never ranges (L597) |
| L582 | Fold | `feature-plan/SKILL.md` → Task rules rule 2 (L247 line) | Append: when tables change, the lock also runs `go tool sqlc generate` and `bun run --cwd apps/api gate` |
| L583 | Fold | `orchestrator/references/worktree-env.md` → step 5 | Append: a `DATABASE_URL=` prefix alone fails `config.Load`; source the whole file |
| L584 | Fold | `orchestrator/SKILL.md` → O6 (disposition sentence) | Append: a fix pattern cites its owning rule row; copy a neighbor only when that row agrees |
| L585 | Fold | `feature-design/SKILL.md` → step 6 part A item 3 (Permission matrix) | Append: join two actions in one row only when one scope rule covers both |
| L586 | Fold | `branch-finish/SKILL.md` → §2 repo checks | New item 4: `bun run test:scripts` (CI job `workflow` runs it) |
| L587 | Fold | `frontend-ui/SKILL.md` → the fixed-width trigger bullet (L388) | Merge: a fixed-width Select trigger fits its longest option label plus 48px |
| L588 | Fold | `docs/ai-development-flow.md` → §6.1 row "Two features at the same time" | Append: merge only into a branch with an open PR that no other worktree has checked out |
| L589 | Fold | `frontend-testing/SKILL.md` → test rules list (L275 area) | New line: await a real promise for the async step before you advance its fake timer |
| L590 | Fold | `branch-finish/SKILL.md` → §5 draft PR sentence | Cite only: the sentence already holds the rule |
| L591 | Fold | `feature-discovery/SKILL.md` → step 2 | New line: read the legacy HRIS sections that the backlog row names (`docs/product-context.md` → Legacy HRIS Reference) |
| L592 | Fold | `backend-testing/SKILL.md` → `dbtest.Redis` bullet | Append: before a new slot, check `config get databases` and the index range of every running suite |
| L593 | Fold | `feature-plan/SKILL.md` → Task rules rule 2 (same line as L582) | Append: the lock commit also updates `apps/web/src/lib/api-paths.ts` and `contract-types.ts` |
| L594 | Fold | `docs/ai-development-flow.md` → §2.1 | Append: the evidence file is needed also on a `chore` branch |
| L595 | Fold | `orchestrator/references/worker-spec.md` (Edit or Write bullet) and `orchestrator/SKILL.md` → O6 | Cite in the worker bullet; O6: read the worker transcript for edit, pipe, or `pkill` slips before you accept a report |
| L596 | Fold | `feature-plan/SKILL.md` → Task rules, `REQUIRED SKILL` row | Cite only: the row already holds the rule |
| L597 | Fold | `orchestrator/references/review-loop.md` → Slicing | Cite exists; no edit |
| L598 | Fold | `orchestrator/references/worker-spec.md` → spec bullets | New bullet: never wait for a clock time; create the data through the app or API, or mark NOT RUN with its covering test |
| L599 | Fold | `branch-finish/SKILL.md` → §1 renumber bullet (L138) | Merge: renumber above the PR base maximum, then recreate the local databases |
| L600 | Fold | `frontend-dev-flow/references/rules.md` → FD05 | Cite exists; no edit |

Per folded lesson: `git rm` its entry file (one per command) and set its index row to `folded → <owner file>`. L581: index `retired`, a `Retired:` line in its file.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | the owner files of the fold table, `docs/lessons/README.md`, `docs/lessons/L581-codex-medium-review-small-slices.md`, the 19 removed entry files | `lessons-learned` | `bun .agents/skills/lessons-learned/scripts/lessons.ts check` exit 0 with 0 active lessons; `bun run check:skills` exit 0; `bun run check:workflow` exit 0 | – |
| T2 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; DESIGN review by another model family `APPROVED` on the final commit; `branch-finish` with `stop before push`; end stop to the user | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: codex CLI, model sol, effort high (chosen by the user; DESIGN stage, `.agents/prompt-review.md`)
- Review cap: 2
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| docs | T1 | claude:sonnet (Agent subagent) | `9965e1ea` → `29e192be` | `lessons.ts check`; `bun run check:skills`; `bun run check:workflow` | 0 | 0 active, 567 folded, 33 retired; 19 entry files removed with one `git rm` each; L581 retired |
| review DESIGN r1 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `29e192be` | `codex exec -s read-only`, one inline slice of 368 lines | 0 | REVISE: F1–F3 medium, F4–F6 low, all accepted; `docs/reviews/2026-12-24-lessons-fold-design-r1.md` |
| fix r1 | T1 | claude:opus-5-5 | `29e192be` → `085e7447` | `lessons.ts check`; `bun run check:skills`; `bun run check:workflow` | 0 | F1 L594 scope (`scripts/check-security-quality.ts:80`), F2 FD05 general rule and `MakeQueryClient`, F3 goose numbers, F4 `test:scripts` condition, F6 command form; no lesson (fold step 4 already holds the rule) |
| review DESIGN r2 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `085e7447` | `codex exec -s read-only`, delta of 93 lines | 0 | APPROVED; F5 low (this ledger), F7 low deferred past the cap of 2; `docs/reviews/2026-12-24-lessons-fold-design-r2.md` |
| self-review ARC | T2 | claude:opus-5-5 | `085e7447` → this commit | owner diff read line by line against each lesson rule and guard; workflow-docs self-check (sentence length, twin files) | 0 | Deviation (F5): L585 sits in `feature-design` step 3 item 3, not step 6 part A; the agent writes the matrix in step 3, and step 6 part A only checks it. Lessons: none |

## Record

QA report: n/a — documentation and skill change, no endpoint, screen, or form

Lessons: PENDING
