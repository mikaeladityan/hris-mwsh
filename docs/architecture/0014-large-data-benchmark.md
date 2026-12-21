# 0014 Large-data benchmark harness

Status: Accepted (2026-11-25, branch `feature/large-data-benchmark`; plan
`docs/plans/2026-11-25-large-data-benchmark.md`, issue #433).
Module docs: none (platform change). Requirements: the plan → `## Discovery` (BR1–BR13,
AC1–AC16, AB1–AB3).

## Context

No measurement shows how the API behaves when a large table holds one million rows or more.
The only plan test uses 20,000 rows (`apps/api/src/test/migration/purchase-index-plans.test.ts:47`).
#441 needs a baseline before it chooses a pagination or count change.

Facts that shape the decision (2026-11-25):

- The production VPS has 2 vCPU, 8 GB RAM, and 80 GB SSD. PostgreSQL, the API, the BullMQ
  worker, and Redis share it (Q8, D1).
- The development machine is an Apple M4 with 10 cores and 16 GB. It has no container tool, so
  a local run cannot cap CPU cores.
- The list window caps the end row of a list page at 10,000 (ADR 0013). `count(*)` and
  `ILIKE '%x%'` filters still read every matching row.
- The activity log keeps 365 days (ADR 0012). Its steady-state size depends on daily volume;
  the development database wrote about 1,553 rows in five weeks.
- No endpoint lists `stock_movements`. Every stock write goes through `postStockEntries`
  (`apps/api/src/lib/stock-ledger.ts:270`), which takes row locks and appends movements.
- The rate limiter skips every request under `NODE_ENV=test` (L190).
- PostgreSQL docs: `EXPLAIN ANALYZE` executes the statement, and timing adds overhead
  ([EXPLAIN](https://www.postgresql.org/docs/current/sql-explain.html)). "A reasonable starting
  value for shared_buffers is 25% of the memory"
  ([Resource Consumption](https://www.postgresql.org/docs/current/runtime-config-resource.html)).

## Decision

### 1. Shape

One manual script, `bun run --cwd apps/api bench:large`, in `apps/api/scripts/benchmark/`. No CI
job and no `bun test` run starts it (BR12). The unit tests of its guard and its loader run in the
normal API suite at a small size.

| Part | Responsibility |
|---|---|
| Guard | Refuses the target before any write (BR1) |
| Fixture loader | Loads deterministic, skewed rows with server-side SQL (BR2) |
| Runner | Sends the flows through `app.request` and samples locks (BR4, BR5, BR9–BR11) |
| Explainer | Captures each flow's SQL and runs `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` apart from the timed runs (BR3, BR10) |
| Reporter | Writes `docs/benchmarks/<date>-large-data.md` and one raw JSON file per run (BR6, BR7, BR8, BR13) |

### 2. Guard

The guard reuses `assertTestEnvironment` (`apps/api/src/test/test-environment.ts:19`): it needs
`NODE_ENV=test`, a database name with `_test`, a test target that differs from the development
target, and an isolated Redis index. It adds one check: the database host must be `localhost`,
`127.0.0.1`, or `::1`. A remote host fails, also when its name has `_test` (AB2). A staging VPS run
still passes, because its PostgreSQL also listens on the local host.

### 3. VPS profile

The user creates a separate PostgreSQL instance with `initdb` on its own data directory and port
(for example 5440) and includes `apps/api/scripts/benchmark/postgresql.vps-profile.conf`. The
file sets the memory and parallel limits of a shared 8 GB VPS:

| Setting | Value | Reason |
|---|---|---|
| `shared_buffers` | `1GB` | 25% of 8 GB, halved because the API, the worker, and Redis share the VPS (D1) |
| `effective_cache_size` | `4GB` | Half of the RAM is left for the OS cache |
| `work_mem` | `8MB` | Small, so 25 parallel sorts stay under the RAM |
| `maintenance_work_mem` | `256MB` | Index builds after the load |
| `max_worker_processes`, `max_parallel_workers` | `2` | 2 vCPU |
| `max_parallel_workers_per_gather` | `1` | One helper per query on 2 vCPU |
| `log_lock_waits` | `on` | Lock evidence in the server log |

The report records every value above, and the profile name `local-vps-profile` or
`staging-vps`. It labels a local run as optimistic, because the CPU gap stays (BR13).

### 4. Fixture loader

- Schema: `prisma migrate deploy` on the benchmark database, so the indexes match `main`.
- Parents: 2,000 finish goods, 170 locations (warehouses and outlets), 200 accounts, and one
  benchmark account whose role holds the permission keys of the four flows.
- Rows: `INSERT … SELECT … FROM generate_series(a, b)` in batches of 250,000. Each value is a
  pure function of the row number (a hash), not `random()`, so two runs give the same data (BR2).
- Skew: a power transform of the hashed value, so about 20% of items, locations, and emails hold
  about 80% of the rows (A5).
- `fg_stocks`: the row number decodes into a unique item × location × condition × month
  combination, so the unique key holds. 1,000,000 rows fill about one month; 5,000,000 fill five.
- Growth: the 5,000,000 step appends rows 1,000,001 to 5,000,000 with the same functions. The
  loader runs `ANALYZE` after each step.

### 5. Runner

- One Bun process imports `app` and sends requests with `app.request` and a minted access token.
  The load generator and the API share one process; the report says so.
- Flows (BR9):
  1. `GET /api/app/activity-logs`: page 1 and page 500 at `take=20`, a `description` search, and
     an `email` search.
  2. `POST /api/app/inventory/fg/stock/adjust`: parallel postings on one hot item, and on
     distinct items. Every posting has its own new UUID `idempotency_key` (S11), so no measured
     posting is a replay. The run checks one new movement row per posting.
  3. `GET /api/app/inventory/fg/stock` and `/summary` with `take=20`, `period_month` = the
     latest loaded month, and the default sort: page 1 and the last non-empty page. The service
     pages finish goods first (`stock.service.ts:271-302`), so with 2,000 finish goods the last
     non-empty page is page 100, inside the window. The runner asserts that this page returns
     rows with stock values, so the `fg_stocks` read runs.
  4. Idempotency replay: one adjust request is posted once, then sent again with the same key.
     Only this flow reuses a key.
- Load: concurrency 1, 10, and 25; 20 warm-up and 200 measured requests per level (BR11).
  Latency percentiles use the nearest-rank method. A non-2xx response counts as an error.
- Cold and warm: when `BENCH_PGDATA` is set, the runner runs `pg_ctl restart` before the first
  request of a flow. The OS file cache stays warm, so the report calls it `pg-cold`. Before any
  restart the guard checks the data directory: its `postmaster.pid` port equals the port of the
  benchmark URL, the port differs from the development URL port, and its `postgresql.conf`
  includes `postgresql.vps-profile.conf`. A mismatch stops the run before the restart.
- Locks: a separate connection samples `pg_stat_activity` every 50 ms and counts sessions with
  `wait_event_type = 'Lock'`. The runner also records the `pg_stat_database.deadlocks` delta.
- Integrity: after the write flow, the runner checks that the final balance equals the start
  balance plus the posted quantities, and that no balance is negative (AC7, AB3).
- Memory: peak RSS of the runner process. PostgreSQL memory comes from `ps` on the local
  instance; on another host it is `n/a` with the reason.

### 6. Explainer

The explainer captures each flow's SQL from the Prisma query event, as
`purchase-index-plans.test.ts` does, and reuses its plan parser. It runs reads with
`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)`. It runs a write on one dedicated `pg` client inside `BEGIN … ROLLBACK`.
The `ROLLBACK` and the client release run in `finally`, also when `EXPLAIN` throws. It checks
that the `stock_movements` row count is unchanged (AC12). The plans never feed the
latency numbers.

### 7. Report

The report has one section per flow and size. Each section shows rows stored, rows returned,
rows processed (from the plan), p50, p95, p99, error rate, lock waits, and the plan nodes. Every
status cell says `baseline` (BR7). A `Seq Scan` on a table of 1,000,000 rows or more, or
processed rows above 100 × returned rows, adds the flow to the bottleneck candidate list (BR8).

## Alternatives

| Option | Why not |
|---|---|
| Prisma `createMany` for fixtures | One round trip per batch through the client; slower for 5,000,000 rows and needs a JS random source to stay deterministic |
| Measure SQL only | Misses Prisma, validation, serialization, and hydration cost (Q3) |
| `bun test` file behind an env flag | A skipped test in the normal suite conflicts with the no-skip rule (`AGENTS.md` → Testing policy) |
| Docker with `--cpus=2 --memory=8g` | No container tool on this machine; the repo has no Docker setup (`AGENTS.md` → Local setup) |
| An external load tool (k6, autocannon) | A new dependency and a separate server process; `app.request` reuses the test token path |

## Consequences

- The harness changes no production code, contract, schema, or permission.
- Local numbers are optimistic against the VPS, because the CPU stays faster. A staging VPS run
  with the same spec gives the closer number.
- The 5,000,000 step of the activity log is above its 365-day steady state at today's volume
  (ADR 0012). It shows the cost curve, not the expected size.
- `pg-cold` does not clear the OS file cache. A fully cold run needs a host restart.
- Thresholds stay open. A later change agrees them from this baseline before any pass or fail.
- The loader runs `VACUUM (ANALYZE)` after each size step (`98c87deb9`). With only `ANALYZE`,
  autovacuum overlapped the measurements of the first run.
- On macOS the data directory must sit in a `*.noindex` folder: Spotlight indexing slowed two
  1,000,000-row runs 4–7× (L299). Playbook: `docs/testing/large-data-benchmark.md`.
- First baseline: `docs/benchmarks/2026-11-25-large-data.md` (run r4, with a run-to-run variance
  section).
- Amendment 1 of the plan used the harness for one fix on the same branch: GIN trigram indexes on
  `logging_activities.description` and `email` (migration `20261125103308_logging_activities_trgm`).
  Report with the before/after comparison: `docs/benchmarks/2026-11-25-trgm/2026-11-25-large-data.md`.
