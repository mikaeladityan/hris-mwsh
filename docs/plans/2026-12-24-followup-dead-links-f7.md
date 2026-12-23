# Plan: follow-ups — dead record links and F7

Date: 2026-12-24 · Branch: `docs/followup-dead-links-f7` (flow §2.0) · Tier: Fast · Job: docs
Modules: [activity-log](../modules/activity-log/README.md), [act-as](../modules/act-as/README.md), [auth](../modules/auth/README.md), [rbac](../modules/rbac/README.md)

## Brief

- Goal: close two follow-ups. (1) Module docs link records that this repo never had. (2) Review finding F7 of `docs/reviews/2026-12-24-lessons-fold-design-r2.md`.
- Expected result: no relative link in `docs/modules/` points to a missing file. The `frontend-testing` exception line uses command form.
- Non-goals: no rewrite of module content. No recreated plans. No change to the example links in `docs/modules/announcement/` (XSS test samples, not links).

## Design

1. F7: `.agents/skills/frontend-testing/SKILL.md:82` says "a test … uses `MakeQueryClient`". Rewrite it in command form; keep the condition and `(L600)`.
2. Dead links. The import commit `40f88c54` (2026-12-21) brought these module docs without their plans, benchmarks, and QA reports. Found by a scan of every relative link and `docs/` code path in `docs/modules/`:
   - `activity-log`: README lines 3, 9, 20, 24, 130, 134, 137, 143; `api.md:21`; `data.md:28`; `ui.md:7` (plans `2026-11-24-data-retention`, `2026-11-25-activity-log-bounded-count`). Code paths: README lines 26, 125; `data.md` lines 4, 10, 31, 32; `ui.md:4` (benchmarks, QA report, plan).
   - `act-as`: README lines 3, 7; `api.md` lines 99, 101 (plan `2026-11-17-act-as`).
   - `auth`: README lines 4, 9 (plan `2026-11-16-refresh-token-retention`).
   - `rbac`: README line 6 (plan `2026-10-26-open-issues-batch-2`).
   Fix: replace each dead link with the record name in backticks. Keep anchors out. Add one line under the `Status:` line of each touched README: "Records before 2026-12-21 (plans, benchmarks, QA reports) were not imported into this repo (commit `40f88c54`)." Code paths stay as text; that line covers them.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/frontend-testing/SKILL.md` | `lessons-learned` | `bun run check:skills` exit 0; the line starts with a verb and keeps `MakeQueryClient`, the server-hydrated condition, and `(L600)` | – |
| T2 | docs | ARC | docs | `docs/modules/activity-log/README.md`, `docs/modules/activity-log/api.md`, `docs/modules/activity-log/data.md`, `docs/modules/activity-log/ui.md`, `docs/modules/act-as/README.md`, `docs/modules/act-as/api.md`, `docs/modules/auth/README.md`, `docs/modules/rbac/README.md` | `module-documentation` | The relative-link scan over `docs/modules/` finds only the `announcement` example links; positive control: the same scan at the base lists the 20 dead links | – |
| T3 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; DESIGN review by another model family `APPROVED`; `branch-finish` with `stop before push`; end stop to the user | T1, T2 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5; scope: all four modules)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: codex CLI, model gpt-6.1-sol, effort high (chosen by the user; DESIGN stage, `.agents/prompt-review.md`)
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
| docs | T1 | claude:sonnet (Agent subagent) | `7c5de438` → `764615c9` | `bun run check:skills` | 0 | `frontend-testing/SKILL.md:82` in command form; `MakeQueryClient`, the server-hydrated condition, the reason, and `(L600)` kept |
| docs | T2 | claude:sonnet (Agent subagent) | `764615c9` → `83f805f2` | `bash /tmp/dead-links/scan.sh` | 0 | 20 dead links in 8 files replaced; only the `announcement` XSS sample links remain (positive control: 20 hits at the base) |
| review DESIGN r1 | T1, T2 | codex:gpt-6.1-sol high (cli, read-only) | `83f805f2` | `codex exec -s read-only`, one inline slice of 167 lines | 0 | APPROVED with F1 low (passive voice), accepted; `docs/reviews/2026-12-24-followup-dead-links-f7-design-r1.md` |
| fix r1 | T2 | claude:opus-5-5 | `83f805f2` → `5c7988c0` | `bash /tmp/dead-links/scan.sh` | 0 | The import note uses active voice in the four READMEs; no lesson (a one-step wording slip) |
| review DESIGN r2 | T1, T2 | codex:gpt-6.1-sol high (cli, read-only) | `5c7988c0` | `codex exec -s read-only`, delta of 36 lines | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-followup-dead-links-f7-design-r2.md` |
| self-review ARC | T3 | claude:opus-5-5 | `5c7988c0` → this commit | read every changed line of the diff against the plan Design | 0 | Scope kept: 9 files; no live link removed. Out of scope, noted for a later docs job: stale `apps/api/src/...` owner paths (act-as, auth, activity-log) and old-repo issue numbers in `rbac/README.md`. Lessons: none |

## Record

QA report: n/a — documentation and skill change, no endpoint, screen, or form

Lessons: PENDING
