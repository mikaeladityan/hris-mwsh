# Query Performance and Index Design

## Read the plan first

```sql
EXPLAIN (ANALYZE, BUFFERS) <the exact query with real parameter values>;
```

Look for: `Seq Scan` on a large table, row estimates far from actual rows, `Sort` with
`external merge` (spills to disk), and nested loops over many rows. To see the SQL that a Prisma
call sends, reproduce it as raw SQL or log it in a local probe; never leave query logging on.

Run `EXPLAIN ANALYZE` only on a read query: it runs the statement. Analyze a write on a test
database in a rolled-back transaction (L484).

Before you bound a Prisma count with `take`, EXPLAIN it with each indexed text filter of that list (L302).
Prisma adds `ORDER BY id`, which can turn a trigram scan into a primary key scan.

Plan checks that must not regress live in `src/test/migration/` (`purchase-index-plans.test.ts`
asserts that list queries use their indexes). Add one for a hot query you index.

To see how a query behaves at 1,000,000 rows or more, run the manual benchmark
(`docs/testing/large-data-benchmark.md`). In its report, compare `Rows processed` with
`Rows returned`. A read case that processes more than 100 times the rows it returns is a
bottleneck candidate. A `Seq Scan` on a table of 1,000,000 rows or more is one too. Judge latency
only at the threshold point (1,000,000 rows, concurrency 10, `in-process`); other rows are `info`.

## Index design (D02)

| Query shape | Prisma index |
|---|---|
| `where: { fk_id }` | `@@index([fk_id])` — required for every FK |
| `where: { a, b }` + `orderBy: { created_at: "desc" }` | `@@index([a, b, created_at])` — equality first, then sort |
| Soft-delete list `where: { deleted_at: null }` + sort | NEW table: partial `@@index([updated_at], where: raw("deleted_at IS NULL"), map: "<table>_active_updated_at_idx")` (D11). Existing tables use `@@index([deleted_at, updated_at])` (backlog) |
| Retention job on a soft-delete table | `@@index([deleted_at])` for the archive step; `@@index([archived_at])` on `<table>_archive`; an index on each inbound FK column for the `NOT EXISTS` checks (D02, D11) |
| `where: { status: "PENDING" }` on a mostly-finished table | Partial `@@index([created_at], where: raw("status = 'PENDING'"), map: "...")` |
| `contains` / `ILIKE '%x%'` | `@@index([name(ops: raw("gin_trgm_ops"))], type: Gin, map: "<table>_name_trgm_idx")` (needs `pg_trgm`) |
| `startsWith` | B-tree on the column |
| "One active X per Y" | Partial unique `@@unique([y_id], where: raw("<active condition>"), map: "...")` |

Every index slows writes and uses disk. Add one for a real query, not "just in case". Remove an
index that `pg_stat_user_indexes.idx_scan` shows as unused, in its own migration.

## Write-heavy tables

Unindexed columns, `fillfactor`, autovacuum, and the one-query hot path: `schema-design.md` §4.

## Common fixes

- N+1 → `include`, `in`, or one raw query with `= ANY(${ids}::text[])` (D09).
- `count()` on a large table for every page → keep it (the UI shows totals) but index the
  `where`; for reports, check `count()` against the cap before reading rows (S18).
- `select` only the DTO columns on hot lists; avoid wide `include` trees.
- A function on an indexed column (`lower(email)`) → an expression index in a `--create-only`
  migration, or store the normalized value.
- Large report aggregations → raw SQL with the right indexes; move very slow reports to a job.
- Parallel reads: `Promise.all([findMany, count])` is fine; `Promise.all` over hundreds of queries
  drains the pool (C05).

## Connection pools

`src/config/prisma.ts` builds a `pg` Pool from `DATABASE_URL` (driver default size, 10) for
`prisma`, and a second Pool with `max: 5` for `advisoryLockPrisma`. API, worker, and test runs
each open their own pools. The total must stay below the server's `max_connections`. Long
transactions hold a connection: keep them short (D03), and never wait for a second connection
while holding one inside a transaction.
