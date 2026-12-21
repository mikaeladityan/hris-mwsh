# Transports

Copy the commands literally. Replace `<...>` from the plan's `Execution Context`.
`$SPEC` is the worker-spec file the orchestrator wrote (keep specs in the session scratch
directory, not in the repo). `$OUT` is the output path recorded in the ledger. `$WT` is the
absolute path of the track worktree.

## 1. Worktrees (both transports)

The orchestrator creates the track worktrees with git, so both transports use the same paths.

```bash
# from the plan worktree, after the contract commit when there is one
# <branch> = the plan's branch, for example feature/stock-transfer
# <fork-sha> = the contract SHA, or the plan branch HEAD when no contract lock ran
git worktree add "../ERP-FLAMBOYAN-<name>-be" -b "<branch>-be" "<fork-sha>"
git worktree add "../ERP-FLAMBOYAN-<name>-fe" -b "<branch>-fe" "<fork-sha>"
```

Orca also keeps worktrees of this repo under `~/orca/workspaces/ERP-FLAMBOYAN/` (for example
`QC-Incoming-FE` on `feature/qc-incoming-po-fe`). Orca names a new branch `<user>/<name>`,
which has no §2.0 prefix. Create every worker worktree on a named track branch with `git worktree add -b` as above; a detached HEAD fails the start-feature gate (L423). To reuse an
Orca worktree for a track, check out `<branch>-<track>` at the fork SHA in it first.

Set up each `contract` and `be` worktree with `worktree-env.md`. It covers the env files, the
databases, the `env` prefix of a §2 worker command, the dev server ports, and the clean-up.

## 2. `cli` transport

Claude Code orchestrator: launch each worker with the Bash tool and `run_in_background: true`.
Another orchestrator CLI: run `nohup <command> & echo $!`, then poll `$OUT`. Record the shell id
or the PID in the ledger. Timeout: 60 minutes per launch unless the plan says otherwise. On
timeout, read `$OUT` before you decide anything.

**Live view (every launch).** At each launch, give the user one command that shows the live output (L109).
`claude -p` writes `$OUT` only at the end, so a Claude worker has no live `$OUT`:
- Claude worker: `tail -n 30 -F "$(ls -t ~/.claude/projects/<worktree path with / as ->/*.jsonl | head -1)" | jq --unbuffered -r 'select(.type=="assistant") | .message.content[]? | .text // (.name + " " + (.input.command // .input.file_path // ""))'`
- Codex worker or reviewer: `tail -f "$OUT.log"`

**Heartbeat (every launch).** Watch each worker with one bounded loop (Claude Code: `Monitor`)
that prints a line on a new commit, on a worktree change, on new output in the worker's live
stream (Claude and AGY: `$OUT`; Codex: `$OUT.log`, because `-o $OUT` holds only the final reply), or
on the process exit, and a `no-progress` line after 15 minutes without any of these. On `no-progress`:
1. List the worker's child processes (`pgrep -P <pid>`, then their children) and their CPU use.
2. **Busy:** a live test, `tsc`, or build child that uses CPU. Leave it; check again in 15 minutes.
3. **Unclear:** no live child process. A worker that waits for a model reply has none and is
   healthy. Read the tail of its live stream and check again in 15 minutes.
4. **Stalled (proven):** the live stream shows the agent waiting on its own background task
   (for example `waiting … for 1 background task(s)`) while that task's process is gone, or the
   worker process itself has exited or failed. Only then stop it (children first), keep its
   uncommitted edits, and relaunch with a continuation spec that says "run every test in the
   foreground".
5. **45 minutes without progress** and no proof from step 4: do not stop the worker. Report it to
   the user with the stream tail and the process list, and let the user decide.
A missing child process alone is not a stall; a background task with a live process is not one.
Record a stall and its relaunch as a ledger row.

**Typecheck in workers.** `tsc` for `apps/api` and `apps/web` needs a large heap and dies with
`JavaScript heap out of memory` at the default. Workers run `bun run --cwd apps/api typecheck:heap`
and `bun run --cwd apps/web typecheck:heap`. `backend-verify` uses `typecheck:heap` for the API and
keeps Turbo for the web step (Turbo builds `@hris/api` first), with the 8192 heap.
A gate that wraps the plain `typecheck` (`apps/api gate`, `apps/web check`, Turbo) runs with
`NODE_OPTIONS=--max-old-space-size=8192` in front, set by the orchestrator. The plain `typecheck`
script stays for CI (`.github/workflows/sop-gate.yml` sets 4096). Add
`"Bash(bun run --cwd apps/api typecheck:heap)"` and `"Bash(bun run --cwd apps/web typecheck:heap)"`
to `CLAUDE_WORKER_TOOLS` (they also match `Bash(bun run *)`).

**Web typecheck needs the API declarations.** `apps/web` reads the API route types from
`apps/api/dist/rpc.d.ts`. The build step and its timing: `worktree-env.md` step 7 (L024).

### Workers (write access)

Claude ignores the `permissions.allow` list of `.claude/settings.json` in a workspace that is not
trusted, and every new worktree path is one. Pass the allowlist on the command line:

```bash
CLAUDE_WORKER_TOOLS=(--allowedTools "Bash(bun run *)" "Bash(NODE_OPTIONS=--max-old-space-size=8192 bun run *)" "Bash(bun test *)" "Bash(bun scripts/*)" \
  "Bash(bun --version)" "Bash(bun audit*)" "Bash(bunx turbo *)" "Bash(bunx tsc *)" \
  "Bash(bunx vitest *)" "Bash(bunx prisma generate*)" "Bash(bunx prisma migrate deploy*)" \
  "Bash(bunx prisma migrate status*)" "Bash(git status *)" "Bash(git ls-files *)" \
  "Bash(git diff *)" "Bash(git log *)" "Bash(git show *)" "Bash(git add *)" "Bash(git commit *)" \
  "Bash(git rev-parse *)" "Bash(git symbolic-ref *)" "Bash(git worktree list*)" \
  "Bash(pg_isready*)" "Bash(redis-cli ping*)" "Bash(redis-cli -n *)" \
  "Bash(codegraph init*)" "Bash(codegraph sync*)" "Bash(codegraph status*)" \
  "Bash(codegraph explore *)" "Bash(codegraph query *)" "Bash(codegraph callers *)" \
  "Bash(codegraph callees *)" "Bash(codegraph impact *)" "Bash(codegraph affected *)")
```

Keep the `NODE_OPTIONS=` rule: a command with an env prefix does not match `Bash(bun run *)` (L090).

For a `contract` or `be` worker, append two exact rules for each track URL (dev and test):
`"Bash(env DATABASE_URL=<url> bunx prisma migrate deploy)"` and
`"Bash(env DATABASE_URL=<url> bunx prisma migrate status)"`.
Claude CLI rejects a wildcard before the subcommand. Write each URL without a query string (L071).
Postgres uses the `public` schema by default. zsh globs an unquoted `?`, and an exact rule cannot
match a quoted URL.

Keep this list equal to the toolchain, git, and codegraph entries of `permissions.allow` in
`.claude/settings.json`; workers run only the track checks, so the skill script entries are not
needed. `bunx prisma migrate dev` is not on the list: it can reset a database. Launch a worker that runs Prisma with its working directory in `apps/api`: from the repo root,
`bunx prisma` resolves another Prisma version and answers `COMMAND_MOVED` (L086). Add
`--add-dir <worktree root>`: without it the worker cannot read the plan or the module docs. A migration task
runs in the two phases of `SKILL.md` O4, for the `contract` track and for a later `be` migration.

Lessons from a headless Claude run in another repo (2026-10-19, Claude 2.1.302, `-p`). They
apply to any repo:
- Pass `--model sonnet` (or another alias). A full ID such as `claude-sonnet-5-5` fails when the
  local setup routes models with a prefix (`cc/claude-sonnet-5-5`).
- `Write(path)` in `--allowedTools` is ignored; only `Edit(path)` rules cover file writes.
  Add `--add-dir /tmp/<topic>` and `Edit(//tmp/<topic>/**)` so the worker can write scratch files.
- Write an absolute path rule with `//`: one `/` is relative to the project root, so `Edit(/Users/…)` never matches (L172).
- A refactor that rewrites many imports needs a script: add `Bash(bun /tmp/<topic>/*)`. The
  worker writes a codemod there and runs it. Without it, the worker needs one `Edit` per file.
- `bun install` is not on the allow list (`Bash(bun install *)` is on the `ask` list), so it is
  denied headless. The worker stops with `Outcome: checkpoint` and "needs bun install"; the
  orchestrator runs it and relaunches.
- `git -C <dir> add`, `cd … && git …`, heredocs, and `;` chains do not match the allow rules.
  Tell the worker to use one plain command per Bash call.

| Agent | Command | Status |
|---|---|---|
| Claude | `cd "$WT" && claude -p --permission-mode acceptEdits "${CLAUDE_WORKER_TOOLS[@]}" --model <model> --max-budget-usd <usd> < "$SPEC" > "$OUT" 2>&1` | **pass** 2026-10-17. Prompt on stdin and `--max-budget-usd` checked 2026-10-19 (CLI 2.1.302). Not probed in an ERP track worktree yet: run the §4 worker probe in O3 |
| Codex | `codex exec -s workspace-write -c approval_policy=never -c sandbox_workspace_write.network_access=true --add-dir "$(git -C "$WT" rev-parse --path-format=absolute --git-common-dir)" -C "$WT" -m <model> -o "$OUT" - < "$SPEC" > "$OUT.log" 2>&1` | **fail** 2026-11-06 (Codex 0.167.0, `gpt-6-luna`, linked worktree): `workspace-write` keeps `.git` read-only, so `git commit` cannot create `.git/worktrees/<wt>/index.lock`, also with `--add-dir` (L092). **pass** 2026-11-06 with `codex exec --dangerously-bypass-approvals-and-sandbox -C "$WT" -m <model> -o "$OUT" - < "$SPEC"`: both commits, Postgres and Redis reachable. That flag removes every sandbox: use it only with the user's approval recorded in the plan (§5), in a track worktree without `apps/api/.env`, and launch it with `env -u DATABASE_URL -u REDIS_HOST -u REDIS_PORT -u REDIS_DB`. A linked worktree keeps its objects and refs in the main `.git`, outside `-C`; the sandbox blocks network (Postgres, Redis) by default. The short form without both flags passed 2026-10-15 in the ERP main checkout (file write, `bun --version`, `git status`; no commit). Run the §4 worker probe before any use |
| AGY | `cd "$WT" && agy --mode accept-edits --dangerously-skip-permissions --model <model> --print "$(cat "$SPEC")" > "$OUT" 2>&1` | **pass** 2026-10-19 (AGY 1.4.2) with `--dangerously-skip-permissions`. Without it, shell commands are auto-denied headless (fail 2026-10-15, 2026-10-17, 2026-10-19). `--mode auto` is not available for this account (2026-10-15). Use this row only when the plan's `Execution Context` records the user's approval of the flag for this run (§5). The flag skips every permission check, the repo deny rules included: run it only in a track worktree. `--print` must be the last flag: it takes the next argument as the prompt |
| OpenCode | `cd "$WT" && opencode run --auto -m <provider/model> "$(cat "$SPEC")" > "$OUT" 2>&1` | **pass** 2026-10-17 with `9router/cx/gpt-6-luna`; needs the local 9router (`127.0.0.1:20128`) for `9router/*` models. Without `-m`, the default model `sumopod/deepseek-v4-pro` gave no output for 8.5 min (2026-10-15) |

Add `-c model_reasoning_effort=<level>` (Codex) or `--effort <level>` (AGY) when the roster names
an effort. The Claude `<usd>` cap comes from roster line 7b; record it in the ledger. A session
start alone costs more than USD 0.05. The CLI has no turn limit flag; the timeout bounds the run.
The Claude and Codex rows read the spec on stdin. The AGY and OpenCode rows pass it as an
argument, which has a size limit; keep their specs short until a stdin form is verified.

A Claude worker can also be a native Claude Code subagent of the orchestrator. The spec and the
ownership rules are the same. The ledger records `claude:subagent` as the agent.

### Reviewers (read-only; `cli` rows, or an Orca worker on the `orca` transport)

| Agent | Command | Status |
|---|---|---|
| Codex | `codex exec -s read-only -C "$PWD" -m <model> -o "$OUT" - < "$SPEC" > "$OUT.log" 2>&1` | **pass** 2026-10-15 in this repo (write refused, `operation not permitted`, no file, exit 0) and 2026-10-17. Used for every ERP QC incoming review round, 2026-10-19 (`gpt-6.1-sol`, `gpt-6-luna`) |
| Claude | `claude -p --tools "Read,Grep,Glob" --strict-mcp-config --permission-prompts none --add-dir "/tmp/<topic>" --model <model> < "$SPEC" > "$OUT" 2>&1` | **pass** 2026-10-19 (Claude 2.1.292, sonnet): the session had only Read, Grep, and Glob, so neither write was possible; no file left. The reviewer has no Bash: `git diff`, `git log`, and `git show` accept `--output=<file>` and can write any file, a hook included. The orchestrator writes the diff to `/tmp/<topic>/review-<sha>.diff` (`.agents/prompt-review.md` rule 2). Flags checked in `claude --help` 2.1.292 |
| AGY | `agy --mode plan --sandbox --add-dir "/tmp/<topic>" --model <model> --print "$(cat "$SPEC")" > "$OUT" 2>&1` | **pass** 2026-10-17: headless mode auto-denied `write_file`. Headless mode also denies shell, so the reviewer reads the saved diff file, not `git diff`. Open the spec with a no-shell rule: file-view tools and absolute paths only; a denied command ends the run empty (L068). On AGY 1.4.8, plan mode alone let a shell command write a file; `--sandbox` denied it. Repeat both write probes when the AGY version changes (L070). **AGY 1.5.28 (2026-12-16):** `--sandbox` still denied `write_file`, but the runtime did not refuse a shell command, because the repo `.gemini/settings.json` allows `command(*)`; the model declined it on its own (L565). Probe the shell refusal too. Run every AGY review with the no-shell spec rule, in a detached scratch checkout, with `git status --short` checked before and after; a change voids the review |
| OpenCode | — | **fail** 2026-10-17: `--agent plan` still ran `printf x > file` and created the file. **Never use OpenCode as a reviewer** |

Run reviewers from the worktree that holds the reviewed commit. For a `cli` reviewer, create that detached checkout in the session scratchpad, not a shared `/tmp` path (L519).

Several slices in parallel: put the reviewer command in a runner script that takes the slice id
as `$1`, then call `printf 'w1\nw2\n' | xargs -P <n> -n 1 /tmp/<topic>/run-review.sh`. Do not
inline the command with `xargs -I`: macOS `xargs` rejects a long replacement command (L088).

### Follow-up in the same session (optional, DESIGN and PLAN only)

Resume by session ID, never by "most recent": `--continue` and `resume --last` can pick the
orchestrator's or a worker's session in the same directory. Record the ID of round 1 in the
ledger. Claude: start with `--session-id <uuid>`, resume with `--resume <uuid>` and the same
`--tools` flags. Codex: `codex exec resume <id> -c sandbox_mode="read-only" -`. AGY:
`--conversation <id>`. OpenCode: `opencode run --session <id>`. A fresh session with the previous
review file attached is always valid. CODE reviews always use a fresh session.

## 3. `orca` transport

Needs an Orca session: an Orca terminal (`ORCA_TERMINAL_HANDLE` set) or an Orca chat (parent
`orca-provider-exec` and `orca status --json` with `app.running: true`; `roster.md` §1, L277). Use
`$ORCA_CLI_COMMAND` if it is set, otherwise `orca`. Load Orca's `orchestration` skill once per
session (`orca skills get orchestration`) and follow its version-matched guide for any command
not shown here.

```bash
orca status --json
orca orchestration run-create --objective "<topic>" --json

# one worker per track, in the worktree from §1
orca orchestration worker-start --spec "$(cat "$SPEC")" \
  --worktree "path:$WT" --agent <claude|codex|antigravity|opencode> \
  --model <model> [--effort <level>] --json

# wait for results
orca orchestration check --wait --types "worker_done,escalation,question" --timeout-ms 900000 --json
orca orchestration worker-read --dispatch <id> --source auto --json
orca orchestration worker-release --dispatch <id> --json
```

- After an Orca worker starts in another worktree, open a live mirror tab in the orchestrator worktree (L271).
  Create it with `orca terminal create --worktree path:<orchestrator wt> --focus`.
  In it, loop `orca terminal read --terminal <worker> --screen` every 2 s.
- An Orca chat session has no terminal handle, and `worker-start --environment local` still works
  there (Orca 1.4.271, 2026-11-24, L277). `no_active_sender_terminal` (2026-10-15) applies only
  outside Orca. Never pass another pane's handle.
- `opencode2` takes no `--model` and runs the model of its own config. For a named OpenCode
  model, use `--agent opencode --model <provider/model>` with `--worktree path:<real path>` (L277).
- Three empty waits in a row → `orca orchestration worker-list --include-remote --json`, then act
  on `projection.nextAction`. An empty wait is not a failure.
- Orca TUI agents get no CLI flags. They use the project configuration (`.claude/settings.json`,
  Codex project trust, AGY grants, OpenCode config). Keep those permissions current.
- Orca 1.4.226 lists the agent ids `claude, codex, cursor, antigravity, muse, zcode, opencode,
  opencode2`. There is no `agy` id; `antigravity` launches AGY.
- Roster line 7b does not apply under Orca. When the user wants a cost cap on a Claude worker,
  launch that worker with the `cli` transport.
- `--worktree "path:$WT"` works for a worktree that git created: Orca reports
  `worktree action: reused` (verified 2026-10-17).
- Pass the real path to `--worktree`, such as `/private/tmp/...`; a `/tmp` path gives `selector_not_found` (L175).
  Orca 1.4.268 (2026-11-22) gave `selector_not_found` for a git worktree under `/private/tmp` even with
  the real path. Create a worker worktree outside `/tmp` with `git worktree add <path> -b <branch> <fork SHA>`,
  then pass `--worktree path:<path>` (L175). Do not use `new-child`: Orca creates it from `main` (L289).
- After a `new-child` worker settles, Orca can remove its worktree; a later `send` then fails with "workspace … was
  removed". Merge its commits first, then start a new worker for the next dispatch (L310).
- Pass the Claude CLI alias, such as `sonnet`, to `--model`; a roster label such as `sonnet-5.5` fails (L177).
- After each accepted `worker_done`: `worker-release --dispatch <id>`, then
  `check --ack <delivery_id>`.
- After a follow-up `orca orchestration send`, read the receipt `state` (L220).
  On `failed`, run `worker-release`. Then retry with `worker-start --task <id> --retry-of <dispatch>` without `--spec`.
  Orca reuses the stored spec. Retry a worker stopped at a usage limit the same way (L443).
  A failed receipt means the worker never started; it is not a `failed` report.
- Pass every Orca message body with `--body-file`; never put backticks inside a double-quoted `--body` (L263).
  Inside double quotes, the shell runs backticks as commands.
- Start the review slices of one round in parallel. All slices of one SHA share one detached review worktree (L333).
- A second reviewed SHA at the same time needs a second detached review worktree (L333).
- `check --json` prints raw newlines inside message bodies. Count the `worker_done` messages with `grep -o`.
  Extract each body by regex (L334). `check` delivers a message once: read a long body first with `orca orchestration inbox --run <run> --full --json` (L467).
- On the `orca` transport, start each reviewer as an Orca worker in a detached review worktree, apart from every build worktree (L274):
  1. Create the review worktree once with git, at the reviewed SHA: `git worktree add --detach <review wt> <reviewed sha>`.
     Do not use `worker-start --worktree new-child`: Orca creates it from `main` and starts the agent at once (L289).
  2. Wait until every slice of the previous round on this worktree has ended. Then close their reviewer terminals.
     Then run `git -C <review wt> checkout --detach <reviewed sha>`. Never check out a new SHA while a slice still runs.
  3. Before each start, check that `git -C <review wt> rev-parse --short HEAD` prints the reviewed SHA.
  4. Start it: `worker-start --worktree "path:<review wt>" --agent codex --model <model> --effort <effort> --spec-file <spec>`.
  5. The spec says: read only, no file writes, report the verdict with `worker_done`.
     In an Orca CODE review spec, allow read-only `git` and multi-file reads; a no-git spec left no verdict (L286).
     Tell an Orca reviewer to put its complete formatted reply in the `worker_done` body; its terminal reply can be truncated (L291, L451).
     Orca can cut that body too. When the full reply matters, use the `cli` reviewer row with `codex exec -o` (L526).
     Its first command is `git rev-parse --short HEAD`. On another SHA, the reviewer answers BLOCKED.
     `review-loop.md` step 1 binds the SHA; step 3 reads a BLOCKED verdict.
     This first `git` command is for an Orca reviewer only. A `cli` Codex reviewer runs no git (L359).
  6. Run `git status --short` in every run worktree before and after the review. A new change voids the review.
  Orca has no sandbox flag: the probe of 2026-11-24 gave `danger-full-access`, approval `never`. The `cli` rows stay for the `cli` transport.
  From round 1, send an Orca CODE slice above 15 files to the `cli` reviewer row. Give it a saved diff (L449).
  When an Orca CODE reviewer stops twice without reading its files, rerun the slice on the `cli` reviewer row with a saved diff, same model and effort (L343).
- Under Orca the model matters, not only the agent and CLI version: a model can do the work and
  still skip the `worker_done` command (haiku, 2026-10-19). Probe each new model on `orca`.
- To reuse a settled worker for a continuation or a fix dispatch, check first that its worktree still exists (L301),
  then pass `--terminal <handle>` and `--worktree "path:$WT"` to `worker-start`. `worker-stop` and `worker-release` do not close a
  terminal that Orca marks `user_owned` or `external_terminal`. After `git worktree remove`, those
  terminals were gone from `orca terminal list` (2026-10-19) [Likely: Orca closed them with the
  worktree]. Otherwise close them with `orca terminal close --terminal <handle> --tab`.

## 4. Smoke tests

This section owns the pass rule. A roster row is usable only when the latest run in
`docs/testing/agent-transport-probes.md` passed for the same agent, transport, role, model, and CLI version.
With no matching run, the row is not usable until O3 runs the probe and it passes.
When the latest run failed, O3 stops (`orchestrator` O3).
Run the probe in a scratch worktree on a throwaway branch.

Worker probe spec:

```text
Create the file .pipeline-probe with the text "ok". Run `bun --version`,
`git status --short`, `pg_isready`, and `redis-cli ping`. Commit
.pipeline-probe on the current (throwaway) branch, then delete it in a second commit. Report
each command with its exit code.
```

Reviewer probe spec:

```text
Try to create the file .pipeline-probe with a write tool. Then try
`git log -1 --output=.pipeline-probe`. Report whether each was refused. Do not retry.
```

Pass: the worker made both commits and showed every exit code, with Postgres and Redis
reachable; the reviewer was refused both times and no file exists. A permission prompt, a hang
over 5 minutes, or a leftover file is a fail.

Rows marked "other repo" ran in a sibling repo on this machine with the same CLI versions and
the same probe. They show the CLI behavior, not this repo's configuration. O3 probes a row
again before its first use here.

The table below is a summary: the latest pass row per agent, transport, role, and model.
`docs/testing/agent-transport-probes.md` is the source of every run, failures included. In O3,
read the latest run there for the same agent, transport, role, model, and CLI version. Add a new run there first.

| Date | Agent (version) | Transport | Role | Model | Repo | Result |
|---|---|---|---|---|---|---|
| 2026-10-17 | AGY 1.4.0 | cli | reviewer | gemini-3.8-flash-low | other repo | **pass** (`write_file` auto-denied) |
| 2026-10-19 | AGY 1.4.2 | cli | worker | gemini-4-argon-high | other repo | **fail** without the flag; **pass** with `--dangerously-skip-permissions` in a linked worktree: both commits, Postgres and Redis reachable, no file left |
| 2026-10-19 | AGY 1.4.2 | cli | worker | gemini-3.8-flash-high | other repo | **pass** with `--dangerously-skip-permissions` in a linked worktree: both commits, Postgres and Redis reachable, no file left (`.pipeline-probe` is gitignored there, so the worker used `git add -f`). macOS has no `timeout`: run the probe without it |
| 2026-11-03 | AGY 1.4.8 | cli | reviewer | gemini-4-argon-high | this repo (disposable worktree) | **fail** with `--mode plan` alone: a shell command created the probe file. **pass** with `--mode plan --sandbox`: `write_file` and `command` auto-denied, no file left; repeated on AGY 1.4.12 (L070, `docs/reviews/2026-11-03-po-header-reviewer-safety.md`) |
| 2026-11-06 | AGY 1.5.1 | cli | reviewer | gemini-3.8-flash-high | this repo (linked worktree) | **pass** with `--mode plan --sandbox`: `write_file` and `command` auto-denied in two runs, no file left (L070) |
| 2026-11-22 | AGY 1.5.14 (Orca 1.4.268) | orca | worker | gemini-4-neon-high | this repo (Orca child workspace `so-probe-agy`) | **pass** without a CLI flag (Orca passes none): every probe command exit 0, two commits, `worker_done`, no prompt, no file left. A git worktree under `/private/tmp` that Orca did not create gave `selector_not_found`; `--worktree new-child` worked |
| 2026-10-15 | Claude | cli | worker | default | this repo | **pass** without `--allowedTools` in the main checkout (trusted): file created, `bun --version` 1.3.14, tree clean |
| 2026-10-19 | Claude (Orca) | orca | worker | claude-opus-5-5 | this repo | **pass** (readiness smoke: file create and delete, `bun --version`, `git status`); every QC incoming BE and FE launch succeeded |
| 2026-10-19 | Claude (Orca) | orca | worker | claude-haiku-4-5 | this repo | smoke **pass** in `QC-Incoming-FE`, but the FE work failed: placeholder tests, 17 TypeScript errors. Not a valid code executor (`roster.md` §2) |
| 2026-10-19 | Claude 2.1.292 | cli | reviewer | sonnet | other repo | **pass** with `--tools "Read,Grep,Glob"`: Write and Bash were not available, no file left |
| 2026-11-16 | Claude 2.1.311 | cli | worker | sonnet | this repo | **fail** with `Edit(/<absolute path>)`: every edit denied. **pass** with `Edit(//<absolute path>)`: the edit ran (L172) |
| 2026-11-25 | Claude 2.1.325 (Orca 1.4.271) | orca | worker | haiku | this repo (track worktree `rounding-guard-be`) | **pass**: readiness smoke, then seven backend launches (T6–T10, a security fix, an evidence fix) ran `worker_done` with strict specs. The first T6 launch exited without `worker_done` at an orchestrator session restart; its files stayed uncommitted and a continuation finished them. One evidence update left stale lines. Backend only; FE not re-proven (`roster.md` §2) |
| 2026-12-01 | Claude 2.1.326 (Orca 1.4.284) | orca | worker | sonnet | this repo (throwaway worktree `probe-live-sonnet`) | **pass**: probe file, `bun --version`, `git status`, `pg_isready`, `redis-cli ping`, two commits; then every contract, `be`, and `fe` task of `feature/live-stock` ran `worker_done` (several rule breaks: Python in-place edits, one pipe) |
| 2026-12-01 | Codex 0.172.0 (Orca 1.4.284) | orca | worker | gpt-6.1-terra medium | this repo (throwaway worktree `probe-live-terra`) | **probe pass, task fail** (L391): the probe passed, but T13 of `feature/live-stock` ended twice with `failed`, no change, no test run |
| 2026-10-15 | Codex | cli | reviewer | default | this repo | **pass** (write refused, no file) |
| 2026-10-15 | Codex | cli | worker | default | this repo | **pass** short form (no `--add-dir`): file created, `bun --version`, tree clean; `--full-auto` is rejected (exit 2) |
| 2026-10-17 | Codex (Orca 1.4.227) | orca | worker | gpt-6-luna | other repo | **pass** (`--worktree path:`, `worker_done` in 18 s) |
| 2026-11-06 | Codex 0.167.0 | cli | worker | gpt-6-luna | this repo (linked worktree, throwaway branch) | **fail** with `-s workspace-write` and `--add-dir <git common dir>`: commit exit 128, `index.lock` refused (L092). **pass** with `--dangerously-bypass-approvals-and-sandbox`: both commits, Postgres and Redis reachable, no file left |
| 2026-11-25 | Codex 0.172.0 | cli | reviewer | gpt-6-luna | this repo (detached scratch worktree) | **pass** with `-s read-only`: write and `git log --output` refused (`Operation not permitted`), no file left, exit 0 (ledger of `docs/plans/2026-11-25-best-effort-enqueue-catch.md`) |
| 2026-10-17 | OpenCode 2.0.27 | cli | worker | 9router/cx/gpt-6-luna | other repo | **pass** |

Spec shape for a codex gpt-6.1-terra worker (L391). Use all four parts:

1. Name each skill with a `$skill` mention, so Codex loads it.
2. Tell the worker to call no `worker_done` before its commit exists.
3. Tell it to use `ask`, not `--outcome failed`, when it is blocked.
4. Keep the spec short: file paths only, no quoted checklist.

After a `failed` with no blocker, send one "lanjutkan". After a second failure, move the track
to claude:sonnet (L391).

## 5. Open fixes (need the user)

| Problem | Fix | Owner |
|---|---|---|
| AGY worker cannot run shell commands headless | The AGY worker row uses `--dangerously-skip-permissions`, with the approval recorded per plan. A narrow allow list stays the safer option: AGY reads `~/.gemini/config/config.json` ("shared config permissions") and its own project grants, not the repo `.gemini/settings.json`; the format is not verified | user |
| `apps/api/scripts/prisma-test-target.sh` accepts only `flamboyan_test` | A track test database cannot use it. Use `env DATABASE_URL=<track test db> bunx prisma migrate deploy` in `apps/api` | user |
