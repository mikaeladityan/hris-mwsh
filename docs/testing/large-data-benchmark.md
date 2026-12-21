> History: S12b removed the benchmark scripts (Q25) and the `bench:large` script. This playbook stays as the record of the runs in `docs/benchmarks/`. Do not run the commands below.

# Large-data benchmark

This playbook runs `bench:large` (ADR [0014](../architecture/0014-large-data-benchmark.md) and
[0020](../architecture/0020-large-data-benchmark-phase-2.md)). The harness loads deterministic
fixtures of 1,000,000 or more rows into a local `_test` database. It measures the flows below and
writes a report to `docs/benchmarks/`. It is manual: no CI job and no `bun test` run starts it.
Before a fixture fixes rows per key, measure that density on real data and cite it (L345).

| Flow | Cases | Threshold class |
| --- | --- | --- |
| Activity log list | page 1, page 500, `description` and `email` search | list/detail |
| FG stock list and summary | page 1 and the last page | list/detail |
| FG detail (control) | the hot item | list/detail |
| Stock posting, idempotency replay | parallel postings on one item and on distinct items; one replay | write |
| FG issuance reports | sales analytics list and summary (12 months), rekap page 1 and last page | report |
| Outlet SALES grid | the uploaded month | report |
| FG issuance import | 2,000 SKU rows × 25 channels = 50,000 entries, five runs | import |
| Outlet SALES upload | 50,000 rows, five runs | import |

**Warning.** The harness writes millions of rows and can empty its four fixture tables
(`logging_activities`, `stock_movements`, `fg_stocks`, `fg_issuances`). Run it only against a
separate benchmark instance. The guard refuses a database name without `_test`, a
name without `bench`, a remote host, any URL query other than `schema=public`, the development
target, and a remote Redis host.

## Instance setup (once)

Use a separate PostgreSQL instance with the VPS profile. On macOS, put the data directory in a
folder whose name ends in `.noindex`, so Spotlight does not index it during a run (L299).

```bash
PGBIN=/opt/homebrew/opt/postgresql@18/bin
$PGBIN/initdb -D ~/pg-bench.noindex/data -U <db user> --auth=trust
cp apps/api/scripts/benchmark/postgresql.vps-profile.conf ~/pg-bench.noindex/data/
printf "port = 5440\ninclude 'postgresql.vps-profile.conf'\n" >> ~/pg-bench.noindex/data/postgresql.conf
$PGBIN/pg_ctl -D ~/pg-bench.noindex/data -l ~/pg-bench.noindex/server.log -w start
$PGBIN/createdb -h localhost -p 5440 -U <db user> flamboyan_bench_test
cd apps/api && env DATABASE_URL="postgresql://<db user>@localhost:5440/flamboyan_bench_test?schema=public" bunx prisma migrate deploy
```

Check the profile: `psql -h localhost -p 5440 -d flamboyan_bench_test -c "show shared_buffers"`
shows `1GB`.

## Run

1. Stop other heavy work on the machine (test runs, builds, other agents).
2. On macOS, wait until Spotlight is idle (`mdworker` near 0% CPU in `ps -axo %cpu,command -r`) (L299).
3. Run the first size with a fresh fixture:

   ```bash
   export DATABASE_URL="postgresql://<db user>@localhost:5440/flamboyan_bench_test?schema=public"
   export BENCH_PGDATA=~/pg-bench.noindex/data
   bun run --cwd apps/api bench:large -- --size 1000000 --reset
   ```

4. Grow to the next size without `--reset`: `bun run --cwd apps/api bench:large -- --size 5000000`.

Options: `--levels 1,10,25`, `--warmup <n>`, `--measured <n>`, `--no-explain`,
`--profile local-vps-profile|staging-vps`, `--out <dir>`, `--date <YYYY-MM-DD>`,
`--transport in-process|http`, `--cases <flow or case ids>`. Give `--out` an absolute
path: `bun run --cwd apps/api` resolves a relative path from `apps/api`. Write a trial run to `--out /tmp/<topic>/`, or overwrite the report. Never delete `docs/benchmarks/` to clear a run (L300).
`BENCH_PGDATA` turns on the `pg-cold` restart; the guard first checks that the directory belongs to
the benchmark port and holds the profile include. Do not set it for an `http` run: the restart ends
the connections of the API child.

The outlet flows never use the `OUTLET_JSON_STORAGE_DIR` of your `.env`. The run creates its own
directory under the OS temp directory and removes it at the end (ADR 0020 §4). The FG issuance
import writes the month before the current one, the latest closed period; the fixture leaves it
empty (ADR 0020 §1).

A 1,000,000-row load takes about 50 s and a run about 5 minutes on an Apple M4. The step to
5,000,000 rows takes about 4 minutes to load and 13 minutes to measure.

## Investigate the API cost (FG stock and other CPU-bound flows)

The default transport runs the load generator and the API in one Bun process. To separate them:

1. Run the flow in both transports at the same size, without `--reset` and without `BENCH_PGDATA`
   for the `http` run:

   ```bash
   bun run --cwd apps/api bench:large -- --size 1000000 --transport http --cases fg-stock-read --out <dir> --date <date>
   ```

   The raw file of an `http` run ends in `-http.json`, so it never replaces the in-process run.
2. Profile one case in process, and write the profile outside the repo:

   ```bash
   cd apps/api && NODE_ENV=test bun --cpu-prof-md --cpu-prof-dir /tmp/<topic>/prof scripts/benchmark/index.ts \
     --size 1000000 --cases fg-stock:list-page-1 --levels 25 --no-explain --out /tmp/<topic>/report
   ```
3. Write the top frames by self time and the cause into a hand-written section of the report.

## Read the report

- A row is `pass` or `fail` only at `local-vps-profile`, 1,000,000 rows, concurrency 10, transport
  `in-process` (imports: each run). Every other row is `info`. A failed integrity check fails the run.

  | Class | Pass when |
  | --- | --- |
  | list/detail | p95 ≤ 300 ms, 0% errors |
  | report | p95 ≤ 1,500 ms, 0% errors |
  | write | p95 ≤ 150 ms, 0% errors |
  | import | total ≤ 60 s per file, every entry written |
- Latency comes from `app.request`; plans come from a separate `EXPLAIN (ANALYZE, BUFFERS)` pass.
- `Rows processed` sums the plan nodes of every statement in one request, the auth query included.
- The integrity table must show every check `ok`. A failed check voids the run.
- A local run is optimistic against the 2 vCPU / 8 GB VPS. Compare runs on one machine only.
- With one run per size, treat a difference under about 2× as noise (report → Run-to-run variance).
- Latest report: [`2026-11-28-phase-2`](../benchmarks/2026-11-28-phase-2/2026-11-28-large-data.md) (run r7). It predates the realistic fixture (ADR 0020 Amendment 1): its FG stock rows read 340 `fg_stocks` rows per item and month.
- Fixture defaults: 2,000 finish goods, 41 locations (9 warehouses, 32 outlets), 200 accounts; `fg_stocks` holds 4 rows per item and month (2 locations × 2 conditions), as measured on real data.

## Clean up

```bash
/opt/homebrew/opt/postgresql@18/bin/pg_ctl -D ~/pg-bench.noindex/data stop
```

Remove `~/pg-bench.noindex` only when no further run is planned.
