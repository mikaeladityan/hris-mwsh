---
name: backend-database
description: All database work in the backend — create or change Prisma models, relations, enums, indexes (composite, partial, GIN trigram), and constraints in apps/api/prisma/schema.prisma; write Prisma 7 migrations (migrate dev, --create-only for CHECK constraints and backfills, migrate deploy); choose a delete strategy (never, hard, soft delete with trash, suspend); write ORM and raw SQL queries ($queryRaw, Prisma.sql, Prisma.join, unnest, ON CONFLICT); transactions, row locks, and advisory locks; fix Prisma client, migration drift, and test-database errors; tune slow queries. Use whenever a task touches the schema, migrations, a service query, SQL, Postgres, or Prisma — "add a column", "bikin tabel", "tambah index", "query lambat", "soft delete", "migration error", "prisma generate", "P2002".
---

# Database — Prisma Models, Migrations, Queries, Transactions

Stack: PostgreSQL + Prisma 7 with `@prisma/adapter-pg` on a `pg` Pool. The schema is
`apps/api/prisma/schema.prisma`; migrations live in `apps/api/prisma/migrations/`; the CLI
config is `apps/api/prisma.config.ts`. All are committed. Only `*.service.ts` files (and
`src/lib/` primitives, workers, bulk upserts) import `config/prisma` (arch D1).

Rules: D01–D14 (`../backend-dev-flow/references/rules/data.md`). Read only the reference you need:

| Reference | Read when |
|---|---|
| `references/queries.md` | Writing ORM queries, raw SQL, enums, dynamic filters, bulk upserts, locks |
| `references/soft-delete.md` | A table uses soft delete (trash, restore, clean trash) or suspend |
| `references/offline-troubleshooting.md` | Prisma client, migration, drift, or test-database errors; CI fails on Prisma |
| `references/performance.md` | Slow query, index design, `EXPLAIN` |
| `references/schema-design.md` | A new model or a big schema change: normalization check, column rules, hot path, privileges, a reference schema |

## Local setup

```bash
pg_isready                                         # host Postgres; no Docker (AGENTS.md → Local setup)
cd apps/api
bunx prisma migrate deploy && bunx prisma generate # development database from apps/api/.env
SEED_TARGET_DB=<dev database name> bun run seed    # seed data, RBAC positions; name must match DATABASE_URL
bun run test:setup                                 # migrate flamboyan_test
```

Run Prisma commands from `apps/api`. `prisma.config.ts` loads `DATABASE_URL` from
`apps/api/.env` through `dotenv/config`. It never reads `.env.test`: for the test database, pass
`DATABASE_URL` explicitly and check that its name contains `_test` before any write
(`docs/conventions/testing-policy.md`).

## Migration workflow (D01)

```bash
cd apps/api
# 1. edit prisma/schema.prisma
bunx prisma migrate dev --create-only --name add_supplier_country_index   # write only, never apply first
# 2. read prisma/migrations/<timestamp>_add_supplier_country_index/migration.sql:
#    delete every unintended DROP (see the MUST below); add SQL the schema cannot express
#    (CHECK, backfill, special index) in the same file
# 3. apply it
bunx prisma migrate dev
bunx prisma migrate status                                           # nothing pending, no drift
```

Before a migration reuses a data statement of an older migration, read that table in the current `schema.prisma` (L096).
A later migration can move a column to another table, and the old statement then fails halfway.

Never ask a worker to run prisma format; it realigns unrelated models. Run prisma validate only (L182).

**MUST: read every generated `migration.sql` before you apply or commit it (L014).** Delete every
`DROP INDEX`, `DROP CONSTRAINT`, or other drop that your change did not intend. Prefer
`--create-only`, so you can read the file before it runs. The two raw indexes that once caused
such drops are now declared in `schema.prisma`: `units_name_trgm_idx` on `Unit` and
`supplier_materials_one_preferred_per_rm` on `SupplierMaterial`. Declare a new raw or partial index
in `schema.prisma` when Prisma can express it. `partialIndexes` is on, so copy a neighbor partial index (L476).
Use raw SQL only when Prisma cannot express it (CHECK, expression index).

Then from the repo root: `bun .agents/skills/backend-verify/scripts/backend-verify.ts --only prisma,migrate`
(validate, generate, and `migrate status` against the development and test databases).

Every new model:

1. Write the **delete strategy** (never / hard / soft / status) in the module's
   `docs/modules/<module>/data.md`. A NEW soft-delete model follows D11 (how-to:
   `references/soft-delete.md` §6).
2. Id: `String @id @default(uuid())` (newer tables) or `Int @id @default(autoincrement())`
   (follow the neighbors); a public `slug String @unique` when users or URLs address the record.
3. `created_at DateTime @default(now())`, `updated_at DateTime @updatedAt`; `updated_by String?`
   for master data (the actor's email, S10).
4. Money, rates, and fractional quantities `Decimal @db.Decimal(p, s)` (FG piece counts are `Int`); status as a Prisma `enum` with the
   same values in `packages/shared/src/enums.ts` (D07, G12, D06).
5. Relations with `onDelete: Restrict` for history and posted records; an `@@index` on every FK column (D02).
   Give a per-item configuration row `onDelete: Cascade` to its item (L514).
6. Indexes for the list query and every filter and sort column; a GIN trigram index for `contains`
   search; a partial index for "active rows" or "one open X per Y" (D02, D13).
7. `@@map("snake_case_plural")`, `snake_case` fields.
8. Normalization check done and written in the module `data.md` (`references/schema-design.md` §1).

Never edit a migration that ran anywhere outside your machine. Add a new one.

### Changing a model that already has data

- Add a required column in steps: add it as optional → backfill in a `--create-only` migration →
  make it required in the next migration.
- Rename: add the new column → write both → switch reads → drop the old column, across releases.
- A new enum value: add it in its own migration and update `@hris/shared/enums` in the same change
  (parity). Removing a value needs a data migration first.
- Before a migration adds a row kind, list the table's `CHECK` constraints and relax each one that refuses it. Before a new `CHECK` on an existing table, prove that it accepts every value the old `CHECK` allowed. `schema.prisma` does not show `CHECK` constraints; read `pg_constraint` (L211, L548).
- Large tables: build an index with `CREATE INDEX CONCURRENTLY` in its own `--create-only`
  migration; Prisma runs each migration in a transaction, so check the migration notes before you
  rely on `CONCURRENTLY`.
- Data migrations with a contract get a test in `src/test/migration/` (`bun run test:migration`,
  disposable `_test` database, CI job `backend-migration`).
- Run that test on the real migrated tables (one transaction, rolled back), never on a table the
  test creates itself: a fake table hides a wrong column (L021).
  To prove that a migration keeps old rows, run its SQL on a scratch schema of `LIKE` copies that hold them (L483).
- When a soft delete cascades to a child, grep every writer that clears the parent `deleted_at`, not only restore (L112).

## Transactions and locks (D03, D12–D14)

```ts
const result = await prisma.$transaction(async (tx) => {
    const [locked] = await tx.$queryRaw<Array<{ id: string; version: number }>>`
        SELECT id, version FROM stock_condition_documents WHERE slug = ${slug} FOR UPDATE`;
    if (!locked) throw documentNotFound();
    if (locked.version !== input.expected_version) throw staleVersion();
    const created = await tx.stockDocumentAttachment.create({ data: { /* ... */ } });
    await tx.stockConditionDocument.update({ where: { id: locked.id }, data: { version: { increment: 1 } } });
    return created;
}, { maxWait: 10_000, timeout: 30_000 });
```

- Every call in the callback uses `tx`. A throw rolls back everything.
- Lock rows you decide on (`FOR UPDATE`), or take a transaction-scoped advisory lock first
  (`takeLock(tx, RBAC_GRANT)`). Follow the documented lock order (`references/queries.md` → Row locks).
- Before you add a lock, grep every writer of the table, workers included, and fit all into one order (L061).
  Before a design adds a writer of a shared table, list each writer's locks, foreign key locks included (L346).
- Inside a guard trigger, take an advisory lock on the checked key before the trigger reads other rows (L321).
  When it reads another row's status, lock that row first. Also guard the status transition itself (L457).
  Enforce the trigger's isolation level. Never wait while a row lock is held: use `NOWAIT` (L460).
  Allow a missing parent only for a delete; an insert or update needs a visible parent (L468).
- Counters and stock: `{ increment }`/`{ decrement }` with a `where` guard and a `count` check, or
  `postStockEntries` for stock (D08).
- No S3, Google, HTTP, or BullMQ calls inside the callback.
- Bulk work: chunks of 500 rows, one transaction per chunk, explicit `{ maxWait, timeout }`.
- Run a read of several statements over rows that writers change in one REPEATABLE READ read-only transaction (L389).
  Pass `isolationLevel: Prisma.TransactionIsolationLevel.RepeatableRead`; run `SET TRANSACTION READ ONLY` first (`ITEM_STOCK_READ_TX`, `beginItemStockRead`).

## Done checklist

- [ ] Add each new RESTRICT child table to `src/test/setup.ts` cleanup before its parent (L144).

- [ ] Migration created with `prisma migrate dev`; one logical change; no edit of an applied migration (D01).
- [ ] Every generated `migration.sql` read; no unintended `DROP INDEX` or `DROP CONSTRAINT` (for example `supplier_materials_one_preferred_per_rm`, `units_name_trgm_idx`) (D01).
- [ ] `prisma validate` and `prisma generate` ran; `migrate status` shows nothing pending on the development and test databases (D06).
- [ ] Delete strategy written in `data.md`; soft delete has `deleted_at` indexes, restore, and clean trash (D11).
- [ ] NEW soft-delete table meets D11 rules 5–7 (partial index, `<table>_archive`, retention job).
- [ ] Normalization check done: BCNF or 3NF, each denormalization has a reason (`references/schema-design.md`).
- [ ] Every FK and filter or sort column indexed; GIN trigram for `contains` search (D02).
- [ ] Invariants backed by `@unique`, partial unique, or a named `CHECK` (D13).
- [ ] Raw SQL only as tagged templates; sort columns from an enum (D04, D05).
- [ ] No query inside a loop (D09).
- [ ] New Prisma enum values equal `@hris/shared/enums` (`bun scripts/check-parity.ts --strict`).
- [ ] `prisma migrate reset` or a destructive command ran only after the user agreed, and only on a development or `_test` database.
- [ ] `prisma`, `@prisma/client`, and `@prisma/adapter-pg` pinned to one exact version; an upgrade changes them alone (L066).
