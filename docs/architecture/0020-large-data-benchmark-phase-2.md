# 0020 Large-data benchmark, phase 2

Status: Accepted (2026-11-28, T13; proposed 2026-11-28, branch `feature/large-data-benchmark-phase-2`; plan
`docs/plans/2026-11-28-large-data-benchmark-phase-2.md`, issue #433). Extends ADR 0014; every
decision of ADR 0014 stays unless this ADR names it.
Module docs: none (platform change). Requirements: the plan → `## Discovery` (BR1–BR14,
AC1–AC16, AB1–AB4).

## Context

- ADR 0014 measured four flows and wrote a `baseline` report. #433 still asks for the detail,
  report, and import flows, and for agreed thresholds (#433 AC4).
- The FG stock list p50 grows about linearly with concurrency (6.6, 64.9, 168.5 ms at c=1, 10,
  25) while its SQL takes about 1 ms. The load generator and the API share one Bun event loop
  (ADR 0014 §5), so the run cannot tell API cost from generator cost.
- The only import into a large table is the FG issuance import (cap 50,000 entries,
  `import.service.ts:22-25`). Its worker processor runs in-process in tests
  (`import.worker.test.ts:44`).
- The outlet grid reads, parses, and validates the whole period file on every request
  (`view.service.ts:9-27`). The file cap is 50,000 rows and 64 MiB.
- Bun 1.4.5 has `--cpu-prof-md` (a Markdown CPU profile written on process exit).

## Decision

### 1. Fixtures

| Data | Shape | Size |
| --- | --- | --- |
| `issuance_channels` | 25 rows `BENCH-CH-01` … `BENCH-CH-25`, active | fixed |
| `fg_issuances` | Row number decodes into item × channel (first 10 channels) × month, months counted back from two months before the current month, so the unique key holds. Qty is a hashed, skewed function of the row number, as in ADR 0014 §4 | same steps as the other tables: 1M, then 5M (50 and 250 months of 2,000 × 10) |
| Outlet SALES file | Not loaded by SQL. The import flow builds it (§3) | 50,000 rows |

The loader adds `fg_issuances` to its table list. `--reset` truncates it with the others, and
`removeFixtures` deletes the bench channels. The current month and the month before it stay
free of `fg_issuances` rows. The month before the current one is the import month: the FG
issuance import accepts only a closed period, at the latest the month before the current one
(`issuance-period.shared.ts:8`), and it starts empty after every load. (Amended during T9: the first
draft named the current month, which the import refuses with `PERIOD_NOT_CLOSED`.)

### 2. Read flows

| Flow id | Case | Request | Threshold class |
| --- | --- | --- | --- |
| `fg-detail` | `fg-detail:hot` | `GET /api/app/inventory/fg/<hot slug>` | list/detail |
| `issuance-report` | `issuance-report:analytics-list` | `GET /api/app/forecast/sales-analytics?take=20&page=1` + a 12-month window ending at the last loaded month | report |
| `issuance-report` | `issuance-report:analytics-summary` | `GET /api/app/forecast/sales-analytics/summary` + the same window | report |
| `issuance-report` | `issuance-report:rekap-page-1` | `GET /api/app/inventory/issuance/fg/rekap?year&month=<last loaded>&take=20&page=1` | report |
| `issuance-report` | `issuance-report:rekap-last` | same, page 100 (2,000 items / 20) | report |
| `outlet-grid` | `outlet-grid:sales` | `GET /api/app/outlet/sales/grid?year&month=<import month>` after the upload of §3 | report |

The existing four flows keep their ids and classes: activity log and FG stock are list/detail;
stock write and replay are write.

### 3. Import flows

The runner measures an import as one timed sequence, not as concurrent requests. Each size runs
the sequence five times and reports p50, max, and each run.

**FG issuance import** (`issuance-import:multi-50k`). The runner builds one multi-channel CSV in
memory: 2,000 SKU rows × 25 channel columns = 50,000 entries. Every cell holds a quantity of at
least 1 from the seeded hash: an empty cell is not an entry, and a 0 into an empty month is a
no-op (`bulk/bulk.upsert.ts`), so both would lower the rows written. The file is about 0.3 MB; the
runner asserts that it stays under the 10 MiB limit (`import.service.ts:25`) before the first run.
Each run:

1. `POST /api/app/inventory/issuance/fg/import/preview` (multipart, `mode=multi`): timed as `preview_ms`.
2. `POST …/execute` with `year`, `month` (the import month: the month before the current one, the
   latest closed period that `assertIssuancePeriodClosed` accepts), and the import id: timed as `enqueue_ms`.
3. The runner calls `processFGIssuanceImportJob` in the same process with the job payload of step
   2 and a no-op `updateProgress`, instead of waiting for a BullMQ worker: timed as `worker_ms`.
   The BullMQ job of step 2 is removed from the queue after the run.
4. `total_ms` = the sum. The lock sampler and the RSS sampler run during steps 1–3.

Runs 2–5 rewrite the same month, so they measure the update path (`ON CONFLICT DO UPDATE`); run 1
measures the insert path. The report shows both.

**Outlet upload** (`outlet-upload:sales-50k`). The runner builds one SALES JSON file of 50,000
rows for the current month: row r decodes into day (28), outlet (150 bench outlets), and product
(bench items), so `(outlet_code, product_code, date)` is unique. Each run: `POST
/api/app/outlet/sales/upload/preview`, then `POST …/execute` with the upload id; the sum is
`total_ms`.

### 4. Outlet storage isolation

Before the first outlet request, the runner creates a new directory with `mkdtemp` under the OS
temp directory and sets `process.env.OUTLET_JSON_STORAGE_DIR` to it. The storage module reads
`process.env` first (`outlet-json-storage.ts:15`), so the app uses it. The runner checks that the
directory is empty before the first write and removes it in `finally`. It never reads the value
that the environment had before (BR1, AB1).

### 5. Threshold status

`report.ts` gets a threshold table:

| Class | Metric | Pass when |
| --- | --- | --- |
| list/detail | p95 | ≤ 300 ms |
| report | p95 | ≤ 1,500 ms |
| write | p95 | ≤ 150 ms |
| import | `total_ms` of every run | ≤ 60,000 ms |
| every class | error rate | 0% |
| run | integrity checks | all `ok` |

A row gets `pass` or `fail` only at profile `local-vps-profile`, size 1,000,000, concurrency 10
(imports: concurrency 1, size 1,000,000), transport `in-process`. Every other row gets `info`.
A failed integrity check turns every status of that run into `fail`.

### 6. HTTP transport

`--transport in-process|http` (default `in-process`). In `http` mode:

1. The runner asks the OS for a free port (`Bun.listen` on port 0, then close).
2. It spawns `bun src/server.ts` with the same environment, `HOSTNAME=127.0.0.1`, `PORT=<port>`,
   and `LOG_LEVEL=error`.
3. It waits for `GET /health` = 200 (at most 30 s).
4. `createSender` sends `fetch("http://127.0.0.1:<port>" + path)` with the same token.
5. In `finally` it sends `SIGTERM`, waits at most 5 s, then sends `SIGKILL`.

The import worker processor (§3 step 3) always runs in the runner process. The report names the
transport in the run facts and in every table title.

### 7. FG stock investigation

The playbook adds one investigation recipe, run by hand and summarized in the report:

1. Run the FG stock flow in both transports at c=1, 10, 25 (`--cases fg-stock-read`).
2. Run the in-process FG list case once under `bun --cpu-prof-md --cpu-prof-dir <tmp>` with
   `--cases fg-stock:list-page-1 --levels 25 --no-explain`.
3. Write the top frames by self time (Prisma, Zod, JSON, Hono, the runner) and the cause statement
   into a hand-written `## FG stock investigation` section of the report.

A new `--cases <flow or case ids>` option limits a run to the named flows or cases. Fixture loading
still runs, and it is a no-op when the size is already loaded.

### 8. Skills and docs

- `docs/testing/large-data-benchmark.md`: the new flows, `--transport`, `--cases`, the threshold
  table, and the investigation recipe.
- `backend-testing/SKILL.md`: one line that points large-data runs to the playbook.
- `backend-dev-flow/references/rules/testing.md` T09: a note that the benchmark explainer records
  the statement count per request, until a statement-count helper exists.
- `backend-database/references/performance.md`: how to run the benchmark and read rows processed
  against rows returned.

## Alternatives

| Option | Why not |
| --- | --- |
| Wait for a real BullMQ worker process in the import flow | Adds queue latency and worker polling noise to `worker_ms`; the processor call measures the same code |
| Concurrent imports | The FG issuance import holds a per-import lock and runs with worker concurrency 1 (`issuance-import.worker.ts`); concurrent files do not run in parallel in production |
| An external load tool for the `http` mode (k6, autocannon) | A new dependency; `fetch` from a second process gives the same separation |
| Profile in `http` mode | The profile then covers only the API child; the in-process profile shows API and generator cost together, which is the open question |
| Thresholds at c=25 | The user chose c=10 (Q2); c=25 stays information |

## Consequences

- The harness still changes no production code, contract, schema, or permission.
- One report per run: `docs/benchmarks/2026-11-28-phase-2/2026-11-28-large-data.md` (run r6) with
  the old and the new flows, so old flows show their r5 → r6 drift.
- `fg_issuances` at 5M (250 months) is far above any real size; it shows the cost curve only.
- The import numbers are in-process. A real worker process adds queue time that this run does not
  measure.
- Bottleneck candidates become separate issues on user approval (Q4); this branch fixes none.
- First report: `docs/benchmarks/2026-11-28-phase-2/2026-11-28-large-data.md` (run r7, after the CODE review r1 fixes). Every threshold
  row passed at 1,000,000 rows, c=10. The FG stock cost is API CPU: about 6,800 `fg_stocks` rows
  decoded, mapped, and pivoted per page; the `http` transport gave the same latency.

## Amendment 1 (2026-11-28): realistic `fg_stocks` density

Trigger: #517. The fixture of ADR 0014 §4 put a `fg_stocks` row in every location and condition for
every item: 340 rows per item and month over 170 locations. The development database holds 2.3–4.0
rows per FG and month (maximum 4) and 41 active locations (9 warehouses, 32 outlets; read-only query,
2026-11-28). The FG stock list therefore decoded about 6,800 rows per page in the benchmark and
about 70 on real data, and the report listed a cost that real data does not have.

Decision (plan `docs/plans/2026-11-28-realistic-stock-fixture.md`):

- Default parents: 41 locations, 9 of them warehouses (were 170 and 20).
- `fg_stocks`: each item and month holds 2 locations × 2 conditions = 4 rows. Slot `k` of item `i`
  sits at location `(i + k × ⌊L / 2⌋) mod L`; the hot item keeps its GOOD row at `bench-loc-000`.

Effect at 1,000,000 rows (in-process, same instance): the `fg_stocks` query of a list page reads 80
rows (was 6,800); `fg-stock:list-page-1` p50 at c=25 is 8.8 ms (run r7: 171 ms). The FG stock cases
stay on the BR8 candidate list only through the ratio trigger: the `finish_goods` count reads the
2,000 fixture items (0.1 ms), a fixed number that does not grow with the size step. Reports before
this amendment use the dense fixture; do not compare their FG stock rows with later runs.

