---
name: feature-plan
description: 'Plan phase. Fast and Bug get a plan mini and a Plan stop. Standard and Full get a plan in docs/plans/: contract lock, task table with owner and Verification, Execution Context, and ledger. Use after feature-design, or for "bikin plan", "pecah jadi task".'
---

# Feature Plan

**Team mode position:** `ARC`, or the path holder for a plan mini. Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

A plan says **who does what, in which order, checked how**. The layer skills say how to write
the code, so the plan does not repeat it. Templates: `templates/plan.md` (Standard, Full) and
`templates/plan-mini.md` (Fast, Bug).

Plan gate and "skip the plan": flow §5 → Plan gate.

Owner (`docs/team.md`): `ARC` writes the plan of Standard and Full. The plan mini author follows
`docs/team.md` → Position boundary → Plan mini author. The holder of every touched path writes it.
`ARC` writes it when the paths belong to two holders. In `solo` mode the one developer holds `ARC`.

## Plan mini (Fast, Bug)

1. Copy `templates/plan-mini.md` to `docs/plans/YYYY-MM-DD-<topic>.md`.
2. Fill `## Brief` and `## Design` (at most 10 lines). Bug: the `bug-fix` capture, the failing
   test that T1 writes, the expected result with its source, and the root cause with
   `path:line`. Fast: the approach, the files, and the reason. End a Fast Design with the
   `Coverage:` line of the template: the categories C1–C13 of
   `feature-discovery/references/coverage.md` §1, grouped by status.
3. Write 1–3 tasks in the same table shape as the full plan, with the `Owner` column, so the
   board draws them. No per-position groups and no `## Per position` table: the last task names
   the hand-off. A fourth task or a Standard trigger means a wrong tier: escalate (flow §2.0
   rule 4). In solo mode a second track also means a wrong tier. In team mode a plan mini may
   hold one `be` and one `fe` track (`docs/team.md` → Plan mini author).
4. Fill `## Execution Context`: mode `1`, `Transport: inline`, `Main executor: PENDING`, the
   reviewer from the step 0 line, the cap, `Team mode`, and `Positions`. Team mode with two
   tracks: `Main executor` becomes `be executor` and `fe executor`, both `PENDING`. A plan mini
   has no other roster field (`templates/plan-mini.md`). `Finish` is `stop before push` unless the user
   named another.
5. Run `design-board` with `--plan <plan>` (no `--open` needed; give the user the path).
   Commit the plan mini alone as `docs(plan): <topic>`.
6. Ask the Plan stop in one message (flow §5). The message holds these items:
   - the plan path and the board path;
   - `Setujui plan? ya / revisi <apa>`;
   - the executor question as a choice of the detected `agent:model` values (flow §5 →
     Executor rule). One track: `Main executor?`. Team mode with two tracks: `be executor?`
     and `fe executor?`. Never pre-fill an executor;
   - `Perlu buat issue di GitHub, lalu update otomatis saat task selesai? ya / tidak`.

   Run `github-tracking` → Plan stop (Fast, Bug) only after the plan is approved and the answer
   is `ya`. Record the answers in `## Execution Context`. Team mode: ask the holder choice and the parallel option for each
   track at this stop (`docs/team.md` → Position boundary).
   Commit the approved plan mini alone before the first commit that changes code (L347).
   Then start in mode 1. No doc review.

## Full plan (Standard, Full)

**Gate:**
- Classify escalated fixes touching both `apps/api` and `apps/web` as Full tier (L143).
- Run `start-feature` steps 0–4 before this skill, also when the user starts here (L318). In team
  mode on Standard and Full, the `ARC` holder asks its roster at the phase start (`docs/team.md` →
  Roster per position). In solo mode, and for a single-holder job, the roster comes from step 4.
- `feature-discovery` passed the Ready stop, and `feature-design` wrote the module docs: the
  folder on Full, the delta in the touched files on Standard. A platform change has no module
  folder: its input is the ADR in `docs/architecture/` plus the `## Discovery` section of the
  plan (`feature-design` → platform row). The user approves the docs together with the plan in
  the start bundle (flow §5), not before.
- Keep `## Ledger` the last section of the plan; place `## Discovery` above it (L314).

## Steps

1. **Read** the module docs that `feature-design` wrote (Full: the folder; Standard: the delta;
   platform: the ADR and the plan's `## Discovery`; the user approves them in the start bundle), the affected code (`docs/conventions/discovery.md`), the rules of each track (`backend-dev-flow/references/rules.md`,
   `frontend-dev-flow/references/rules.md`), and the layer → skill maps in
   `backend-dev-flow` and `frontend-dev-flow`.
2. **Write the change brief** (5–10 lines): what changes, why, links to the module doc sections,
   non-goals. Standard tier links the module docs delta and adds the codebase findings
   (`docs/conventions/discovery.md` §5).
   Check existing module README rule and AC IDs before assigning new IDs (L146).
   - A platform change with no module folder still needs diagrams when it changes structure.
     A platform or architecture change writes an ADR in `docs/architecture/` with Mermaid
     blocks: topology, dependencies, request flow, and an ERD when tables change. A module
     change updates the module's `data.md` or `flow.md` instead. The change brief links them.
3. **Write the tasks** as one table (rules below) in `docs/plans/YYYY-MM-DD-<topic>.md`. Load
   `references/plan-checks.md` first: its greps decide owner rows.
4. **Write the ownership table** for every track (rules below).
5. **Add `## Execution Context`** and an empty `## Ledger`. Copy the run shape and roster answers
   from `start-feature` step 4 (`Transport`, `Orchestrator`, executors, `Doc author`, reviewers,
   cap, finish, `GitHub tracking`, `Team mode`, `Positions`). Team mode: the contract executor
   (`ARC`) and the `be` executor (`BE`) are two fields, also with one holder. In team mode
   `start-feature` step 4 asks only `Positions` and `GitHub tracking`. Each holder fills its own
   fields at its phase start (`docs/team.md` → Position boundary → Roster per position).
   Executor fields follow flow §5 → Executor rule. Keep `PENDING` for every field not decided
   yet. `Execution mode` is always `PENDING` here: the start bundle asks it.
6. **Check** the plan against the checklist. Run `references/plan-checks.md` again. Commit the plan (`docs(plan): <topic>`).
7. **Approval:** load the `design-board` skill and run its render script with `--plan <plan>`
   (add `--module docs/modules/<module>` only when that folder exists, and `--doc <file>` for
   each ADR or design doc the brief links) and `--open`, so the user sees the diagrams and the
   task graph. In a pipeline, the orchestrator runs the PLAN review loop first;
   inline, when `Doc reviewer` is not `none`, run `.agents/prompt-review.md` stage PLAN first
   (Full; its DESIGN review ran in `feature-design`). On Standard, that stage is one combined
   DESIGN+PLAN review of the module docs delta and the plan (flow §7).
   When you ask the start bundle, set the PRD rows to `Next: USER` (status stays `designed`).
   Then ask the start bundle in one message (flow §5): the module docs, the plan, the execution
   mode, and every `PENDING` executor, each as a choice. Record the answers in the plan.
8. **Self-review.** When `ARC` writes the plan, it copies the SA self-review from the SA
   hand-off note as the first ledger row `self-review SA`. Before the start bundle, `ARC` checks
   the plan against the checklist and adds the ledger row `self-review ARC`.
9. **After the approval, before any contract task:** run `bun scripts/base-branch.ts --fetch --require`. When the PR base moved, merge it and check new ADRs against the design (L487). Then commit the approval first
   (`docs(plan): <topic> approved`). In that commit:
   - Set the module rows in `docs/prd/README.md` to `planned` with the plan link. Change only
     rows that exist. A Standard change without a row skips this.
   - Set `Next: ARC` when the plan has contract tasks. Otherwise set the track positions.
   - Record the execution mode.
   - Replace each `planned (<plan path>)` placeholder in `docs/modules/<module>/` with the plan
     path.
   - With `GitHub tracking: yes`, run `github-tracking` → Plan approved, and add the `## GitHub`
     section with the milestone and issue numbers.
10. **Hand-off (team mode).** `ARC` then commits the contract lock task. That commit is the
    hand-off SHA, and it sets the rows to `contract-locked` with `Next: BE, FE` (the plan's
    tracks). Without contract tasks, the approval commit is the hand-off SHA, and it sets
    `contract-locked` itself. `ARC` hands the SHA to `BE` and `FE` with their holders' names.
    Then `ARC` stops. When this holder also holds the next position, ask the boundary question
    first (`docs/team.md` → Boundary question).

## Task rules

| Column | Rule |
|---|---|
| `#` | `T1`, `T2`, … Numbers are labels, not order. `Depends` sets the order |
| `Track` | `contract`, `be`, `fe`, `be-<module>` (a second backend module), `docs`, or `qa` |
| `Owner` | Exact header `Owner` (`design-board` reads it). One position code: `SA`, `ARC`, `BE`, `FE`, or `QA` (`docs/team.md` → Positions). `ARC` for `contract`, `BE` for `be` and `be-<module>`, `FE` for `fe`, `SA` for discovery docs and `ARC` for the records task in `docs`, `QA` for `qa`. An executor session runs only the tasks whose owner position its holder holds (`docs/team.md` → Position boundary) |
| `Layer` | The layer name from the dev-flow map: migration, contract, module scaffold, endpoint, auth, jobs, api-client, route, form, ui, tests, docs |
| `Files` | Exact paths or folders. Tests the task writes are listed too |
| `REQUIRED SKILL` | One or more skill names from the dev-flow maps. Never empty. A `self-review` row names the skill whose checklist it runs; the `QA` self-review row writes `none (QA checklist: docs/qa/README.md)`, because no skill owns that checklist. A `hand-off` row writes `none (hand-off)`: it loads no skill, and `docs/team.md` → Hand-offs governs it. The holder's session runs `self-review` and `hand-off` rows; a worker never gets them. A task that adds or changes a route, page, component, dialog, form, table, or UI text lists `frontend-design` before `frontend-ui`. Only a pure logic task (service, query, hook, schema, server function with no UI) omits it (L596). Add the cross-track feature skill (`import-pipeline`, `export-csv`, `print-report`, `sheet-sync`, `file-upload`) to every task of that feature, on both tracks. That skill lists example task rows (`import-pipeline/references/plan-rows.md`, `export-csv/references/plan-rows.md`, or its Plan task rows section) |
| `Rules` | Rule IDs that the reviewer checks for this task |
| `Verification` | A command, or `visual: <screen>` for presentation-only UI. A web `.test.ts` file and a hook `use.*.test.tsx` file run with `test:logic`; any other `.test.tsx` file runs with `test:ui` (L102, `apps/web/vitest.logic.config.ts`). A UI or asset task also gets a visual or browser check, not only a test command (L331). An `fe` task Verification runs its whole feature test folder, not only the changed files (L406) |
| `Depends` | Task IDs separated by commas (`T1, T2`), or `–`. The board also expands a range (`T1–T7`) and warns on any other token (L037). A task with a typed route hook, link, or navigation depends on the task that creates that route. Two routes that link to each other get one first task with both as loadable shells (L400) |

0. **Group by position.** Write one table. Order the rows by position in hand-off order:
   `SA` → `ARC` → `BE` / `FE` → `ARC` (records) → `QA`. Leave out the group of an `n/a`
   position. Each group ends with two rows (the `ARC` records group has only its `hand-off` row;
   `self-review ARC` is written once):
   - a `self-review` row (Layer `self-review`): the checklist the position runs, recorded as
     the ledger row `self-review <code>`;
   - a `hand-off` row (Layer `hand-off`): the commit or PR, the next position and its holder,
     and the stop (`docs/team.md` → Position boundary).
   The `QA` group always has the QA report tasks: black box, white box, self-review, and the
   hand-off row with the sign-off (`docs/qa/README.md`). Exception: a `solo` Standard or Full
   change with no endpoint, screen, or form change records `QA report: n/a — <reason>` in
   `Execution Context` and keeps only the QA self-review and hand-off rows.
   For these two rows, write `–` in `Files`.
   Make the self-review row depend on the `ARC` records hand-off.
   Set its Verification to a check of the `n/a` reason.
   Make the hand-off row depend on the self-review row.
   Set its Verification to `branch-finish` and the end stop to the user, with no QA sign-off.
   Above the table, write the `## Per position` table: position, holder, tasks, done when,
   hand-off to.
1. **One task = one commit** in one layer and one track. Self-review and hand-off rows add no
   code commit. Split a task that needs two skills
   from different tracks. Give the approval commit, each PRD status write, and each track merge a task row with its files (L477).
2. **Contract first.** When the change touches the contract, plan one contract task with one commit:
   the OpenAPI files, the permission catalog, the regenerated files, and a goose migration when tables change (ADR 0032, L111). On Full with a frontend track, that commit is the contract
   lock (flow §3 phase 4). In team mode, `ARC` commits the contract commit (`docs/team.md` → Ownership per position). When `ARC` and `QA` holders differ, plan a signed commit or a merged `ARC` PR for each `ARC` commit (L470). A plan without
   contract tasks has no lock.
   When a form schema refines a request field, also export its unrefined base for the FF02 form (L397).
   Check each contract-lock path against flow §6.2: no path under `apps/api/internal/modules/`, tests included (L338, L522). Never copy contract rows from an earlier plan (L338).
   When the plan adds permission keys, list the `prerequisites` and `level` fields of each key in `packages/contract/permissions.yaml` in the contract row (L339).
   Keep the lock additive for `apps/api`: no nullable column change, no new required response field. The lock adds response fields as optional. A `be` task fills them and makes any nullable change with its readers (L212).
   Every contract lock Verification runs `bun run --cwd packages/contract gate`, `bun run --cwd apps/api typecheck`, and `bun run --cwd apps/web typecheck` (L247).
   When tables change, also run `go tool sqlc generate` and `bun run --cwd apps/api gate` in the lock (L582).
   Update `apps/web/src/lib/api-paths.ts` and `apps/web/src/lib/contract-types.ts` in the lock commit (L593).
   List the expected caller errors from a typecheck of the draft lock, not from the module folders (L566).
   On Full with a frontend track and contract tasks, put the `contract` task first.
   When tables change, list the goose file in `apps/api/migrations/` in that task. The plan names no
   generated file as hand-written: the regenerated files are `packages/contract/openapi.bundled.yaml`,
   `packages/contract/src/api.gen.ts`, `packages/contract/src/permissions.gen.ts`,
   `apps/api/internal/contract/api.gen.go`, and `apps/api/internal/platform/rbac/permissions_gen.go`.
   When the tables already fit, record the inspected tables and the reason in the change brief (flow §6.2 step 1). A migration task that a worker owns runs in the two
   phases of `orchestrator` O4. A later `be` migration uses the same phases.
   Then → the contract: path file `packages/contract/openapi/paths/<module>.yaml`, schemas in
   `packages/contract/openapi/components/<module>.yaml`, permission keys in
   `packages/contract/permissions.yaml` (ADR 0032, flow §6.2). Form schemas in
   `packages/shared/src/<module>/` come with their tests and `satisfies` the generated request type. The contract
   lock registers no placeholder route and no stub handler: routes come in `be` tasks with a real
   handler and the per-route chain (`Authenticate`, `RequireActive`, `RequirePerm`, `Validate`). The `fe` track types against the
   generated types in `@hris/contract`. Until the `be` track merges, a new frontend feature folder has no backend
   module in `apps/api/internal/modules/`, so `check:parity --strict` fails (exit 1) in the `fe` worktree; that is expected.
   Run `bun run check:parity` (warnings only) there. The
   strict parity check runs after the merge (`orchestrator` O7, `branch-finish`). With contract tasks,
   every `fe` task depends on the last contract task. Without contract tasks, the `fe` track starts
   from the Fork SHA (flow §6.1).
3. **Test-first is visible.** Where `docs/conventions/testing-policy.md` requires TDD, the
   `Verification` names the test that fails first.
4. **No code** in the plan. Add a short note under the table only for a decision the skill
   template cannot show, for example a query shape or a lock order. Link it from the task:
   `see N3`.
   In a note, write the present code with `path:line` first, then the change and its task ID (L227).
   When a note fixes a shared hook gap or claims fixtures cover a changed function's callers, run `codegraph callers` on it. List every caller in the note (L229, L527).
5. **Docs last.** The records task (`ARC`) sets the module docs in `docs/modules/<module>/` to
   `implemented`. Team mode: it sets the PRD row to `qa` with `Next: QA`. Solo mode: it sets the PRD row
   to `implemented` with `Next: -`. The status edits land before the last CODE review (flow §7,
   `feature-execute` §4 step 3); `branch-finish` §3 checks them. When endpoints change, it also
   checks that the OpenAPI path file matches `api.md` (`module-documentation` → Project records). It runs after the tracks merge and before the CODE
   branch review. UI scope gets black box cases in the QA report (`QA` group), not a new UIT
   document; a running scope whose plan already names a UIT document keeps it.
6. **Gates are not tasks.** The security gate runs per track after its last task. The code review
   gate runs per track on Full, and once for the whole branch on Standard (flow §7). Do not list them as tasks. The QA final
   review is the exception: it is the `QA` group of tasks (rule 0). The `orchestrator` calls this point the track's "security
   checkpoint".
7. Before you write a test path into a Verification, check the glob of the package script that runs it (L120).
   Copy each ui.md list loading mode value, staleTime included, into the api-client task Verification (L396).
8. Never put a pipe character in a task cell; write rg alternatives with -e flags (L159). Give each no-match grep Verification a positive control; a missing binary or failed rewrite also exits 1 (L542).
9. Make the last `fe` task Verification check each `ui.md` `Elements` row and permission matrix line against the component (L230).
10. Name the app typecheck in the Verification of every web test task: `vitest` does not type-check (L319). A Go test task names `go build ./...` through `bun run --cwd apps/api typecheck`.
11. Plan a held-lock test per write-path mode gate, per check that runs after a lock, and per idempotency key lock (L381, L475).
12. When tasks split a signature change and its callers, plan transitional forms and one removal task (L446).
13. Before a case names a control of a shared component, read that component; write its real label (L495).

## Ownership rules


One row per track. A worker writes only its `May write` paths.

- Files in `docs/ai-development-flow.md` §6.3 have exactly one owner in the plan.
- `contract` owns `apps/api/migrations/`, `packages/contract/openapi/`,
  `packages/contract/permissions.yaml`, the regenerated files of ADR 0032, and
  `packages/shared/src/<module>/` (form schemas) until the contract SHA exists. After that, `be` owns
  them. A contract change after the lock goes through `be` and pauses `fe`. In `team` mode `ARC`
  owns the contract files also after the lock: a contract change goes through `ARC` and pauses
  `fe` (`docs/team.md` → Rules that change from `solo`).
- `be` owns `apps/api/internal/modules/<module>/` (`routes.go`, `queries.sql`, the generated
  `store/`, and the `*_test.go` files included), the module entry in `apps/api/sqlc.yaml`, and the
  wiring in `apps/api/internal/app/app.go`. The contract track never writes a route (flow §6.2).
  `fe` owns its feature folder, its routes under `apps/web/src/app/(application)/<module>/`,
  its tests under `apps/web/src/test/<module>/`, and the generated
  `apps/web/src/routeTree.gen.ts`. When the plan adds a permission key, `fe` also owns
  `apps/web/src/features/rbac/permission/permission-scopes.ts`: each new key needs a scope
  there, or `apps/web/src/test/rbac/permission-scopes.test.ts` fails (`frontend-auth`
  Checklist A).
- `docs/qa/<date>-<topic>.md` belongs to `QA` on `<branch>`, after the records commit. No other
  track writes it.
- Team mode: `ARC` owns only the §6.3 Backend data and Contract rows. Each other §6.3 file has
  one writing position in the plan: `BE` for backend wiring (`apps/api/internal/app/app.go`), `FE` for frontend
  wiring (`routeTree.gen.ts`, `permission-scopes.ts`).
- `docs` belongs to the plan owner on `<branch>`. Its tasks run after the tracks merge and
  before the last CODE review (flow §7), so the approved commit holds the status edits.
- Two tracks never share a file. If they must, merge the two tasks into one track.
- Before the plan commit, run the grep checks of `references/plan-checks.md` (L055, L103, L115, L121, L135, L148, L167, L174, L216, L228, L246, L278, L287).

## Checklist

- [ ] Every task has `Owner`, `REQUIRED SKILL`, `Rules`, and `Verification`.
- [ ] Rows are grouped in hand-off order; each group ends with a `self-review` and a `hand-off`
      row; the `QA` group has black box, white box, and sign-off rows. Rule 0 exception
      (`QA report: n/a`): the `QA` group has only its self-review and hand-off rows.
- [ ] `## Per position` lists every position with its holder, tasks, done when, and hand-off.
- [ ] `QA report` in `Execution Context` copies the QA scope of the module README
      (`## Acceptance criteria`). A platform change without a module folder copies it from the
      plan's Discovery section. Otherwise record `n/a — <reason>` where `docs/qa/README.md` allows it.
- [ ] `Positions` names a holder or `n/a` for every position; no needed position is `PENDING`
      (team mode).
- [ ] Full with a frontend track and contract tasks: start `fe` only after the contract owner records the SHA.
- [ ] Full with a frontend track and no contract tasks: start `fe` from the Fork SHA.
- [ ] Every file in §6.3 that the plan touches has one owner.
- [ ] No two tracks list the same path.
- [ ] Each module-doc acceptance criterion and business rule, and each proof an adopted ADR requires, maps to a task's `Verification` (L007, L490).
- [ ] Each screen AC maps to a UI test of its rendered value; an API test alone misses the screen (L217).
- [ ] Each AC clause, constraint, state row, and `Elements` row maps to a named test case that can fail (L268, L471).
- [ ] When a rework removes tests, list each rule they proved; name its new test in a task Verification (L234).
- [ ] The records task updates the module docs, the PRD row, and the OpenAPI check; no new UIT document.
- [ ] `Execution Context` exists. Roster answers are copied; undecided fields and
      `Execution mode` are `PENDING`.
- [ ] No pasted code beyond short notes.

## Anti-patterns

| Do not | Do instead |
|---|---|
| Paste full code for each step | Name the skill; it holds the template |
| One task per file | One task per commit-sized layer change |
| "Write tests" as a final task | Tests go with the task they verify |
| Shared files in two tracks | One owner; merge the tasks |
| Ask for the mode while planning | Ask it in the start bundle, with the plan approval |
| Let one session run tasks of a position its holder does not hold | Stop at the hand-off; the next holder starts its own session |
| Save the plan outside `docs/plans/` | Every plan goes in `docs/plans/` |
