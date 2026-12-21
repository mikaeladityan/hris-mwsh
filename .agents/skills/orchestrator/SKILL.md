---
name: orchestrator
description: Runs a Standard or Full tier change end to end with several agents — detects Orca or plain CLI, asks the roster every run, drives discovery → design → plan → contract lock → parallel BE/FE worktrees → cross-agent review loops → integration → finish, and reports an evidence ledger. Use when the user says "jalankan pipeline", "orchestrator", "koordinator", "jalankan dari awal sampai PR", "pakai beberapa agent", "paralel BE FE", when .agents/prompt-pipeline.md is used, or when a plan's Execution Context names the transport `cli` or `orca`. Not for Fast tier work, chore or docs jobs, or a bugfix or hotfix that stays on the Bug tier.
---

# Orchestrator

The orchestrator is the session the user opened. It decides who does each step and how each
agent is launched. `docs/ai-development-flow.md` stays the authority for phases, tiers, and
parallel rules. The layer skills stay the authority for code.

Do not use it for the Fast tier, or when one agent can finish the change alone and the user
did not ask for multiple agents.

Job types (`docs/ai-development-flow.md` §2.0):
- `feature` (Standard, Full) and any job escalated to Standard or Full: the phases of its tier.
  A Standard tier runs O1 with the module docs delta and no separate DESIGN review (its one
  combined DESIGN+PLAN review runs in O2), and skips O4. A Full tier runs all of them.
- `bugfix` and `hotfix` on the Bug tier (not escalated): never use the orchestrator. Run
  `bug-fix`; its §7 sends the fix to the other-family reviewer. A bug that escalates gets a
  plan (`feature-plan`) and then follows its new tier here.
- `refactor` on the Fast tier, `chore`, and `docs`: never use the orchestrator.

## References

| File | Read when |
|---|---|
| `references/roster.md` | Phase 0: detection, the roster question, model families |
| `references/transports.md` | Before any launch: exact commands for `orca` and `cli`, smoke tests |
| `references/review-loop.md` | Every DESIGN, PLAN, and CODE review |
| `references/worker-spec.md` | Before each worker launch: the spec template |

## Phases

```
SESSION 1 — with the user
  O0  start-feature (step 0 job type); detect transport and agents; ask the roster (one message;
      team mode: positions too)
  O1  feature-discovery → Ready stop; feature-design → DESIGN review loop (Standard: the delta,
      no DESIGN loop here)
  O2  feature-plan → PLAN review loop (Standard: one combined DESIGN+PLAN loop) → start bundle
      (docs + plan + mode + executors)
  O3  readiness: smoke test for every roster row not yet verified; test slots

UNATTENDED — mode 1 (mode 2 stops before each launch)
  O4  contract lock: main executor in the feature worktree → contract SHA
      (migration in two phases: schema → orchestrator migrate dev --create-only → SQL review)
  O5  fan-out: one worktree per track from the fork SHA; launch tracks in parallel
  O6  per track: security checkpoint → continuation (Full: + CODE review loop per track)
  O7  integration: merge tracks into <branch>; baseline backend-verify + frontend-verify;
      check:parity --strict (verify skills scan); whole-branch CODE review loop
      (the final verify is branch-finish §2 in O8)
  O7b QA final review: security evidence, black box, white box, QA report (docs/qa/), QA final
      review round on the report commit
  O8  finish as the roster says: stop before push, or push + draft PR + CI check

SESSION 2 — with the user
  O9  report (format below); the user decides merge, revise, or close
```


## Phase notes

**O0 — roster.** Follow `references/roster.md`. Ask every role in one message with the detected
options. Record the answers in the plan's `Execution Context` when the plan exists; until then,
keep them in the session and write them in O2. An empty field stops the pipeline.

**O1, O2 — documents.** `feature-discovery` runs first and ends at the Ready stop. The doc
author writes, the doc reviewer reviews (cap from the roster). The review loops close without a
user stop; the user approves docs, plan, mode, and executors once, in the start bundle (flow §5).
After the start bundle, the orchestrator sets the PRD rows to `planned` with their `Next`
position (`docs/prd/README.md` → Status values), and with `GitHub tracking: yes` it runs `github-tracking` → Plan
approved (milestone, one issue per track) and records the numbers in the plan.
If the doc author is not the orchestrator, launch it with the worker spec in docs mode. Ask the
execution mode in the start bundle: `Execution mode? 1 = Full execution, 2 = Step-by-step.`
In team mode the `SA` holder writes discovery, README, and `ui.md`; the `ARC` holder writes
`api.md`, `data.md`, `flow.md`, and the plan (`docs/team.md`).

**O3 — readiness.** Every roster row needs a passing smoke test (pass rule: `references/transports.md` §4;
runs: `docs/testing/agent-transport-probes.md`). Run the missing probes now. A failed
probe stops here; offer a verified alternative. Never add a broader permission flag without
the user's explicit approval recorded in the plan.

Also in O3, while the user is present:
1. Create two Postgres databases per `contract` and `be` track from `Environment per track`.
   `createdb` asks for approval. Name them by `references/worktree-env.md` steps 3 and 4.
   Workers cannot run `createdb`.
2. Assign one test slot (one database and one `REDIS_DB` index) per owner. Write the table of
   slots in `Environment per track`: owner, database, `REDIS_DB`, command scope. Never give one
   slot to two runners at the same time. The orchestrator reuses the `be` slot in O7 only after
   that track settles.
   Check each `REDIS_DB` index first (`references/worktree-env.md` step 4, L105). The API tests flush their index.
3. Tell the user which commands of the unattended phase are on the `ask` list of
   `.claude/settings.json`, or on no list (they prompt by default): `git worktree add` and
   `remove`, `git merge`, `bunx prisma migrate dev` (O4 phase A), `bunx prisma migrate deploy`,
   `git push`, and `gh.ts pr create`. The
   `branch-finish` checks (`bun scripts/check-*.ts`, `bun run check:*`) are allowed. The user
   approves them for this session now, or answers each prompt when it appears. A pending prompt
   is not a pipeline failure.

**O4 — contract lock.** Only on Full with a frontend track. In team mode the `ARC` holder's
executor commits it (`docs/team.md` → Rules that change from `solo`). The main executor runs the
`contract` tasks in the feature worktree and commits (`feature-plan` rule 2: Prisma migration when the schema changes,
`@hris/shared` schemas and permission keys; no placeholder route, flow §6.2). Record the contract
SHA in the plan.

Before phase A, set up the feature worktree with the `contract` databases
(`references/worktree-env.md`). A worker cannot run `bunx prisma migrate dev`: it is not on the
worker allow list (`references/transports.md` §2). A migration task therefore runs in two phases:
1. **Phase A (worker).** The contract worker edits `apps/api/prisma/schema.prisma` only. It
   stops with `Outcome: checkpoint` and proposes the migration name.
2. **Orchestrator.** In the main session, in the same worktree, run
   `cd apps/api && env DATABASE_URL=<track dev db> bunx prisma migrate dev --create-only --name <name>`.
   The command is on the `ask` list, so the user approves it (O3 step 3). `--create-only`
   writes `prisma/migrations/<ts>_<name>/migration.sql` and applies nothing.
   Run it once per phase: it first applies every pending migration. A second, data-only
   migration gets a hand-made folder with a later timestamp (L072). After phase B, check each
   new migration on the track dev database. Compare its `_prisma_migrations.checksum` with
   `shasum -a 256` of its file.
   A Claude Code session is non-interactive, and `migrate dev` refuses it. Then write the file with
   `cd apps/api && env DATABASE_URL=<track dev db> bunx prisma migrate diff --from-config-datasource
   --to-schema prisma/schema.prisma --script > prisma/migrations/<ts>_<name>/migration.sql`. The track
   dev database must hold every earlier migration (L085).
3. **Phase B (worker, continuation).** The worker reads the SQL and removes each statement
   that the change did not intend, for example a `DROP` of an object outside the change
   (`backend-database`). Then it runs these from `apps/api`, one command per call:
   - `env DATABASE_URL=<track dev db> bunx prisma migrate deploy`
   - `env DATABASE_URL=<track dev db> bunx prisma migrate status`
   - `bunx prisma generate`
   - `env DATABASE_URL=<track test db> bunx prisma migrate deploy`
   - `bun run test:migration`

   It commits the schema and the migration in one task commit. When the worker cannot run an `env` prefix, run both deploys in the main session; never substitute `test:setup` (L492).

A migration that the `be` track adds after the lock uses the same two phases in the `be`
worktree, with the `be` databases. In team mode a schema or contract change after the lock is
`ARC` work. Pause `fe` and `be`. Dispatch the change to the `ARC` holder's executor in the
feature worktree. Record the new contract SHA. Then let each track rebase on it.

A new frontend feature folder has no backend `*.route.ts` until the `be` track merges, so the `fe` track runs `bun run check:parity` without `--strict`; O7 runs it with
`--strict` after the merge. Never add a parity allowlist entry to get a track green.

**O5 — fan-out.** Solo mode: before the first launch, set the PRD rows to `in progress`. Set
`Next` to the track positions. Team mode: the rows are already
`contract-locked`; only `ARC` edits them on `<branch>` (`docs/team.md` → Work queue).
`<branch>` is the plan's branch, with its job-type prefix (for example
`feature/stock-transfer` or `refactor/split-po-service`). Create one worktree per track from
the **fork SHA**: the contract SHA when O4 ran, otherwise the plan branch HEAD at fan-out. Record
it in the plan as `Fork SHA`. Tracks: `<branch>-be`, `<branch>-fe` (and `<branch>-be-<module>`
for a second backend module). Each worker gets its own test slot (`docs/ai-development-flow.md`
§6.4). Set up each `be` worktree with the steps below, then launch the tracks in parallel.

Worktree environment: run `references/worktree-env.md` in each `be` worktree here. Run it in the
feature worktree before O4 with the `contract` databases. Use local URLs only (L218) and a
distinct `REDIS_DB` (L123).

**O6 — tracks.** Each track runs its tasks up to its security checkpoint (after its last task;
`feature-plan` rule 6), writes the security evidence file, and ends with `Outcome: checkpoint`.
Launch one large backend task per worker launch, also in mode 1 (L215).
A launch with four large backend tasks ran out of context after one commit.
Disposition each finding (accept or reject with evidence), then dispatch the continuation:
accepted fixes and the final track checks. The worker never runs the code review gate on its
own code; the CODE review loop below is that gate (flow §7). A track is settled at
`Outcome: succeeded`. Full tier: then run its CODE review loop. Standard tier: skip the per-track
CODE review; the whole-branch CODE review in O7 is the code review gate (cap 2 rounds, flow §7).
In team mode the peer position runs that O7 review. With `GitHub tracking: yes`, the
orchestrator ticks each task of the report (`issue tick`) when it writes the ledger rows;
workers never call GitHub.

Check the content of the test files in each report, not only the pass count. A test that only
checks `typeof` or that mocks the unit under test is a finding (ERP pipeline, 2026-10-19).
Quote each new AC text verbatim in the worker spec. Before a review, match each AC label in a test to its Given and Then (L235).

**O7 — integration.** Merge each settled track or fix branch into `<branch>` with
`git merge --no-ff <track-branch>`, without `-m` (L409). Git writes its default subject
`Merge branch '<track-branch>'`, which `checkSubject` in `scripts/check-commit-msg.ts` skips. A custom subject
such as `merge: be track` is not a Conventional Commits type and fails `branch-finish` §1. A
merge conflict means the ownership failed: stop and report. Run the plan's `docs` tasks on
`<branch>` (solo: the orchestrator owns them; team: the `ARC` holder's records task, after the
`BE` and `FE` hand-offs) and commit them: the status edits must be in the approved commit
(flow §7). Then verify in two steps (flow §1 principle 8). Team mode: steps 1 and 2 belong to
the `QA` holder's session after the `ARC` records hand-off. `QA` runs the baseline once and
coordinates the CODE branch review; no builder session runs them (`docs/team.md` → Hand-offs).
1. **Baseline.** Run `backend-verify` and `frontend-verify` in full in the feature worktree;
   never narrow the API suite to a folder list (L560). Then run
   `bun scripts/check-parity.ts --strict`. Both verify skills scan from the fetched merge base
   of the PR base (`bun scripts/base-branch.ts`, flow §2.0.1) and `HEAD`. Record the last security output in the ledger and compare it
   with each evidence file's `Re-review:` line. If a line differs, dispatch an evidence update
   to its owner. Merge the owner's commit into `<branch>` with `git merge --no-ff`, then rerun
   the scan. A failure in worker code goes to its owner as a fix dispatch, even
   for one line (Rules, L087).
2. Run the whole-branch CODE review loop on `git diff <base>..HEAD`. Between rounds, the fix
   owner runs only the affected tests and tsc (L033).
3. **Final.** The final verify is `branch-finish` §2 in O8, on the final commit. It reuses this
   baseline when every later commit only adds the QA report, review records, or ledger rows
   (`branch-finish` §2). A scope that no fix touched keeps its baseline evidence (testing policy).

**O7b — QA final review.** After O7 is APPROVED, the `QA` holder's session (a new session,
read-only on code) writes `docs/qa/<YYYY-MM-DD>-<topic>.md` from `docs/qa/template.md`: black box
cases per AC, white box rows per BR, the security evidence check, and the sign-off. It writes
only `docs/qa/`, its review records in `docs/reviews/`, and the plan ledger. Then QA runs the QA
final review round on the report commit (`.agents/prompt-review.md` → Team mode) with the agent
reviewer of another model family. A FAIL goes as a fix dispatch to the owner position. Each fix
commit gets a CODE review round on its delta (`references/review-loop.md`), then QA reruns the
affected cases and the QA final review round on the new head. O8 starts only when the CODE
review covers the head code and the QA final review is `APPROVED` (`POLICY.md` → Manual merge
rule, item 3). A `solo` run without an endpoint, screen, or form change
records `QA report: n/a — <reason>`, skips O7b, and goes from O7 to O8 when the CODE review is
`APPROVED`. In `solo` mode the user signs the black box part in the end
stop. When the QA holder built a track, its final review goes to another holder or the agent
reviewer (`docs/team.md` → Review rules).

**O8 — finish.** Run the finish the roster chose (`branch-finish` §5). Without
"push + draft PR", stop with the branch ready and report.

## Rules

- The orchestrator never edits worker code. It sends a fix dispatch to the owner. An
  orchestrator edit would have no independent reviewer.
- Launch every reviewer read-only where the transport allows it: a read-only `cli` reviewer row, or on `orca` a detached review worktree (L274).
  Orca has no sandbox: its spec forbids writes, and a change in `git status` after the review voids it (`references/transports.md` §3).
- A reviewer's model family differs from the author's model family (`references/roster.md`).
- In a read-only codex review spec, the orchestrator checks HEAD before the launch. A `cli` reviewer runs no git (L359); an Orca reviewer may run read-only git (L286).
- Every launch and every review round adds one row to the plan's `## Ledger`
  (`docs/ai-development-flow.md` §7). Only the orchestrator writes it.
- A worker report is a claim. Check its commit exists and rerun one `Verification` before you
  accept `succeeded`. Match a code list against every code an audit report names, its notes included, not only its main list (L418).
- Before you accept a report, read its transcript for forbidden commands: any reviewer launch, `git checkout`, and piped gates (L166).
- Copy the report summary (commits, checks, outcome) into the plan ledger before the next launch.
  `/tmp/<topic>/` does not survive a restart; a launch that a restart stopped gets a resume note (L094).
- An empty wait or a silent process is not a failure. Inspect the worker before you retry,
  launch a duplicate, or take over its work.
- **Heartbeat (L025).** While a worker runs, check it every 15 minutes: a new commit, a changed file in
  its worktree, or new output in `$OUT`. After 15 minutes with none of these, inspect it at once
  (`references/transports.md` §2 → Heartbeat). Stop and relaunch it only when the inspection proves
  a stall (`transports.md` → Heartbeat step 4); a running child process or a waiting model reply is
  not a stall.
- Before you stop a runner, stop its child processes and confirm that they exited.
- Never infer a model or a transport from the last run.
- **Position boundary** (team mode; flow §5, `docs/team.md`). Each worker spec names the
  positions its holder holds. A worker runs only tasks whose `Owner` is one of them. At a
  hand-off row it stops and reports the next position and holder. The orchestrator never runs
  a task of a position whose holder it is not, unless the roster gives it that position.

## Stop rules

Stop and report in the session-2 format when:

- a roster field is empty, a needed position is `PENDING`, or a reviewer shares the author's
  model family;
- a roster row has no passing smoke test;
- `docs/ai-development-flow.md` §5 stops apply: material ambiguity, failed baseline, destructive
  action, missing authority, open decision from `AGENTS.md`, external blocker;
- a review returns `BLOCKED`, or high or medium findings stay open after the review cap;
- a reviewer gives no verdict, an empty reply, or a non-zero exit twice for one round
  (`references/review-loop.md`); report the raw output path;
- a worker reports `failed` (no automatic retry);
- a worker times out and inspection shows it waits on a permission prompt;
- a merge conflict happens in O7;
- contract drift happens after the frontend track already paused once for the same contract.

## Session-2 report

```markdown
## Pipeline report — <topic>
- Branch / PR: <branch> / <PR url or "not pushed">
- Tier / mode / transport: <Standard|Full> / <1|2> / <orca|cli>
- Roster: doc author <a:m>, doc reviewer <a:m>, main <a:m>, parallel <track a:m, ...>, code reviewer <a:m>
- Contract SHA: <sha or "n/a">; Fork SHA: <sha>; HEAD: <sha>
- Positions: SA=<holder>; ARC=<holder>; BE=<holder>; FE=<holder>; QA=<holder>
- QA report: docs/qa/<file>.md (<PASS|FAIL>) or n/a — <reason>

### Ledger
<copy of the plan's ledger; review rows included>

### Open findings (need your decision)
- ...

### Accepted risks (low only)
- ...

Decision needed: merge / revise / close
```
