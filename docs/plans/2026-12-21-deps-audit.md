# Plan: deps-audit

Date: 2026-12-21 · Branch: `chore/deps-audit` (flow §2.0) · Tier: Fast · Job: chore
Modules: -

## Brief

- Goal: `bun run check:audit` fails on `staging` with 11 advisories (2 critical, 4 high, 4 moderate, 1 low).
- Expected result: `bun run check:audit` exits 0; every gate stays green. The plan first said "no new ignore row"; Clarification C1 below replaces that.
- Non-goals: major upgrades that the advisories do not need; the Go migration (`refactor/be-golang-bff`).
- Coverage: C1–C13 `N/A` except C8 (security) `Clear` from `bun audit` and `bun pm why` on `ebbeb2d`.

## Design

Trace (`bun pm why`, `ebbeb2d`), as `backend-dev-flow/references/dependencies.md` requires (L265):
- `vite` 8.3.5 (critical, dev server RCE): direct in `apps/web/package.json:91` (`^8.3.5`). Fix: `^8.3.7` or later.
- `ws` 8.21.3, `cross-spawn` 7.0.6, `semver` 6.3.1, `minimatch` 11.0.9: their parent ranges accept a fixed version. Fix: `bun audit fix` (inside the ranges).
- `semver` 7.8.5: `bullmq` pins `7.8.5` exactly. Fix: a root `overrides` entry `7.8.6` or later.
- `unzipper` 0.10.14 (high, Zip Slip) and `glob` 7.2.3 (moderate): only through `exceljs` (`archiver`, `unzipper`). No fixed version fits the `exceljs` 4.4.0 ranges, and before T2 `exceljs` was a production dependency, so an ignore row was not allowed (dependencies.md → Audit ignores, condition 2).
  Before T2, the only `exceljs` use was `workbookToCsvBuffer` in `apps/api/src/lib/csv.ts:129`. No file under `apps/api/src` or `apps/api/scripts` imported `lib/csv` except `src/test/lib/csv.test.ts`, and that test did not call the function. Fix: remove that function and the `exceljs` dependency.
- The existing ignore row (GHSA-g3hv-75wg-m249, `archunit`) stays.
- `minimatch` 10.2.6 (moderate, GHSA-c859-jr93-m5j4): this plan first missed it. Only `archunit` 2.5.5 (dev) brings it; the fix needs `minimatch` 11.0.8 or later, which removes `makeRe`, the same limit as GHSA-g3hv. `bun audit --production` passes. See C1.

## Clarifications

- C1 (user, 2026-12-21, during T2): Q: GHSA-c859-jr93-m5j4 stays after T2; ignore it like GHSA-g3hv, or find another way? A: accept it; add an ignore row next to the archunit row and an `--ignore` in `check:audit`. The three conditions of dependencies.md → Audit ignores hold: no fixed version for that path, dev only, the user accepts the risk.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | dependencies | `package.json` (overrides), `apps/web/package.json`, `bun.lock` | `backend-verify`, `frontend-verify` | `bun audit` lists no `vite`, `ws`, `cross-spawn`, `semver`, or `minimatch` 11.0.9 advisory; `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate`, `bun run --cwd apps/web test:ui`, `bun run --cwd apps/web build` exit 0 | – |
| T2 | be | BE | dependencies | `apps/api/src/lib/csv.ts`, `apps/api/src/test/lib/csv.test.ts`, `apps/api/package.json`, `bun.lock`, `.agents/skills/backend-dev-flow/references/dependencies.md` (the `exceljs` table cell) | `backend-verify` | `rg -n exceljs apps/api/src apps/api/package.json` no hit, with the positive control `rg -n csv-parse apps/api/package.json` one hit; `bun run check:audit` exit 0; `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/api gate` and `bun run --cwd apps/api test` exit 0 | T1 |
| T3 | be | BE | hand-off | – | none (hand-off) | `bun run check:bun`; `bun run --cwd packages/shared gate`; `bun scripts/check-parity.ts --strict`; `bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD`; `branch-finish` | T2 |

## Execution Context

- Plan approved: user, 2026-12-21 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:opus-5-5 (this session, inline)
- Code reviewer: codex:gpt-6-luna effort medium (user choice; T2 edits `.agents/skills/backend-dev-flow/references/dependencies.md`, so another model family reviews, stage DESIGN; flow §2.0, `.agents/prompt-review.md` rule 9)
- Review cap: 2
- Finish: push + draft PR + CI check (as Job 1)
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=Mikael; FE=Mikael; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Fast: the verify output goes here.

QA report: n/a — dependency versions only; no endpoint, screen, or form change

Lessons: none yet
