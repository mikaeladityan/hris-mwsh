# Worker spec

One text block per launch. Write it to a file in the session scratch directory and deliver it
with `transports.md`. Copy task IDs, skills, rules, files, and commands from the plan. Never
write them from memory. Copy every `Constraints:` line of the template into each spec; never
shorten the block (L533).
Run merges and fast-forwards in the orchestrator before the launch. A spec never asks a worker
for `git merge`: it is not in `CLAUDE_WORKER_TOOLS` (L056).
After a forward that brings a `main` merge into a track worktree, run `bun install --frozen-lockfile` there first (L273).
Write a spec with the Write tool, which expands nothing, or with a quoted heredoc. Fill the variables in a separate Python step (L119). A QA spec is a worker spec too: on 2026-12-21 an unquoted QA spec ran `git apply -R` and `go test`. Quote every heredoc that holds command text, a JSON config, or an argument. On 2026-11-29 an unquoted JSON heredoc ran the API test suite.
Quote verbatim under `Change:` each BR and AC row that a task touches; never restate one (L206, L235).
In every fe spec with UI work, quote the whole `frontend-design` Checklist (L390).
Name the path and the section of each `frontend-design` reference that its screens use (L390).
A restated rule once dropped a condition and once added a limit.

## Template

```text
Target:   Tasks <T..> of <plan path>, track <contract|be|fe|be-<module>|docs>
Worktree: <absolute path>   Branch: <branch>
Change:   <one line per task, copied from the plan>

Read first:
  - AGENTS.md, docs/ai-development-flow.md, the plan, and docs/modules/<module>/.
  - docs/product-context.md for product-domain work.
  - Run feature-context-load for this track before the first code task.
  - In a new worktree, run `codegraph init` once, then use the CodeGraph CLI before grep
    (docs/conventions/discovery.md §1). Reuse the primitives in the plan's Codebase findings.

Constraints:
  - Execution mode <1|2>. Base commit <sha>. Contract SHA <sha or "n/a">. Fork SHA <sha>.
  - REQUIRED SKILL per task — read the full .agents/skills/<name>/SKILL.md before that task:
      <T4>: <skill-a>, <skill-b>
  - Rules to meet per task: <T4>: <rule IDs>
  - Testing: docs/conventions/testing-policy.md. Write the failing test first where it
    requires TDD (backend, contract and form schemas, frontend service, hooks, and logic).
    Presentation-only UI: visual evidence; ask the orchestrator before any browser run (FQ06).
    Record one failing run for each new logic test before the task commit (L107).
    For a test written after its code: break the behavior, run the test, restore the code.
  - Use Edit or Write for every file change; never a python, sed, or heredoc rewrite. Use `git apply -R`, not `git checkout`. Do not pipe a test command (L110, L532, L595).
  - Do not use `git stash`: all worktrees share one stash stack. Record RED by running the new test before the code edit (L304).
  - Download nothing and install no tool. A toolchain mismatch ends the launch with Outcome: checkpoint (L281).
    `psql` is not on the worker allow list: the orchestrator runs those checks. A RED run against old migration SQL uses a database that the orchestrator prepares and names here (L551).
  - Do not launch any reviewer; the orchestrator runs every review (L166).
  - Session start facts: you hold <positions>; the start check is done. Run no ask-list
    command, such as `git config`; nobody answers a worker prompt (L486).
  - Stop only processes you started; report a busy host, and never stop another process (L219).
  - Never wait for a clock time. Create the data through the app or API, or mark the case NOT RUN and name its covering test. Use no sleep over 60 seconds (L598).
  - Test slot: Postgres template database <name> (contains _test), base REDIS_DB <n> (a package
    adds its slot). API port <p>, Vite port <p>. Only this worker uses this slot. apps/api/.env.test
    points at it. Put `env DATABASE_URL=<db url>` on every `migrate` command; the Go binaries read
    only the process environment. Stop before any migration if the resolved target differs from this slot.
  - Never change a constraint or table by hand, even in the test slot; a migration is the only path (L214).
  - Do not change the plan, the module docs, or the scope. A material gap → stop with
    Outcome: failed and describe the gap.
  - Scratch and probe files go to /tmp/<topic>/ only. Never create them under apps/, packages/,
    docs/, or .agents/, and never run a recursive delete on a product path (flow §8.1).
  - Commit after each task with a Conventional Commit message.

Ownership:
  - May write: <paths from the plan's ownership row; run `ls` on each one before the launch, L039>
  - May write: docs/reviews/<date>-<topic>-<track>-security.md
    (security evidence only; `bun run check:security` reads it there)
  - Must not write: anything else, including the other tracks' paths, apps/api/migrations/,
    packages/contract/, and packages/shared/ after the contract SHA (exceptions: the be track in solo mode, and in team
    mode the ARC contract dispatch for the contract paths it names; a be worker in team mode
    never writes them), the parity allowlist
    in scripts/parity/, docs/plans/, and docs/prd/README.md (the orchestrator writes the status).
  - Do not call GitHub (gh.ts). The orchestrator ticks issues from your report.

Unit of this launch:
  - <mode 1: "tasks up to the security checkpoint" | continuation | fix | mode 2: "task <T..> only">
  - Stop when the unit ends. Do not start the next unit.

Security row (when it is in this unit):
  - Run backend-security-review (be) or frontend-security-review (fe). Write every finding
    with a proposed fix to the security evidence file (feature-execute §4 step 1). check:security
    reads the skill name, `Scope:` with apps/api or apps/web, and the exact `Status: PASS` (L240).
    Keep one final `Status:` line; earlier sections write `Section result:` (L323). Start the
    evidence line with `Re-review:`; check:security matches only that line start (L341).
    Commit it. End with Outcome: checkpoint. Do not fix findings in this launch.

Final report (last message), in this order:
  1. Changed files
  2. Commands run, each with its exit code
  3. RED → GREEN evidence per new test group (failing output, then passing output; L107)
  4. Visual evidence paths for UI tasks
  5. Skills read, per task
  6. Rules marked N/A, with reasons
  7. Commit SHAs
  8. Ledger rows for these tasks, in the plan's ledger format (docs/ai-development-flow.md §7)
  9. Active process IDs, and whether the test slot is released
 10. Outcome: succeeded | failed | checkpoint — with the reason (failed) or the stopped row
     (checkpoint)
```

For the `orca` transport, Orca adds its own `worker_done` and `ask` commands to the preamble.
The worker uses them exactly as given. State in the spec: after an `ask`, end your turn and do nothing else until the answer arrives (L399).

## Variants

| Variant | `Change:` | `Ownership:` | Ends with |
|---|---|---|---|
| Docs (doc author is not the orchestrator) | Write or fix module docs or the plan | `docs/modules/<module>/`, the plan file | `succeeded` |
| Continuation (after a security checkpoint, mode 1) | Accepted security findings by ID with their fix, then the final track checks. Never the code review gate: the CODE review loop is that gate (flow §7) | Track ownership | `succeeded` — this settles the track |
| Next task (mode 2) | The next task only; add "Previous report: <path>" | That task's files | `succeeded` or `checkpoint` |
| Migration phase A (contract, or a later `be` migration) | Write the goose file `apps/api/migrations/<NNNNN>_<name>.sql` by hand, with Up and Down sections. Choose each column type by `backend-database`; list each choice in the report (L491). Apply nothing | `apps/api/migrations/` | `checkpoint`; the orchestrator then reads the SQL (`SKILL.md` O4) |
| Migration phase B | Run the O4 phase B commands; run `go tool sqlc generate` in `apps/api` for each changed `queries.sql`; commit the migration, the queries, and the generated store files | `apps/api/migrations/`, the `queries.sql` and `store/` of the module | `succeeded` |
| Fix (after a CODE review round) | Accepted findings by ID with the reviewer's fix text. Scope each ban check to the finding's lines; exclude imports that already exist on the base (L415). Name the rule rows of the touched layer; the worker checks the fix against them (L231). Before a fix dispatch says no document asks for a behavior, grep the module docs for it (L497) | Only the files in those findings. A frontend fix marks each shared helper outside the feature read-only; the worker asks before it changes one (L408) | `succeeded`; report the new SHA after the track checks pass. Give every fix dispatch the full check set of its track, verify-greps included, not only the tests (L185). Scope its test run to every folder with a changed test or a caller of a changed hook (L436) |

## Track checks

| Track | Checks |
|---|---|
| contract | `env DATABASE_URL=<track dev db> bun run --cwd apps/api migrate`, `bun run --cwd apps/api test:setup` (when a migration changed); then `bun run --cwd packages/contract gate`, `bun run --cwd packages/shared gate`, `bun run --cwd apps/api gate`, `bun run --cwd apps/web typecheck`, `bun run check:parity`. Team mode: a type error is allowed only in a caller file the hand-off lists (flow §6.2 step 4) |
| be | `bun run --cwd apps/api gate`, from `apps/api`: `go test -race -count=1 ./internal/modules/<module>/...`, `bun run check:parity` |
| fe | `bun run --cwd apps/web gate` (conventions, arch, typecheck, logic tests; the layout and rbac tests live outside the feature folders, L561), `bun run --cwd apps/web test:ui src/test/<module>` (when component tests changed), `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --include-ui` (6d also covers tests, L089) |
| docs | links resolve; `git diff --check`; when the change touches `.agents/` or the agent docs: `bun run check:skills` and `bun .agents/skills/lessons-learned/scripts/lessons.ts check` (a rewrite must keep each `(L0NN)` line of a folded lesson, L577) |

Workers never run the full gates (`backend-verify`, `frontend-verify`, `bun run check:security`,
`bun scripts/check-parity.ts --strict`). The orchestrator runs them as the O7 baseline. The
final verify is `branch-finish` §2 in O8, on the approved commit.
