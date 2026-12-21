# Bootstrap — `server.ts`, `worker.ts`, `config/`, Scripts

Global middleware and mounts are in `app-and-state.md`.

`apps/api` runs as **two processes from one code base**: the HTTP server (`src/server.ts`) and
the BullMQ worker (`src/worker.ts`). Both import the same services and `src/config/` singletons.
Route tests import `src/app.ts` directly and never start a server.

```
apps/api/
├─ prisma/
│  ├─ schema.prisma            # generator (partialIndexes preview), datasource, enums, models
│  ├─ migrations/              # <timestamp>_<name>/migration.sql, migration_lock.toml
│  ├─ seed.ts, seed-rbac.ts, seed-data/
├─ prisma.config.ts            # schema + migrations path, seed command, DATABASE_URL via dotenv/config
├─ bunfig.toml                 # [test] preload = ["./src/test/preload.ts"]
├─ scripts/                    # check-conventions.ts + conventions/, gen-feature.ts (stub), test-parallel.ts, prisma-test-target.sh
└─ src/
   ├─ server.ts                # Bun.serve(app.fetch) + init + graceful shutdown
   ├─ worker.ts                # BullMQ worker registry + repeatable-job bootstrap + shutdown
   ├─ app.ts, rpc.ts           # app-and-state.md
   ├─ config/                  # env.ts, prisma.ts, redis.ts, queue.ts
   ├─ middleware/              # auth, active, act-as, permission, system, rate.limit, report-rate-limit, error.handler, request, request.logger, sanitizer, origin
   ├─ lib/                     # helpers that import no module (A08)
   ├─ queues/                  # shared processors: activity-log
   ├─ types/index.ts           # RequestUser, PaginatedResponse re-export, IntegrationClientContext (unused leftover)
   ├─ modules/{auth,application}/
   └─ test/                    # preload.ts, setup.ts, test-environment.ts, arch/, conventions/, fixtures/, <feature>/
```

## `src/server.ts`

1. Logs the loaded environment (secrets as "defined"/"missing" only).
2. Exits when `PASETO_LOCAL_KEY` is empty outside development.
3. `Bun.serve({ fetch: app.fetch, hostname: env.HOSTNAME, port: env.PORT })`.
4. `initialize()`: `initializeDatabase()` (`prisma.$connect()`) and `redisClient.ping()`; exit 1 on failure.
5. `SIGINT`/`SIGTERM` → `server.stop(true)`, `closeRedisConnection()`, `closeDatabase()`, with a
   5 s forced exit.

## `src/worker.ts`

- `attachWorkerLogging(name, worker)` logs `error` and every `failed` job, and keeps the worker
  for shutdown.
- A shared processor gets `new Worker(name, processor, { connection: bullConnection })`; feature
  workers come from their `create<X>Worker()` factory (`createRefreshTokenCleanupWorker`).
- Bootstrap functions add repeatable jobs at start (`bootstrapRefreshTokenCleanup`,
  `bootstrapActivityLogCleanup`); their errors are logged, not fatal.
- `SIGTERM`/`SIGINT` → `worker.close()` on every worker (waits for the active job), then exit.
- Never import ioredis here (Q3). Details: `backend-jobs` → `references/setup.md`.

## `src/config/`

| File | Holds |
|---|---|
| `env.ts` | `cleanEnv(process.env, {...})` (envalid). Required: `DATABASE_URL`, `PASETO_LOCAL_KEY` (64 hex chars). Defaults for the rest. Exports `env` (+ `isDevelopment`, `isProduction`, `isTest`) and `corsConfig` |
| `prisma.ts` | `pg` Pool → `PrismaPg` adapter → `prisma` (default export) and `advisoryLockPrisma` (separate pool, max 5); `initializeDatabase`, `closeDatabase` |
| `redis.ts` | `redisClient` (ioredis, `REDIS_HOST/PORT/PASSWORD/DB`), alias `redis`; `closeRedisConnection` |
| `queue.ts` | `bullConnection` (Redis options for BullMQ) and `QUEUES` (names, `test-` prefix in tests) |

A new environment variable: add it to `env.ts` with a validator and a safe default (or required),
add it to `apps/api/.env.example` with a placeholder, and add it to the CI `env:` block in
`.github/workflows/sop-gate.yml` when tests need it (S04).

## Environment files

| File | Loaded by | Purpose |
|---|---|---|
| `apps/api/.env` | Bun (dev), `prisma.config.ts` (`dotenv/config`) | Development database and Redis index |
| `apps/api/.env.test` | `bun test` (Bun loads it automatically with `NODE_ENV=test`, on top of `.env`) | `DATABASE_URL` to a `_test` database, another `REDIS_DB`, sheet sync off |
| `apps/api/.env.example` | People | The variable list with placeholders; the only committed one |

`.env.test` is gitignored. Prisma CLI does not read it: pass the test `DATABASE_URL` explicitly
(`test:setup` does it inline; the `backend-verify` script reads it from the file).

## `apps/api/package.json` scripts

| Script | Command | Use |
|---|---|---|
| `dev` | `bun --hot src/server.ts & bun --hot src/worker.ts & wait` | API + worker with reload |
| `start` / `worker` | `bun src/server.ts` / `bun src/worker.ts` | Production processes |
| `typecheck` | `tsc --noEmit` | G13 |
| `build` | `prisma generate && tsc -p tsconfig.build.json` | Emits `dist/` (RPC declarations for `@hris/api/client`) |
| `test` | `bun ../../scripts/check-bun-version.ts && bun scripts/test-parallel.ts` | Regular suite in parallel workers (ADR 0011); with a path, a scoped serial run |
| `test:serial` | `bun ../../scripts/check-bun-version.ts && NODE_ENV=test bun test --serial --timeout 60000 --path-ignore-patterns '**/migration/**'` | Regular suite in one process |
| `test:migration` | Not in `package.json` yet. The first migration contract test adds `NODE_ENV=test bun test --serial src/test/migration/` | Migration contracts on a disposable database |
| `test:setup` | `prisma generate` + `prisma migrate deploy` against `hris_test` | Prepare the test database |
| `check:conventions` | `bun scripts/check-conventions.ts` | R001–R013 (`--rule R002` for one rule) |
| `check:arch` | `NODE_ENV=test ARCH_ONLY=1 bun test --timeout 60000 src/test/arch/` | Structural rules, no database |
| `check` / `gate` | conventions + arch (+ typecheck in `gate`) | Package gate used by `turbo run gate` |
| `seed`, `db:seed`, `db:seed:rbac` | `bun prisma/seed*.ts` | Seed data; the RBAC seed upserts system positions with every key. `seed` and `db:seed:rbac` refuse to run unless `SEED_TARGET_DB` equals the `DATABASE_URL` database name |
| `gen:feature` | `bun scripts/gen-feature.ts` | Stub: prints "not implemented yet". Scaffold by copying a module (`backend-module`) |
