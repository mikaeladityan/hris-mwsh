# Prisma Client, Migrations, and Test Database — Troubleshooting

The Prisma client is generated code (`bunx prisma generate`). Type checking, the API, and the
tests all use the generated client, so a stale client is the most common cause of confusing
errors after a schema change.

```bash
cd apps/api
bunx prisma validate            # schema syntax and relations
bunx prisma generate            # regenerate the client after every schema change
bunx prisma migrate status      # pending migrations or drift on the database in DATABASE_URL
```

From the repo root, `bun .agents/skills/backend-verify/scripts/backend-verify.ts --only prisma,migrate`
runs these and checks both the development and the test database.

| Error | Cause | Fix |
|---|---|---|
| `Property 'x' does not exist on type …` after a schema change | Client not regenerated | `bunx prisma generate`, rerun typecheck |
| `The table … does not exist` / `column … does not exist` at run time | Database not migrated | `bunx prisma migrate dev` (development) or `bun run test:setup` (test database) |
| `Drift detected` on `migrate dev` | The database differs from the migration history (manual SQL, edited migration, branch switch) | Find the cause first. On your own development database, after the user agrees: `bunx prisma migrate reset`. Never on a shared database |
| `The migration … was modified after it was applied` | An applied migration file changed | Restore the file from Git; put the change in a new migration (D01) |
| `Environment variable not found: DATABASE_URL` in CI or a script | `prisma.config.ts` reads `.env` only | Export `DATABASE_URL`, or pass it inline as `test:setup` does |
| P2002 on a create that "cannot" collide | A unique on a derived value (`slug` from `name`) | Map it to a business message (E03); decide whether the field should be unique |
| P2028 "Unable to start a transaction" | Pool exhausted: long transactions, or `Promise.all` over many transactions | Shorter transactions, chunking (C05), map with `isPrismaTransactionStartTimeout` |
| P2028 with `meta.operation` / "Transaction already closed" | The callback ran longer than `timeout` | Move IO out of the transaction, chunk the work, or raise `timeout` with a reason |
| `Destructive tests require a database named with _test` | `bun test` resolved a non-test `DATABASE_URL` | Create or fix `apps/api/.env.test`; never point tests at the development database |
| `Destructive tests require an isolated Redis database` | `.env.test` has no `REDIS_DB`, or the same index as `.env` | Set another `REDIS_DB` in `.env.test` |
| `ECONNREFUSED 127.0.0.1:5432` or `:6379` in a sandbox | The sandbox blocks localhost | Rerun the same command with network access; record both results (`backend-testing` → Sandbox) |
| Migration tests fail on the shared test database | The `migration/` tests of `src/test/` need a disposable database | Run `bun run test:migration` on a disposable `_test` database (CI job `backend-migration`) |

## Reset the local development database

Destructive. Ask the user first, and check `DATABASE_URL` points to your own database:

```bash
cd apps/api && bunx prisma migrate reset && SEED_TARGET_DB=<dev database name> bun run seed
```

## Reset the test database

The test suite resets its data itself (`resetDatabase()` in `src/test/setup.ts`). To rebuild the
schema of `hris_test` from the migrations, after the user agrees:

```bash
cd apps/api && DATABASE_URL="<the _test URL from .env.test>" bunx prisma migrate reset --force
```

Only one runner may use a test database and Redis index pair at a time
(`docs/ai-development-flow.md` §6.4). Record the owner before you start.
