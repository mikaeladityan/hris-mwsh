# Query Patterns

## Default: the Prisma ORM

Use the generated client first. It is typed from the schema, so a renamed column fails `tsc`.

```ts
const row = await prisma.division.findUnique({ where: { slug } });
if (!row || row.deleted_at !== null) throw new NotFoundError("Divisi tidak ditemukan");
```

| Call | Use |
|---|---|
| `findUnique` | Lookup by a unique field (`slug`, `id`, `code`) |
| `findFirst` | Lookup by a non-unique filter; always with a deterministic `orderBy` when several rows can match |
| `findMany` | Lists; always with `take` (D10) or a bounded `where` |
| `count` | Totals for pagination and the export cap (S18) |
| `create` / `update` / `upsert` / `delete` | Single-row writes; wrap in try/catch for P2002/P2025 (E03, R007) |
| `updateMany` / `deleteMany` | Conditional writes; check `count` (D08, D12) |
| `$transaction(async (tx) => …)` | Two or more writes (D03) |

`select` only the columns the DTO needs on hot paths. Keep shared `include`/`select` blocks as
module-private constants (`const roleInclude = {…} satisfies Prisma.RoleInclude`).

## Enums

```prisma
enum STATUS {
  PENDING
  ACTIVE
  SUSPENDED
}
```

```ts
// packages/shared/src/enums.ts — same values, as a const array
export const STATUS = ["PENDING", "ACTIVE", "SUSPENDED"] as const;
export const StatusEnumSchema = z.enum(STATUS);
```

`bun scripts/check-parity.ts --strict` compares the two. Add a value in its own migration and in
`enums.ts` in the same change.

## Optional filters

Build the `where` object with conditional spreads; Prisma skips `undefined`. Code:
`buildListWhere` in `backend-module/templates/03-repository.md`.

Never pass a request field straight into a Prisma `where`: an undefined value drops the filter and matches any row (L049).

`contains` + `mode: "insensitive"` is `ILIKE '%x%'`: it needs a GIN trigram index on large
tables (D02). Updates: pass `data` straight through; Prisma skips `undefined` fields and writes
`null` for an explicit clear. Do not write `...(data.x !== undefined && { x: data.x })` by hand.

## Sort whitelist (D05)

The `sortBy` enum of the shared Query schema is the contract. The service repeats the same keys
in a `Set` as a second guard, and adds `{ slug: "asc" }` last for a stable order (D10). Code:
`buildOrderBy` in `backend-module/templates/03-repository.md`.

- Order history rows by a key that cannot tie, never by a random UUID tie-breaker (L140).

## Pagination (D10)

`GetPagination` plus `findMany` and `count` in one `Promise.all`. Code: the list function in
`backend-module/templates/04-service.md`.

## Raw SQL (D04)

Use raw SQL when the ORM cannot express the query efficiently: bulk upserts, row and advisory
locks, `ORDER BY` over computed values, reports with aggregates. Write the reason in a comment.

```ts
// tagged template: values are bound parameters
const rows = await prisma.$queryRaw<Array<{ slug: string }>>`
    SELECT slug FROM divisions WHERE slug IN (${Prisma.join(slugs)}) AND deleted_at IS NOT NULL`;

// composed fragments
const direction = query.sortOrder === "asc" ? Prisma.sql`ASC` : Prisma.sql`DESC`;
const ordered = await db.$queryRaw<Array<{ slug: string }>>(Prisma.sql`
    SELECT "row"."slug" FROM "divisions" AS "row"
    WHERE "row"."slug" = ANY(${slugs}::text[])
    ORDER BY ${column} ${direction}, "row"."slug" ASC`);
```

- Every raw result has an explicit row type (G01). Postgres `bigint` comes back as `bigint`;
  `COUNT(*)::int` returns a number.
- `Prisma.raw` only for code constants (a table name from a whitelist object).
- Never `$queryRawUnsafe` or `$executeRawUnsafe` (`check:security` BSEC003).
- Multi-statement raw work runs inside `$transaction`.
- Add `OFFSET 0` to a `LATERAL` subquery that must probe an index. Otherwise the planner makes it a join (L199).
- Do not add an `EXISTS` on a table that the same query already joins for the same key (L365).

## Batch reads (D09)

```ts
const addresses = await prisma.address.findMany({ where: { user_id: { in: userIds } } });
const byUser = new Map<string, typeof addresses>();
for (const address of addresses) byUser.set(address.user_id, [...(byUser.get(address.user_id) ?? []), address]);
```

Chunk very large `in` lists (1,000 ids per query).

- Pass a report-sized id list as one array parameter: `col = ANY(ids::text[])` (L132).

## Bulk upsert

```ts
const values = chunk.map((r) => Prisma.sql`(${r.code}, ${r.name}, ${r.slug}, ${now}, ${now})`);
await tx.$executeRaw`
    INSERT INTO employees (code, name, slug, created_at, updated_at)   -- target table (pattern)
    VALUES ${Prisma.join(values)}
    ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, updated_at = EXCLUDED.updated_at`;
```

One statement per chunk of 500 rows, inside one transaction per chunk with
`{ maxWait: 60_000, timeout: 120_000 }`. Never loop `prisma.x.upsert()` per row
(`import-pipeline` skill). Use `RETURNING id, slug, (xmax = 0) AS inserted`
when the caller needs insert-versus-update counts.

## Atomic counters (D08)

```ts
// pattern: target LeaveBalance (not existing code)
const r = await tx.leaveBalance.updateMany({
    where: { employee_id: employeeId, year, days: { gte: days } },
    data: { days: { decrement: days } },
});
if (r.count === 0) throw new BadRequestError("Saldo cuti tidak mencukupi", "LEAVE_BALANCE_INSUFFICIENT");
```

A balance with a ledger gets one shared posting function. It locks, guards, writes the balance,
and records the change row together. Every writer calls it; none updates the balance directly.

## Row locks

```ts
const [locked] = await tx.$queryRaw<Array<{ id: string; version: number }>>`
    SELECT id, version FROM employment_contracts WHERE slug = ${slug} FOR UPDATE`;   -- target table (pattern)
```

- `FOR UPDATE` for a row you will change; `FOR SHARE` for a row whose state you rely on but do not
  change (for example, a leave approval locks the employee row `FOR SHARE` to read its status).
- A check on a non-key column (`deleted_at`, a status) needs `FOR SHARE` and a re-read in the locked statement. `FOR KEY SHARE` does not wait for a soft delete `UPDATE` (L354).
- Read a mode flag `FOR SHARE` inside the write transaction. Run every chunk of a job in that transaction (L356).
- Lock order for balance postings: domain and document locks → owner rows read for state
  (`FOR SHARE`) → parent row (`FOR UPDATE`) → balance rows sorted by their full key.
  RBAC lock order: `src/lib/rbac/locks.ts` (`DIVISION_TREE`, `POSITION_ORDER`, `RBAC_GRANT`).
- `FOR UPDATE SKIP LOCKED` lets several workers take different rows of a queue table.
- After you lock ids from an unlocked read, check that each id came back; else 404 (L045).
- Map a foreign key error with `isPrismaForeignKeyError`; a RESTRICT foreign key fails with P2039, not P2003 (L395).
- Lowercase a UUID before you compare or sort it against a value that PostgreSQL returned (L040).

## Advisory locks

```ts
// transaction-scoped: released at commit or rollback
await takeLock(tx, RBAC_GRANT);                 // src/lib/rbac/locks.ts → pg_advisory_xact_lock(key)

// keyed by a value, on the dedicated lock pool
await advisoryLockPrisma.$transaction(async (lockTx) => {
    await lockTx.$queryRaw(Prisma.sql`SELECT pg_advisory_xact_lock(hashtext(${NAMESPACE}), hashtext(${divisionSlug}))::text AS lock_acquired`);
    return action();
}, { timeout: 30_000 });
```

Take the advisory lock as the first statement. Keep the keys as named constants. Never hold a
session-level advisory lock (`pg_advisory_lock`): a crash leaves it on the pooled connection.

## Read-only snapshot for reports

```ts
prisma.$transaction(async (tx) => {
    await tx.$executeRaw`SET TRANSACTION READ ONLY`;
    // several reads that must see one snapshot
}, { isolationLevel: Prisma.TransactionIsolationLevel.RepeatableRead, maxWait: 10_000, timeout: 120_000 });
```
