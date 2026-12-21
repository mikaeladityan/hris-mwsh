---
name: feature-execute
description: 'Build phase — executes an approved plan from docs/plans/ task by task: checks the gate (start bundle or Plan stop approved, mode recorded, branch), runs a baseline, loads feature-context-load per track, then for each task loads its REQUIRED SKILL, writes the failing test where TDD applies, implements, runs the task''s Verification, commits, and adds a ledger row; runs the security and code review gates per track; supports inline execution or parallel subagents per track. Use when the user says "eksekusi plan", "jalankan plan", "mulai implementasi", "lanjut task berikutnya", after the start bundle, or when a pipeline worker runs its assigned tasks.'
---

# Feature Execute

Run the plan, not your memory of it. The plan says which skill, which files, and which check.
The layer skills say how to write the code. This skill is the loop around them.

## 1. Gate

Stop before any code when one of these fails:

- [ ] The plan exists in `docs/plans/` and the user approved it: the start bundle (Standard,
      Full) or the Plan stop (plan mini). Before that, only planning paths may change
      (`docs/ai-development-flow.md` §5 → Plan gate).
- [ ] `Execution mode` is `1` or `2`; the user chose it in the start bundle (a plan mini runs
      in mode 1). If `PENDING`, ask the question of `docs/ai-development-flow.md` §5 with the
      start bundle. Never infer it.
- [ ] The roster in `Execution Context` is filled. Full plan: `Main executor`, `Parallel executors`
      (`none` only for a track the plan does not have), `Doc reviewer`, `Code reviewer`, `Review cap`, `Finish`,
      `GitHub tracking` (`yes` or `no`), `Positions` (`SA=..; ARC=..; BE=..; FE=..; QA=..`), and
      `QA report` (`docs/qa/<file>.md` or `n/a — <reason>`). Plan mini: only `Plan approved`,
      `Transport`, `Main executor` (team mode with two tracks: `be executor` and `fe executor`),
      `Code reviewer`, `Review cap`, `Finish`, `Team mode`, and `Positions`
      (`feature-plan/templates/plan-mini.md`); its `QA report` line is in `## Record`.
      Standard and Full, single-holder job: if a field is `PENDING`, ask the `start-feature` step 4
      question with the mode question. Team mode on Standard and Full: check only the fields of the
      active phase. Fields of a later phase stay `PENDING` until their holder answers them
      (`docs/team.md` → Roster per position). A plan mini runs in mode 1. A `PENDING` executor of a
      plan mini goes back to the Plan stop (flow §5).
      Never fill a role from detection, an earlier run, or silence.
- [ ] **Executor rule** (flow §5): each track executor was asked as a choice with no default.
      A `PENDING` executor blocks the tasks of its own track. If this session's `agent:model` is not
      the executor of the track it builds, stop and ask.
- [ ] `Code reviewer` uses a model family that differs from each executor whose code it reviews
      (`.agents/prompt-review.md` rule 0). A builder never reviews its own code (rule 1).
- [ ] Every task row has `REQUIRED SKILL` and `Verification`. If not, stop and fix the plan.
      A `hand-off` row has `none (hand-off)`, and the `QA` self-review row has
      `none (QA checklist: docs/qa/README.md)`. Both load no skill (`feature-plan` → Task rules).
- [ ] You are on the plan's branch or worktree, not `main`.
- [ ] `Transport` is recorded. Who checks it:
      - **Controlling session** (the user opened it): `inline` → continue. `cli` or `orca` → use
        `orchestrator`. `PENDING` or empty → stop and ask the `start-feature` step 4 run-shape
        question; never choose `inline` silently.
      - **Pipeline worker** (started with a worker spec, `orchestrator/references/worker-spec.md`):
        do not route again. Check that the spec names this plan, these tasks, this worktree and
        branch, the mode, and your `May write` paths. Stop on a mismatch. The orchestrator owns
        the transport and the roster; a worker never asks the roster.

**Position check (team mode, before each task).** Read the task's `Owner` position and the
plan's `Positions:` line. Apply flow §5 → Position boundary: identity from `bun run team:whoami`,
the refusal, and the hand-off order. Solo mode skips this check.

## 2. Preflight (once per track)

0. Plan owner only (the inline session or the orchestrator, never a worker): set the module
   rows in `docs/prd/README.md` to `in progress` in one commit before the first launch (only
   rows that exist). `Next` lists the track positions. Team mode: skip this step. `ARC` sets
   `contract-locked` with `Next: BE, FE` in the commit of the hand-off SHA, and no track session
   edits the PRD. `docs/prd/README.md` is outside every track's `May write`.
1. Run `feature-context-load` for the track.
2. Check the environment the track needs. `be` and `contract` need Postgres and Redis
   (`pg_isready && redis-cli ping`). Before any runner or Prisma command, check the worktree
   against `orchestrator/references/worktree-env.md` (env files, database names, `REDIS_DB`, `prisma generate`).
   - The targets match `Environment per track` in the plan. Inline plan owner: when
     `Base commit` or `Environment per track` is `PENDING`, write the current `HEAD` and this
     checkout's test database and `REDIS_DB` index there (flow §6.4) before the first task.
   An `fe` track that runs only Vitest needs no Postgres or Redis.
3. Run the baseline: the track checks from `orchestrator/references/worker-spec.md` on the
   current commit. A failing baseline stops the work. Report it; do not attribute it to the
   change. Team mode exception: a type error in a caller file that the contract hand-off lists
   for this track is the expected baseline (flow §6.2 step 4). The first task of the track
   fixes it, and its Verification is the app type check, green.

   Wait for the baseline exit before editing task files; only read-only discovery may run alongside it (L156).
   Run `bun run check:bun` before `bun install` and the baseline; an older Bun cannot read `bun.lock` (L344).

One controller owns each Postgres database and `REDIS_DB` pair (a test slot). Never run two
suites against the same pair at the same time, even when the code ownership is disjoint (L031).
Every `bun test` in `apps/api` counts as a suite, a pure convention or unit test included: the
preload (`apps/api/bunfig.toml` → `src/test/preload.ts`) resets the test database and Redis first
(L031, 2026-10-24: a 3-file `r010.test.ts` run during the full suite failed 5 unrelated tests).
Only `ARCH_ONLY=1` runs and runs of `src/test/migration/` files skip that reset.
Before you stop a runner, stop its child processes too, and confirm that they exited.

## 3. Task loop

Take tasks in `Depends` order. For each task:

1. Team mode: run the position check (§1). Announce: `Invoking <skill> for <T#> <layer>.`
   Mode 2: wait for the go-ahead before each layer.
2. Load every `REQUIRED SKILL` of the task in full. A skill loaded earlier in this context does
   not need a reload unless it changed.
3. **RED** — where `docs/conventions/testing-policy.md` requires TDD, write the test and run it.
   It must fail for the expected reason. Keep the output. Backend, `@hris/shared` contracts, and
   frontend service, hooks, and logic need TDD. Presentation-only UI uses visual evidence.
4. **GREEN** — write the minimum code that passes, inside the task's `Files` only.
5. Run the task's `Verification`. Keep the output and the exit code. Follow the bounded
   execution rules in `docs/conventions/testing-policy.md`: run the affected tests first, and
   keep the broad gates for `branch-finish`.
6. Did the task meet an incident (a blocked command, a wrong assumption, a retry, a user
   correction, an accepted review finding)? Then write the lesson now (`lessons-learned`): `find`
   first, then `new` or an update. The ledger row names the lesson or says `no lesson` (L032).
7. Commit: `<type>(<module>): <T#> <summary>`. Chain a commit after a check with `&&`, never `;` (L319). One task, one commit. A lesson of the task goes into this commit.
   A commit can shift lines that module docs or the plan cite.
   Then remap those `path:line` citations in the same commit (L493).
   Stage explicit paths in a shared worktree; never run `git add -A` or `git add .` (L256).
8. Add a ledger row to the plan (format: `docs/ai-development-flow.md` §7). Commit the row with
   the next task commit, or alone as `docs(<module>): ledger`. The plan's ledger is always
   writable for the plan owner, outside every task's `Files`. A subagent does not write the
   plan. It puts its rows in its final report, and the coordinator copies them in.
9. Tick the task when the plan's `GitHub tracking` is `yes`, or `ya (issue #<n>)` on a plan mini.
   Run `github-tracking` → Task committed (`issue tick`).
   A plan mini ticks its issue `#<n>`; a full plan ticks the track issue.
   A two-track plan mini shares one issue. Each track reports its task id to the plan mini author.
   The author alone runs every tick on that issue, one at a time.
   Report a failed tick in the ledger row. Do not retry it; the commit stands.
   Pipeline workers never tick (no network, no keychain in the sandbox): the orchestrator ticks
   each task after it accepts the worker report, together with the ledger row.

A file outside the task's `Files` (the plan's ledger excepted) → stop. Either the plan is wrong
(fix it with the user) or the change is out of scope.

## 4. Gates per track

After the last task of a track:

1. Run `backend-security-review` or `frontend-security-review`. Write the findings to the
   security evidence file and add a `security` ledger row that points to it. Do not stop for the
   user: give each finding its disposition and go to step 2. Stop only for a blocker of
   `docs/ai-development-flow.md` §5. Team mode: this run is also the position's self-review;
   add the `self-review <BE|FE>` ledger row.

   The security evidence file is the file that `bun run check:security`
   (`scripts/check-security-quality.ts`) reads. Flow §7 owns its name pattern; the table in `backend-code-review/references/gate-protocol.md`
   → Security evidence file and scan loop gives the `<track>` value per side. The script finds it only under `docs/reviews/` and only
   with the `-security.md` ending. It must contain these lines:
   `Scope:` (names `apps/api` and/or `apps/web`), `Findings:`, `Remediation:`, `Re-review:`,
   and the exact line `Status: PASS` when every finding has its disposition. It must name
   `backend-security-review` for `apps/api` scope and `frontend-security-review` for
   `apps/web` scope.
   Give each branch its own security evidence file. Never append to the file of a merged branch (L098).
   Two open branches that edit one evidence file conflict at merge.
2. Fix the accepted findings test-first. Rerun the affected checks. Write each disposition under
   its finding in the same file. An accepted finding that shows a wrong habit, not a one-off
   slip, becomes a lesson (`lessons-learned`).
3. Last track only, plan owner: run the plan's `docs` tasks now. Without a `docs` task, make the
   status edits (`branch-finish` §3: module docs items `implemented`, `docs/prd/README.md`
   rows). Commit them. The last CODE review must see them (flow §7). Team mode: skip this step.
   The records task belongs to `ARC` and runs after the track hand-offs below. The CODE branch
   review that sees the records runs after them, under `QA` (`docs/team.md` → Hand-offs).
4. Run the code review gate. **Full tier:** after each track. **Standard tier:** once, after the
   last track, on `git diff <base>..HEAD` (flow §7, cap 2 rounds); skip it for earlier tracks.
   The gate is the CODE review by the plan's `Code reviewer`
   (`.agents/prompt-review.md`, `orchestrator/references/review-loop.md`). The reviewer uses the
   `backend-code-review` / `frontend-code-review` checklists. The builder never runs the code
   review gate on its own code. Record the findings. Do not stop for the user. Team mode on Full:
   this step is the per-track peer review. On Standard there is no per-track review; the peer
   position runs the whole-branch CODE review instead (flow §7). The peer position (`BE` for `fe`, `FE` for `be`) runs this review with an agent reviewer of
   another model family under it. When the peer position is `n/a`, or its holder built the
   track, the agent reviewer is the CODE reviewer alone (`docs/team.md` → Review rules).
   Before you request it, reconcile the security evidence summaries with the latest code.
   Label old rows superseded, and keep pending rows inside their table (L077).
5. Fix the accepted findings test-first. Rerun the affected checks. Send the next round to the
   reviewer in a new session, up to the `Review cap` (Standard: 2 rounds in total, the fix check
   included). Round 2 and later review only the diff since the last reviewed SHA and the open
   findings. The loop ends at the first `APPROVED`.

The gates do not wait for the user in either mode; they stop only for a blocker of flow §5 (for
example a review cap reached with high or medium findings open). Never skip a gate because the
track was small.

**Hand-off (team mode).** Full: after the track's peer CODE review is `APPROVED`. Standard:
after the track's affected tests, type check, and security gate pass; its only CODE review runs
later on the whole branch. Then commit, open or update the track PR, and report the hand-off to
`ARC`. The track branch never edits `docs/prd/README.md`. `ARC` merges the track PR into
`<branch>` and writes the `hand-off <track>` ledger row there. After the last track, `ARC` sets
the row to `built` with `Next: ARC` in the same commit (`docs/team.md` → Hand-offs). One
position writes the row at a time, so the two tracks never conflict on it. On Standard and Full
with `GitHub tracking: yes`, the hand-off also closes the phase issue. It then comments for the
next holder (`github-tracking` → Moments). Then ask the
boundary question when this holder also holds the next position (`docs/team.md` → Position
boundary). Without that, stop. Order: track peer reviews
(Full only) → track PRs merged → `ARC` records → `QA` runs the full gate once and starts the CODE
branch review on `git diff <base>..HEAD` → QA report. The
QA final review (`docs/qa/README.md`) runs in the QA holder's session, never as a continuation
of a builder session that does not hold `QA`.

**Whole-branch CODE review (two tracks).** When the plan has a `be` and an `fe` track, run one
more CODE review after both tracks passed their gates (inline) or merged (§5 step 5): same
reviewer, same `Review cap`, on `git diff <base>..HEAD`. It checks every item that a frontend gate
marked "verify after merge" (route method, `validate(...)`, `requirePerm(...)` key) against the real
routes. Before the review, the author runs `bun scripts/check-parity.ts --strict` on the merged
branch. The author gives the output to the reviewer. The reviewer runs no gate
(`.agents/prompt-review.md` → reviewer prompt, item 6). Under the `orchestrator`, O7 is this review. The status edits of step 3 come before it.

A finding is a claim, not an order. Check it against the code before you accept it. Reject it
only with evidence: a `path:line`, a test, or a rule ID. Ask when the finding is unclear; do
not guess the reviewer's intent.

## 5. Parallel subagents (one CLI)

Use this only for a Full-tier plan with two tracks when one CLI is enough. For different CLIs,
cross-agent review, or a roster, use `orchestrator`.

1. Finish the `contract` tasks yourself, if the plan has any. Record the contract SHA. When a
   subagent owns a migration, use the two phases of `orchestrator` O4:
   `bunx prisma migrate dev` is on the `ask` list and not on the worker allow list.
2. Create one worktree per track from the fork SHA: the contract SHA, or the plan branch HEAD
   when there is no contract task (`orchestrator/references/transports.md` §1).
3. Dispatch one subagent per track with the template in
   `orchestrator/references/worker-spec.md`. Each subagent runs this skill for its tasks.
4. Never let two subagents write the same path. Never edit a subagent's files yourself; send
   the fix back to it.
5. Merge each finished track with `git merge --no-ff <track-branch>`, without `-m`. Git's
   default subject `Merge branch '<track-branch>'` passes `checkSubject` in `scripts/check-commit-msg.ts`;
   a custom subject such as `merge: ...` fails `branch-finish` §1. A conflict means the
   ownership failed: stop and report.

An empty tool response does not mean that a subagent failed. Check its status or its process
before you dispatch again or take over its work.

## 6. Failures

| Failure | Response |
|---|---|
| RED test passes before the code exists | The test is wrong or the behavior already exists. Fix the test or tell the user |
| Verification fails | `bug-fix` §1–§6 only. Skip its §7–§8: the task's `Verification` and the track gates cover the fix. Put the root cause in the ledger row and write the lesson (`lessons-learned`). Do not stack guesses |
| Three failed fixes for one problem | Stop. Report the attempts and the evidence |
| Contract change needed after the lock | Stop the `fe` track. Solo: the `be` owner changes the contract and records a new SHA. Team: hand off to `ARC`; the `ARC` holder changes the contract and records a new SHA. A `BE` session never edits contract files in team mode |
| Tool or service missing (bun, Postgres, Redis) | Report the step that cannot run. The task is not done |
| Test refuses the target (`Destructive tests require ...`) | The `.env.test` target is wrong. Fix the environment; never weaken the guard |

## 7. End

When every task and both gates are closed, report the ledger and go to `branch-finish`. Team
mode: go to `branch-finish` only when this session holds `QA`, and the QA report is PASS or the
plan records `QA report: n/a — <reason>` where `docs/qa/README.md` → When a report is required
allows it (Fast, Bug). Otherwise end with the hand-off. On Standard and Full, ask the boundary
question first when this holder also holds the next position (`docs/team.md` → Boundary question).
Do not run the full verify gates here; `branch-finish` runs them once on the final code.
Under the `orchestrator`, O7 runs them once as a baseline before the CODE review. The final
verify is `branch-finish` §2. It reuses the O7 output only when every later commit is a
metadata commit (flow §1 principle 8).
