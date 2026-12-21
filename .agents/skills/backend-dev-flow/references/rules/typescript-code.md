# Rules G and C — TypeScript Code, Async, Dependencies

`apps/api/tsconfig.json` sets `strict`, `noUncheckedIndexedAccess`, `useUnknownInCatchVariables`,
`module: nodenext`, and `moduleResolution: NodeNext`. `bun run check:conventions` (`apps/api/scripts/check-conventions.ts`,
rules in `scripts/conventions/`) enforces R001–R013; `rules.md` → Checker codes maps each to its rule. When a check rejects code, fix
the code. Do not weaken the check. The repo has no ESLint and no Prettier: review covers the rest.

## G01 — No `any` (R001)

`any` switches the type checker off for every value it touches. One `any` in a service spreads
to the controller and the response.

```ts
// ❌
const rows = await prisma.$queryRaw<any[]>`SELECT id, name FROM suppliers`;
function apply(fn: Function) {}
const meta: Record<string, any> = {};
const tx: any = ...;

// ✅
const rows = await prisma.$queryRaw<Array<{ id: number; name: string }>>`SELECT id, name FROM suppliers`;
function apply(fn: (row: SupplierRow) => string) {}
const meta: Record<string, unknown> = {};
async function write(tx: Prisma.TransactionClient) {}
```

| Case | Anti-pattern | Use instead |
|---|---|---|
| Transaction client | `tx: any` | `tx: Prisma.TransactionClient` |
| Generic Prisma delegate | `model: any` | An explicit type literal with the method signature you call |
| `$queryRaw` result | `$queryRaw<any[]>` | `$queryRaw<Array<{ id: number; name: string }>>`, or `Array<Record<string, unknown>>` + zod |
| Nested relation | `(item.product_type as any)?.name` | Prisma `include` / `select`; relations are typed by the generated client |
| Hono body | `c.get("body") as any` | `getValidated<RequestFeatureDTO>(c, "json")` |
| Error in `catch` | `catch (e: any)` | `catch (e)` (type `unknown`), then `instanceof` or `isPrismaUniqueError(e)` |

Last-resort order: an explicit type literal or `Record<string, unknown>` → `unknown` + narrow →
a declaration file in `src/types/`. `any` is never on the list.

## G02 — No lazy `unknown` (R008)

`unknown` is correct for values whose type nobody knows yet: `JSON.parse`, a `catch` variable,
a raw row before a zod schema narrows it. It is wrong when the type is known and the author
skipped writing it. An exported function returns its DTO: `Promise<ResponseSupplierDTO>`, never
`Promise<unknown>` or `Record<string, unknown>`. R008 warns on `unknown` in an exported return type.

## G03 — Log with `logger`

`src/lib/logger.ts` (winston) gives levels, a file transport, and structured fields.
`console.*` gives none of them. Production source has zero `console.*` calls today; keep it so.

```ts
logger.error("Supplier sheet: enqueue failed", { error: err instanceof Error ? err.message : String(err), payload });
```

Never log the request body, a token, or a password (S03).

## G04 — No forced casts in modules

`as unknown as X` tells the compiler to trust you. In `src/modules/**` it is a finding. When a
library type is wrong, put one cast in a `src/lib/` helper with a comment that names the
limitation. Example: `csvResponse` in `src/lib/api.response.ts` casts `Buffer` to `BodyInit`
once, so no controller needs the cast.

## G05 — Do not silence the type checker

No `@ts-ignore`. `@ts-expect-error` only with a reason on the same line, and only for a known
library defect. Never change `tsconfig.json` to relax `strict`, `noUncheckedIndexedAccess`, or
`useUnknownInCatchVariables`.

## G06 — No floating promises

A promise without `await` runs detached. Its rejection is unhandled and its error is invisible.

```ts
// ❌ the activity log can fail silently and the order of effects is undefined
prisma.loggingActivity.create({ data });

// ✅
await logActivity(c, "CREATE", `Supplier: ${data.name} [${data.code}]`);

// ✅ deliberate best effort: the callee catches and logs its own errors (C03)
void enqueueSupplierSheetSync({ action: "upsert", supplierId: row.id, slug: row.slug });
```

## G07 — Avoid `!`

`noUncheckedIndexedAccess` makes `rows[0]` possibly `undefined`. Narrow it:

```ts
const [row] = await tx.$queryRaw<Array<{ id: string }>>`SELECT id FROM accounts WHERE id = ${id} FOR UPDATE`;
if (!row) throw new NotFoundError("Account tidak ditemukan");
```

Use `!` only right after a check the compiler cannot follow, and say so in a comment.

## G08 — ESM imports

`module: nodenext` resolves `./supplier.service.js` to the `.ts` file. A local import without
`.js` fails at run time. Use `import type` for types only, so the import disappears at run time
and cannot create a cycle (A03).

## G09 — Unions, not boolean flags

```ts
// ❌ what does `true` mean at the call site?
await importService.execute(id, true, actorEmail);
// ✅
await importService.execute(id, "update", actorEmail);   // ImportMode = "skip" | "update"
```

## G10 — No barrels inside a module

An `index.ts` that re-exports a module's files hides the real dependency and makes cycles easy.
`src/test/arch/purchase-po-contract-boundary.test.ts` already rejects category barrels in
purchase. Import from the file that defines the symbol. The one allowed `export *` is the BE
schema file that re-exports `@hris/shared/<path>/<feature>.schema` (H01).

## G11 — Small functions

A long service function usually mixes validation, persistence, and side effects. Extract
module-private helpers (`buildReportWhere`, `mapResponse`, `isUniqueConflict`). Many parameters
→ pass an object (`{ actorId, targetAccountId, roleId, via }` in `assertRoleAssignable`).

## G12 — Make illegal states unrepresentable

A status is a Prisma `enum`, the same values as an array in `packages/shared/src/enums.ts`, and
`z.enum(Array)` in the schema. `bun scripts/check-parity.ts` fails when the Prisma enum and the
shared array differ. Variants with different fields are a zod `discriminatedUnion`
(`CleanJobPayloadSchema` in `src/queues/activity-log.processor.ts`). Never type a status as
`string`.

## G13 — Typecheck

`bun run --cwd apps/api typecheck` must pass with no new error. A `@hris/shared` change also
needs `bun run --cwd packages/shared typecheck` and the web typecheck (H06).

## G14 — Comments and docs

- English. Explain **why** (constraint, business rule, trade-off, lock order). Do not narrate the code.
- A JSDoc line on each exported service function that throws: what it does, which errors and when.
- Name the contract section when code implements one (`// Lock order (lib/stock-ledger.ts): ...`).

## G15 — Dependencies

- `bun add <pkg>` inside the workspace that uses it (`apps/api`, `packages/shared`). Never npm,
  yarn, or pnpm.
- Commit `bun.lock`. CI installs with `bun install --frozen-lockfile`.
- Run `bun run check:audit` after a dependency change (S08). Say in the PR why an existing dependency or
  Bun itself is not enough.
- `@hris/shared` depends only on `zod`. Never add `@prisma/client` or a server package to it,
  because the frontend imports it.
- Keep Prisma on `@prisma/adapter-pg` and Redis on ioredis + BullMQ (`AGENTS.md` → Monorepo orientation).

## C01 — Do not block the event loop

The API is one Bun process. A blocking call stalls every request.

| Blocking | Use instead |
|---|---|
| `readFileSync` in a request path | `Bun.file(path).text()` or `await` file APIs |
| Parsing a large XLSX/CSV or rendering a big workbook in the request | Preview with a row cap (`IMPORT_MAX_ROWS`), then a BullMQ job (`backend-jobs`) |
| Image resize (`sharp`) on large input | Size check first (`assertDocumentFile`), bounded input |

## C02 — No request state in module scope

Module-level variables live for the whole process and are shared by every request. Allowed:
lazy singletons such as `let _queue: Queue | undefined` with a `getQueue()` getter, which also
keeps `import app` free of Redis sockets. Not allowed: caches of request data without a bound
and an owner.

## C03 — No fire-and-forget for required work

`void promise` loses the error and dies with the process. Use it only for a best-effort mirror
that has a recovery path: sheet sync records final failures and has resync endpoints
(`sheet-sync` skill). Work that must happen is a BullMQ job (J01).

## C04 — Timeouts on outbound calls

Every `fetch` gets `signal: AbortSignal.timeout(ms)`. Every SDK client gets its timeout
option. A hung dependency must not hold a request, a worker slot, or a transaction.
Example: `exchange-rate.worker.ts` passes `AbortSignal.timeout` and caps the body (`BI_MAX_RESPONSE_BYTES`).

## C05 — Bound parallel work

`Promise.all(items.map(...))` on user-sized input opens one query per item at once and drains
the pool (`pg` default 10 connections). Chunk the input (`chunkArray(rows, 500)`). Give each
BullMQ `Worker` an explicit `concurrency`. A report read uses a fixed number of set-based
statements instead (L392). The supplier report's chunks of 1,000 ids are an older pattern.
