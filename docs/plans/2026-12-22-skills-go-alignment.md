# Plan: skills Go alignment

Date: 2026-12-22 · Branch: `docs/skills-go-alignment` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: every skill and workflow doc describes the Go API (ADR 0031), with no TypeScript-era backend instruction left.
- Expected result: the lines below name the Go code; the golden fixture text states the real gate state.
- Non-goals: no product code; no new golden fixture folder unless the user picks option B at the Plan stop; no wording change in correct history notes.

## Design

Audit at `fec10c2` (origin/staging), read from disk:
- `.agents/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `POLICY.md`, `docs/ai-development-flow.md`, `docs/conventions/`, `docs/testing/`, and `scripts/` were searched for Prisma, Hono, BullMQ, `apps/api/src`, `bun test` on the API, and TypeScript middleware names.
- Every `bun run --cwd apps/api <script>` in those files names a script of `apps/api/package.json` (0 unknown).
- `bun run check:skills` already proves every inline repo path exists.
- The remaining hits are correct: history notes, `ioredis` of the web BFF, `NODE_ENV` read by `apps/api/internal/platform/config/config.go:17`, and the contract's generated TypeScript types.

Findings to fix:
- F1 `.agents/skills/feature-discovery/SKILL.md:88` (L190) names `rateLimiter`. The Go code is `middleware.RateLimit`, which is off when `NODE_ENV=test` (`apps/api/internal/platform/httpx/middleware/limits.go:74`). The rule still holds; only the name changes.
- F2 `.agents/skills/feature-discovery/SKILL.md:89` (L292) says "read the route `validate(...)` status". A Go route chains `d.Validate` (`apps/api/internal/modules/rbac/routes.go:40`), the OpenAPI request validator in `apps/api/internal/platform/httpx/middleware/validator.go`.
- F3 `docs/conventions/testing-policy.md:83` names the gate `golden-fixtures.arch.test.ts in gate`. That test does not exist.
- F4 `scripts/check-golden-fixtures.ts:10` reads `GOLDEN_DIR = "apps/api/src/test/golden"`, a folder of the deleted TypeScript API. `bun run check:golden` and the CI step pass without checking anything. `.agents/skills/backend-dev-flow/references/rules/testing.md:156` already records this as an open item.
- F5 `scripts/check-skill-descriptions.ts:28` keeps `"prisma"` in `PACKAGE_ROOTS`. It has no effect.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `.agents/skills/feature-discovery/SKILL.md`, `docs/conventions/testing-policy.md`, `.agents/skills/feature-plan/references/plan-checks.md` (F1–F3, F6; see N1) | `lessons-learned` | `bun run check:skills` exits 0; `bun .agents/skills/lessons-learned/scripts/lessons.ts check` exits 0; `git diff --check` prints nothing | – |
| T2 | docs | ARC | scripts | F4 (option B) and F5: `scripts/check-golden-fixtures.ts`, `scripts/__tests__/check-golden-fixtures.test.ts`, `scripts/check-skill-descriptions.ts`, `scripts/__tests__/check-skill-descriptions.test.ts`, `.agents/skills/backend-dev-flow/references/rules/testing.md`, `.agents/skills/backend-dev-flow/references/rules/architecture.md`, `docs/architecture/0019-golden-fixtures.md` (amendment), `docs/architecture/README.md` (see N1, N2) | `lessons-learned` | `bun test scripts/__tests__/check-golden-fixtures.test.ts scripts/__tests__/check-skill-descriptions.test.ts` exits 0; `bun run check:golden` exits 0; `bun run check:skills` exits 0 | T1 |
| T3 | docs | ARC | hand-off | – | none (hand-off) | DESIGN review by another model family on the final commit (`.agents/prompt-review.md`); end stop to the user | T2 |

Notes:
- N1 — option B, added after the Plan stop because the choice reaches these files (no new decision):
  - F6 `.agents/skills/feature-plan/references/plan-checks.md:10` (L148) says to list `golden-fixtures.arch.test.ts`.
    That TypeScript arch test is gone. The line names the `testdata/golden/` folder and the Go runner test instead.
  - ADR 0019 Decision 1 names `apps/api/src/test/golden/` and Decision 5 the TypeScript arch test. The ADR is an approved
    record, so T2 appends an `## Amendment 2026-12-22 (Go API)` section and changes no decision text:
    the folder is a `testdata/golden/` folder of the owning package under `apps/api/internal/`; Decision 5 has no Go check yet (open);
    Decision 6 reads the new folders. The index row in `docs/architecture/README.md` names the amendment.
  - Script shape: `GOLDEN_DIR` becomes `GOLDEN_ROOT = "apps/api/internal"` and `GOLDEN_FOLDER = "testdata/golden"`.
    `isGoldenPath(path)` is true for a path under `GOLDEN_ROOT/` that holds `/testdata/golden/`. `readSnapshot` and
    `collectGoldenSets` list `GOLDEN_ROOT/` and keep only those paths. The label message names the folder pattern.
    New tests: two sets in two packages are both read; a JSON file outside `testdata/golden/` is ignored; a changed Go
    runner (`*_test.go`) in the folder needs the label. Example names use HRIS terms (for example `leave-balance`).
- N2 — F5 in full: `PACKAGE_ROOTS` (`scripts/check-skill-descriptions.ts:28`) holds `src`, `prisma`, `scripts`. A skill path that starts
  with `internal/`, `cmd/`, or `migrations/` (Go, relative to `apps/api`) is never checked. 23 such paths exist; 21 resolve.
  T2 replaces `prisma` with `internal`, `cmd`, `migrations`, adds a test for a Go-relative path (found and dead), and writes the two
  illustrative paths of `.agents/skills/backend-dev-flow/references/rules/architecture.md:30` as `internal/modules/<a>` and `internal/modules/<b>`.

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5). Golden gate: option B — the script reads every `testdata/golden/` folder under `apps/api/internal/`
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
| audit | – | claude:opus | fec10c2 | grep of TS-era backend terms; `apps/api` script names checked against `apps/api/package.json` | 0 | 5 findings (F1–F5); the other hits are correct history or web BFF text |
| launch | T1–T2 | claude:sonnet (Orca `ctx_66fb0f7dd5d9`, run `run_1418f4797da8`) | 55c422e | `orca orchestration worker-start --spec-file /tmp/hris-fold/spec-goalign.md` | 0 | worker_done, outcome succeeded; the report left out the RED output |
| T1 | T1 | claude:sonnet | 55c422e → 63428bc | `bun run check:skills`; `lessons.ts check`; `git diff --check` | 0 | F1, F2, F3, F6 lines name the Go code; `validator.go` answers 422 for a schema error and 400 for bad JSON |
| T2 | T2 | claude:sonnet | 63428bc → 26e76e9 | the two script test files; `bun run test:scripts`; `check:golden`; `check:skills`; `check:workflow` | 0 | F4 `GOLDEN_ROOT` and `isGoldenPath`; F5 Go package roots; ADR 0019 amendment; README row; the worker amended its unpushed commit once for a test sort order |
| RED (orchestrator) | T2 | claude:opus | 26e76e9 | the new tests against the scripts of 55c422e in a scratch worktree (`/tmp/hris-fold/red`, removed) | 1 (expected) | 2 fail: the Go-relative path test; the golden test file cannot import `GOLDEN_FOLDER` |
| fix runner | T2 | claude:sonnet (send, `ctx_a418e7976ba1`) | 26e76e9 → c2290bf | the same checks | 0 | the spec of 55c422e put the Go runner inside `testdata/golden/`, which Go ignores. The runner is now `<calculation>_golden_test.go` in the owning package, and `isGoldenPath` counts it, so a runner change still needs the label (ADR 0019 Decision 6). RED: 2 fail before the script change. No lesson: the ADR amendment and `rules/testing.md` now state where the runner lives |
| verify (orchestrator) | – | claude:opus | c2290bf | `bun run test:scripts`; `check:golden`; `check:skills`; `check:workflow`; `lessons.ts check`; `check:plan-gate`; `check-commit-msg`; `git diff --check` | 0 | `Ran 350 tests across 21 files`; `skill-check: 39 skills, ... 0 error`; `workflow-check: 0 error` |
| self-review ARC | – | claude:opus | c2290bf | plan checklist against the diff | 0 | F1–F6 done; ADR 0019 keeps its decision text and adds an amendment; the new lines keep their `(L0NN)` ids |
| review DESIGN r1 | – | codex:gpt-6-luna high | 328f874 | `codex exec -s read-only` (`/tmp/hris-fold/goalign-r1.txt`) | 0 | REVISE: F1 low accepted; `docs/reviews/2026-12-22-skills-go-alignment-design-r1.md`. The golden checks of Decision 6 hold |
| fix F1 | T2 | claude:sonnet (send, `ctx_3889e490ad18`) | 328f874 → f3dbdc2 | `git diff --check`; `bun run check:skills` | 0 | the sentence is two sentences; no lesson, a one-step slip |
| review DESIGN r2 | – | codex:gpt-6-luna high | 99b9cf5 | delta review (`/tmp/hris-fold/goalign-r2.txt`) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-skills-go-alignment-design-r2.md` |
| verify (orchestrator) | – | claude:opus | 9251096 → final | `check-protected-branch`, `check-commit-msg`, `check:plan-gate`, `check:golden`, `check:positions`, `check:bun`, `check:workflow`, `check:skills`, `test:scripts`, `check-parity --strict`, `lessons.ts check`, `git diff --check` | 2 → 0 | `git diff --check` found trailing spaces copied from the reviewer reply into the r2 record; removed, reply text unchanged. No lesson: a one-step slip |

## Record

QA report: n/a — a docs and script-check change with no endpoint, screen, or form

Review: DESIGN r1 REVISE (F1 low accepted, fixed in f3dbdc2), r2 APPROVED at 99b9cf5.

Lessons: none — the one incident (runner inside `testdata`) was a spec slip that the orchestrator found before review; the owner text now states the rule
