# Anti-Patterns (and What to Do Instead)

Many habits from other Node frameworks look tidy but add noise and bugs here. Use this list when
writing or reviewing code. The rule ID points to the full reason.

| Anti-pattern | Why it hurts | Do this | Rule |
|---|---|---|---|
| `XxxRepository` class or `repositories/` folder | A second data layer; `check:arch` fails (N2b) | Functional exports in `<feature>.service.ts`, private helpers for shared queries | A05 |
| `interface IXxxService` + one class, or a static-class service | Indirection with one implementation | `export const create = async (...) => {...}` | A07 |
| Ports and adapters per module (`domain/`, `ports/`, `infra/`), use-case classes, an `index.ts` public API, or a DI container | A second architecture beside the feature layout; `check:arch` fails (N1, N2, N2b) | Parameter injection: `db: Prisma.TransactionClient = prisma`; IO in `src/lib/` (`docs/architecture/0005-dependency-direction.md`) | A05, A06, A07, G10 |
| Mocking Prisma (`mock.module("…/config/prisma.js")`) | Tests pass while SQL, constraints, and locks are wrong; breaks other test files | Real test Postgres (`src/test/preload.ts`) | T04 |
| `new PrismaClient()` or `new Redis()` in a module | A second pool; connections leak; config drifts | Import from `src/config/prisma.ts`, `src/config/redis.ts`, `bullConnection` | A06 |
| Defining `z.object` for a wire schema in `apps/api` or `apps/web` | Two copies drift; the frontend and backend disagree silently | Define in `@hris/shared`, re-export in the BE schema file | H01 |
| `RequestUpdateXSchema = RequestXSchema.partial()` exported from the schema file | Derived variants multiply and drift | `.partial()` inline in the route; `Partial<RequestXDTO>` in the service signature | H01 |
| `.partial()` of a create schema for an update that needs `version`, must leave out a create-only field, or must not get the create default | The lock check stops, or a Zod 4 default overwrites the stored value | One `Request<F><Action>Schema` + DTO with a comment that names the shape difference (`rules/api.md` → H01) | H01, D12 |
| Inline `z.enum(["DRAFT", "APPROVED"])` that copies a Prisma enum | The copy drifts and enum parity does not see it | Add the array to `enums.ts`; use `z.enum(X)` or `z.enum(X).extract([...])` | H01, D06 |
| `z.coerce.number()` | Hides type bugs; `"abc"` becomes `NaN` silently | `zQueryNumber.pipe(...)` for URL values; strict `z.number()` for JSON | H02 |
| `const body = await c.req.json()` in a controller | No validation; any shape reaches the service | `validate("json", Schema)` + `getValidated<T>(c, "json")` | H02 |
| `return c.json(data)` in a controller | Breaks the response envelope the frontend parses | `sendSuccess(c, data, status)` | H05 |
| `catch (e: any)` / `$queryRaw<any[]>` | Type checking stops at that value | `catch (e)` + narrowing; typed row arrays | G01 |
| Returning the Prisma row from the service | Internal columns leak; contract tied to the table | `mapResponse(row)` to the Response DTO | H04 |
| Business logic in the controller | Cannot test without HTTP; duplicated across endpoints | Controller: getValidated → service → logActivity → sendSuccess | A04 |
| A service importing another top-level feature's service | Feature boundary disappears; `check:arch` fails (S1) | Shared primitive in `src/lib/`, or a job | A02 |
| `findFirst` to check, then `create` | Race between the two statements (TOCTOU) | Create, catch P2002, map to a business error | E03 |
| `read stock → compute → write stock` | Lost updates under concurrency | `{ decrement }` with a `where` guard, or `postStockEntries` | D08 |
| `await` inside a `for` or `map` over rows | N+1 queries | `include`, `in`, `Prisma.join`, `unnest` | D09 |
| Looping `prisma.x.upsert()` per CSV row | One round trip per row; transaction timeouts | `INSERT … VALUES ${Prisma.join(values)} ON CONFLICT … DO UPDATE` per chunk | D09 |
| `$queryRawUnsafe` with a template string | SQL injection | Tagged `$queryRaw\`…\`` / `Prisma.sql` | D04 |
| `orderBy: { [query.sortBy]: "asc" }` with `sortBy: z.string()` | Arbitrary columns; errors and data probing | `z.enum(SORT_KEYS)` + a code-side map | D05 |
| `number` arithmetic on money or quantities | Rounding errors | `Prisma.Decimal` | D07 |
| `Math.round(x * 100) / 100` or `x.toFixed(2)` on money, a rate, or a fractional quantity | `1.005` rounds to `1`; `check:conventions` fails in application modules (R013) | `round2` / `roundUnitPrice` on `Prisma.Decimal`, or `decimal.toFixed(n)` | D07 |
| `status: string` | Typos compile | Prisma enum + `@hris/shared/enums` + `z.enum` | G12 |
| `save(x)`, `save(x, prisma)`, or `prisma.x.create(…)` inside `prisma.$transaction(async (tx) => …)` | The write runs outside the transaction; a rollback leaves it behind; `check:conventions` fails (R011) | Pass `tx` to every helper; call `tx.x.create(…)` | D03, A05 |
| External API call inside `prisma.$transaction` | Locks stay held while the network waits | IO before the transaction or after the commit | D03 |
| Requiring a permission only on the parent router | Sub-routes (`/export`, `/import/preview`) slip through | `requirePerm` on every route registration | S01 |
| Forgetting `logActivity` in a mutating handler | No trace of who changed what; `check:conventions` fails | `await logActivity(c, "UPDATE", …)` after the service call | S02 |
| Storing `status`, `created_by`, or a price sent by the client | The client sets its own price or approves its own document | Leave the field out of the Request schema; the service sets it | S10 |
| Idempotency only in the frontend (disabled button) | A retry or a second tab still posts twice | `idempotency_key` + `request_hash` + unique scope/key in the effect's transaction | S11 |
| Updating or deleting a posted stock movement or document | History changes after the fact; stock gaps disappear | A reversal or correction row that references the original | S13 |
| Invariant checked only in the service ("number is free") | Parallel requests both pass | `@unique`, partial unique, or `CHECK`, mapped to an error | D13 |
| Enqueueing a job inside the transaction | The job runs before the commit or for rolled-back data | Enqueue after the commit (J02) | J02 |
| Looping `enqueueXSheetSync` per record for a bulk resync | Thousands of jobs; Google quota exhausted | One resync-all job with chunked `writeRange` | J03 |
| Worker reads `job.data` without parsing | A stale or crafted payload runs unchecked; `check:security` fails (BSEC005) | `PayloadSchema.parse(job.data)` first | J06 |
| `void somePromise()` for work that must happen | Error and work lost on restart | A BullMQ job | C03 |
| `fetch(url)` without a timeout | A hung provider holds a worker slot forever | `fetch(url, { signal: AbortSignal.timeout(10_000) })` | C04 |
| `console.log` for diagnostics | No level, no file, noise in production | `logger.info(…, { fields })` | G03 |
