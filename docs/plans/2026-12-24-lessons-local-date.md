# Plan: lessons.ts writes the local date

Date: 2026-12-24 · Branch: `bugfix/lessons-local-date` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: `-` (tooling: `.agents/skills/lessons-learned/scripts/`)

## Brief

- Goal: `lessons.ts new` stamps a new lesson with the UTC date. East of UTC, before the UTC day turns, that is one day early.
- Expected result: a lesson without `--date` gets the local calendar date, in its entry file and in its index row.
- Non-goals: no change to existing lesson dates. No other script.

## Design

- Symptom: L601 was created at 2026-12-24 00:48 WIB (commit `8fbfd78e`, `+0700`). `lessons.ts new` wrote `Date: 2026-12-23` and the index row `2026-12-23` (review `docs/reviews/2026-12-24-module-docs-stale-paths-design-r2.md` → F5).
- Trigger: `lessons.ts new` without `--date`, when the local date and the UTC date differ (in WIB, 00:00–06:59).
- Expected result and source: the local date. Plans, review files, and commit dates of this repo use the local date (`docs/plans/2026-12-24-*`, commit `8fbfd78e` dated `2026-12-24 00:48:19 +0700`); the reviewer of r2 asked to match them.
- Root cause: `today()` returns `new Date().toISOString().slice(0, 10)` (`.agents/skills/lessons-learned/scripts/lessons.ts:65-67`). `toISOString` formats in UTC. `renderEntry` (`:70`) and `createLesson` (`:132`) both use it.
- Failing test (T1, written in the scratch worktree `/tmp/lessons-date/repro`): `createLesson without a date stamps the local date, not the UTC date` in `lessons.test.ts`. It sets `TZ=Asia/Jakarta` and the system time `2026-12-23T17:49:00Z`. RED output: `Expected to contain: "Date: 2026-12-24 ·"`, received `Date: 2026-12-23`.
- Fix: `today()` builds `YYYY-MM-DD` from `getFullYear`, `getMonth`, and `getDate` (local time). Probe in the scratch worktree: 30 pass, 0 fail.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | tests | `.agents/skills/lessons-learned/scripts/lessons.ts`, `.agents/skills/lessons-learned/scripts/lessons.test.ts` | `bug-fix`, `lessons-learned` | `bun test ./.agents/skills/lessons-learned/scripts/lessons.test.ts -t "local date"` fails first (RED), then the whole file passes; `bun run test:scripts` passes | – |
| T2 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; CODE review by another model family `APPROVED`; `branch-finish` with `stop before push`; end stop to the user | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: codex CLI, model gpt-6.1-sol, effort high (CODE stage; the branch edits `.agents/skills/`)
- Review cap: 5
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| fix | T1 | claude:sonnet (Agent subagent) | `dcc8c1a3` → `3f54280c` | `bun test …/lessons.test.ts -t "local date"` RED, then the whole file; `bun run test:scripts` | 0 | RED received `Date: 2026-12-23`; GREEN 30 pass. `test:scripts` failed 1 before `bun install` (`vitest` missing, same on the baseline), then 368 pass. The executor ran `git stash` for the baseline; worker spec forbids it (L304); restored cleanly, no lesson (rule exists) |
| review CODE r1 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `9745291f` | `codex exec -s read-only`, 72 diff lines | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-lessons-local-date-code-branch-r1.md` |
| fix C1 | T1 | claude:opus-5-5 | `9745291f` → `45dd84d1` | probe `/tmp/lessons-date/probe/tz.test.ts`; `lessons.test.ts`; `bun run test:scripts` | 0 | Coordinator finding C1: the restore set `TZ="undefined"`; fixed in `45dd84d1`; 30 pass, 368 pass; lesson L605 (created as L602, renumbered after #115 took L602–L604) |
| review CODE r2 | T1 | codex:gpt-6.1-sol high (cli, read-only) | `ce0000b5` | `codex exec -s read-only`, delta of 17 lines | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-lessons-local-date-code-branch-r2.md` |
| self-review ARC | T2 | claude:opus-5-5 | `ce0000b5` → this commit | diff read against the bug report | 0 | Fix at the root cause; both outputs tested; `TZ` restore checked set and unset |
| merge base | – | claude:opus-5-5 | `c69645a5` → `4d3e110f` | `git merge origin/staging`; `lessons.ts merge-check`; `lessons.ts check` | 0 | PR #115 took L602–L604; this branch's L602 renumbered to L605 with its citations; both checks ok |
| review CODE r3 | – | codex:gpt-6.1-sol high (cli, read-only) | `4d3e110f` | `codex exec -s read-only`, delta of 97 lines | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-lessons-local-date-code-branch-r3.md` |

## Record

Bug: `lessons.ts new` without `--date` stamps the UTC date; in WIB before 07:00 that is one day early (L601 got 2026-12-23 on 2026-12-24).
Root cause: `today()` returned `new Date().toISOString().slice(0, 10)`, and `toISOString` formats in UTC — evidence: `.agents/skills/lessons-learned/scripts/lessons.ts:65-67` at `dcc8c1a3`; the RED test below.
Fix: `today()` builds `YYYY-MM-DD` from the local `getFullYear`, `getMonth`, and `getDate` (`3f54280c`).
Test: `createLesson without a date stamps the local date, not the UTC date` (`lessons.test.ts`; `TZ=Asia/Jakarta`, system time `2026-12-23T17:49:00Z`) — failed before (`Expected to contain: "Date: 2026-12-24 ·"`, received `Date: 2026-12-23`), passes after.
Verification: `lessons.test.ts` 30 pass, 0 fail; `bun run test:scripts` 368 pass, 0 fail (after `bun install`; before it, 1 unrelated failure: `vitest` was not installed in this checkout, the same on the baseline); `lessons.ts check` exit 0. The full gate follows in `branch-finish` §2.
Security: none — checked: the diff touches only a local docs tool and its test; no production source under `apps/`, no input from a network, no file path built from user input beyond the existing slug check (`lessons.ts:122`). No evidence file needed (`check:security` scope).
Review: `docs/reviews/2026-12-24-lessons-local-date-code-branch-r1.md` (APPROVED; then coordinator finding C1, fixed), `docs/reviews/2026-12-24-lessons-local-date-code-branch-r2.md` (APPROVED at `ce0000b5`)
Related risks: `renderEntry` and `createLesson` share `today()`; the test covers both outputs. A lesson created exactly at local midnight takes the new day, as intended.
Lessons: L605 (restore an unset env var with delete; created as L602, renumbered after the merge of PR #115)

QA report: n/a — tooling script, no endpoint, screen, or form
