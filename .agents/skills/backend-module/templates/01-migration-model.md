# Step 1 — Migration (goose)

Example: an `employees` master with slug identity and soft delete. It is a pattern, not existing code.
The base schema is `apps/api/migrations/00001_hris_init.sql`; copy its column style.

File: `apps/api/migrations/<NNNNN>_create_employees.sql` (the next number after the last file).

```sql
-- +goose Up
CREATE TABLE employees (
    id          TEXT         NOT NULL,
    slug        VARCHAR(100) NOT NULL,
    name        VARCHAR(100) NOT NULL,
    email       VARCHAR(255),
    status      "STATUS"     NOT NULL DEFAULT 'ACTIVE',
    created_at  TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP(3) NOT NULL,
    deleted_at  TIMESTAMP(3),
    updated_by  VARCHAR(255),

    CONSTRAINT employees_pkey PRIMARY KEY (id),
    CONSTRAINT employees_email_lowercase CHECK (email IS NULL OR email = lower(email))
);

CREATE UNIQUE INDEX employees_slug_key ON employees (slug);
CREATE INDEX employees_deleted_at_idx ON employees (deleted_at);
CREATE INDEX employees_active_updated_at_idx ON employees (updated_at) WHERE deleted_at IS NULL;
CREATE INDEX employees_name_trgm_idx ON employees USING gin (name gin_trgm_ops);

-- +goose Down
DROP TABLE employees;
```

## Checklist

- [ ] The delete strategy is written in `docs/modules/<module>/data.md` (D11). This example is soft delete.
- [ ] `id TEXT` primary key that the service generates; a public `slug` with a unique index (`backend-database` → every new table).
- [ ] `created_at` with a default; `updated_at` with no default (every update sets it); `updated_by` holds the actor email (S10).
- [ ] Status is a Postgres `ENUM` with the same values in the spec (D06, G12). Create it in the same migration with `CREATE TYPE`.
- [ ] Money and fractional quantities are `NUMERIC(p, s)` (D07). Calendar dates are `DATE`.
- [ ] An index on every FK, list, filter, and sort column (D02). The trigram index needs `pg_trgm` (the base migration creates it).
- [ ] A NEW soft-delete table also has the partial index, a `<table>_archive` table, and a retention job (D11, `../../backend-database/references/soft-delete.md` §6).
- [ ] Named `CHECK` and unique indexes back the invariants (D13).
- [ ] A `Down` section that undoes `Up`.
- [ ] Read the whole file before you apply it (D01, L014). Then run `bun run --cwd apps/api migrate`.
- [ ] Add the table to the test cleanup in `apps/api/internal/platform/db/dbtest/seed.go` when it has RESTRICT children (L144).
