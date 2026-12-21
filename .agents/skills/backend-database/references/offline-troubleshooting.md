# Migrations, sqlc, and Test Database — Troubleshooting

The `store/` packages are generated code (`go tool sqlc generate`). A stale `store/` is the most
common cause of confusing errors after a schema or query change.

```bash
cd apps/api
go tool sqlc generate           # regenerate store/ after a migration or a queries.sql edit
bun run sqlc:diff               # committed store/ matches the SQL
go run ./cmd/migrate status     # applied and pending goose migrations on the DATABASE_URL database
go build ./...                  # the Go code still compiles against the new store/
```

From the repo root, `bun run --cwd apps/api gate` runs `sqlc:diff` with the other checks.

| Error | Cause | Fix |
|---|---|---|
| `undefined: store.X` or a field missing after a change | `store/` not regenerated | `go tool sqlc generate`, rebuild |
| `sqlc diff` prints a diff | A migration or `queries.sql` changed with no regenerated files | Run `go tool sqlc generate`, commit `store/` |
| sqlc: `relation "x" does not exist` | The query names a table that no migration creates | Fix the name, or add the migration |
| sqlc: `column "x" does not exist` | A later migration renamed or moved it | Read the migrations in order; fix the query |
| `relation "x" does not exist` at run time | Database not migrated | `bun run --cwd apps/api migrate` (development) or `bun run --cwd apps/api test:setup` (test database) |
| `goose: no migration files found` or a version gap | A migration file has a wrong number or name | Rename it to the next number; never reuse a number |
| A migration passes `Up` and fails `Down` | The `Down` section does not undo the `Up` | Fix `Down`; test both on a `_test` database (D01) |
| Unique violation (`23505`) on a create that "cannot" collide | A unique index on a derived value (`slug` from `name`) | Map it to a business message (E03); decide whether the field should be unique |
| `23503` on a delete | A `RESTRICT` foreign key found a child row | Map it to 409 (E03) |
| `pool exhausted` or `context deadline exceeded` on acquire | Long transactions, or parallel work over many connections | Shorter transactions, chunking (C05), a bigger `DATABASE_MAX_CONNS` with a reason |
| `dbtest: DATABASE_URL name must contain _test` | `go test` resolved a non-test `DATABASE_URL` | Create or fix `apps/api/.env.test`; never point tests at the development database |
| `dbtest` cannot clone the template | The template database is not migrated, or another session holds it | Run `bun run --cwd apps/api test:setup`; wait for the other runner |
| `ECONNREFUSED 127.0.0.1:5432` or `:6380` in a sandbox | The sandbox blocks localhost | Rerun the same command with network access; record both results (`backend-testing` → Sandbox) |

## Reset the local development database

Destructive. Ask the user first, and check `DATABASE_URL` points to your own database:

```bash
cd apps/api && go run ./cmd/migrate down   # reverts one goose migration; repeat as needed
```

Or drop and recreate the database, then run `bun run --cwd apps/api migrate` and
`SEED_TARGET_DB=<dev database name> bun run --cwd apps/api seed`.

## Reset the test database

The test packages reset their own data (`dbtest.ResetAccessData`) and each clones its own database from
the template. To rebuild the template of `hris_test`, after the user agrees: drop it, create it,
and run `bun run --cwd apps/api test:setup`.

Only one runner may use a test database and Redis index range at a time
(`docs/ai-development-flow.md` §6.4). Record the owner before you start.
