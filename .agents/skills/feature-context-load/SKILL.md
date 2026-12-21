---
name: feature-context-load
description: 'Context primer per track before code: module docs with BR/AC rows, the plan tasks of this position, the contract, a neighbor module, lessons, and anti-patterns. Use at the start of every BE, FE, or QA track, and for every agent that picks up a plan task. Needs a plan.'
---

# Feature Context Load (Primer)

Load the real project artifacts before you write code for a feature. This reduces invented
patterns and SOP drift. It also gives every parallel agent the same starting context. It works
for the backend (BE), the frontend (FE), and the QA track. The steps split where the artifact
differs. The contract track (`ARC`) uses the BE steps.

## Triggers

- Explicit request: "load context for feature `rbac/division`" (BE) or "load context for frontend
  feature `me/signature`" (FE).
- Start of a feature track, before `backend-dev-flow` or `frontend-dev-flow`.
- A fresh agent or subagent receives a plan task.

## Input

`<feature>` is the feature path under the module root, for example `rbac/division` or
`me/address`. The Go module folder, the contract path file, and the frontend feature folder use
the same module name. `<module>` is its first segment (`rbac`). An optional `<neighbor>` names the
reference feature.

Find the track from the request or the path:
- `apps/api/internal/modules/<module>/` → BE
- `apps/web/src/features/<feature>/` or `apps/web/src/app/(application)/<feature>/` → FE

## Steps

1. **Find the module docs and the plan.**
   - Read `docs/modules/<module>/` (README first, then the files the track needs: `data.md`
     and `api.md` for BE, `ui.md` and `api.md` for FE, `flow.md` for both). From the README,
     quote the `BRn` and `ACn` rows and the `Abuse cases` that the track's tasks touch: they are
     the expected results. From `ui.md` (FE), quote the `Elements` rows and the
     `Permission matrix` of the screens in the tasks.
   - **QA:** read the whole README (every `BRn`, `ACn`, and `Abuse cases` row), `ui.md`
     (Screen flow, Permission matrix), and `api.md` (permissions, error cases). They are the
     source of the black-box cases. Read the track PRs and the self-review ledger rows of the
     other positions. They are the input of the white-box review.
   - When `docs/modules/<module>/` does not exist yet, read the legacy module docs and say so in
     the output: `apps/api/docs/application/<feature>/README.md` and its
     `frontend-integration.md` (FE prefers this file). These files
     can be stale. When they disagree with the contract or the code, the code wins; flag the
     difference.
   - Read the matching plan in `docs/plans/`. Extract the tasks of this track,
     their `REQUIRED SKILL`, their `Verification`, and the `Execution Context`.
   - **Positions** (`docs/team.md`). Quote the `Team mode:` and `Positions:` lines. In `team`
     mode, keep only the tasks whose `Owner` is a position that this session's holder holds.
     A task with another owner is out of scope (`docs/team.md` → Position boundary). When the
     holder holds no position of this track, output "This session holds no position for the
     <track> track (Positions: <line>)." and stop. Name the next hand-off from the plan's
     `Per position` section. A `PENDING` holder blocks the task: stop and report it.
   - If the plan is missing, output: "No plan for this feature. Run feature-plan first
     (feature-design first on Full). A Fast-tier change does not use this skill." Then stop.
   - For domain work, read `docs/product-context.md`. If the work depends on a `PENDING`
     section, stop and ask the user.

2. **Extract the contract.**
   - **BE:** Open the goose files in `apps/api/migrations/` that create or change the tables of
     the feature. Quote the `CREATE TABLE` and `CREATE TYPE` statements (for example `divisions`
     for `rbac/division`). Quote the queries of `apps/api/internal/modules/<module>/queries.sql`.
     If the feature exists, quote the operations of
     `packages/contract/openapi/paths/<module>.yaml`, its schemas in
     `packages/contract/openapi/components/<module>.yaml`, and the permission keys of the module in
     `packages/contract/permissions.yaml`.
   - **FE:** Open `packages/contract/openapi/paths/<module>.yaml` (the contract). Quote the
     operation IDs and the request, response, query, and param schema names. Quote the aliases
     of the feature in `apps/web/src/lib/contract-types.ts` and the form schemas in
     `packages/shared/src/<module>/`. Quote the permission keys of the feature. List the API routes
     from the spec (method, path, permission). The web calls them through server functions with
     `apps/web/src/lib/api.server.ts`. If the spec has no path for the feature, output: "Contract
     not yet committed. The contract lock (ARC in team mode) comes first." Then stop. The
     frontend has nothing to type against yet. A missing Go module is expected before the `be`
     track merges (flow §6.2): list the planned routes from `docs/modules/<feature>/api.md` or the
     plan, type against the generated contract types, and note that the handlers come from the `be` track.

3. **Pick a neighbor reference.**
   - List the existing modules: `ls apps/api/internal/modules/` (BE) or
     `ls apps/web/src/features/<module>/` (FE). If the module has no sibling, list the whole
     tree: `ls apps/web/src/features/`.
   - Choose by shape, not by name: similar layers, similar lifecycle actions (CRUD, approve,
     cancel, import, export, sheet sync). A `transaction` feature takes another transaction
     feature; master data takes a `master/*` feature; an import takes an existing import.
   - If more than one fits: in a user session, offer 2–3 candidates and ask. A pipeline worker
     cannot ask: pick the closest by shape and write the choice and the reason in the output.
   - If no feature exists yet, write "No neighbor — first module". Then use the templates of
     `backend-module` (BE) or the patterns in `frontend-dev-flow` (FE).

   Read from the neighbor and quote briefly (signatures and key patterns only):
   - **BE:** `routes.go`, `handler*.go`, `service*.go`, `errors.go`, and `queries.sql` of the
     neighbor module in `apps/api/internal/modules/`.
   - **FE:** `<module>.service.ts`, `<module>.queries.ts`, the server functions
     (`<module>.functions.ts`), the form schema file (for example `<module>.schema.ts`), one route under
     `apps/web/src/app/(application)/<feature>/`, and one representative file under
     `components/`. Note the list loading mode recorded in the module's `ui.md`.
   - **QA:** no neighbor code. Read the newest report in `docs/qa/` as the format reference.

4. **Reuse and blast radius.** Read the `## Codebase findings` of the module README (or the
   plan's design note). For each symbol the track changes, run `codegraph callers <symbol>` (or
   `codegraph_callers` through MCP) when `.codegraph/` exists (`docs/conventions/discovery.md`
   §1). A new worktree needs `codegraph init` first. List the shared primitives the track must
   reuse, one line each.

5. **Lessons.** Run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <layer> <module> <tool>` with the words of this
   track (for example `goose migration`, `vitest form`). List the hits, one line each. Read the
   ones that touch the first task.

6. **Anti-patterns.** List the headings and rule IDs of
   `backend-dev-flow/references/anti-patterns.md` (BE) or
   `frontend-dev-flow/references/anti-patterns.md` (FE), one line each. The agent reads the
   file when a rule applies to its task.

## Output format

One message:

```markdown
## Feature Context: `<feature>` (<BE|FE|QA>)

### Module docs and plan
> Module docs: `docs/modules/<module>/` (or legacy: `<path>`) — [quote purpose, SOP decisions, the track's files]
> Rules and examples: [BRn and ACn rows the tasks touch; QA: all of them, plus Abuse cases]
> Plan: `<path>` — tasks <N>–<M> of this track, each with Owner, REQUIRED SKILL, and Verification
> Execution Context: mode <1|2|PENDING>, main executor <...>
> Positions: team mode <solo|team>; this session holds <codes>; next hand-off <position → holder>

### Contract
[BE: table and enum statements of the goose files; the `queries.sql` names; contract operation and schema names and permission keys if the feature exists]
[FE: contract DTO aliases and form schema names; permission keys; route list (method, path, permission); Elements and Permission matrix rows]
[QA: permission keys and the route list, for the permission and error black-box cases]

### Neighbor reference: `<neighbor>` (shape: <shape>)
[BE] **Routes:** [endpoints, `RequirePerm` key] **Handler:** [validated input, status codes, activity log call] **Service:** [signatures, `db.InTx` use] **Queries:** [sqlc query names]
[FE] **Service:** [function signatures] **Queries:** [queryOptions keys] **Hook:** [use.<leaf> exports] **Route:** [validateSearch, loader, list mode] **Component:** [pattern]

### Lessons (from `docs/lessons/`)
[one line per hit: id and rule; or "no match"]

### Anti-patterns (active)
[one line per anti-pattern: rule ID and heading]

---

Ready to invoke `<backend-dev-flow|frontend-dev-flow>`.
```

## Fallback behavior

| Situation | Action |
|---|---|
| Module docs, legacy docs, and plan all missing | Stop; ask for feature-design or feature-plan first |
| Plan missing | Stop: "no plan — Standard and Full need one" (`AGENTS.md`). A Fast-tier change does not use this skill |
| BE: no table for the feature in `apps/api/migrations/` | Note "Tables not yet defined — the migration task creates them" |
| FE: no spec path for the feature | Stop; the contract lock comes first |
| Team mode: no task of this track belongs to a position the session holds | Stop; report the Positions line and the holder that owns the track |
| An `ACn` row has no `BRn`, or a `BRn` has no `ACn` | Flag it in the output; SA fixes the README before the track starts |
| FE: Go module missing, spec present | Continue: list the planned routes from `api.md` or the spec; the `be` track adds the handlers (flow §6.2) |
| Legacy README disagrees with the contract or code | Trust the code; flag the stale line in the output |
| Neighbor ambiguous | User session: list 2–3 candidates and ask. Worker: pick by shape, record the reason |
| Product context `PENDING` for this domain | Stop; ask the user |

## When not to use

- A fast-path change in one file.
- A pure rename.
- Documentation-only or skill-only changes.

## Cross-references

- `start-feature` — branch gate before design
- `backend-dev-flow` — BE entry, usually invoked after this primer
- `frontend-dev-flow` — FE entry, usually invoked after this primer
- `module-documentation` — the module docs this primer reads
- `feature-discovery` — the BR and AC rows this primer quotes
- `docs/team.md` — positions, hand-offs, and the position boundary
- `docs/product-context.md` — domain vocabulary and boundaries
