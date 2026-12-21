# Plan: lessons fold 2026-12-22

Date: 2026-12-22 · Branch: `docs/lessons-fold-2026-12-22` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: `lessons.ts check` warns at 19 active lessons (fold threshold 15). Move each rule into the file the agent reads at the moment of the mistake.
- Expected result: 16 lessons folded into their owner files, 3 lessons retired, 0 active lessons; `lessons.ts check` passes without the fold warning.
- Non-goals: no rewrite of TypeScript-era text in skills beyond the lines below; no product code; no change to the lesson script.

## Design

Run `lessons-learned` → Fold. Base: `origin/staging` 7ca68bd. No open PR changes a lesson file (`gh pr list`: none, L298).
Nine lessons already have their line in the owner file (`lessons.ts audit` → cited in). Their lines stay, except L579, whose owner line is narrower than its rule.
Seven lessons get a new or merged line. Three lessons are retired: their code, tool, and domain left the repo with the Go migration (ADR 0031).
Each folded entry file is removed with `git rm`; its index row keeps the id and says `folded → <owner file>`.
A retired entry keeps its file, gets a `Retired:` line under the title, and its index row says `retired`.

### Fold table

| Lesson | Decision | Owner file → section | New or changed line |
|---|---|---|---|
| L424 | Fold | `docs/testing/ci.md` → the `workflow` job paragraph (script tests) | New: "Pass the git author and committer env to every git call in a script test. Hosted runners have no `user.email` (L424)." |
| L529 | Retire | – | HRIS has no PO module; the wizard, BR8 of po-discount, and `formatDeduction` are gone (`apps/web/src/features/po` does not exist) |
| L564 | Fold | `.agents/skills/feature-discovery/SKILL.md` → step 6 | No change; the line already names the goose files in `apps/api/migrations/` |
| L565 | Fold | `.agents/skills/orchestrator/references/transports.md` → §2 AGY reviewer row | No change |
| L566 | Fold | `.agents/skills/feature-plan/SKILL.md` → task rule 2 | No change |
| L567 | Fold | `.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers | No change |
| L568 | Fold | `.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers | No change |
| L569 | Fold | `.agents/skills/file-upload/SKILL.md` → the contract table (Limits and types) | New, under the table: "Probe a library input limit with every character class before you write the limit as a rule (L569)." The old guard test is gone with the Bun API |
| L570 | Fold | `docs/ai-development-flow.md` → §2.0.1 item 3 (back-merge) | Added: "When the back-merge ports code, commit its plan mini before the first port commit. Run `check:plan-gate` before the push (L570)." |
| L571 | Retire | – | `apps/api` no longer runs `bun test`; the Bun `S3Client` spy and both test files are gone (Go API, ADR 0031) |
| L572 | Fold | `.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers | No change |
| L573 | Retire | – | The Bun `--serial` harness with one preload reset is gone; `dbtest` clones one database per Go package. Finish good sizes are ERP domain |
| L574 | Fold | `.agents/skills/feature-design/SKILL.md` → step 1, the CHECK lines (L261, L546) | New, after them: "Before a design moves rows into existing tables, list every CHECK and trigger of each target table (L574)." |
| L575 | Fold | `docs/ai-development-flow.md` → §2.0.1 item 8 (rehearse on a database clone) | Added: "On a production clone, start each API and worker with empty Google credentials, sheet sync off, and dummy S3 values (L575)." |
| L576 | Fold | `.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers, after L572 | New: "Before a parity plan note, read the main query, each filter branch, and each caller: export, print, sibling tab (L576)." |
| L577 | Fold | `.agents/skills/orchestrator/references/worker-spec.md` → Track checks, row `docs` | No change |
| L578 | Fold | `.agents/skills/orchestrator/references/transports.md` → probe source paragraph | No change |
| L579 | Fold | `.agents/skills/backend-verify/SKILL.md` → step 5 | Changed: "A test of env defaults clears every variable that has a default; the CI job of `.github/workflows/sop-gate.yml` sets several of them (L579)" |
| L580 | Fold | `.agents/skills/backend-database/SKILL.md` → Local setup, after the `cmd/migrate` paragraph | New: "The goose CLI (`go tool goose`) passes the URL to pgx unchanged. Strip the query string from `DATABASE_URL` first (L580)." |

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | the owner files of the fold table; `docs/lessons/README.md`; `git rm` of the 16 folded entry files | `lessons-learned` | `bun .agents/skills/lessons-learned/scripts/lessons.ts check` exits 0; `bun run check:skills` exits 0; `git diff --check` prints nothing | – |
| T2 | docs | ARC | docs | `docs/lessons/L529-new-screen-reuses-discount-sign.md`, `docs/lessons/L571-restore-bun-prototype-spy.md`, `docs/lessons/L573-serial-run-shared-fixture-state.md`, `docs/lessons/README.md` | `lessons-learned` | `lessons.ts check` exits 0 and prints no fold warning; `lessons.ts audit` lists 0 active | T1 |
| T3 | docs | ARC | hand-off | – | none (hand-off) | DESIGN review by another model family on the final commit (`.agents/prompt-review.md`); end stop to the user | T2 |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5; fold table approved as written)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (Orca worker), chosen by the user 2026-12-22
- Code reviewer: codex:gpt-6-luna high, read-only, DESIGN stage (flow §2.0), chosen by the user 2026-12-22
- Review cap: 2
- Finish: push + draft PR + CI check (user, 2026-12-22)
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael Aditya N; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| audit | – | claude:opus | 7ca68bd | `bun .agents/skills/lessons-learned/scripts/lessons.ts audit` | 0 | 19 active; 9 already cited by an owner file |
| launch | T1–T2 | claude:sonnet (Orca `ctx_9e1b43624cea`, run `run_1418f4797da8`) | 62207b2 | `orca orchestration worker-start --spec-file /tmp/hris-fold/spec-fold.md` | 0 | worker_done, outcome succeeded |
| T1 | T1 | claude:sonnet | 62207b2 → b229629 | `lessons.ts check`; `bun run check:skills`; `git diff --check` | 0 | 8 owner lines written or changed as the fold table says; 16 entry files removed with `git rm`; 16 index rows `folded → <owner file>` |
| T2 | T2 | claude:sonnet | b229629 → 096630e | `lessons.ts check`; `lessons.ts audit` | 0 | L529, L571, L573 have a `Retired:` line and `Status: retired`; index rows `retired`; audit: 0 active |
| verify (orchestrator) | – | claude:opus | 096630e | `lessons.ts check`; `bun run check:skills`; `git diff --check 62207b2 HEAD`; placement read of each new line | 0 | `lessons: ok (580 lessons: 0 active, 548 folded, 32 retired)`; `skill-check: 39 skills, descriptions 10652/11000 characters, 0 error`; the worker report said 9 lines, the diff holds the 8 of the spec |
| self-review ARC | – | claude:opus | 096630e | `lessons-learned` → Fold step 4 checks | 0 | each new line stands alone, keeps the conditions of its rule, and has at most 20 words per instruction sentence |
| review DESIGN r1 | – | codex:gpt-6-luna high | d93fb94 | `codex exec -s read-only` (`/tmp/hris-fold/fold-r1.txt`) | 0 | REVISE: F1 medium accepted (L579 line 21 words); no lesson, a one-step slip that Fold step 4 already covers; `docs/reviews/2026-12-22-lessons-fold-design-r1.md` |
| fix F1 | T1 | claude:sonnet (send, `ctx_87c57c287580`) | d93fb94 → 37f905f | `lessons.ts check`; `bun run check:skills`; `git diff --check` | 0 | L579 line split into two sentences of 10 and 9 words |
| review DESIGN r2 | – | codex:gpt-6-luna high | b2845ce | delta review (`/tmp/hris-fold/fold-r2.txt`) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-lessons-fold-design-r2.md` |

## Record

QA report: n/a — a docs change with no endpoint, screen, or form

Verify: `lessons.ts check` exit 0 (0 active, 548 folded, 32 retired, no fold warning); `bun run check:skills` exit 0; `git diff --check` clean. A docs-only change runs no build or tests (testing policy).

Review: DESIGN r1 REVISE (F1 accepted, fixed in 37f905f), r2 APPROVED at b2845ce.

Lessons: none — the one accepted finding (F1) is a one-step slip that Fold step 4 already covers
