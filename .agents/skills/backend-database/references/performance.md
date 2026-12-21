# Query Performance and Index Design

## Read the plan first

```sql
EXPLAIN (ANALYZE, BUFFERS) <the exact query with real parameter values>;
```

Look for: `Seq Scan` on a large table, row estimates far from actual rows, `Sort` with
`external merge` (spills to disk), and nested loops over many rows. The SQL of a query is the text
in `queries.sql`, so copy it with real values. Never leave query logging on.

Run `EXPLAIN ANALYZE` only on a read query: it runs the statement. Analyze a write on a test
database in a rolled-back transaction (L484).

Before you bound a count with a `LIMIT` subquery, EXPLAIN it with each indexed text filter of that list (L302).
An added `ORDER BY id` can turn a trigram scan into a primary key scan.

Plan checks that must not regress belong in a Go test that runs `EXPLAIN` through `dbtest` and asserts the index name.
Add one for a hot query you index.

To see how a query behaves at 1,000,000 rows or more, run the manual benchmark
(`docs/testing/large-data-benchmark.md`). In its report, compare `Rows processed` with
`Rows returned`. A read case that processes more than 100 times the rows it returns is a
bottleneck candidate. A `Seq Scan` on a table of 1,000,000 rows or more is one too. Judge latency
only at the threshold point (1,000,000 rows, concurrency 10, `in-process`); other rows are `info`.

## Index design (D02)

| Query shape | Index |
|---|---|
| `WHERE fk_id = $1` | `CREATE INDEX ... ON t (fk_id)` — required for every FK |
| `WHERE a = $1 AND b = $2 ORDER BY created_at DESC` | `(a, b, created_at)` — equality first, then sort |
| Soft-delete list `WHERE deleted_at IS NULL` + sort | NEW table: partial `(updated_at) WHERE deleted_at IS NULL`, named `<table>_active_updated_at_idx` (D11). Existing tables use `(deleted_at, updated_at)` (backlog) |
| Retention job on a soft-delete table | `(deleted_at)` for the archive step; `(archived_at)` on `<table>_archive`; an index on each inbound FK column for the `NOT EXISTS` checks (D02, D11) |
| `WHERE status = 'PENDING'` on a mostly-finished table | Partial `(created_at) WHERE status = 'PENDING'` |
| `ILIKE '%x%'` or `strpos(lower(col), ...)` | `USING gin (col gin_trgm_ops)`, named `<table>_<col>_trgm_idx` (needs `pg_trgm`). A `strpos` filter does not use it: use `ILIKE` when the table is large |
| Prefix search | B-tree with `text_pattern_ops` |
| "One active X per Y" | Partial unique `(y_id) WHERE <active condition>` |

Every index slows writes and uses disk. Add one for a real query, not "just in case". Remove an
index that `pg_stat_user_indexes.idx_scan` shows as unused, in its own migration.

## Write-heavy tables

Unindexed columns, `fillfactor`, autovacuum, and the one-query hot path: `schema-design.md` §4.

## Common fixes

- N+1 → one query with `= ANY(@ids::text[])` or a join (D09).
- `COUNT(*)` on a large table for every page → keep it (the UI shows totals) but index the
  `WHERE`; for reports, check the count against the cap before reading rows (S18).
- Select only the DTO columns on hot lists; avoid wide joins.
- A function on an indexed column (`lower(email)`) → an expression index, or store the normalized value.
- Large report aggregations → SQL with the right indexes; move very slow reports to a job.
- Parallel reads: two goroutines for a list and its count are fine; hundreds of parallel queries
  drain the pool (C05).

## Connection pools

`pgxpool` opens one pool per process (`db.NewPool`, `apps/api/internal/platform/db/db.go`). `DATABASE_MAX_CONNS` sets the size
(`apps/api/internal/platform/config/config.go`; the default 0 keeps the pgx default). The API, the worker, and each test
package open their own pools. The total must stay below the server's `max_connections`. Long
transactions hold a connection: keep them short (D03), and never wait for a second connection
while holding one inside a transaction.
