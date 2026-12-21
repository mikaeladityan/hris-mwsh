# Schema Design

Read this before you add a new model or make a big schema change. It extends D02, D07, D11,
and D13. The result of the check goes into `docs/modules/<module>/data.md`.

## 1. Normalization check

Target: BCNF, or 3NF when BCNF costs a table that nothing reads. Fill one row per model:

| Model (table) | Determinants (keys) | Check | Form |
|---|---|---|---|

Ask these questions:

1. A column holds a list, an array, or `Json` of values you filter on → move them to a child
   model, one row per value (1NF). `Role.permissions` and `IntegrationClient.scopes` are
   existing `String[]` columns; do not copy that pattern into a new model.
2. A column depends on part of a composite key → move it to its own model (2NF).
3. A column depends on a non-key column → move it (3NF). Example: a division name does not
   belong in the `Account` model; read it through the relation.
4. A value can be computed from other columns → do not store it. A public `slug` is not a
   derived value: it is set once at create and never changes (D07).

Allowed denormalization. Write the reason in a comment above the field in `schema.prisma` and
in `data.md`:
- A snapshot that must not change later: the price on a posted document, or a due date made
  from a policy that can change.
- A counter or a stock quantity that SQL updates atomically (D08).
- A reporting summary table that a job fills.

Other rules:
- Split a 1:1 model only when the two parts have a different lifecycle, a different permission,
  or a different read path. A 1:1 split is not a normal-form rule and it adds a join.
- A list owned by code (permission keys, integration scopes) has its values in code. Store each
  value as a `String` that the shared schema validates. A new model keeps them as child rows
  (rule 1). A mirror catalog table goes stale. Add a catalog model only when the database must
  enforce the foreign key. A fixed set of states is a Prisma `enum` (D07).
- `Json` only for data with no fixed shape that you never filter by field (D07).

## 2. Column and constraint conventions

D07 owns the type table. These rules add to it:

| Need | Use |
|---|---|
| Client IP (new column) | `String @db.Inet`; existing columns stay `VarChar` |
| Normalized text (email, code) | store the normalized value (`normalizeSlug`, `toLowerCase()` in the shared schema) and add a named `CHECK (email = lower(email))` |
| Client text | `@db.VarChar(n)` that matches the shared schema `max()`; a `CHECK` for a minimum length when the rule needs one |
| Format | a named `CHECK` for a key format or a hash prefix |
| Counter or quantity that must not go below zero | a named `CHECK (x >= 0)` (D13) |
| Decimal with fewer allowed decimals than the column scale | add `x = round(x, n)` to the named `CHECK` (D13, L116) |
| Time order | a named `CHECK (ends_at > starts_at)` and similar |
| Foreign key | `onDelete: Restrict` by default; `Cascade` only for rows that live and die with the parent (document items) |

- A `CHECK` and an expression index (`UNIQUE (lower(name))`) go into a `--create-only` migration
  (D01, D13). Prisma does not model them, so the migration SQL is their only source. Read every
  later `migration.sql` for a `DROP` of them (the D01 drift rule).
- Give a deferred constraint trigger a `WHEN` clause, so rows that cannot break the invariant queue no event. A pending event refuses a later `ALTER TABLE` in the same transaction (L236).
- Repeat a request size bound in the database guard when a later read or copy depends on it (L466).
- Every FK has an `@@index`. A unique index that starts with the FK column already covers it (D02).
- When a column of a composite foreign key becomes nullable, move the key off that column. Postgres checks it with MATCH SIMPLE: one null skips the whole key (L213).
- Name every constraint and index (D13). A Prisma-declared index or unique uses `map:`. A `CHECK`
  gets its name in the migration SQL (`ADD CONSTRAINT <name>`).
- With `@default(dbgenerated())`, fix fixtures typed as the model and test tables copied with `LIKE` (L122).
- Refuse blank text with `col ~ '[^[:space:]]'`; `btrim()` trims only spaces (L131).

## 3. Writes and time

- Compare an expiry or a lock time with the database clock, not with `new Date()` of an API
  instance. Skew between the API and the worker can extend a lock.
- Put the time test in the `where` of one tagged `$executeRaw` statement (D04, D12). Example:
  `UPDATE ... SET locked_until = NOW() AT TIME ZONE 'UTC' + interval '5 minutes' WHERE id = ${id} AND locked_until < NOW() AT TIME ZONE 'UTC'` (R010).
- Throttle a write with one conditional statement:
  `UPDATE ... SET last_used_at = NOW() AT TIME ZONE 'UTC' WHERE id = ${id} AND (last_used_at IS NULL OR last_used_at < NOW() AT TIME ZONE 'UTC' - interval '1 minute')`.
- A check that depends on a row lock names its lock order in the module docs (D14,
  `queries.md` → Row locks).
- Give each write action of a multi-step document its own idempotency record, not one slot per row. Store the key on the action's event row (S11, L239).
- Reference data that `prisma/seed.ts` writes uses `upsert` or `createMany({ skipDuplicates: true })`.
  A second run must change nothing. Define the result of every seed for each start state: empty,
  partial, complete, a parallel seed, and a parallel user write (L463).
- A migration inserts only the rows that the schema change needs (for example the default
  category that a new FK points to). Use `ON CONFLICT DO NOTHING` there. A backfill of existing
  rows in a `--create-only` migration is allowed (D01).

## 4. Hot path and storage

- A lookup that runs on every request (for example the account check of `requireActive`) is one
  query with joins on primary keys or unique keys. A test proves the query count when you change it.
- An index on a column that changes often (`last_used_at`, a counter, a lock time) has a write
  cost. An update that changes only unindexed columns can be HOT (heap-only) and creates less bloat.
- Index such a column only when a list query filters or sorts by it (D02). Write the reason in
  `data.md`. A column that no query filters or sorts by gets no index.
- For a table with steady updates, set `fillfactor` (80 to 90) so HOT updates find room.
- On a table with steady churn, set a low `autovacuum_vacuum_scale_factor` (for example 0.05).
- Write both as `ALTER TABLE ... SET (...)` in a `--create-only` migration. Prisma does not model them.
- Do not add partitioning or a cache without a measurement (`performance.md`). A small table
  gains nothing from either.

## 5. Privileges

Today the API, the worker, and `prisma migrate` connect with one database role, and no
migration has a `GRANT` or `REVOKE`. A table owner bypasses table privileges, so a `REVOKE`
for that role has no effect.

- Do not add a `REVOKE` migration while the role is shared.
- For a table that holds identity or audit data, write the operations that the runtime needs in
  the module `data.md`. Example: "insert and select only; no update, no delete".
- A role split (an owner role for migrations, a runtime role that owns nothing) is an open
  decision for the user. Do not start it inside a feature.

## 6. Migration split

One logical change per migration (D01). Order the models by foreign key. A new Prisma `enum`
goes into the migration of its first model, with the same values in `@hris/shared/enums` (D06).
Prisma has no down migration: test the change on a disposable or `_test` database before it
runs anywhere else (`../SKILL.md` → Migration workflow).

## 7. A reference schema from another repo

A schema from another project is evidence, not a spec. Do not copy it (L001).

1. For each table and column, ask: does this feature read or write it?
2. Keep an element only when the answer is yes. Normalize what you keep (section 1).
3. Write the decision and the reason for each dropped or changed element. Use the
   `Reference check` table of the module `data.md`. Name the source file and lines.
4. Do not add a term that `docs/product-context.md` does not have. Ask the user first.
