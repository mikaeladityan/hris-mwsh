# Discovery

Every design or plan starts from the real codebase and from known practice, not from memory or
guesses. This file owns the discovery step. `feature-discovery` step 2, `feature-design` step 1,
`feature-plan` step 1, and `.agents/prompt-brainstorming.md` link here. `bug-fix` §4 uses the
same tools to trace a cause.

## When

| Job | Discovery |
|---|---|
| Standard and Full (`feature-discovery`) | All of it, before the first question round |
| Standard and Full (`feature-design`, `feature-plan`) | Codebase only, for the design choices; the research is done |
| Bug tier (`bug-fix` §4) | Codebase only, along the failing path |
| Fast tier, `chore`, `docs` | The files you edit; one line of findings in the plan mini's `## Design` |

## 1. Codebase

Answer these with evidence (`path:line`) before you ask the user anything:

1. What exists for this domain now: modules (`apps/api/internal/modules/<module>/`), tables
   and migrations (`apps/api/migrations/`), queries (`queries.sql` of the module), endpoints
   (`packages/contract/openapi/paths/` and `routes.go` of the module), screens
   (`apps/web/src/features/<module>/`, `apps/web/src/app/(application)/<module>/`), BFF server
   functions (`apps/web/src/features/<module>/<feature>.functions.ts`), and jobs
   (`apps/api/internal/platform/jobs/`, `apps/api/cmd/worker/`).
2. Which shared primitives the change can reuse instead of writing new code:
   - backend `apps/api/internal/platform/`: `httpx` (`Handler`, `WriteSuccess`, `AppError`
     constructors, `WriteError`, `CheckListWindow`), `httpx/middleware` (`Guard` with
     `Authenticate` and `RequireActive`, `RequirePerm`, `RequireAnyPerm`, `NewRequestValidator`,
     `RateLimit`, `Sanitize`, `BFFCredential`, `ClientIP`), `db` (`NewPool`, `InTx`),
     `activity` (`Writer`: `Log`, `LogTx`, `LogFor`), `auth` (`Tokens`, `HashPassword`,
     `VerifyPassword`), `rbac` (`HasPerm`, `HasAnyPerm`, act-as store), `jobs` (River clients),
     `storage` (`GenerateKey`, S3 client), `redis`, `jsontime`, `logging`, and `config`;
   - backend tests: `platform/db/dbtest` (clone, Redis slot, seed helpers);
   - contract `packages/shared/src/lib/`: `boundary.ts` (`zDate`, `zQueryNumber`,
     `zQueryBool`) for form and URL-filter schemas;
   - frontend: `apps/web/src/components/ui/` (shadcn primitives, `form/`, `table/`,
     `dialog/`), `apps/web/src/lib/` (`api.server.ts`, `session*.server.ts`, `contract-types.ts`,
     `bff-result.ts`, `api-error.ts`, `query.ts`, `utils/` formatters), `apps/web/src/hooks/`,
     and `apps/web/src/shared/` (`permissions.ts`, `hooks.ts`, `store.ts`);
   - cross-track skills for a repeated feature shape: `import-pipeline`, `export-csv`,
     `print-report`, `sheet-sync` (patterns with no HRIS implementation yet) and `file-upload`.
3. Which permission keys (`packages/contract/permissions.yaml`), error codes
   (`apps/api/internal/platform/httpx/errors.go`), and spec schemas
   (`packages/contract/openapi/components/`) exist that the change must follow.
   For access, read `docs/modules/rbac/README.md`, the `level` and `depends_on` fields of
   `permissions.yaml`, and the latest approval rule. Before an access question, propose catalog keys with their RBAC levels (L243).
   A write that posts stock, money, or a document gets the S11 stored key, not a status guard (L245).
   A write that bumps a version has no same-version replay; claim idempotency only with a stored key (L363).
4. Which other modules call the code you will change (blast radius). For a compound key,
   check each `queries.sql` that names the table. Search the table name in every module (L082).
   Before a design changes a shared function, list every caller of it: `codegraph callers <symbol>` (L104).
   Before a design reuses a shared function, read its input guards and design each refused case (L244).
5. What is missing: write "not found" for each item you searched for and did not find.
6. What the development data shows, read only, with `psql` (counts, statuses, volumes). Remove
   any query parameter that `psql` refuses from `DATABASE_URL` first (L242).
   `psql` is on no allow list. Only the session that talks to the user runs it, after the user approves
   the prompt. A worker, or a session with a denied prompt, writes "development data: not read".

Tools, in this order:

| Tool | When | Command |
|---|---|---|
| CodeGraph MCP | The `codegraph` MCP server is connected (Claude Code: `claude mcp list`) | `codegraph_explore` for "how does X work"; `codegraph_callers`, `codegraph_impact` before you change a symbol |
| CodeGraph CLI | Any agent, when `.codegraph/` exists | `codegraph explore "<symbol or question>"`, `codegraph query <name>`, `codegraph callers <symbol>`, `codegraph impact <symbol>`, `codegraph affected <files>` |
| Text search | No index, no `codegraph` CLI (check `command -v codegraph` at launch and record a miss; L535), or to confirm a hit | `rg`, `git ls-files` |

The index is local and gitignored. The main checkout has one. Create or refresh it from the
repo root: `codegraph init` (first time). Run `codegraph sync` after every pull or branch switch,
before the first query: a stale index returns symbols that no longer exist.
Each worktree has its own index; run `codegraph init` there before you query it.

Permissions: `.claude/settings.json` allows the read commands and `init` / `sync`. The worker
allowlist in `orchestrator/references/transports.md` matches it. If a command is denied, use
text search and say so in the findings. Do not widen a permission to get past it.

Read-only reviewers (Claude with `Read,Grep,Glob`, AGY in plan mode) have no shell. They check
reuse with Grep and Read, against the findings the author wrote.

## 2. Research

Research is required in `feature-discovery`, and in any job that adds a business rule, a
workflow, or a new library. Find known practice first:

- the business norm (for example purchase order approval, stock FIFO, goods receipt and QC
  incoming, document numbering);
- the official docs of the library at the version in `AGENTS.md` → Stack;
- the law and regulation that apply (for example personal data, tax invoices, document
  retention);
- a known failure or abuse case for this kind of feature.

Use a web search tool when one is available. Cite each source (title and URL) in the findings.
Mark a claim without a source `[Guessing]`. A source never overrides `docs/product-context.md`
or a user decision: list the conflict as a question instead.

Use the source order in `feature-discovery/references/sources.md`. Every default that a
question proposes has a source, or the question marks it `[Guessing]`.

A schema or code from another repo is evidence, not a spec. Test each element against the
feature, keep only what it needs, and record each decision (`backend-database/references/schema-design.md` §7).

## 3. Memory

Agent memory (Claude auto-memory and similar) is private to one agent and one machine. Other
agents cannot read it.

- Read it as a hint only. Check every hint against the repo before you rely on it.
- A decision that still holds and is not in the repo goes into the repo docs in the same change:
  `docs/product-context.md`, an ADR in `docs/architecture/`, or the module docs.
- Never make a skill step depend on memory.

## 4. Shared code and its limit

Reuse has one limit: code that knows a business feature stays in its feature folder. This holds
even when two features have the same lines.

- Backend: feature code stays in `apps/api/internal/modules/<module>/`. Code that two or more
  modules need moves to `apps/api/internal/platform/`. `platform/` never imports `modules/`
  (A08, archtest rule `platform-never-imports-modules`). A module never imports another module
  (A02, archtest rule `module-never-imports-module`); share through `platform/`.
- Contract: a schema shared by the API and the web app goes in `packages/contract/openapi/components/`.
  A form helper used only by the web app stays in `packages/shared` or in the web app.
- Frontend: feature code stays in `apps/web/src/features/<module>/`. Only business-agnostic
  code moves to `apps/web/src/components/ui/`, `apps/web/src/lib/`, or `apps/web/src/hooks/`.
  Those folders never import `@/features/*`. Gap: no arch test enforces this on the web side
  today (no file breaks it now); review checks it. A feature never imports another feature's
  `.service.ts` (FA03, conventions FS1).
- A pattern that appears a second time moves into the shared place. One use stays local.
- Before a DRY move, search every variant name and the body pattern of the helper, not only its first name (L311).

## 5. Output: "Codebase findings"

Write the findings once, where the reviewer will see them:

- Standard and Full: the `## Codebase findings` section of `docs/modules/<module>/README.md`
  (`feature-discovery` step 2).
- A change without a module folder (a platform change): the `## Discovery` section of the plan.
- Fast, `chore`, `docs`: one line in the plan mini's `## Design`.

Format:

```markdown
## Codebase findings

- Exists: <thing> (`path:line`)
- Reuse: <primitive> for <need> (`path:line`)
- Affected: <module or symbol> calls <changed symbol> (`path:line`)
- Not found: <thing searched for>
- Practice: <norm or library guidance> (<source title>, <URL>)
- Recommendation: <the approach you propose and why, one line each>
```

The DESIGN and PLAN reviewers check this section (`.agents/prompt-review.md`). A design that adds
code the findings show already exists is a finding.
