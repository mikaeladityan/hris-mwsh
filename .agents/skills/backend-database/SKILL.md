---
name: backend-database
description: 'PostgreSQL work in apps/api (pgx v5, sqlc, goose): tables, enums, indexes, constraints, migrations, the delete strategy, queries.sql queries, transactions, locks, and slow queries. Use when a task touches the schema, a migration, or a query; "tambah kolom", "query lambat", "unique violation".'
---

# Database — goose Migrations, sqlc Queries, Transactions

Stack: PostgreSQL through `pgx` v5 (`pgxpool`, `apps/api/internal/platform/db/db.go`). Schema changes are
goose SQL files in `apps/api/migrations/`, embedded by `apps/api/migrations/embed.go`.
Queries are SQL in `apps/api/internal/modules/<module>/queries.sql`; `sqlc` generates the Go code
into `apps/api/internal/modules/<module>/store/`. The sqlc config is `apps/api/sqlc.yaml`. Only
service files call the store (arch `store-is-lowest-layer`, A04).

Rules: D01–D14 (`../backend-dev-flow/references/rules/data.md`). Read only the reference you need:

| Reference | Read when |
|---|---|
| `references/queries.md` | Writing sqlc queries, enums, dynamic filters, bulk writes, locks, error mapping |
| `references/soft-delete.md` | A table uses soft delete (trash, restore, clean trash) or suspend |
| `references/offline-troubleshooting.md` | Migration, sqlc, drift, or test-database errors; CI fails on the database |
| `references/performance.md` | Slow query, index design, `EXPLAIN` |
| `references/schema-design.md` | A new table or a big schema change: normalization check, column rules, hot path, privileges |

## Local setup

```bash
pg_isready                                  # host Postgres; no Docker (AGENTS.md → Local setup)
bun run --cwd apps/api migrate              # goose files, then River tables, on DATABASE_URL
SEED_TARGET_DB=<dev database name> bun run --cwd apps/api seed
bun run --cwd apps/api test:setup           # migrate the test database from apps/api/.env.test
```

`cmd/migrate` reads the process environment (`apps/api/internal/platform/config/config.go`). It does not read
`.env` files by itself. For the test database, `test:setup` sources `apps/api/.env.test`. Check that
the database name contains `_test` before any write (`docs/conventions/testing-policy.md`).

The goose CLI (`go tool goose`) passes the URL to pgx unchanged. Strip the query string from `DATABASE_URL` first (L580).

## Migration workflow (D01)

1. Create `apps/api/migrations/<NNNNN>_<name>.sql`. Use the next number after the last file.
2. Write `-- +goose Up` and `-- +goose Down`. Wrap a function or trigger body in
   `-- +goose StatementBegin` and `-- +goose StatementEnd`.
3. Write the queries that use the change in `queries.sql`.
4. Run `bun run --cwd apps/api migrate` on the development database.
5. Run `go tool sqlc generate` in `apps/api`. Commit the generated `store/` files with the migration.
6. Run `bun run --cwd apps/api sqlc:diff`. It must print no diff.

sqlc reads the migrations as its schema. A migration that sqlc cannot parse fails `sqlc diff`.

**MUST: read the whole migration before you apply or commit it (L014).** A `DROP INDEX` or
`DROP CONSTRAINT` that your change does not intend is a defect. Keep the raw and partial indexes
(`logging_activities_description_trgm_idx`, `user_signatures_one_active_per_user`) and the trigger
`accounts_sessions_revoked_at_monotonic` unless the change targets them.

Before a migration reuses a data statement of an older migration, read that table in the current schema (L096).
A later migration can move a column to another table, and the old statement then fails halfway.

Every new table:

1. Write the **delete strategy** (never / hard / soft / status) in the module's
   `docs/modules/<module>/data.md`. A NEW soft-delete table follows D11 (`references/soft-delete.md` §6).
2. Id: `TEXT` primary key that the service generates, as the neighbor tables do. A public `slug` with a
   unique index when users or URLs address the record.
3. `created_at` with a default; `updated_at` that every update sets (no database default, as in the base migration);
   `updated_by` for master data (the actor's email, S10).
4. Money, rates, and fractional quantities as `NUMERIC(p, s)` (whole counts are `INTEGER`). Status as a Postgres
   `ENUM` with the same values in the OpenAPI spec (D07, G12, D06).
5. Foreign keys with `ON DELETE RESTRICT` for history and posted records; an index on every FK column (D02).
   A per-item configuration row gets `ON DELETE CASCADE` to its item (L514).
6. Indexes for the list query and every filter and sort column; a GIN trigram index for substring
   search; a partial index for "active rows" or "one open X per Y" (D02, D13).
7. `snake_case_plural` table names, `snake_case` columns.
8. Normalization check done and written in the module `data.md` (`references/schema-design.md` §1).

Never edit a migration that ran outside your machine. Add a new one.

### Changing a table that already has data

- Add a required column in steps: add it as nullable → backfill → make it `NOT NULL` in the next migration.
- Rename: add the new column → write both → switch reads → drop the old column, across releases.
- A new enum value: `ALTER TYPE ... ADD VALUE` in its own migration, and update the spec enum in the same change (parity).
  Removing a value needs a data migration first.
- Before a migration adds a row kind, list the table's `CHECK` constraints and relax each one that refuses it. Before a new `CHECK`
  on an existing table, prove that it accepts every value the old `CHECK` allowed. Read `pg_constraint` (L211, L548).
- Build an index on a large table with `CREATE INDEX CONCURRENTLY`. Goose runs a file in a transaction by default:
  put `-- +goose NO TRANSACTION` at the top of that file.
- Run a migration test on the real migrated tables (one transaction, rolled back), never on a table the test creates itself (L021).
  To prove that a migration keeps old rows, run its SQL on a scratch schema of `LIKE` copies that hold them (L483).
- When a soft delete cascades to a child, grep every writer that clears the parent `deleted_at`, not only restore (L112).

## Transactions and locks (D03, D12–D14)

Pattern for the target `EmploymentContract` document (not existing code):

```go
err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
    q := store.New(tx)
    locked, err := q.LockContractBySlug(ctx, slug) // SELECT id, version ... FOR UPDATE
    if errors.Is(err, pgx.ErrNoRows) { return contractNotFound() }
    if err != nil { return err }
    if locked.Version != input.ExpectedVersion { return staleVersion() }
    if _, err := q.InsertContractAttachment(ctx, params); err != nil { return err }
    return q.BumpContractVersion(ctx, locked.ID)
})
```

- `db.InTx` (`apps/api/internal/platform/db/db.go`) commits on `nil`, rolls back on an error or a panic. Every call in the callback uses `store.New(tx)`.
- Lock rows you decide on (`FOR UPDATE`), or take a transaction-scoped advisory lock first (`pg_advisory_xact_lock`).
  Example: `takeLock` in `apps/api/internal/modules/rbac/service.go`. Follow the documented lock order (`references/queries.md` → Row locks).
- Before you add a lock, grep every writer of the table, workers included, and fit all into one order (L061).
  Before a design adds a writer of a shared table, list each writer's locks, foreign key locks included (L346).
- Inside a guard trigger, take an advisory lock on the checked key before the trigger reads other rows (L321).
  When it reads another row's status, lock that row first. Also guard the status transition itself (L457).
  Enforce the trigger's isolation level. Never wait while a row lock is held: use `NOWAIT` (L460).
  Allow a missing parent only for a delete; an insert or update needs a visible parent (L468).
- Counters and balances: `SET x = x + $1 ... WHERE <guard>` and a row-count check, or one shared posting function per ledger (D08).
- No S3, Google, or HTTP calls inside the callback.
- Bulk work: chunks of 500 rows, one transaction per chunk.
- Run a read of several statements over rows that writers change in one `REPEATABLE READ` read-only transaction (L389).
  Use `pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})`. Share the options in one named constant per read.

## Errors (E02, E03)

Map a Postgres error by SQLSTATE, never by message. Read `references/queries.md` → Error mapping. Modules
define `pgCode(err)`, `pgUniqueViolation` (`23505`), and `pgForeignKeyViolation` (`23503`) and test `errors.Is(err, pgx.ErrNoRows)`
for a missing row. Copy `apps/api/internal/modules/rbac/service.go`.

## Done checklist

- [ ] Add each new RESTRICT child table to the test cleanup before its parent: `ResetAccessData` in `apps/api/internal/platform/db/dbtest/seed.go` (L144).
- [ ] Migration has Up and Down; one logical change; no edit of an applied migration (D01).
- [ ] The whole migration read; no unintended `DROP INDEX` or `DROP CONSTRAINT` (D01).
- [ ] `bun run --cwd apps/api migrate` ran on the development and test databases; `sqlc:diff` prints no diff (D06).
- [ ] Delete strategy written in `data.md`; soft delete has `deleted_at` indexes, restore, and clean trash (D11).
- [ ] NEW soft-delete table meets D11 rules 5–7 (partial index, `<table>_archive`, retention job).
- [ ] Normalization check done: BCNF or 3NF, each denormalization has a reason (`references/schema-design.md`).
- [ ] Every FK and filter or sort column indexed; GIN trigram for substring search (D02).
- [ ] Invariants backed by a unique index, a partial unique index, or a named `CHECK` (D13).
- [ ] SQL only in `queries.sql` with sqlc parameters; sort columns from an enum (D04, D05).
- [ ] No query inside a loop (D09).
- [ ] New enum values equal the spec enum (`bun scripts/check-parity.ts --strict`).
- [ ] A destructive command ran only after the user agreed, and only on a development or `_test` database.
- [ ] `pgx`, `sqlc`, and `goose` are pinned in `apps/api/go.mod`; an upgrade changes them alone (L066).
