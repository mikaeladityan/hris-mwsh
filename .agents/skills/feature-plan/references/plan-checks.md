# Plan checks — greps before the plan commit

Load it before `feature-plan` step 3. Run the checks again at step 6, before the commit.
Each check finds a caller, test, or file that needs an owner row. Each line names its lesson.

## Shared constants, constraints, and fixtures

- Before extending a shared constant object or a request converter, find its exact-object assertions. List each affected test file (L148).
- Before adding a named DB constraint, find exact-list assertions of constraint names. List each test file (L148).
- Before adding a golden fixture set, list `golden-fixtures.arch.test.ts` and its exact folder list in the task files (L148).
- Before a lock adds a column field to a read schema, add it to every `*_REPORT_COLUMN_KEYS` list
  that names those columns (L438).

## Ownership and callers

- Before the plan commit, grep each file named in one ownership row against the folder rows of the other tracks (L228).
- Before you write the table, grep tests and screens outside the module for each renamed label or
  removed symbol. For a new export of a hook module, grep every test that mocks that module.
  Give each hit an owner row (L055, L509).
- Before a plan changes a read value, grep tests outside the module that assert it. Give each an owner row (L174). For a computed value, also grep tests by each caller of the changed helper, not only field names (L420).
- Before a plan changes what a read value means, grep UI and docs prose that describes it. Give each hit a task (L572).
- Before a parity plan note, read the main query, each filter branch, and each caller: export, print, sibling tab (L576).
- Before a plan bounds a shared query field, grep the `*_test.go` files in `apps/api/internal/` for values above the new bound. List each file (L287).
- Before you list a component file, check that the component has a caller: `codegraph callers <symbol>` (L103).
- Before the plan adds a member to a spec enum or union, grep `apps/web` for its narrowings and `apps/api/internal/` for its `switch` statements (L115). Solo mode: put each web fix in the contract-lock task. Team mode: `ARC` cannot write the BE- or FE-owned paths of `apps/api` and `apps/web`. `ARC` keeps its own paths there, such as `apps/api/migrations/` and `packages/contract/` (`docs/team.md` → Path ownership). List each caller fix in the hand-off with its type error. Make it the first task of the owning track (`fe` or `be`). The lock's Verification is the `packages/contract` gate plus the app type checks, with errors only in the listed callers (flow §6.2 step 4). The first track task's Verification is the type check of its app, green.
- Before a task makes a field required or not null, grep every caller and literal fixture. List each file (L121).
- A change of a foreign key or a column name reaches callers that a grep of the changed table misses.
  Before a plan adds an FK, grep the `queries.sql` files for `count(` joins on the referenced table.
  Before a column rename, grep every query and every generated `store/` caller of the old name. List
  each hit as a lock caller (L501, L559).
- When a plan moves a web route folder, list its `scripts/parity/allowlist.ts` entry in the same task (L567).
- Before a plan changes what an endpoint accepts, grep tests and `scripts/` outside the module for its path (L568).
- Remove a contract schema that both tracks consume only after both tracks merge (L246).
  Give the removal its own contract-owner task: `ARC` in team mode, the `be` owner in solo mode.
- Name a new FE feature folder by the BE module path (L135). Put the parity check in the last `fe` task.
  It runs `bun scripts/check-parity.ts --strict` when the backend module is in that worktree. Otherwise `feature-plan`
  Task rules, rule 2, sets the command and the order.
  Give each BE module folder its own FE folder; one FE folder for two BE folders fails parity (L135).
- Before a plan hooks a side effect onto a write, grep that write repo-wide. List every call site (L167).
- When a command becomes a field's only writer, remove that field from every other request schema and service (L216).
- Before a plan replaces a package script, grep every caller that passes it arguments. Keep their meaning (L278).
