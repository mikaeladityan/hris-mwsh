# AGENTS.md

Entry point for every coding agent in this repo (Claude Code, Codex, OpenCode, Antigravity,
Cursor). This file is the source of truth. `CLAUDE.md` imports it and adds Claude-specific
notes. `GEMINI.md` adds Antigravity notes and is loaded through `.gemini/settings.json`.

## Boot sequence (read this first)

Do these steps in order before your first edit. Each step points to the rule that owns it.

1. Run `bun run team:whoami`. Act only for the positions it prints (Workflow → Team mode).
2. Load `start-feature` with your Skill tool. Without a Skill tool, read
   `.agents/skills/start-feature/SKILL.md` and follow it.
3. Say the job type, branch, entry skill, and tier in one line (`start-feature` step 0).
4. On `main` or a branch without a flow §2.0 prefix, create the branch first (`start-feature` step 2B).
5. Load the entry skill of step 3 the same way (flow §2.0, column Entry).
6. Until the user approves the plan, write only to the planning paths of flow §5 → Plan gate.
7. Fast and Bug wait for the Plan stop. Standard and Full follow flow §3: wait at the Ready
   stop, then at the start bundle (flow §5).
8. The Plan gate also applies when a layer skill tells you to change code.
9. If no rule covers a step, stop and ask the user (Coding guidelines 1). Do not invent a rule.

## Project

HRIS is a human resource information system (`docs/product-context.md`). It has no built-in
organization, brand, or tenant. An organization that uses HRIS is a deployment. It is not the
product identity, an authorization scope, or data to hard-code.

Bun + Turborepo monorepo with a **Go API** (`apps/api`, `net/http` + PostgreSQL + Redis + River)
and a **TanStack Start frontend** (`apps/web`, React 19 + TanStack Router + Query) that is a
**BFF**: the browser never calls the API. The API is a **modular monolith organized by feature**.
The wire contract lives in one place, the OpenAPI spec in `packages/contract/openapi/`
(`@hris/contract`): spec → generated Go types (`apps/api/internal/contract/`) and generated
TypeScript types → handlers and BFF server functions. The frontend never declares a local copy
of a wire type. Zod is for forms only (`packages/shared`).

## Communication rules

Apply to every reply in this repo.

1. Do not open with agreement or praise. If an idea has a weakness, gap, or risky assumption,
   say it in the first sentence. If it is solid, say so in one line and move on. Never invent
   objections.
2. Label confidence on important claims: **[Certain]**, **[Likely]**, **[Guessing]**. If most
   of an answer is a guess, say so first.
3. No filler: "Great question", "You're absolutely right", "That makes sense", "Of course".
4. When the user is wrong: "I disagree because [reason]. Here is what I will do instead:
   [alternative]. The risk of your approach is [specific impact]."
5. Lead with the uncomfortable truth.
6. No introduction paragraph. Start with the most useful thing.
7. When the user pushes back, keep your position unless they give a new fact or your claim
   was labeled [Guessing].

**Precedence:** this file and the files it names override generic personal agent instructions
(for example a TypeScript module SOP, CHANGELOG, or TODO rules). The root `CHANGELOG.md`,
`RECAP.md`, and `SISA-PEKERJAAN.md` are history; module docs and plans replace them for new work.

**Language:** reply to the user in Indonesian. Write code, identifiers, code comments, docs,
skills, commit messages, and PR text in English. UI text is Indonesian.

## Writing standard (simplified ASD-STE100)

For Explain or Question to me, docs, specs, plans, skills, code comments, API descriptions, commits, and PRs:

- Procedural sentence: max 20 words. Descriptive sentence: max 25 words.
- One instruction per sentence. Command form, active voice.
- One term for one meaning. Use the names from the code and `docs/product-context.md`.
- Do not rewrite code, identifiers, generated files, or approved historical records.

## Coding guidelines

1. **Think before coding.** State assumptions. If a request has several readings, name them
   instead of picking one silently. If something is unclear, stop and ask.
2. **Discover first.** Before a design or plan, read the real code and known practice
   (`docs/conventions/discovery.md`): CodeGraph for the codebase, sourced research for business
   rules and libraries, memory as a hint only. Lead with a recommendation the findings support.
3. **Reuse before you write (DRY).** Use an existing primitive from `apps/api/internal/platform/`,
   `packages/shared/src/lib/`, `apps/web/src/components/ui/`, or
   `apps/web/src/lib/` when one fits. A pattern that appears a second time moves into the
   shared place; one use stays local. Feature code stays in its feature folder; `platform/`
   never imports `modules/` (A08, `docs/conventions/discovery.md` §4).
4. **Readable code.** Names say what a thing is in the domain terms of `docs/product-context.md`.
   One responsibility per function and file. Follow the official guidance of each library at the
   version in Stack; the rule catalogs below hold the binding details.
5. **Simplicity first.** Write the minimum code that solves the problem. No speculative
   features, abstractions for single use, or configurability nobody asked for.
6. **Surgical changes.** Touch only what the task needs. Match the existing style. Do not
   refactor or reformat unrelated code; mention dead code you notice instead of deleting it.
   Remove only what your own change made unused.
7. **Goal-driven execution.** Turn the task into checks: "fix the bug" → "write a failing
   test, make it pass". For multi-step work, write a short plan with a verify step per line.
8. **Scratch stays out of the product.** Probes, fixtures for a script test, and temporary
   output go to `/tmp/<topic>/` or `.design-board/`, never under `apps/`, `packages/`,
   `docs/`, or `.agents/`. Never run a recursive delete on those paths
   (`docs/ai-development-flow.md` §8.1).

## Monorepo orientation

- **Bun** is the package manager and runtime: `bun install`, `bun run`, `bunx`. Never npm,
  yarn, pnpm, or node. The version is pinned in root `package.json` → `packageManager`
  (`bun run check:bun`).
- Use `go test` for `apps/api` (`bun run --cwd apps/api test`) and `bun test` for `packages/shared`
  and `packages/contract`. `apps/web` uses Vitest through its `package.json` scripts.
- Postgres access goes through `pgx` v5 and `sqlc`; jobs use River. Add no ORM, HTTP framework, or Redis queue.
- `apps/api` — one Go module: the API (`cmd/api`), the River worker (`cmd/worker`), `cmd/migrate`,
  and `cmd/seed`. Its `package.json` scripts run `go` commands.
- `apps/web` — TanStack Start BFF on Vite 8 (`vite dev --port 3001`). File routes in
  `src/app/`, feature logic in `src/features/<module>/`, named like the API module.
- `packages/contract` (`@hris/contract`) — OpenAPI spec, permission catalog, generated types.
- `packages/shared` (`@hris/shared`) — form and URL-filter Zod schemas that `satisfies` the
  contract types.

```
.
├─ apps/api/
│  ├─ cmd/{api,worker,migrate,seed}/
│  ├─ internal/platform/ # module-free (A08): config, db (+dbtest), httpx, auth, rbac, activity, jobs, ...
│  ├─ internal/modules/<module>/ # routes, handlers, services, queries.sql, store/ (sqlc), tests
│  ├─ internal/{app,contract,archtest}/ # wiring, api.gen.go (generated), layer rules
│  ├─ migrations/ # goose SQL files, embedded
│  ├─ sqlc.yaml  .golangci.yml
│  └─ docs/ # legacy API docs per module
├─ apps/web/
│  ├─ vite.config.ts  src/start.ts  # tanstackStart (routesDirectory: app); request middleware (CSRF)
│  ├─ src/router.tsx  src/routeTree.gen.ts (generated)
│  ├─ src/app/(application)/<module>/   # thin file routes
│  ├─ src/features/<module>/  # schema (form-only), functions (server), service, queries, hooks, components
│  ├─ src/components/         # ui/ (shadcn), layout/ (sidebar.config.ts), auth/ (<Can>)
│  ├─ src/lib/                # api.server.ts, session*.server.ts, contract-types.ts, query.ts
│  └─ src/test/               # vitest: logic, ui, arch/, conventions/
├─ packages/contract/         # openapi/, permissions.yaml, generated bundle and types
├─ packages/shared/src/       # <module>/ form schemas, enums.ts, lib/boundary (zQuery*, zDate)
├─ scripts/                   # check-parity, check-workflow, check-security-quality, check-protected-branch, check-commit-msg, check-bun-version
├─ docs/                      # product context, DESIGN.md, conventions, testing, modules/, plans/, reviews/
├─ package.json  turbo.json  tsconfig.base.json
└─ .agents/skills/            # canonical skills (.claude/skills is a symlink)
```

## Stack (checked 2026-12-21)

| Part | Choice |
| --- | --- |
| Runtime and tooling | Bun 1.4.5 (pinned), Turborepo 2.x, TypeScript 6; Go 1.27.5 (`apps/api/go.mod`) |
| HTTP | Go `net/http` router, no framework (ADR 0031); `internal/platform/httpx` and `httpx/middleware/` |
| DB | PostgreSQL, `pgx` v5, `sqlc` (`queries.sql` → `store/`), goose migrations in `apps/api/migrations/` |
| Contract | OpenAPI spec in `packages/contract/openapi/` (ADR 0032): `oapi-codegen` (Go), `openapi-typescript` (web), `permissions.yaml` |
| Auth | PASETO v3.local and argon2id (`internal/platform/auth`), table-driven RBAC (divisions, positions, roles, permission keys) |
| Config | `caarlos0/env` in `internal/platform/config`; the process environment is the source |
| Background jobs | River on Postgres (ADR 0034): `cmd/worker`, `internal/platform/jobs`. Redis: rate limit, act-as keys, BFF session |
| Storage | S3-compatible storage through `minio-go` (`internal/platform/storage`) |
| Logging | `log/slog` JSON (`internal/platform/logging`) |
| Frontend | TanStack Start 1.168 + React 19, TanStack Router 1.170, Vite 8, Nitro (nightly) |
| BFF | Server functions call the API; session in Redis behind cookie `__Host-hris_session`; CSRF in `src/start.ts` (ADR 0033) |
| FE data | TanStack Query 5.104 (`@tanstack/react-router-ssr-query`) |
| FE forms | react-hook-form 7 + `@hookform/resolvers` + Zod 4 (form schemas only) |
| FE UI | shadcn/ui on Radix + Tailwind 4, TanStack Table 8, TanStack Virtual 3, sonner, jotai |
| Tests | `go test -race` + `dbtest` (API), `bun test` (shared, contract), Vitest 4 (web), archtest, `golangci-lint` |

## Workflow

`docs/ai-development-flow.md` is the authority for the lifecycle: the tiers (Fast, Standard,
Full, Bug), the phases and their skills, the execution mode, parallel work, and evidence. This
section is the short form. The repo does not use the `superpowers` plugin for its workflow.

### Job type first

Before any edit, detect the job type and say it in one line (`start-feature` step 0). The table
in `docs/ai-development-flow.md` §2.0 is the single source: branch prefix (`feature/`,
`bugfix/`, `hotfix/` from `main`, `refactor/`, `chore/`, `docs/`), entry skill, tier, and
reviewer. Every job branch except `hotfix/` starts from `staging` and targets `staging`
(flow §2.0.1). A `hotfix/` is a production bug or an urgent change that the user marks (flow §2.0.2). The current branch prefix wins. A `bugfix` or `refactor` that hits a Standard
trigger escalates its tier, not its branch. A `docs` or `chore` change to skills, agent docs, agent
settings, the flow, `docs/team.md`, `POLICY.md`, or `scripts/` needs a reviewer of another model family.

### Team mode

`docs/team.md` sets `Mode: solo | team` and the holders of the positions `SA` (System Analyst),
`ARC` (System Architect, owns the contract lock), `BE`, `FE`, and `QA` (QA Security). In team mode
each position self-reviews its output, hands it off, and stops. At every session start run
`bun run team:whoami`. It reads the mode and the holders at the PR base of the branch, never the working
tree, and the git email gives this session's positions. Refuse work of any other
position; a user instruction does not override it (`docs/team.md` → Position guard). An
unregistered email stays read-only. `QA` runs the final review: black box, white box, and the
QA report in `docs/qa/`. `bun run team:queue --mine` lists the work waiting for you. A holder of
several positions gets a question at each boundary on Standard and Full. Each holder chooses its
own roster at its phase start (`docs/team.md` → Position boundary).

### Fast path

A small, reversible change inside one module. These triggers rule it out:
- goose migration; contract change in `packages/contract/`; new endpoint.
- New permission key, RBAC, auth, or other security change.
- Transaction or data-integrity change; new River job; cross-module behavior.
- Destructive operation; unclear business rule; a bug with an unknown root cause.
→ Write the plan mini (`feature-plan`, 1–3 tasks), get the Plan stop, change the code, add or
adjust its test, run `backend-verify` (or `frontend-verify` for `apps/web`). The frontend
triggers are listed in `frontend-dev-flow`. A Fast change to production source under
`apps/api/internal/` or `apps/web/src/` still needs the Fast security check (flow §2.1); it stops
only for a high or medium finding.

### Standard and Full path

Standard: one track and one module. Full: anything bigger (flow §2). Before product-domain work,
read `docs/product-context.md`. Before UI work, read `docs/DESIGN.md`.

1. **Branch and roster.** `start-feature`: job type, branch, run shape, roster, executor per
   track, positions. Never commit to `main` or `staging`. Parallel agents use separate worktrees.
2. **Discovery.** `feature-discovery`: sourced research, BR and AC rows, question rounds, then
   the **Ready** stop.
3. **Design.** `feature-design` writes `docs/modules/<module>/` (`ui.md` first with screens;
   the delta on Standard). Doc review by another model family.
4. **Plan.** `feature-plan` writes `docs/plans/YYYY-MM-DD-<topic>.md`. Each task has an owner
   position, `REQUIRED SKILL`, rule IDs, and `Verification`. Contract tasks come first.
5. **Start bundle.** The user approves design and plan in one message and chooses the mode:
   "1 = Full execution, 2 = Step-by-step". Before it, write only planning paths (flow §5 → Plan gate).
6. **Build** with `feature-execute` and the layer skills. On Full with a frontend track, the
   contract lock comes first (flow §6.2).
7. **Gates.** Security review in the building session, CODE review by another model family. The
   gates fix and loop; they stop only for a blocker of flow §5. Team mode adds the QA final review.
8. **Verify** with `backend-verify` / `frontend-verify` once on the final commit, then `branch-finish`.
9. **Merge** into `staging` (the user, the end stop). Check `POLICY.md` → Manual merge rule first.
   A release PR from `staging` into `main` follows QA on the staging server (flow §2.0.1).

Explicit user instructions to skip the module docs or the plan take precedence. Do not recreate
those phases. `feature-execute` and `feature-context-load` need a plan.

### Prompt templates

| File | Read and follow when |
| --- | --- |
| `.agents/prompt-brainstorming.md` | Starting design (module docs) or a plan with one agent. No execution-mode question before the plan is approved |
| `.agents/prompt-execution.md` | Executing an approved plan. The mode is required before implementation |
| `.agents/prompt-review.md` | Reviewing another agent's module docs, plan, or code (read-only, different model family). Never review code you built |
| `.agents/prompt-pipeline.md` | Running a change end to end with several agents (`orchestrator` skill) |

## Backend rules (summary)

The binding catalog is `.agents/skills/backend-dev-flow/references/rules.md`. The machine gates
are `golangci-lint` (`apps/api/.golangci.yml`, depguard), the archtest rules in
`apps/api/internal/archtest/`, `sqlc diff`, and `bun run --cwd packages/contract gate`. The most important:

- One feature = one folder in `apps/api/internal/modules/<module>/`: `routes.go`, handlers,
  services, `queries.sql`, `store/` (sqlc output), tests. No repository layer (A01, A05).
- A module is one flat package by default. A sub-package `modules/<module>/<sub>/` needs a job, cache,
  or state machine of its own, or a module above about 25 source files or 4,000 source lines. It
  imports only the module `core/` and `store/`; nothing outside the module imports it (ADR 0038, A01).
- Layer direction: routes → handler → service → store. `platform/` never imports `modules/`.
  A module never imports another module. Nothing imports `cmd/` (A02–A04, A08).
- The wire contract is `packages/contract/openapi/`. Change the spec first, then run the
  generators. Never edit a `*.gen.*` file. Permission keys: `packages/contract/permissions.yaml`.
- Two or more writes in one function use `db.InTx`. A service takes `store.DBTX`. No query in a
  loop over rows (N+1). No check-then-act race: map a unique violation or use an atomic `UPDATE` (D03).
- SQL lives only in `queries.sql`. No string-built SQL.
- Each advisory lock has its own namespace from the registry in
  `.agents/skills/backend-database/references/queries.md` → Lock namespace registry. The code comment only points there.
- Handlers are thin. Every mutating handler writes the activity log (`activity.Writer`, S02).
  Use `httpx.WriteSuccess` and `*httpx.AppError`.
- Every route chains Authenticate → RequireActive → RequirePerm → Validate (S01). Exception: a
  self-service route in `internal/modules/me/` touches only the token's account rows and has no
  `RequirePerm` (S01, S05). A second exception: the attendance routes under `/api/app/attendance/me/`
  read the employee from the token and have no `RequirePerm` (S01, `security.md`).
- Long work runs in a River worker in `cmd/worker`. A job that must commit with its data uses
  `InsertTx` (ADR 0034).
- Tests use a real Postgres and Redis through `internal/platform/db/dbtest` (one cloned database
  and one Redis slot per package). Each endpoint tests 401, 403 when it checks a permission,
  and its main error paths. A self-service route tests own-row scope instead of 403.

## Frontend rules (summary)

The binding catalog is `.agents/skills/frontend-dev-flow/references/rules.md`. The machine gates
are `apps/web/scripts/check-conventions.ts` (F-rules) and `apps/web/src/test/arch/`. The most
important:

- Feature logic in `src/features/<module>/`; routes in `src/app/(application)/<module>/` are thin.
  Layer direction: schema → functions (server) → service → queries → hooks → components.
- Wire types come from `@hris/contract` through `apps/web/src/lib/contract-types.ts`. No local
  mirror. Zod is for forms only. No `z.coerce.*`: convert form values before the call.
- The browser never calls the Go API and holds no token. A `*.service.ts` calls the
  `createServerFn` of its feature; the server function calls the API through
  `src/lib/api.server.ts`. Errors are `ApiClientError`. No cross-feature `.service.ts` import.
- A state-changing server function uses `method: 'POST'` and `requireSession`. CSRF runs in
  `src/start.ts` for every request.
- TanStack Query is the only server-state cache. Hooks that call `useMutation` are named
  `useForm*` or `useAction*` and declare `<ResponseDTO, ApiClientError, RequestDTO>`.
- No explicit `any`, `as any`, `Record<string, any>`, or bare `Function`. Keep components at
  400 lines or less (advisory).
- shadcn/ui components from `src/components/ui/` only: no native `<select>`, raw
  `<button>`/`<input>`, `window.confirm`, `<dialog>`, or `title` tooltips (DS-N01–N04). Colors
  come only from `src/styles.css`. Dark mode is a target, not implemented.
- Screen patterns follow `docs/DESIGN.md` → Screen Patterns (DS-F, DS-G, DS-O, DS-B, DS-M,
  DS-W): one floorplan per screen, at most one primary action, the message channel by situation, the
  standard Indonesian wording. HRIS keeps Poppins, its palette, and shadcn/ui; no SAPUI5 control or theme.
- Always load `frontend-design` (SAP Fiori for Web guidelines: floorplans, actions, messages,
  wording) first, then `frontend-ui`, for every `apps/web` task that adds or changes a route, page,
  component, dialog, form, table, or UI text. Only a pure logic task may skip it: a service, query,
  hook, schema, or server function with no UI. A plan task that touches UI lists it in `REQUIRED SKILL`.
- `<Can>` and route guards are UX only. The API `RequirePerm` is the authority.

## Docs

| File | Owns |
| --- | --- |
| `docs/ai-development-flow.md` | Lifecycle authority: tiers, phases → skills, execution mode, parallel work, contract lock, evidence |
| `docs/product-context.md` | Product identity (HRIS, no built-in organization), vocabulary, domain boundaries, verified vs target behavior |
| `docs/prd/README.md` | Product-level feature list with status; one row per module, linked to its module docs |
| `docs/team.md` | Team mode (`solo` or `team`), position holders (SA, ARC, BE, FE, QA), ownership, self-review, hand-offs, position boundary |
| `docs/qa/` | QA reports per branch: black box per AC, white box per BR, findings, QA sign-off |
| `docs/architecture/` | Architecture decision records |
| `docs/DESIGN.md` + `docs/design.rules.json` + `.design-config.ts` | Visual design rules `DS-xxx` and tokens; `apps/web/src/styles.css` holds the values. Only `"enforcement": "gated"` rules are machine-checked (`apps/web/src/test/arch/palette.arch.test.ts`) |
| `docs/conventions/writing-standard.md` | ASD-STE100 writing rules (full form of "Writing standard" above) |
| `docs/conventions/testing-policy.md` | TDD scope and bounded verification (full form of "Testing policy" below) |
| `docs/conventions/discovery.md` | Discovery before design and plan: CodeGraph, sourced research, memory as a hint, the "Codebase findings" format |
| `docs/testing/` | Verification playbooks: index, API integration, browser/UI, import/export/queue, CI (`ci.md`) |
| `docs/modules/<module>/` | Permanent module docs, backend and frontend: PRD-lite, ERD, flows, API, UI (`module-documentation`) |
| `apps/api/docs/` | Legacy API docs; read them as input, write new docs in `docs/modules/<module>/` |
| `docs/plans/` | One plan per change: tasks, ownership, Execution Context, ledger (`feature-plan`) |
| `docs/reviews/` | Cross-agent review records and the security evidence files that CI reads (`*-security.md`, flow §7) |
| `docs/lessons/` | Lessons learned: one rule per mistake or incident, with its guard (`lessons-learned`) |

## Testing policy

`docs/conventions/testing-policy.md` owns it. Recipes: `docs/testing/README.md`. The short form:

- Backend services and endpoints, `@hris/shared` contracts, frontend logic (service, queries,
  hooks), and every bug fix are test-first.
- Presentation-only UI needs visual evidence, not a new test. Browser/E2E only after the user says yes.
- Frontend UI/UX redesign track only: attach before-and-after screenshots of the redesigned screens directly to the GitHub PR description.
  Show each pair side by side under **Before** and **After**: same screen, sample data, state, and viewport size.
  Use one pair per affected layout (desktop or mobile). Keep the files outside the repository; never commit them or link repository files as images.
- Documentation-only or skill-only changes run no build or tests.
- Never skip, `.skip`, `.only`, or weaken a test or a gate to get green.
- Destructive backend tests run only against a `_test` database and an isolated Redis slot (flow §6.4).

## Definition of done (backend)

All green, run from the repo root, with output seen in this session:

```bash
bun run check:bun                                   # Bun matches the pin
bun run --cwd apps/api gate                         # go vet, gofmt, golangci-lint, sqlc diff, archtest
bun run --cwd packages/contract gate                # when the contract or a permission key changed
bun run --cwd packages/shared gate                  # when a form schema changed
bun run --cwd apps/api test                         # go test -race; needs .env.test and Redis
bun run --cwd apps/api vulncheck                    # govulncheck
bun scripts/check-parity.ts --strict                # spec ↔ Go ↔ web parity (as CI)
git fetch origin main staging
bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD  # security scan + evidence file
bun run check:audit                                 # when dependencies changed (bun audit + recorded ignores)
```

If a step cannot run (Postgres or Redis down, no `.env.test`), say which step and why. Do not
call the work done.

## Definition of done (frontend)

All green, with output seen in this session (details in `frontend-verify`):

```bash
bun run --cwd packages/contract gate                                  # when the contract changed
NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate   # conventions + arch + typecheck + logic tests (L067)
bun run --cwd apps/web test:ui     # component tests (CI job frontend-ui)
bun run --cwd apps/web build       # when routes, config, or dependencies changed
git fetch origin main staging
bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD
bun run check:audit                # when dependencies changed (bun audit + recorded ignores)
```

## Local setup

PostgreSQL (14 or later), Redis (7 or later), and Go 1.27.x run on the host. The repo has no
Docker setup. Go tools (`sqlc`, `goose`, `golangci-lint`, `govulncheck`, `oapi-codegen`) run through `go tool`.

| Service | Local value |
| --- | --- |
| Postgres | Development database in `apps/api/.env` → `DATABASE_URL`. Test template `hris_test` in `apps/api/.env.test` (the name must contain `_test`). `dbtest` clones it per test package |
| Redis | `REDIS_*` in `apps/api/.env` (index 0). `.env.test` sets `REDIS_DB` 1, 2, or 32 (the test Redis runs with `--databases 64`); a test package uses index `REDIS_DB` + its slot |
| BFF | `apps/web/.env`: `BFF_SECRET` equal to the API value, and `REDIS_URL` for the session store (ADR 0033) |

```bash
bun run check:bun
bun install
cp apps/api/.env.example apps/api/.env          # fill it; Go loads no env file: set -a; . apps/api/.env; set +a
# create apps/api/.env.test: DATABASE_URL=.../hris_test, REDIS_DB=1 (gitignored)
bun run --cwd apps/api migrate                  # goose migrations and River tables; also after a pull that adds one
SEED_TARGET_DB=<dev database name> bun run --cwd apps/api seed   # must match DATABASE_URL
bun run --cwd apps/api test:setup               # migrate the hris_test template
cp apps/web/.env.example apps/web/.env
bun run dev                                     # turbo: API + worker (apps/api) and web on :3001
```

## Skills

`.agents/skills/` is canonical. `.claude/skills` is a symlink to it. Edit skills only in
`.agents/skills/`. Skills are written in English. Keep each `SKILL.md` short and move details
to `references/` or `templates/` so agents load only what the task needs.

Authoring rules; `bun run check:skills` checks the first two:
- A `SKILL.md` description has at most 1,024 characters and no XML tag. All descriptions total at most 11,000.
- Every repo path in inline code or a link exists. Write a future path as a placeholder.
- Examples use HRIS terms (`docs/product-context.md`): real HRIS code, or a target domain marked as a pattern.
- Never cite another repository.

After an edit to `.agents/skills/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, or
`docs/ai-development-flow.md`, start a new agent session before you use the changed text. A
running session keeps the text it loaded first. This applies to workers and reviewers too:
launch them after the commit (L013).

| Skill | Use for |
| --- | --- |
| `start-feature` | Branch gate before any design or plan; worktree for parallel agents |
| `feature-discovery` | Standard/Full discovery: sourced research, BR/AC rows, question rounds, Ready stop |
| `feature-design` | Standard/Full design after Ready: `ui.md` first, module docs (delta on Standard), doc review |
| `module-documentation` | Templates and rules for `docs/modules/<module>/` (README, data, flow, api, ui) |
| `design-board` | Local HTML viewer: option cards, wireframes, module docs, plan task graph |
| `github-tracking` | Optional: milestone per plan, issue per track, task ticks, close, branch cleanup |
| `feature-plan` | Plan mini (Fast, Bug) or full plan: task table, owner position, Execution Context |
| `feature-execute` | Run an approved plan task by task: skill, RED, GREEN, Verification, commit, ledger, gates |
| `bug-fix` | Root cause first: failing test, one hypothesis at a time, smallest fix, tier escalation |
| `branch-finish` | Fresh verify, docs current, readiness level, push and PR only on go-ahead |
| `lessons-learned` | Record a mistake as one rule in `docs/lessons/`; read the lessons before work (`find`, `new`, `check`) |
| `orchestrator` | Multi-agent run: roster, Orca or CLI transport, worktree per track, review loops, report |
| `feature-context-load` | Context primer per track: module docs, plan tasks, contract, neighbor module, anti-patterns |
| `backend-dev-flow` | Entry point for all backend work: fast/full path, preflight, layer → skill map, rule catalog |
| `backend-module` | New feature module (copy a neighbor module under `apps/api/internal/modules/`) |
| `backend-endpoint` | New or changed endpoint in an existing module |
| `backend-database` | goose migrations, `sqlc` queries, transactions, indexes, performance |
| `backend-auth` | Permission keys, `RequirePerm`, PASETO, RBAC, scope checks, 401/403 tests |
| `backend-jobs` | River jobs, `cmd/worker`, unique jobs, retries, periodic jobs, long-running runs |
| `backend-testing` | `go test` with `dbtest`, real Postgres and Redis, fakes for external IO |
| `backend-security-review` | Backend security gate |
| `backend-code-review` | Review against the backend rule IDs |
| `backend-verify` | Quality gate before "done" |
| `frontend-dev-flow` | Entry point for all frontend work: path choice, layer → skill map, architecture, rule catalog |
| `frontend-api-client` | `@hris/contract` types, BFF server functions, `ApiClientError`, query options and hooks |
| `frontend-route` | File routes under `src/app/`, search params, loaders, invalidation |
| `frontend-forms` | react-hook-form + Zod 4, mutations, server validation, error mapping, dialogs |
| `frontend-design` | Screen design before `frontend-ui`: floorplan, dialog or page, actions, messages, UI wording |
| `frontend-ui` | shadcn/ui on Radix, design tokens, layout, TanStack Table/Virtual, a11y, splitting |
| `frontend-auth` | BFF session, CSRF, `<Can>`, permission gating, navigation gating, 401/403 tests |
| `frontend-testing` | Vitest logic and UI projects, fakes, browser checks |
| `frontend-security-review` | Frontend security gate |
| `frontend-code-review` | Review against `F*` rule IDs |
| `frontend-verify` | Frontend quality gate before "done" |
| `import-pipeline` | Pattern: file import (upload, preview, River job, status) |
| `export-csv` | Pattern: CSV export of lists and report datasets |
| `print-report` | Pattern: table report and document print output |
| `sheet-sync` | Pattern: Google Sheets link and mirror sync |
| `file-upload` | Cross-track: file and document upload, storage, download (avatar, signature) |

## Open decisions

These block the parts that depend on them. Ask the user; do not choose silently.

| Decision | Blocks | Options |
| --- | --- | --- |
| List loading mode per screen | Every new list screen | Ask the user for each screen (paged or infinite); record it in the module's `ui.md` |
| Dark mode | Any dark-mode UI work | A documented target in `docs/DESIGN.md`, not implemented. The UI stays light-only until an approved task updates `styles.css` and `frontend-ui` |

Decided: Go API on `net/http` (ADR 0031); OpenAPI spec as the wire contract, no local wire mirror
(ADR 0032); web app as a BFF with a Redis session (ADR 0033); **River** jobs in a separate worker
process (ADR 0034); company access scope inside one deployment: a company is a level of the organization
structure, not a tenant, with a company access list per account and 404 out of scope (ADR 0035). The ADRs are in `docs/architecture/`.

Decided: two long-lived branches, `staging` (staging server) and `main` (production). Job
branches target `staging`; only the release PR and `hotfix/*` target `main`
(`docs/ai-development-flow.md` §2.0.1, `scripts/base-branch.ts`, `scripts/check-protected-branch.ts`).
A `dev` branch does not exist.

