# Rules A and E — Architecture and Errors

## A01 — Module layout

```
apps/api/src/modules/application/<feature>/
├─ <feature>.schema.ts       # export * from "@hris/shared/<path>/<feature>.schema" (+ BE-internal schemas)
├─ <feature>.service.ts      # business rules + every Prisma call; functional exports
├─ <feature>.controller.ts   # thin handlers: getValidated → service → logActivity → sendSuccess
├─ <feature>.route.ts        # new Hono<{ Variables: { user: RequestUser } }>(); requirePerm → validate → handler; export default
├─ <sub-feature>/            # same four files (suppliers/fragrance/, purchase/po/receipt/)
├─ import/                   # optional import pipeline (`import-pipeline` skill)
│  ├─ import.{schema,service,controller,route}.ts
│  ├─ queue/<feature>-import.{queue,worker}.ts
│  └─ bulk/bulk.upsert.ts
├─ sheet/                    # optional Google Sheets mirror (`sheet-sync` skill)
└─ internal/                 # existing folders only (the baseline); a new one is a design change (ADR 0030 E1–E5 cover the four that keep an edge)
```

No `shared/` folder exists under `src/modules`. Shared code goes to its owner as
`<topic>.service.ts` or `<topic>.utils.ts`. `module-folders.arch.test.ts` fails on a `shared/`
folder. Gate N1 fails a new `internal/` folder: one that is not in the `internal/` baseline of
that test. The existing `internal/` folders stay in the baseline. A new baseline entry is a
design change. It needs a recorded decision in the owner module docs, and the entry names that
doc. The gate also fails an entry without a folder. Review reads the recorded decision of a new
entry.

Tests live outside the module, in `apps/api/src/test/<feature>/` (`<feature>.service.test.ts`,
`<feature>.routes.test.ts`).

Rules the checkers enforce:
- **N1** — every file in `src/modules/**` ends in an approved suffix:
  `schema|service|controller|route|routes|shared|utils|worker|queue|upsert|engine`.
  A typo (`user.serivce.ts`) or a rogue layer (`user.repository.ts`) fails.
- **N2** — `*.service.ts`, `*.controller.ts`, `*.schema.ts`, `*.route.ts` exist only under `src/modules/**`.
- **N2b** — no `*.repository.ts` file and no `repositories/` folder (A05).
- **R006** — every `*.route.ts` has `export default`.

A module may add files when one grows too large (`po.lines.service.ts` style splits with an
approved suffix). It must not add a new layer kind (`helpers.ts`, `common.ts`). Code shared by
two or more features goes to `src/lib/` or `src/queues/` (lane L, A02, A08) or, for wire types,
to `@hris/shared`. A declared provider edge of ADR 0030 (lane E) is the only other way.

## A02 — No cross-feature service import (S1)

A top-level feature is the first folder under `modules/application/`. A service does not import
a file of another top-level feature, unless the pair is a declared provider edge of ADR 0030.
`src/test/arch/slices.arch.test.ts` (S1) fails on any other import in a non-test file.

Two lanes decide where shared domain code lives (ADR 0030):
- **Lane L (lift).** The helper and its imports belong to one top-level feature. Move it to
  `src/lib/<topic>`, or to `src/queues/<topic>.queue.ts` for a queue helper. Consumers import it there.
- **Lane E (declared edge).** The closure crosses features or is large. The code stays with its
  owner. The importer reaches it through an entry of `s1-allowed-edges.ts` with `from`, `to`,
  `reason`, and `doc`. A stale entry fails S1. A new edge needs a new entry and a recorded decision.

```ts
// ❌ purchase service reaches into the inventory feature
import { adjust } from "../../inventory/fg/stock/stock.service.js";

// ✅ the shared primitive lives in lib and both features call it
import { postStockEntries } from "../../../../lib/stock-ledger.js";
```

`s1-baseline.ts` holds only the lane L imports that still exist; each lift deletes its rows,
and the file ends empty.

Inside one top-level feature, sub-features may import each other (`purchase/po/receipt` uses
`purchase/po`). Raw SQL or Prisma calls against another feature's tables are allowed by the
tools but need a reason in review: prefer the shared `src/lib/` primitive that owns the
invariant (`lib/stock-ledger.ts` owns stock posting and its lock order). Foreign keys to
another feature's table are allowed.

## A03 — Acyclic imports (C1, C2)

`src/test/arch/dependencies.arch.test.ts` fails on any import cycle in `src/modules/**` or
`src/lib/**`. If A needs B and B needs A:
- move the shared part into `src/lib/` (A08, lane L) or an existing `internal/*.shared.ts` file
  that both import, or
- turn one direction into a job (`backend-jobs`).

Type-only imports (`import type`) do not create a run-time cycle, but archunit still counts them.

## A04 — Layer responsibilities (L1–L3, D1)

| Layer | Does | Does not |
|---|---|---|
| route | `requirePerm` → `validate(...)` → handler; static paths before `/:slug`; `export default` | Business logic, Prisma |
| controller | `getValidated<T>(c, …)`, actor email from `c.get("user")`, one service call, `logActivity`, `sendSuccess` | Business `if`s, Prisma, loops over data, transactions |
| service | Business rules, transactions, locks, raw SQL, mapping rows to DTOs, enqueueing jobs | Import `hono` or `Context`, know HTTP status codes except through `AppError` classes |
| schema | Re-export of `@hris/shared`; BE-internal job payload and sanitizer schemas | Import service, controller, route, or `config/prisma` |

Checker rules: L1 schema ↛ service/controller/route; L2 service ↛ controller/route;
L3 controller ↛ route; D1 controller/route/schema ↛ `config/prisma.ts`.
Limit: archunit sees internal imports only. "Service imports `hono`" is a review check.

```ts
// ❌ transport leaks into the domain
export const getDetail = async (c: Context) => prisma.supplier.findUnique({ where: { slug: c.req.param("slug") } });

// ✅
export const detail = async (slug: string): Promise<ResponseSupplierDTO> => { ... };
```

## A05 — The service is the data-access layer

ERP has no repository layer (N2b). A service:
- exports functions, never a static class: `export const create = async (data, actorEmail) => {…}`;
- keeps shared query pieces as module-private helpers: `const standardIncludes = {…} as const`,
  `buildReportWhere(query)`, `mapResponse(row)`;
- takes `db: Prisma.TransactionClient = prisma` when a caller may pass its transaction
  (`resolveSupplierExportRows(query, ids, db = prisma)`); inside a `$transaction` callback, R011
  rejects a call that omits `tx` or passes the global `prisma`;
- maps rows to the `Response<F>DTO` before it returns (H04); converts `Decimal` deliberately.

## A06 — Wiring

| Singleton | File |
|---|---|
| `prisma`, `advisoryLockPrisma` | `src/config/prisma.ts` (Prisma 7 + `@prisma/adapter-pg` on a `pg` Pool). `prisma` serves data. `advisoryLockPrisma` serves advisory-lock transactions. `new PrismaClient` appears in no other non-test file (`prisma-client.arch.test.ts`) |
| `redisClient` | `src/config/redis.ts` (ioredis) |
| `bullConnection`, `QUEUES` | `src/config/queue.ts` |
| `env`, `corsConfig` | `src/config/env.ts` (envalid) |
| `logger` | `src/lib/logger.ts` |

Mount a new route in its parent: a sub-feature in the feature's `<feature>.route.ts`
(`supplierRoute.route("/import", importRoute)`), a new top-level feature in
`src/modules/application/app.routes.ts`. `app.routes.ts` applies `authenticate` and
`requireActive` to everything under `/api/app`. Never mount application routes in `src/app.ts`.

## A07 — No single-implementation abstractions

An interface plus one class for every service adds indirection and buys nothing: there is one
database and tests use the real one (T04). External IO lives in a small `src/lib/` module with
plain functions or one client class (`src/lib/s3.ts`, `GoogleSheetsClient` in
`src/lib/google-sheets.ts`). Tests replace it with `spyOn` (`backend-testing` →
`references/external-io.md`).

An interface is allowed when two or more implementations exist in production code. A test double
is not a second implementation. `docs/architecture/0005-dependency-direction.md` maps each DI and
DIP term (port, adapter, composition root, unit of work) to the form this repo uses.

## A08 — `src/lib/` imports no module (B1)

`src/lib/**` never imports `src/modules/**`. B1 checks only this. A lib helper takes plain
values or the caller's database client and returns plain values. A feature service applies the
business rule.

```ts
// ❌ lib calls a feature service
import { detail } from "../modules/application/user/user.service.js";
export const formatUserName = async (id: string) => `User: ${(await detail(id)).name}`;

// ✅ lib is generic; the service applies it
export const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
```

Domain code that two or more top-level features need (stock ledger, RBAC locks, supplier code
builder, lane L lifts of ADR 0030) is allowed in `src/lib/`, when the caller passes the
database client. A lib file that needs a module import goes back to lane E.

## A09 — Pure calculation files have no I/O (P1)

A pure calculation file does no I/O and reads no clock. Its formulas stay deterministic, so
golden tests stay stable. Pass dates and database values to it as arguments.

The P1 test (`src/test/arch/calc-purity.arch.test.ts`) checks these files:
- Every `src/**/*.calc.utils.ts`.
- `src/lib/planning/forecast.formula.utils.ts`, `src/lib/planning/forecast.stock-allocation.utils.ts`,
  `src/lib/planning/recipe-bom.utils.ts`, `src/lib/outlet-safety-stock.ts`.
- `src/modules/application/purchase/internal/purchase.coverage.utils.ts`.

Forbidden value imports: `config/{prisma,redis,queue,env}`, `hono`, `bullmq`, `ioredis`, `pg`,
`@prisma/adapter-pg`, `googleapis`, `react`, `lib/s3`, `apps/web`, and relative `*.service`,
`*.shared`, `*.route`, `*.controller`, `*.queue` modules. `import type` is allowed.
Forbidden clock reads: `new Date()` without an argument and `Date.now()`. `new Date(value)` is allowed.
`@prisma/client` is allowed, for `Prisma.Decimal`.

```ts
// ❌ the formula reads the clock and the database
import { prisma } from "../../config/prisma.js";
export const isLate = (due: Date) => due < new Date();

// ✅ the caller passes the date; the file stays pure
export const isLate = (due: Date, now: Date) => due < now;
```

To add a pure file, name it `*.calc.utils.ts`, or add its path to the explicit list in the P1 test.
`purchase/internal/purchase-order.shared.ts` is not in the set: it mixes calculation with clock defaults.

## E01 — `AppError` subclasses with a stable code

`src/lib/errors.ts` defines the only error types a service throws for a client-visible case:

| Class | Status | Default code |
|---|---|---|
| `BadRequestError` | 400 | `BAD_REQUEST` |
| `UnauthorizedError` | 401 | `UNAUTHORIZED` |
| `ForbiddenError` | 403 | `FORBIDDEN` |
| `NotFoundError` | 404 | `NOT_FOUND` |
| `ConflictError` | 409 | `CONFLICT` |
| `PayloadTooLargeError` | 413 | `PAYLOAD_TOO_LARGE` |
| `ValidationError` | 422 (or the status passed to `validate`) | `VALIDATION_ERROR` + `details` |
| `TooManyRequestsError` | 429 | `TOO_MANY_REQUESTS` |
| `ImageProcessError` | 500 | `IMAGE_PROCESS_ERROR` |
| `StorageError` | 502 | `STORAGE_ERROR` |
| `ServiceUnavailableError` | 503 (+ `Retry-After`) | `SERVICE_UNAVAILABLE` |

Pass a specific `code` for every business case the frontend must tell apart:
`new ConflictError("Versi dokumen sudah berubah, muat ulang data", "STALE_VERSION")`. The
message is Indonesian and safe to show. Keep repeated errors in a module-private factory
(`const staleVersion = () => new ConflictError(…, "STALE_VERSION")`).
Codes are `UPPER_SNAKE`, prefixed by the area when shared names would clash
(`STOCK_DOCUMENT_NOT_FOUND`). Add a new subclass only for a new HTTP status that several modules
need. A new business case is a new `code`, not a new class.

## E02 — Map only what you expect

```ts
// ❌ every Prisma failure becomes "duplicate"
catch (err) { throw new BadRequestError("Nama sudah digunakan"); }

// ✅ map the known codes, rethrow the rest (becomes a logged 500)
catch (err: unknown) {
    if (isPrismaUniqueErrorOn(err, "code")) throw new BadRequestError("Code supplier sudah digunakan");
    if (isPrismaNotFoundError(err)) throw new NotFoundError("Supplier tidak ditemukan");
    throw err;
}
```

## E03 — Constraint violations become business errors (R007)

Do not check with a read and then write: another request can write between the two statements
(TOCTOU). Let the constraint decide. Catch the Prisma error. Map it with the helpers of
`src/lib/prisma-errors.ts` (table with mappings: `../errors.md`).

Project standard: a duplicate (P2002) is **400** with a business message; a lock conflict, a
foreign-key RESTRICT with children, a state or version conflict is **409**. R007 warns on a
single `update`/`delete`/`upsert` with no try/catch; decide per call whether the default 500 is
acceptable.

## E04 — Do not leak internals

`errorHandler` (`src/middleware/error.handler.ts`) logs an unknown error once, with the stack
outside production, and returns `500 INTERNAL_SERVER_ERROR` with a generic message. Never put a
Prisma message, a file path, or a stack trace in an `AppError` message. Never throw a 500 by hand.

## E05 — Plain `Error` stays at the edges

A plain `Error` thrown from a service becomes a 500. Use it only where no client waits: bootstrap
(`src/server.ts`), workers (a failed job; BullMQ retries it), and invariant breaks that mean a bug.
