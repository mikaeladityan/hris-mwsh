# 0011 Parallel API tests with one database per worker

Status: Accepted (2026-11-24; superseded by [ADR 0031](0031-go-api.md) §10 on 2026-12-21; built on branch `chore/api-test-speed`; measured on Bun 1.4.5). Requirements:
`docs/plans/2026-11-24-api-test-speed.md` → Discovery (BR1–BR7, AC1–AC9). Extends ADR 0002
(local services).

## Context

The full `apps/api` suite runs serial in 381 s (2026-11-24). All 515 files share one Postgres
database and one Redis index from `apps/api/.env.test`. The preload resets both before and after
each file (`src/test/preload.ts`). Two causes make the run long:

- A few tests wait for real timeouts or plan without statistics. The top 5 files take 46 % of
  the test time (plan → Codebase findings).
- One process runs every file. The machine has 10 cores and Postgres allows 100 connections.

Bun runs test files in N worker processes with `bun test --parallel=<N>`. Each worker gets
`BUN_TEST_WORKER_ID` (1-based), so that a test can pick its own database
([Bun docs](https://bun.com/docs/test/parallel)). Two workers that share one database delete
the rows of each other in `resetDatabase()`.

## Decision

Two stages. Stage 1 makes the slow tests short. Stage 2 runs the files in parallel workers.

### Stage 1 — slow tests

- A test that proves a lock timeout uses a short timeout from configuration. The PO draft lock
  reads `PO_DRAFT_LOCK_TIMEOUT_MS` from `src/config/env.ts` (envalid, default `30000`). The test
  preload sets `2000` when the variable is empty. Without the variable, production keeps 30 s
  (AC3).
- A test that seeds a large table runs `ANALYZE` on the seeded tables before it measures (BR2).
- Each other slow file gets the same treatment after it is profiled. No assertion changes (BR1).

### Stage 2 — parallel workers

```mermaid
flowchart TD
    A["bun run test<br/>scripts/test-parallel.ts"] --> B{"Guards: NODE_ENV=test,<br/>local _test DB, not dev DB,<br/>loopback Redis 6380 reachable,<br/>run lock free"}
    B -- refuse --> X["Exit before any write<br/>(AC5b, AC7, AC10, AC11)"]
    B -- pass --> C["prisma migrate deploy<br/>on the .env.test DB (once)"]
    C --> D["Drop + clone &lt;name&gt;_w1..wN<br/>CREATE DATABASE … TEMPLATE &lt;name&gt;"]
    D --> E["ALTER DATABASE &lt;name&gt;_wN<br/>SET synchronous_commit = off"]
    E --> F["bun test --parallel=N"]
    F --> G["preload in worker K:<br/>DATABASE_URL → &lt;name&gt;_wK<br/>REDIS_PORT 6380, REDIS_DB K"]
```

- **Entry.** `bun run --cwd apps/api test` runs `scripts/test-parallel.ts`. `test:serial` keeps
  today's command: one database, one Redis index, `--serial` (BR6, AC8).
- **Template.** The template is the `.env.test` database itself (for example `flamboyan_test`).
  The wrapper runs `prisma migrate deploy` on it once per run, then clones it (BR4, AC6). A
  clone copies files and replays no SQL. The template must have no open connection during the
  clone, so the clones run one after the other, before the workers start.
- **Run lock.** The wrapper takes a session advisory lock on the `postgres` maintenance
  database, keyed by the test database name, before the first write. A second run with the same
  `.env.test` refuses (AC10). The lock ends with the wrapper process.
- **Worker names.** Worker K uses `<test database name>_w<K>`. The name comes from the
  `.env.test` URL, so a worktree with its own `_test` database gets its own clones. A run first
  drops the worker databases that a crashed run left behind.
- **Durability.** The wrapper sets `synchronous_commit = off` on each clone and on the template
  with `ALTER DATABASE`. A clone does not copy database settings, so each clone gets it. The
  wrapper never changes `fsync`, `full_page_writes`, or a server setting (BR7, AC9).
- **Redis.** A separate test Redis runs on port 6380 without persistence. Worker K uses index K.
  The developer starts it (ASSUMPTION A2); the wrapper checks it and stops with the start command
  when it does not answer (AC5b). Redis 6379 is not touched (AC5).
- **Preload.** When `BUN_TEST_WORKER_ID` is set, the preload rewrites `DATABASE_URL`,
  `REDIS_PORT`, and `REDIS_DB` before the first import of `src/config/env.ts`. Then it runs the
  existing guard.
- **Guards.** `src/test/test-environment.ts` keeps every check and adds: under a worker id, the
  database name ends with `_w<K>`, and Redis is port 6380 with index K (BR5, AC4, AC7). The
  wrapper reuses `assertTestEnvironment` and `isLocalTestDatabaseUrl`; it does not copy their
  rules. The parallel path also requires a local Postgres URL and a loopback Redis host before
  any write (AC11). The serial guard keeps its current rules, so CI still passes. `scripts/prisma-test-target.sh` stays the guard of `test:setup`.
- **Worker count.** The default is 4 (`scripts/test-parallel.ts`, `--workers=<N>` overrides it).
  Measured on one commit, full suite of 7795 tests, Bun 1.4.5: N=2 208 s (34 connections), N=4
  143 s and 145 s (45), N=6 127 s with 1 failure (59), N=8 142 s and 147 s (67 and 73), serial
  220 s. N=4 ties N=8 with fewer connections. N=6 lost the load-sensitive forecast-group test
  (`57014`, 5 s statement timeout), so N=4 keeps a margin.
- **Bun version.** The parallel run needs Bun 1.4.5 or later. `--parallel` implies `--isolate`, and
  under `--isolate` Bun 1.3.14 never finishes a module with top-level await, such as
  `src/lib/oidc-signing.ts`. The repo pin moves to 1.4.5 (user, 2026-11-24).
- **CI.** Unchanged in this decision (ASSUMPTION A3). CI keeps the serial command.

## Alternatives considered

| Option | Why not |
|---|---|
| One shared database, `--parallel` | `resetDatabase()` of one worker deletes the rows of another worker (AC4) |
| Migrate each worker database | Replays every migration N times; slower than a file copy (BR4) |
| A separate `<name>_template` database | One more database to migrate and guard; the `.env.test` database is already migrated (user, 2026-11-24) |
| Redis indexes 7 and 8 on 6379 | Only two free indexes on this host; other worktrees claim the rest (plan → Weak points 3) |
| `fsync = off` | Server-wide; a crash can corrupt the development and QA databases (BR7) |
| A shell wrapper | Copies the guard rules into a second language and cannot be unit tested |

## Consequences

- Each developer runs a second Redis on 6380 for `test`. `test:serial` works without it.
- A run holds N + 1 test databases. The clones are disposable; the next run drops them.
- `PO_DRAFT_LOCK_TIMEOUT_MS` is a new production configuration value with a safe default.
- The serial and the parallel run must both stay green; a test that depends on file order or
  on shared state fails only under one of them.

## Revisit when

- CI gets a parallel or sharded job (A3).
- The suite outgrows `max_connections` at the chosen worker count.
- Bun changes the `--parallel` worker contract (`BUN_TEST_WORKER_ID`, preload per test file under `--isolate`).
