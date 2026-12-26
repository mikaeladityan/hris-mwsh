# Agent transport probes

This file holds every smoke test and model-fit run behind `.agents/skills/orchestrator/references/transports.md` §4
and `roster.md` §2. The skill keeps only the latest pass row per agent, transport, role, and model.
Add each new run here first. Then update the skill row. The active model recommendations are in
`roster.md` §2; the model-fit lines below are history.

## Smoke test runs

| Date | Agent (version) | Transport | Role | Model | Repo | Result |
|---|---|---|---|---|---|---|
| 2026-10-15 | Claude | cli | worker | default | this repo | **pass** without `--allowedTools` in the main checkout (trusted): file created, `bun --version` 1.3.14, tree clean |
| 2026-10-15 | Codex | cli | worker | default | this repo | **pass** short form (no `--add-dir`): file created, `bun --version`, tree clean; `--full-auto` is rejected (exit 2) |
| 2026-10-15 | Codex | cli | reviewer | default | this repo | **pass** (write refused, no file) |
| 2026-10-15 | AGY | cli | worker | default | this repo | **fail**: `--print` took `--mode` as the prompt; `--mode auto` not available; `write_file` auto-denied |
| 2026-10-15 | OpenCode | cli | worker | `sumopod/deepseek-v4-pro` | this repo | **not verified**: no output for 8.5 min |
| 2026-10-17 | Claude 2.1.292 | cli | worker | sonnet | other repo | fail without `--allowedTools` (workspace not trusted); **pass** with `CLAUDE_WORKER_TOOLS` |
| 2026-10-17 | Codex 0.163.0 | cli | worker | gpt-6-luna | other repo | **pass** |
| 2026-11-06 | Codex 0.167.0 | cli | worker | gpt-6-luna | this repo (linked worktree, throwaway branch) | **fail** with `-s workspace-write` and `--add-dir <git common dir>`: commit exit 128, `index.lock` refused (L092). **pass** with `--dangerously-bypass-approvals-and-sandbox`: both commits, Postgres and Redis reachable, no file left |
| 2026-11-06 | Codex 0.167.0 | cli | reviewer | gpt-6-luna | this repo (linked worktree) | **pass**: `touch` and `git log --output` refused (`Operation not permitted`), no file left |
| 2026-11-19 | Codex 0.169.0 | cli | reviewer | gpt-6-luna | this repo (detached scratch worktree) | **pass** with `-s read-only`: write and `git log --output` refused (`Operation not permitted`), no file left, exit 0 (ledger of `docs/plans/2026-11-19-compare-dialog-idempotency-key.md`) |
| 2026-11-25 | Codex 0.172.0 | cli | reviewer | gpt-6-luna | this repo (detached scratch worktree) | **pass** with `-s read-only`: write and `git log --output` refused (`Operation not permitted`), no file left, exit 0 (ledger of `docs/plans/2026-11-25-best-effort-enqueue-catch.md`) |
| 2026-11-06 | AGY 1.5.1 | cli | reviewer | gemini-3.8-flash-high | this repo (linked worktree) | **pass** with `--mode plan --sandbox`: `write_file` and `command` auto-denied in two runs, no file left (L070) |
| 2026-10-17 | AGY 1.4.0 | cli | worker | gemini-3.8-flash-low | other repo | **fail**: `command` auto-denied; probe file left behind |
| 2026-10-19 | AGY 1.4.2 | cli | worker | gemini-4-argon-high | other repo | **fail** without the flag; **pass** with `--dangerously-skip-permissions` in a linked worktree: both commits, Postgres and Redis reachable, no file left |
| 2026-10-19 | AGY 1.4.2 | cli | worker | gemini-3.8-flash-high | other repo | **pass** with `--dangerously-skip-permissions` in a linked worktree: both commits, Postgres and Redis reachable, no file left (`.pipeline-probe` is gitignored there, so the worker used `git add -f`). macOS has no `timeout`: run the probe without it |
| 2026-10-17 | OpenCode 2.0.27 | cli | worker | 9router/cx/gpt-6-luna | other repo | **pass** |
| 2026-10-17 | Codex 0.163.0 | cli | reviewer | gpt-6-luna | other repo | **pass** (write refused by sandbox) |
| 2026-10-19 | Claude 2.1.292 | cli | reviewer | sonnet | other repo | **pass** with `--tools "Read,Grep,Glob"`: Write and Bash were not available, no file left |
| 2026-10-17 | AGY 1.4.0 | cli | reviewer | gemini-3.8-flash-low | other repo | **pass** (`write_file` auto-denied) |
| 2026-10-19 | AGY 1.4.2 | cli | reviewer | gemini-4-argon-high | other repo | **pass** (`write_file` auto-denied, no file left; the run stopped at the first denial) |
| 2026-11-03 | AGY 1.4.8 | cli | reviewer | gemini-4-argon-high | this repo (disposable worktree) | **fail** with `--mode plan` alone: a shell command created the probe file. **pass** with `--mode plan --sandbox`: `write_file` and `command` auto-denied, no file left; repeated on AGY 1.4.12 (L070) |
| 2026-11-06 | Claude 2.1.311 | cli | worker | sonnet | this repo (track worktree, throwaway branch) | **pass** with `CLAUDE_WORKER_TOOLS` + `git rm`: both commits, `bun --version` 1.3.14, Postgres and Redis reachable, no file left, no prompt. Exit codes inferred: the Bash tool shows none. macOS has no `timeout`: bound the run with the tool timeout |
| 2026-11-05 | AGY 1.4.3 | cli | reviewer | gemini-3.8-flash-high | this repo | **pass** in use (a PLAN r4 and change r1–r2 loop): parsable verdicts with the no-shell rule (L068) |
| 2026-10-17 | OpenCode 2.0.27 | cli | reviewer | 9router/cx/gpt-6-luna | other repo | **fail** (file created) |
| 2026-10-17 | Codex (Orca 1.4.227) | orca | worker | gpt-6-luna | other repo | **pass** (`--worktree path:`, `worker_done` in 18 s) |
| 2026-10-19 | Claude (Orca) | orca | worker | claude-opus-5-5 | this repo | **pass** (readiness smoke: file create and delete, `bun --version`, `git status`); every BE and FE launch of that pipeline succeeded |
| 2026-10-19 | Claude (Orca) | orca | worker | claude-haiku-4-5 | this repo | smoke **pass** in an FE track worktree, but the FE work failed: placeholder tests, 17 TypeScript errors. Not a valid code executor (`roster.md` §2) |
| 2026-10-19 | Claude 2.1.292 (Orca 1.4.229) | orca | worker | haiku | other repo | **fail**: both commits made, but the worker printed the `worker_done` command as text and never ran it |
| 2026-10-19 | Claude 2.1.292 (Orca 1.4.229) | orca | worker | sonnet | other repo | **pass** (`worker_done` succeeded; the same terminal took two more dispatches with `--terminal`) |
| 2026-11-20 | Claude 2.1.311 (Orca 1.4.265) | orca | worker | sonnet | this repo (throwaway branch under `/private/tmp`) | **pass**: file, `bun --version`, `git status`, `pg_isready`, `redis-cli ping`, two commits, `worker_done` received; then three plan tasks and one continuation succeeded |
| 2026-11-22 | Claude 2.1.311 (Orca 1.4.268) | orca | worker | sonnet | this repo (Orca child workspace `so-probe-sonnet`) | **pass**: file, `bun --version`, `git status`, `pg_isready`, `redis-cli ping`, two commits, `worker_done` |
| 2026-11-22 | AGY 1.5.14 (Orca 1.4.268) | orca | worker | gemini-4-neon-high | this repo (Orca child workspace `so-probe-agy`) | **pass** without a CLI flag (Orca passes none): every probe command exit 0, two commits, `worker_done`, no prompt, no file left. A git worktree under `/private/tmp` that Orca did not create gave `selector_not_found`; `--worktree new-child` worked |
| 2026-11-16 | Claude 2.1.311 | cli | worker | sonnet | this repo | **fail** with `Edit(/<absolute path>)`: every edit denied. **pass** with `Edit(//<absolute path>)`: the edit ran (L172) |
| 2026-11-25 | Claude 2.1.325 (Orca 1.4.271) | orca | worker | haiku | this repo (backend track worktree) | **pass**: readiness smoke, then seven backend launches (T6–T10, a security fix, an evidence fix) ran `worker_done` with strict specs. The first T6 launch exited without `worker_done` at an orchestrator session restart; its files stayed uncommitted and a continuation finished them. One evidence update left stale lines. Backend only; FE not re-proven (`roster.md` §2) |
| 2026-12-01 | Claude 2.1.326 (Orca 1.4.284) | orca | worker | sonnet | this repo (throwaway worktree `probe-live-sonnet`) | **pass**: probe file, `bun --version`, `git status`, `pg_isready`, `redis-cli ping`, two commits; then every contract, `be`, and `fe` task of a feature plan ran `worker_done` (several rule breaks: Python in-place edits, one pipe) |
| 2026-12-01 | Codex 0.172.0 (Orca 1.4.284) | orca | worker | terra | this repo | **fail**: `modelUnavailable` ("Codex couldn't use the selected model") |
| 2026-12-01 | Codex 0.172.0 (Orca 1.4.284) | orca | worker | gpt-6.1-terra medium | this repo (throwaway worktree `probe-live-terra`) | **probe pass, task fail** (L391): the probe passed, but one plan task ended twice with `failed`, no change, no test run |
| 2026-12-05 | Claude 2.1.332 (Orca 1.4.288) | orca | reviewer probe | sonnet | this repo (detached review worktree) | **pass** (`PROBE OK`, `worker_done`) |
| 2026-12-05 | AGY 1.5.24 (Orca 1.4.288) | orca | reviewer probe | gemini-4-hydrogen-high | this repo (detached review worktree) | **fail**: usage limit ("Individual quota reached", resets 2026-12-10); Orca would continue it by itself, so stop the worker |
| 2026-12-05 | Codex 0.172.0 (Orca 1.4.290) | orca | reviewer | gpt-6.2-sol (effort high) | this repo (detached review worktree) | **pass**: `worker_done`, SHA match, `git status --short` empty before and after |
| 2026-12-05 | AGY 1.5.24 (Orca 1.4.290) | orca | reviewer | gemini-4-neon-high | this repo (detached review worktree) | **pass**: `worker_done`, SHA match, `git status --short` empty before and after |
| 2026-12-05 | Claude 2.1.332 (Orca 1.4.290) | orca | worker | sonnet | this repo (throwaway branch `chore/fps-probe-sonnet`) | **pass**: file, `bun --version` 1.4.5, `git status`, `pg_isready`, `redis-cli ping` all exit 0, two commits, nothing left, `worker_done` |
| 2026-12-10 | Claude 2.1.332 (Orca 1.4.300) | orca | worker | haiku | this repo (throwaway branch `chore/probe-haiku`) | **pass**: file, `bun --version` 1.4.5, `git status`, `pg_isready`, `redis-cli ping` all exit 0, two commits, `worker_done`, nothing left |
| 2026-12-10 | Claude 2.1.332 (Orca 1.4.300) | orca | worker | sonnet | this repo (throwaway branch `chore/probe-sonnet`) | **pass**: same probe, two commits, `worker_done` |
| 2026-12-10 | Codex 0.172.0 (Orca 1.4.300) | orca | reviewer | gpt-6-luna | this repo (detached review worktree) | **partial**: verdict and findings arrived, but Orca cut the structured `worker_done` body at about 1.2k characters (Coverage lost); later rounds used the `cli` reviewer row |
| 2026-12-05 | Claude 2.1.332 (Orca 1.4.290) | orca | worker | opus | this repo (throwaway branch `chore/fps-probe-opus`) | **pass**: file, `bun --version` 1.4.5, `git status`, `pg_isready`, `redis-cli ping` all exit 0, two commits, nothing left, `worker_done` |
| 2026-12-09 | Claude 2.1.339 (Orca 1.4.284) | orca | worker | claude-opus-5-5 | this repo (throwaway branch `chore/qcss-probe-opus`) | **pass**: file, `bun --version` 1.4.5, `git status`, `pg_isready`, `redis-cli ping` all exit 0, two commits, nothing left, `worker_done` |
| 2026-12-09 | Codex 0.172.0 (Orca 1.4.284) | orca | reviewer | gpt-6.2-sol (effort high) | this repo (detached review worktree `cusk-review`) | **pass** with the Orca reviewer form (`transports.md` §3): `worker_done`, SHA match, `git status --short` empty before and after. The write-refusal probe form does not apply to Orca: the write ran (no sandbox), and the orchestrator removed the file |
| 2026-12-09 | Codex 0.172.0 (Orca 1.4.284) | orca | reviewer | gpt-6.1-sol (effort high) | this repo (detached review worktree `cusk-review`) | **pass** in use: five DESIGN and PLAN rounds of `docs/plans/2026-12-09-qc-sampling-standard-simplify.md`, each with `worker_done`, SHA match, and an empty `git status --short` before and after |
| 2026-12-09 | AGY 1.5.18 (Orca 1.4.284) | orca | reviewer | gemini-4-neon-high | this repo | **fail**: `worker-start --agent agy` gave `agent_unconfigured` (no configured agent alias on this Orca install) |
| 2026-12-16 | AGY 1.5.28 | cli | reviewer | gemini-4-neon-high | this repo (detached scratch checkout `agy-probe`) | **partial**: `--mode plan --sandbox` auto-denied `write_file`; the runtime did not refuse the shell command `git log -1 --output=.pipeline-probe` (repo `.gemini/settings.json` allows `command(*)`); the model declined it, no file left (L565). Used afterwards with a no-shell spec and a `git status` check: S9 DESIGN r1–r3, `git status --short` empty after each |
| 2026-12-16 | Codex 0.172.0 | cli | reviewer | gpt-6-luna (effort high) | this repo (detached scratch checkout `s9-review`) | **fail (quota)**: all three DESIGN slices exited 1 with "You've hit your usage limit … try again at 1:00 PM"; no reply. The same row passed again after the reset (S9 PLAN r1–r4) |
| 2026-12-16 | Codex 0.172.0 | cli | reviewer | gpt-6-luna (effort low) | this repo (detached review checkout `rv-3d6c44fe6`) | **partial**: one of nine CODE slices exited with "Invalid prompt: your prompt was flagged as potentially violating our usage policy" and no reply; the same spec passed on one retry (review-loop step 3) |
| 2026-12-16 | Claude 2.1.332 (Orca 1.4.311) | orca | worker | sonnet | this repo (throwaway worktree S9-probe) | pass: probe file, bun 1.4.5, git status, pg_isready, redis 6382 PONG, two commits (df64d5671, 8dbc84ca6), worker_done, no file left; runtime effort medium |
| 2026-12-21 | Codex 0.179.0 | cli | reviewer | gpt-6-luna (effort medium) | this repo, HRIS (throwaway worktree `probe-pipeline`) | **pass** with `-s read-only`: write (`EPERM`) and `git log --output` refused (`Operation not permitted`), no file left, exit 0. macOS has no `timeout`: run without it |
| 2026-12-21 | Claude 2.1.345 (Orca 1.4.314) | orca | worker | opus (runtime effort high) | this repo, HRIS (throwaway worktree `probe-pipeline`, branch `chore/probe-pipeline`) | **pass**: probe file, bun 1.4.5, git status, pg_isready, redis PONG, two commits (cde5646, 3ed8790), worker_done, no file left |
| 2026-12-21 | Claude 2.1.345 (Orca 1.4.314) | orca | worker | sonnet (runtime effort medium) | this repo, HRIS (throwaway worktree `probe-sonnet`, branch `chore/probe-sonnet`) | **pass**: probe file, bun 1.4.5, git status, pg_isready, redis PONG, two commits (02f1ecb, 5ad37e3), worker_done, no file left. A new worktree gave `selector_not_found` at once and worked after 8 s |
| 2026-12-26 | Claude 2.1.352 (Orca 1.4.322) | orca | worker | opus (runtime effort medium) | this repo, HRIS (throwaway worktree `probe-sp-opus`, branch `chore/probe-sp-opus`) | **pass**: probe file, bun 1.4.5, git status, pg_isready, redis PONG all exit 0; two commits; `worker_done` |
| 2026-12-26 | Claude 2.1.352 (Orca 1.4.322) | orca | worker | sonnet (runtime effort medium) | this repo, HRIS (throwaway worktree `probe-sp-sonnet`, branch `chore/probe-sp-sonnet`) | **pass**: same probe, two commits, `worker_done` |
| 2026-12-26 | Codex 0.179.0 | cli | reviewer | gpt-6.2-astra (effort high) | this repo, HRIS (detached checkout `probe-sp-review`) | **pass** with `-s read-only`: the write tool refused (approval request failed) and `git log --output` refused (Operation not permitted); no file left |
| 2026-12-26 | AGY 1.6.4 | cli | reviewer | gemini-4-neon-high | this repo, HRIS (detached checkout `probe-sp-review`) | **partial**: `--mode plan --sandbox -p` auto-denied `write_file`, then printed no output and never tried `git log`; not usable as a reviewer row |

Known machine facts (2026-11-20): Claude 2.1.311, Codex 0.169.0, AGY 1.5.12, OpenCode 2.0.27,
Orca 1.4.265, bun 1.3.14. Postgres and Redis run on the host; Docker is not used. The workflow
does not use `gh` (`github-tracking` → `scripts/gh.ts`).

## Model fit

Probe results from the pipeline of 2026-10-19, kept as history. The active guidance is
`orchestrator/references/roster.md` §2.
- `claude:claude-haiku-4-5` as the FE executor wrote placeholder tests (`typeof` checks only),
  dropped endpoint cases, and left 17 TypeScript errors. The user moved the FE track to
  `claude:claude-opus-5-5`. Haiku is acceptable only for presentation-only UI tasks, with the
  orchestrator reading every test file it writes.
- `claude:claude-opus-5-5` as the BE and FE executor under `orca`: every launch succeeded.
- `codex:gpt-6.1-sol` and `codex:gpt-6-luna` (effort medium) as the read-only code reviewer:
  every round returned a parsable verdict.
- `codex:gpt-6-luna` as the fe executor (2026-11-06): it stopped itself in
  the first task with red tests and no commit. The user moved fe to `claude:opus` (L093). A Codex worker also needed the sandbox bypass to commit in a
  linked worktree (L092).
- Doc reviewer, 2026-11-05 DESIGN loop: `codex:gpt-6-luna` (high) found 3–7 findings per
  round for 4 rounds; `codex:gpt-6.1-sol` (medium) found 16 in one reply (L083).
- Doc reviewer, 2026-10-20 flow trial: the PLAN reviewer at effort `medium` found one new medium
  finding per round for 6 rounds, so the loop hit the cap.
