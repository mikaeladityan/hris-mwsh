# Backend SOP — Rule Index

This is the binding rule catalog for `apps/api` and the wire contract in `packages/shared`.
Every rule has an ID. Skills, plans, and reviews cite the ID (for example "violates D04").

- **MUST** / **MUST NOT** — hard rule. A violation is a Critical review finding.
- **SHOULD** / **SHOULD NOT** — default. Deviate only with a code comment that gives the reason.
- **Enforced by** — `tsc` (`bun run typecheck`, strict), `conv` (`bun run check:conventions`,
  `apps/api/scripts/check-conventions.ts`), `arch` (`bun run check:arch`, `src/test/arch/`),
  `sec` (`bun run check:security`, `scripts/check-security-quality.ts`), `parity`
  (`bun scripts/check-parity.ts --strict`), `test`, `verify` (a `backend-verify` step), or
  `review` (human or agent review). Prefer rules that a tool enforces.

## Checker codes

The machine checks print their own codes. This table maps each code to the rule ID of this
catalog, so a checker message and a review finding name the same rule. In findings, write both:
`D03 (conv:R003)`.

| Checker code | Tool | Rule |
|---|---|---|
| R001 no explicit `any` | conv | G01 |
| R002 mutation handler calls `logActivity` | conv | S02 |
| R003 two or more mutations need `$transaction` | conv | D03 |
| R004 controller uses `sendSuccess`, not `c.json` | conv | H05 |
| R005 every `XSchema` has `XDTO`; a BE schema file declares no wire-named schema (`Request|Response|Query|Param<F>Schema`, which includes `RequestCreate*`/`RequestUpdate*`), no mechanical derivative, and no wire-named re-export from a module outside `@hris/shared` (old design label CS1: schema in `@hris/shared` only). The `packages/shared` R005 also fails a mechanical derivative: a `.partial()`/`.pick()`/`.omit()`/`.required()` chain on a schema name, or a `Partial<…>` type. `r005-baseline.ts` is empty since #550 and a stale entry fails (L348) | conv | H01 |
| R006 route file has a default export | conv | A01 |
| R007 single update/delete/upsert has try/catch (warn) | conv | E03 |
| R008 exported function returns `unknown` (warn) | conv | G02 |
| R009 no `z.coerce.*` (also in `packages/shared`) | conv | H02 |
| R014 (`packages/shared` only) a paged list response is `zPaginated(...)` or a derivation; a hand-written `z.object` with `items` and `total`, or a local paging helper, fails. `r014-baseline.ts` holds only the integration page envelopes; a stale entry fails (ADR 0022, L348) | conv | H01 |
| R010 raw SQL writes `NOW() AT TIME ZONE 'UTC'`; no bare `now()`, `CURRENT_TIMESTAMP`, `LOCALTIMESTAMP` (#147, `apps/api/docs/DATABASE.md` → Timestamps in raw SQL) | conv | D04 |
| R011 inside a `$transaction` callback, every `TransactionClient` argument is the callback client, and no call uses the global `prisma` | conv | D03, A05 |
| R012 a `void <call>` in production `src/**` ends in `.catch(h)` followed by zero or more `.finally(f)`, all callbacks safe, or its callee catches its own errors (`runBestEffort`) | conv | G06 |
| R013 no global `Math.round`, `Math.floor`, `Math.ceil`, `Math.trunc`, or `Number#toFixed` in `src/modules/application/`; skips `R013_EXCLUDED_SCOPES` folders and `R013_EXEMPT` `{ file, member, reason }` entries (ADR 0017) | conv | D07, S12 |
| L1, L2, L3 layer import direction | arch | A04 |
| D1 controller, route, and schema files do not import `config/prisma.ts`; forecast `internal/` files do not import the Prisma singleton | arch | A04 |
| B1 `src/lib/**` does not import `src/modules/**` | arch | A08 |
| C1, C2 no import cycles in modules / lib | arch | A03 |
| N1 approved file suffix; N2, N2b canonical layer files only in modules, no repository layer | arch | A01, A05 |
| S1 no cross-feature import in a non-test file, unless the pair is in `s1-allowed-edges.ts` (a stale edge fails); `s1-baseline.ts` shrinks to empty (ADR 0030) | arch | A02 |
| `module-folders.arch.test.ts` no `shared/` folder and no `internal/` folder without a baseline entry that names its decision doc (a stale entry fails); baselines of the existing folders | arch | A01 |
| `prisma-client.arch.test.ts` `new PrismaClient` only in `src/config/prisma.ts` | arch | A06 |
| P1 pure calculation files import no DB, Redis, queue, HTTP, UI, service, or shared module, and read no clock | arch | A09 |
| Q1–Q4 queue files use `bullConnection`; no ioredis in queue, worker, processor files | arch | J07 |
| SEC-QC-03 legacy receipt writer only inside its service | arch | A02 |
| BSEC001 explicit `requirePerm`/`requireAnyPerm` on every application route | sec | S01 |
| BSEC002 controller reads `c.req.json()` | sec | H02 |
| BSEC003 `$queryRawUnsafe`/`$executeRawUnsafe` or untagged raw SQL | sec | D04 |
| BSEC004 credential or token field in a schema | sec | H04 |
| BSEC005 worker or processor does not validate `job.data` (reads `*.worker.ts` and `*.processor.ts`) | sec | J06 |
| enum-parity, module-parity | parity | D06, H07 |

Read the detail file for the reasons, examples, and the correct pattern.

## G — TypeScript code (detail: `rules/typescript-code.md`)

| ID | Rule | Enforced by |
|---|---|---|
| G01 | MUST NOT use explicit `any`, `as any`, `Record<string, any>`, or bare `Function` in `src/modules/**` and `src/lib/**` | conv (R001) + tsc |
| G02 | MUST NOT use lazy `unknown`: `unknown` only for `JSON.parse`, `catch`, and raw rows that a zod schema narrows; exported functions return a specific DTO, never `unknown` | conv (R008, warn) + review |
| G03 | MUST NOT use `console.*` in production source; log with `logger` (`src/lib/logger.ts`, winston) | review |
| G04 | MUST NOT force a type with `as unknown as X` in `src/modules/**`; put an unavoidable cast in a `src/lib/` helper with a reason comment (`csvResponse` is the pattern) | review |
| G05 | MUST NOT silence the type checker: no `@ts-ignore`, no `@ts-expect-error` without a reason, never relax `strict`, `noUncheckedIndexedAccess`, or `useUnknownInCatchVariables` | tsc + review |
| G06 | MUST NOT leave a floating promise. `await` it. Write `void` only when the callee catches its own errors (`runBestEffort`) or a `.catch(h)` follows, with zero or more `.finally(f)`. A comment is optional. R012 checks the `void` form; review checks every other unawaited call (L284) | conv (R012) + review |
| G07 | SHOULD NOT use the non-null assertion `!` to hide a missing value; narrow, or throw `NotFoundError` | review |
| G08 | MUST import local files with the `.js` extension (`module: nodenext`) and type-only symbols with `import type` | tsc + review |
| G09 | MUST NOT use boolean parameters for behavior switches; use a string-literal union or an options object | review |
| G10 | MUST NOT add barrel files (`index.ts` re-export) inside a module; import from the defining file | arch (purchase contract boundary) + review |
| G11 | SHOULD keep functions at ≤ 50 lines and ≤ 4 positional parameters; split, or pass an object | review |
| G12 | MUST make illegal states unrepresentable: Prisma `enum` + `@hris/shared/enums` array + `z.enum`, discriminated unions for variants; never free-text status | parity + review |
| G13 | MUST pass `bun run typecheck` (`tsc --noEmit`, strict) with no new error | verify |
| G14 | MUST write comments in English that explain **why**; a JSDoc line on every exported service function that throws a business error | review |
| G15 | MUST add a package only to the workspace that uses it (`bun add` in `apps/api` or `packages/shared`), commit `bun.lock`, and give the reason in the PR | verify (`bun run check:audit`) + review |

## C — Async and concurrency (detail: `rules/typescript-code.md`)

| ID | Rule | Enforced by |
|---|---|---|
| C01 | MUST NOT block the event loop in a request: no sync file IO, no unbounded CPU work (large XLSX, image resize) in the API; move it to a worker | review |
| C02 | MUST NOT keep request state in module-level variables; module scope holds only lazy singletons (a BullMQ `Queue`, a client) | review |
| C03 | MUST NOT fire-and-forget work that must succeed; `void` is allowed only for a best-effort mirror that has a recovery path (sheet sync) | review |
| C04 | MUST set a timeout on every outbound network call (`AbortSignal.timeout`, client option) | review |
| C05 | MUST bound parallel work: no `Promise.all` over an unbounded array; chunk it (for example 1,000 ids per batch); set worker `concurrency` explicitly | review |

## A — Architecture (detail: `rules/architecture.md`)

| ID | Rule | Enforced by |
|---|---|---|
| A01 | MUST follow the module layout: `<feature>.{schema,service,controller,route}.ts`, approved suffixes only, route file `export default`. No `shared/` folder under `src/modules`: shared code goes to its owner as `<topic>.service.ts` or `<topic>.utils.ts`. Gate N1 fails a new `internal/` folder: one that is not in the `internal/` baseline of `module-folders.arch.test.ts`. The existing `internal/` folders stay in that baseline. A new baseline entry is a design change: it needs a recorded decision in the owner module docs, and the entry names that doc. The gate also fails an entry without a folder. The five lane E edges of ADR 0030 are the recorded decision for the `internal/` folders that keep an edge (`forecast/internal`, `forecast/rm/internal`, `purchase/internal`, `qc/incoming/internal`). The other existing folders stay in the baseline | arch (N1, N2, `module-folders.arch.test.ts` with baselines) + conv (R006) + review (the recorded decision of a new entry) |
| A02 | MUST NOT import another top-level feature from a service unless the pair is a declared provider edge of ADR 0030 (`s1-allowed-edges.ts`, lane E). A shared helper goes to `src/lib/`, `src/queues/`, or `@hris/shared` (lane L) | arch (S1, `s1-allowed-edges.ts`) + review |
| A03 | MUST keep imports acyclic in `src/modules/**` and `src/lib/**` | arch (C1, C2) |
| A04 | MUST keep layers: route → controller → service → schema; in a feature module only the service imports `config/prisma` (`src/lib/` primitives, workers, and bulk upserts may); a service never imports `hono` | arch (L1–L3, D1) + review |
| A05 | MUST keep data access in the service (functional exports, no repository layer); a function that may join a caller's transaction takes `db: Prisma.TransactionClient = prisma` | arch (N2b) + conv (R011) + review |
| A06 | MUST create singletons only in `src/config/` (`prisma`, `redisClient`, `bullConnection`, `env`) and mount routes only in the parent route; no DI container. One `PrismaClient` for data and one `advisoryLockPrisma` for advisory-lock transactions, both created in `src/config/prisma.ts`; `new PrismaClient` appears in no other non-test file | arch (`prisma-client.arch.test.ts`) + review |
| A07 | MUST NOT create a class or interface with one implementation, or a static-class service; external IO stays in a small `src/lib/` module that tests can `spyOn` | review |
| A08 | MUST keep `src/lib/**` free of module imports: it never imports `src/modules/**` (B1). It may hold domain code that two or more top-level features need, when the caller passes the database client | arch (B1) + review |
| A09 | MUST keep the pure calculation files (`*.calc.utils.ts` and the P1 list) free of I/O imports and clock reads; pass dates and values as arguments | arch (P1) |

## E — Errors (detail: `rules/architecture.md`)

| ID | Rule | Enforced by |
|---|---|---|
| E01 | MUST throw `AppError` subclasses from `src/lib/errors.ts` with a stable `UPPER_SNAKE` `code` for every client-visible failure; only `errorHandler` renders | review |
| E02 | MUST NOT catch a Prisma error and rethrow every code as one business error; map only the codes you expect and rethrow the rest | review |
| E03 | MUST map constraint violations (P2002 unique, P2025 not found, P2003 foreign key) to business errors through `src/lib/prisma-errors.ts`; never pre-check with a read (TOCTOU) | conv (R007, warn) + test |
| E04 | MUST NOT return internal error text to the client and MUST NOT throw a 500 by hand; `errorHandler` logs once and returns a generic message | review |
| E05 | MUST NOT throw a plain `Error` for a client-visible case in a service; plain `Error` only in bootstrap and workers | review |

## D — Data, Prisma, and SQL (detail: `rules/data.md`)

| ID | Rule | Enforced by |
|---|---|---|
| D01 | MUST create migrations with `prisma migrate dev`, one logical change each; MUST NOT edit an applied or merged migration; a fix is a new migration | verify (`migrate status`) + review |
| D02 | MUST index every FK and every column used in `where`/`orderBy`/join of a frequent query (`@@index`, `@unique`, GIN trigram for `contains`) | review |
| D03 | MUST wrap two or more writes that belong together in one `prisma.$transaction(async (tx) => …)`, and pass `tx` to every helper it calls | conv (R003, R011) + review |
| D04 | MUST write raw SQL only as tagged templates (`$queryRaw\`…\``, `Prisma.sql`, `Prisma.join`); never `$queryRawUnsafe`/`$executeRawUnsafe`; `Prisma.raw` only for code constants | sec (BSEC003) + review |
| D05 | MUST take dynamic sort columns from a `z.enum` whitelist in `@hris/shared` and map them in code, never from raw input | review |
| D06 | MUST keep the Prisma schema valid and the client generated, and keep Prisma enums equal to `@hris/shared/enums` | verify (`prisma validate`, `parity`) |
| D07 | MUST store money and rates as `Decimal` (`@db.Decimal(p,s)`), fractional quantities as `Decimal` (whole-unit FG stock is `Int`), calendar dates as `@db.Date`, and never do float arithmetic or float rounding on them: round with `Prisma.Decimal` (`round2`, `roundUnitPrice`). Exception: percentages, ratios, and whole-unit FG counts of approved planning formulas (forecast formulas, recipe BOM, outlet safety stock, `ss_ratio`, edar and acuan, sales analytics, prodev recommendation) may round in float (ADR 0016). Compare a `Decimal` with the safe-integer bound before you call `toNumber()` (L373) | machine (R013: `Math.*` rounding and `Number#toFixed` in `src/modules/application/` except `forecast/` and `prodev/`; ADR 0017) + review (the excluded folders, `src/lib/`, and float arithmetic without a rounding call such as `Number(decimal) * rate`) |
| D08 | MUST update counters and stock atomically (`{ increment }`/`{ decrement }` with a `where` guard, or a single SQL statement), never read-modify-write | test + review |
| D09 | MUST NOT run a query inside a loop over rows (N+1); batch with `include`, `in`, `Prisma.join`, or `unnest`. Never loop a per-row database helper in a bulk writer (L145). A loop over a bounded set (distinct sign-off units) still batches with `in` lists. A bounded probe for a free slug or code is not "a loop over rows"; P2002 handles the write race | review |
| D10 | MUST paginate lists with `GetPagination(page, take)`, a hard `take` maximum in the Query schema, the list window `withListWindow` (`page × take` ≤ 10,000, ADR 0013), a stable tie-break order, and `PaginatedResponse<T, Q>` | review + test (`list-window.gate.test.ts`) |
| D11 | MUST choose the delete strategy per table: never (posted records), hard, soft (`deleted_at` + trash, restore, clean trash), or status (suspend). A NEW soft-delete table MUST also have a partial index on active rows (`WHERE deleted_at IS NULL`) and a retention job: archive unreferenced rows to `<table>_archive` after 90 days, hard-delete archive rows after 365 days | review + test |
| D12 | MUST write a state transition as one conditional write (`updateMany` with the expected status or `version`, then check `count`) or as a locked check-then-act (D14); wrong state → 409; stale `expected_version` → 409 `STALE_VERSION` | test (T07) + review |
| D13 | MUST back every business invariant with a database constraint as well as the service check: `@unique`/`@@unique`, partial unique (`where: raw(...)`), named `CHECK` in the migration SQL | test (T07) + review |
| D14 | MUST do check-then-act in one transaction with the row locked (`SELECT … FOR UPDATE` through `tx.$queryRaw`) or a transaction-scoped advisory lock; take locks in the documented fixed order | test (T07) + review |

## H — HTTP and API contract (detail: `rules/api.md`)

| ID | Rule | Enforced by |
|---|---|---|
| H01 | MUST define every wire schema in `packages/shared/src/<path>/<feature>.schema.ts` as base pairs (`Request/Response/Query/Param<F>Schema` + DTO); the BE `<feature>.schema.ts` only re-exports; no mechanical derivative (an export that is only `.partial()`/`.pick()`/`.omit()`/`.required()` of another schema, or a named `Partial<…>` DTO); a paged list schema is `zPaginated(...)` (R014); a `Request<F><Action>Schema` only for a real shape difference (create-only field, required `version`, different default or refine; L155); enum subsets with `.extract()` | conv (R005 in BE and shared schema files; R014 in shared; `check-parity` enum-inline) + review of the shape difference |
| H02 | MUST accept JSON bodies only through `validate("json", Schema)` and read them with `getValidated`; never `c.req.json()`; strict types, no `z.coerce.*` | conv (R009) + sec (BSEC002) |
| H03 | MUST take path and query input only through `validate("param"\|"query", Schema)` with `zQueryNumber`/`zQueryBool`; never read `c.req.param()`/`c.req.query()` raw | review |
| H04 | MUST return DTOs mapped from rows (`mapResponse`), never a raw Prisma row; no credential or token field in a response schema | sec (BSEC004) + review |
| H05 | MUST return through `sendSuccess(c, data, status)` or `csvResponse`; status codes: 200 read/update, 201 create, 202 job enqueued, 4xx from `AppError` | conv (R004) + test |
| H06 | MUST NOT make a breaking contract change without telling the user and updating `apps/web` in the same change. Never add a key to a `.strict()` response schema a deployed client parses; add the data in a new field elsewhere (L034) | verify (`web` typecheck) |
| H07 | MUST commit the migration (when the schema changes), shared schemas, enums, and permission keys as the contract lock before consumers start; register a route only with its real handler; enum parity green at the lock, module parity (`--strict`) green after the `be` track merges | parity + review |

## S — Security (detail: `rules/security.md`)

| ID | Rule | Enforced by |
|---|---|---|
| S01 | MUST put `requirePerm(key)` (or `requireAnyPerm`) on every application route, before `validate` and the handler; no route relies on a parent router. Two exceptions, authenticated-only (`me/`) and global lookup read: `rules/security.md` → S01 | sec (BSEC001) + test (T02) + review |
| S02 | MUST write the activity log on every mutating handler after the service succeeds (`logActivity`); a document with history also writes its change row in the same transaction | conv (R002) + test |
| S03 | MUST NOT log secrets, tokens, or passwords; a body field that holds a secret MUST have a name with a `SENSITIVE_WORDS` word, within the depth `serializeLogValue` inspects; otherwise its route MUST be in `OMIT_BODY` | review |
| S04 | MUST read secrets from `src/config/env.ts` (envalid) only; never commit `.env*` files with values | review |
| S05 | MUST check row ownership or scope in the service when a permission alone is not enough (IDOR); out of scope → 404 | test + review |
| S06 | MUST set `bodyLimit` on every route that accepts a large body, and check upload size before parsing | review |
| S07 | MUST keep CORS on the `CORS_ORIGINS` list outside development; never reflect any origin in production | review |
| S08 | MUST pass `bun install --frozen-lockfile` and `bun run check:audit` when dependencies change | verify + CI |
| S09 | Tenant isolation: ERP has no tenant (`AGENTS.md` → Open decisions); MUST NOT claim isolation between organizations; scope rules use S05 | review |
| S10 | MUST compute authority and money fields on the server: prices, totals, status, document numbers, actor (`created_by`, `updated_by`), and timestamps; request schemas carry ids, quantities, and user text | test + review |
| S11 | MUST require an `idempotency_key` (UUID) on every request that posts stock, money, or a document; store scope + key + `request_hash` with a unique constraint in the same transaction as the effect; replay → first result; other payload → 409 `IDEMPOTENCY_CONFLICT` | test (T08) + review |
| S12 | MUST enforce money and quantity invariants: positive amounts unless zero is valid, `CHECK` constraints, `Decimal` arithmetic, no float | test + review + machine (R013 for float rounding in application modules) |
| S13 | MUST NOT update or delete a posted stock movement, condition document, or financial record; a correction is a reversal or correction row that references the original | test + review |
| S14 | MUST guard sensitive actions with separation of duties: a dedicated permission key, a required reason, a before/after history row; an actor cannot decide their own document, manage their own account, or grant a permission they do not hold | test + review |
| S15 | MUST rate limit abuse-prone endpoints (login, refresh, integration, export, message send) per account and per IP | test + review |
| S16 | MUST verify every inbound external callback (signature, timestamp, unique event id, provider re-read); ERP has no inbound webhook today | review |
| S17 | MUST NOT add an update or delete path to a domain history table (`*_changes`, `qc_audit_events`); the activity log is operational and can be cleaned, so it is not the legal audit | review |
| S18 | MUST protect exports: read or `*:export` permission, `REPORT_MAX_ROWS` cap checked with `count()` before rendering, formula-injection escaping, and an activity log for report exports | test + review |
| S19 | MUST validate uploads: size limit, type by magic bytes (`src/lib/document-file.ts`) or a MIME allowlist for CSV, random storage keys (`generateKey`), and presigned URLs for download | test + review |
| S20 | MUST keep each identity on its own route group: `/api/app/*` accepts only a PASETO access token, `/api/integration/v1/*` only an integration API key, `/api/auth/refresh` only a refresh token. A credential of another kind → 401. Never read the identity or role from a path, header, or body field (OWASP API5) | test (cross-identity 401 per group) + review |
| S21 | MUST NOT fetch a URL that a user, a setting, or a job payload supplies unless it passes a host and scheme allowlist, with private, loopback, link-local, and metadata addresses blocked on the resolved address (`checkDeliveryHost`), a connection to that checked address (`pinnedRequestOptions`), and no redirect (SSRF, OWASP API7). Example of a per-client URL: the OIDC back-channel logout URI (`checkDeliveryHost`). The S3 endpoint is deployment config | test + review |
| S22 | MUST bound the cost of every request: a database `statement_timeout` and pool connection timeout (gap: none today), the 60 s Hono `timeout` in `src/app.ts`, a hard `take` maximum (D10), `bodyLimit` on large bodies (S06), `.max()` on every array and string in the shared request schema, and an index for every free-text search (OWASP API4) | review + test (limits) |
| S23 | MUST treat third-party responses (BI exchange-rate, Google Sheets) as untrusted input: parse and validate the shape, set a timeout (C04) and a body size cap, and re-check any value that changes money or status before it is stored (OWASP API10) | review |
| S24 | MUST keep the deployed surface known: no debug, test, or documentation route in production without `authenticate` and a permission; the public routes stay `/health`, `modules/auth/`, and the OIDC provider (`/api/oidc`); every integration route is in `docs/integration/openapi.v1.json` (OWASP API9) | review + test (`openapi.test.ts`) |
| S25 | MUST store credentials safely: passwords with argon2id (`src/lib/password.ts`); integration keys as a SHA-256 hash of a 256-bit secret; refresh tokens rotate per use and stay revocable in `refresh_tokens`; a password reset, password change, or role change revokes the account's refresh tokens (OWASP API2) | test + review |
| S26 | MUST NOT write user input into a log message string, a header, or a redirect target unescaped: user values go into winston metadata fields (production logs are JSON), header values carry no CR or LF, and redirects go only to a fixed or allowlisted target | review |

OWASP Top 10:2025 and API Top 10:2023 map to these rules in `rules/owasp.md`; every security review reports each item.

## J — Background jobs (detail: `rules/jobs.md`)

| ID | Rule | Enforced by |
|---|---|---|
| J01 | MUST run job processors in the worker process (`src/worker.ts`), never in the API process; the API only enqueues | review |
| J02 | MUST enqueue a job that follows a DB change only after the commit; ERP has no transactional outbox, so a job that must never be lost is an open decision | review |
| J03 | MUST make every processor idempotent and give every job a deterministic `jobId` (import id, `${action}-${slug}`, fixed id for a singleton job) | test + review |
| J04 | MUST put only ids, mode, and the actor email in a payload; bulk data stays in the Redis import cache or Postgres; no secrets | review |
| J05 | MUST let BullMQ own the retry (`attempts` + exponential `backoff`); record a final failure where users need it | review |
| J06 | MUST keep processors thin: `Schema.parse(job.data)`, one service call, progress updates | sec (BSEC005) + review |
| J07 | MUST name queues in `QUEUES` (`src/config/queue.ts`), create queues with `bullConnection`, and never import ioredis in queue, worker, or processor files | arch (Q1–Q4) |
| J08 | MUST run the production queue Redis with `maxmemory-policy noeviction` and persistence; tests use their own `REDIS_DB` | review (ops) |
| J09 | MUST register cron work as a BullMQ repeatable job with a fixed `jobId` and an explicit `tz` | review |
| J10 | MUST store progress and results that users need after the job retention window in Postgres, not only in BullMQ job state | review |

## T — Tests (detail: `rules/testing.md`)

| ID | Rule | Enforced by |
|---|---|---|
| T01 | MUST test every exported service function: success plus every business error it can throw (`statusCode` and `code`) | review |
| T02 | MUST have at least one route test per endpoint through `app.request()`; protected endpoints also test 401 and, when they check a permission, 403. An authenticated-only route (S01 exception) tests 401 and own-row scope, and has no 403 test. A global lookup read (S01 exception) tests 401 and 200 for a token without a permission, and has no 403 test | review |
| T03 | MUST start a bug fix with a test that fails for the bug | review |
| T04 | MUST use the real test Postgres and Redis (`src/test/preload.ts`); MUST NOT mock Prisma; `spyOn` only external IO | review |
| T05 | MUST NOT use `.skip`, `.only`, `.todo`, delete assertions, or loosen a gate to make it pass | review |
| T06 | MUST name tests as behavior sentences and keep them independent: unique fixture prefix, scoped cleanup | review |
| T07 | MUST test concurrency for every function that moves stock or money or changes a status: N parallel calls with `Promise.all`, or a deterministic race that holds the row lock; assert the invariant | review |
| T08 | MUST test idempotency for every S11 endpoint: replay → one effect and `replayed: true`; other payload → 409; parallel identical calls → one effect; key scoped per actor | review |
| T09 | SHOULD prove list and detail endpoints have no N+1; ERP has no statement-count helper yet, so review D09 by hand and record the gap | review |
| T10 | Tenant isolation tests: not applicable (S09); test scope rules (S05) instead | review |
| T11 | MUST turn each row of the module's abuse-case table (`docs/modules/<module>/README.md`) into a test | review |
| T12 | MUST NOT run k6 or other load tests without the user's explicit yes; the repo has no k6 runner | review |
| T13 | MUST take golden fixture values from the business rule by hand, with the approver, date, and change reason per case; never delete a case (ADR 0019) | machine: `golden-fixtures.arch.test.ts`, `bun run check:golden`, CI label `golden-fixture-approved` |
