# Plan: skills hygiene

Date: 2026-12-21 · Branch: `chore/skills-hygiene` (flow §2.0) · Tier: Fast · Job: chore
Modules: `-`

## Brief

- Goal: the skills in `.agents/skills/` carry ERP leftovers, dead paths, and descriptions that are too
  long for the agent skill listing.
- Expected result: a script checks the description budget and the dead paths in CI; every skill has a
  short description; no ERP leftover or dead path remains in the touched skills; `AGENTS.md` states the
  authoring rules.
- Non-goals: `feature-discovery` (in use by the job `refactor/be-golang-bff`); Go-specific content of the
  `backend-*` skills (later job); `docs/lessons/` (its L-numbers are cited by many skills).

## Design

- Findings (2026-12-21): descriptions total 26,219 characters; `frontend-design` has 1,043; 9 skills show
  no description in the Claude Code listing; about 63 dead paths; 142 "ERP" and 195 "supplier" hits;
  worktree names say `ERP-FLAMBOYAN-<name>`.
- T1 adds `scripts/check-skill-descriptions.ts`: each `SKILL.md` description at most 1,024 characters,
  all descriptions at most 11,000 characters, and every repo path that a skill cites exists. It adds a
  test in `scripts/__tests__/`, a root script `check:skills`, and a step in `.github/workflows/sop-gate.yml`.
- T2 shortens the descriptions, gives the 9 skills a description, and replaces the ERP leftovers and dead
  paths with HRIS terms (`docs/product-context.md`) or removes them.
- T3 adds the authoring rules to `AGENTS.md` → Skills: the budget, the path check, and HRIS-only examples.
- The script is self-contained. It cites no other repository.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | tooling | `scripts/check-skill-descriptions.ts`, `scripts/__tests__/check-skill-descriptions.test.ts`, `package.json`, `.github/workflows/sop-gate.yml` | `lessons-learned` (find) | `bun test scripts/__tests__/check-skill-descriptions.test.ts` (fails first) | – |
| T2 | docs | ARC | skills | `.agents/skills/**` except `feature-discovery/` | `lessons-learned` (find) | `bun scripts/check-skill-descriptions.ts` exit 0; `rg -i "ERP-FLAMBOYAN\|supplier" .agents/skills -g '!feature-discovery/**'` shows no hit outside a cited lesson | T1 |
| T3 | docs | ARC | agent docs | `AGENTS.md` | – | `bun scripts/check-workflow.ts` exit 0; `bun test scripts/__tests__` green | T2 |

## Execution Context

- Plan approved: user, 2026-12-21 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline in the executor's own Orca session
- Main executor: claude:opus (Orca worker), chosen by the user
- Code reviewer: codex:gpt-6-luna effort medium (DESIGN review, `.agents/prompt-review.md`), chosen by the user
- Review cap: 3
- Finish: push + draft PR + CI check
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| launch | T1–T3 | claude:opus (orca) | e166720 → 8edea9e | worker spec | 0 | succeeded; orchestrator rerun: `bun scripts/check-skill-descriptions.ts` exit 0 (10440/11000), `bun test scripts/__tests__` exit 0 (266 pass) |
| DESIGN r1 | – | codex:gpt-6-luna medium | 8edea9e | `codex exec -s read-only` | 0 | REVISE: F1 accepted, fixed in 54731a3 |
| DESIGN r2 | – | codex:gpt-6-luna medium | 54731a3 | 5 slices | 0 | REVISE: 6 accepted (fixed in 4dd1a54), 1 rejected with evidence |
| DESIGN r3 | – | codex:gpt-6-luna medium | 4dd1a54 | `codex exec -s read-only` | 0 | REVISE with one finding, rejected with evidence; loop closed |

## Record

QA report: n/a — tooling and skill text only, no endpoint, screen, or form

Lessons: none yet
