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

1. What exists for this domain now: modules (`apps/api/src/modules/application/<module>/`),
   Prisma models (`apps/api/prisma/schema.prisma`), migrations (`apps/api/prisma/migrations/`),
   endpoints (`<leaf>.route.ts`), screens (`apps/web/src/features/<module>/`,
   `apps/web/src/app/(application)/<module>/`), and jobs (`apps/api/src/config/queue.ts`,
   `apps/api/src/worker.ts`).
2. Which shared primitives the change can reuse instead of writing new code:
   - backend `apps/api/src/lib/`: `errors.ts` (`AppError` subclasses), `api.response.ts`
     (`sendSuccess`, `csvResponse`), `prisma-errors.ts` (P2002, P2003, P2025 checks),
     `validator.ts` (`validate`, `getValidated`, `hasPerm`), `activity-logger.ts`
     (`logActivity`, `logActivityFor`, `logActivityForTransaction`), `table-report.ts`,
     `csv.ts`, `s3.ts` (`generateKey`, `putObject`, `presignUrl`), `document-file.ts`
     (`assertDocumentFile`), `get-or-create.ts`, `stock-ledger.ts` (`postStockEntries`,
     row locks), `google-sheets.ts`, `image.ts`, `logger.ts`, `permissions.ts` (re-export of
     `@hris/shared/rbac/permissions`), `rbac/` (division tree, advisory lock keys, role
     assignment), and `utils/` (`GetPagination`, `normalizeSlug`, `ImportCacheService`);
   - backend `apps/api/src/middleware/`: `authenticate`, `requireActive`, `requirePerm`,
     `requireAnyPerm`, `requireSystem`, `rateLimiter`, `sanitizer`, `originGuard`,
     `errorHandler`, and for the integration API `authenticateIntegration`, `requireScope`;
   - contract `packages/shared/src/lib/`: `boundary.ts` (`zDate`, `zQueryNumber`,
     `zQueryBool`), `sanitize-number.ts`, `unit-price.ts`;
   - frontend: `apps/web/src/components/ui/` (shadcn primitives, `form/`, `table/`,
     `dialog/`, `print-report.tsx`), `apps/web/src/lib/` (`apiFetch`, `apiFetchBlob`,
     `MakeQueryClient`, `utils/` formatters, `handleApiFormError`, print HTML builders),
     `apps/web/src/hooks/` (table report actions and selection), and `apps/web/src/shared/`
     (`useDebounce`, `useQueryParams`, `errorAtom`, `notificationAtom`);
   - cross-track skills for a repeated feature shape: `import-pipeline`, `export-csv`,
     `print-report`, `sheet-sync`, `file-upload`.
3. Which permission keys (`packages/shared/src/rbac/permissions.ts`), error codes
   (`apps/api/src/lib/errors.ts`), and `@hris/shared` schemas and DTOs
   (`packages/shared/src/<module>/`) exist that the change must follow.
   For access, read `docs/modules/rbac/README.md`, `permission-levels.ts`, and
   `permission-dependencies.ts`, and the latest approval rule. Before an access question, propose registry keys with their RBAC levels (L243).
   A write that posts stock, money, or a document gets the S11 stored key, not a status guard (L245).
   A write that bumps a version has no same-version replay; claim idempotency only with a stored key (L363).
4. Which other modules call the code you will change (blast radius). For a Prisma compound key,
   check the model of each call: models share key names. Also search the table name for raw SQL (L082).
   Before a design changes a shared function, list every caller of it: `codegraph callers <symbol>` (L104).
   Before a design reuses a shared function, read its input guards and design each refused case (L244).
5. What is missing: write "not found" for each item you searched for and did not find.
6. What the development data shows, read only, with `psql` (counts, statuses, volumes). Remove
   the Prisma `schema` query parameter from `DATABASE_URL` first; `psql` refuses it (L242).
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

- Backend: feature code stays in `apps/api/src/modules/<area>/<module>/`. Code that
  two or more features need moves to `apps/api/src/lib/` (lane L). `src/lib/**` never imports
  `src/modules/**` (A08, checked by arch rule B1). A service never imports another feature
  (A02, arch S1) unless the pair is a lane E edge in `s1-allowed-edges.ts` (ADR 0030); share
  through `src/lib/`, `src/queues/`, or `@hris/shared`.
- Contract: a schema shared by the API and the web app goes in `packages/shared`. A helper that
  only one side uses stays on that side.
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
