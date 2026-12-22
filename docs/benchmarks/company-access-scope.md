# Benchmark: scoped activity log list (D02 plan check, task T17)

Plan: `docs/plans/2026-12-22-company-access-scope.md`, task T17. Rules: activity-log `data.md` → Plan check (D02), D13.
Result: **the D02 check fails** for the list statement `ListActivityLogsScoped`. See Verdict. The index and the contract are
unchanged. The decision goes to ARC.

## Setup

| Item | Value |
|---|---|
| Date | 2026-12-23 |
| Code | commit `6b83553` (T16), statements read from the sqlc output `activitylog/store/queries.sql.go` |
| Database | a clone of the test template `hris_cas_be_test` (`CREATE DATABASE hris_cas_be_t17_test TEMPLATE hris_cas_be_test`), dropped after the run |
| Rows | 5,000,000 in `logging_activities`, `created_at` rising with `id` (6 seconds apart, about 347 days) |
| Companies | C1 25%, C2 15%, C3 10%, C4 8%, C5 6%, C6 5%, C7 4%, C8 3%, C9 2%, C10 2%; 20% of the rows have no company. Later: C11 has no row, C12 has 100 rows |
| Other columns | 300 emails, activity mix 70% UPDATE, 15% CREATE, 8% LOGIN, 4% LOGOUT, 3% DELETE, `description` = text + md5, `needle-common` in 1 of 500 rows, `needle-rare` in 1 of 50,000 rows |
| Indexes | all indexes of the table after migration `00012`, rebuilt after the bulk load, then `ANALYZE` |
| Method | `EXPLAIN (ANALYZE, BUFFERS)` of the exact statement text, with parameters, through pgx. Each statement runs twice; the table shows the second (warm) run |
| Scratch | `/tmp/company-access-scope/` (program, logs, full plans). Nothing under `apps/` |

The statements are the ones that the module runs: page 1 take 20 unless the row says otherwise, so the row window is
`skip + take`.

## Results (warm, ms)

Two data artifacts apply to the first run. In the generator, the activity `DELETE` and the companies C1 to C4 never meet
(the two values come from the same counter), so every `DELETE` filter on C1 to C4 is a no-match scope. Read those rows as
the "filter that matches nothing in the scope" case.

| Case | Scope C1 (25%) | Scope C2, C3, C4 | Scope C10 (2%) |
|---|---:|---:|---:|
| list, no filter, page 1 | 0.11 | 0.07 | 0.07 |
| list, no filter, page 50 (window 1,000) | 0.90 | 2.2 | 2.7 |
| list, `activity=DELETE` | **381** (no match) | **1,129** (no match) | 0.38 |
| list, date range 30 days | 0.03 | 0.08 | 0.07 |
| list, `activity=DELETE` and date range | 22.9 | 67.7 | 0.37 |
| list, `search=needle-common` | 12.1 | 23.2 | 8.7 |
| list, `search=needle-rare` | 0.35 | 1.0 | 0.36 |
| list, `search=needle-absent` | 0.06 | 0.15 | 0.06 |
| list, `email=user42@` | 50.7 | 141 | 47.5 |
| count capped, no text filter | 6.4 | 3.0 | 8.4 |
| count capped, `activity=DELETE` | 230 (no match) | 66.5 (no match) | 9.8 |
| count exact, `search` or `email` | 0.3 to 7.6 (search), 49 (email) | 0.05 to 7.3 (search), 48 (email) | 0.05 to 7.4 (search), 47 (email) |
| all-scope list (new text, join after the page) | 0.016 (no filter), 0.040 (`activity=DELETE`) | | |

Second run, with the empty company and the tiny company:

| Case | Time (ms) |
|---|---:|
| list C11 (no row), no filter, page 1 | **353** |
| list C11, `email=user42@` | **357** |
| list C11, `search=needle-common` | 10.2 |
| list C12 (100 rows), no filter, page 1 | **75** |
| count capped C11 and C12 | 0.007 and 0.017 |
| count exact C11, `search` | 0.005 |

## Verdict

**D02 fails.** The row demands that the plan uses `(company_id, created_at DESC, id DESC)` and stops at the page size.
It does neither for the list.

1. **[Certain]** The branch of the lateral read does not use `logging_activities_company_created_idx`. It runs an
   `Index Scan Backward` on the global index `logging_activities_created_at_idx` with the filter
   `company_id = cid.company_id` and an `Incremental Sort` on top. It stops at the page size only when the company is
   dense in the newest rows.
2. **[Certain]** A scope whose company has few or no recent rows scans the whole table: `Rows Removed by Filter: 5000000`,
   about 89,000 buffers, 353 ms for an empty company and 75 ms for a company with 100 rows. A scope of three companies
   with a rare filter took 1.1 s. These are warm times on a local database; a cold cache and many parallel requests
   are worse (AB-L6).
3. **[Certain]** The page statement with a text filter (`search`, `email`) takes its rows from the trigram indexes, not
   from the company index. It filters the company after it fetched every match of all companies
   (`Rows Removed by Filter: 9900` for `needle-common`). It is exact and leaks nothing, but the cost follows the match
   count of the whole table.
4. **[Likely]** Cause: the company id is a lateral parameter, so the planner does not know its value. It estimates about
   8% of the rows (400,465 of 5,000,000) for every company, and `created_at_idx` with a filter looks cheaper than the
   company index with random heap reads. The estimate is right for C1 and wrong for a small or empty company.
   The count statements use a constant array (`company_id = ANY('{C11}')`), so they use the company index
   (`Index Only Scan`, 0.007 ms) and are not affected.
5. The all-companies page statement keeps its plan: `Limit` over `Incremental Sort` over `created_at_idx`, 0.016 ms. The
   company join runs after the page cut, so the plan does not change.

The merge sort of the scoped list is small (at most companies × window rows), so the "no full Sort over 10,000 rows"
part of D02 holds. The failure is the scan, not the sort.

## Diagnostics (not applied)

Two rewrites of the branch were tried only here, in the scratch program, against the clone:

| Rewrite | Result |
|---|---|
| `ORDER BY l.company_id, l.created_at DESC, l.id DESC` in the branch | same plan, C11 359 ms |
| `l.company_id = ANY (ARRAY[cid.company_id])` | same plan, C11 541 ms |

Neither changes the choice. Options for ARC (none is done; all change code or schema that this task must not change):

- Run one statement per company in the service (a loop over the scope, at most the number of companies of one reader) and
  merge in Go. Each statement has a constant company id, so the planner sees the real selectivity. This breaks the
  "one statement, never a loop in Go" line of `data.md` and needs a decision.
- Give the planner a reason to take the company index: for example a partial or expression form that only the company
  index can serve. This needs an index change.
- Accept the cost for a scope with few recent rows and cap it with a statement timeout. This keeps AB-L6 open.

## Not measured

- A `search` term that matches most rows of the table (for example a word of every description). The trigram bitmap then
  covers the whole table for the all-scope reader as well; the scoped statement adds the company filter after it.
- The retention delete with the new index (the plan check of `data.md` → Delete strategy asks for it; it is not part of
  the T17 row).
- A cold cache and parallel load.

## Reproduce

The program and the full plans are in `/tmp/company-access-scope/` (`main.go`, `plans-run1.txt`, `plans2.txt`,
`plans3.txt`). The steps: clone the template, drop the secondary indexes, load the rows with one `INSERT ... SELECT
generate_series`, rebuild the indexes, `ANALYZE`, run the statements with `EXPLAIN (ANALYZE, BUFFERS)`.

## Fix options

Task: measure the fix options for the D02 failure. No product code, index, migration, or contract changed. Every
variant ran in the scratch program (`fix.go`, `fixa*.txt`, `fixb.txt`, `fixa3.txt`, `del.txt` in
`/tmp/company-access-scope/`) against a new clone with the same 5,000,000 rows as the first section (PostgreSQL plan
output with `Index Searches`, so version 18 or later; warm cache, the second run of each statement).

Two data changes were made after the first run, so that two scopes have matching rows (the first data had none):
7,500 rows of C2, C3, and C4 got `activity = DELETE` (scope S10), and 5,000 rows of C1 got ` needle-common` in the
description (scopes S7 and S11). `VACUUM (ANALYZE)` ran after both. The rows of scope S3 in the table below come from
the run before this change, where no row matched.

Scopes: S1 empty company C11. S2 100-row company C12. S3 C2, C3, C4 with a filter that matches no row. S4 C2, C3, C4
with `search = needle-rare`. S5 dense company C1, page 1. S6 C1, page 50 (window 1,000). S7 C1 with
`search = needle-common`. S8 C1 with `activity = DELETE` and no match. S9 small company C10. S10 C2, C3, C4 with
`activity = DELETE` (7,500 matches). S11 C1 with `search = needle-common`, page 50.

### Option (a): one statement per company, one `pgx.Batch`, custom plan

Each statement is the branch of the lateral query with a constant company id and `LIMIT window`. The transaction runs
`SET LOCAL plan_cache_mode = force_custom_plan`. One batch sends all statements in one round trip. Go merges the windows
and cuts skip and take. "Statement" is the `EXPLAIN (ANALYZE, BUFFERS)` time of one statement. "Batch" is the wall time
of the whole call (transaction, `SET LOCAL`, statements, merge; median of 12 runs, client on the same host).

| Scope | Plan of each statement | Buffers per statement | Statement | Batch (all companies) | Lateral today |
|---|---|---|---|---|---|
| S1 C11, no row | `Index Scan` on `company_created_idx` | hit 3 | 0.020 ms | 0.42 ms | 364 ms |
| S2 C12, 100 rows | `Index Scan` on `company_created_idx` | hit 5 | 0.029 ms | 0.40 ms | 77 ms |
| S3 3 companies, no match | `Index Scan Backward` on `created_at_idx`, filter removes 5,000,000 rows | hit 191, read 89,050 | 370–381 ms | 1,127 ms | 1,100 ms |
| S4 3 companies, `needle-rare` | `Bitmap Heap Scan` on the trigram index | hit 193 | 0.36–0.40 ms | 1.65 ms | 1.1 ms |
| S5 C1 page 1 | `Index Scan Backward` on `created_at_idx` | hit 6 | 0.011 ms | 0.46 ms | 0.03 ms |
| S6 C1 page 50 | `Index Scan Backward` on `created_at_idx` | hit 96 | 0.31 ms | 0.93 ms | 0.46 ms |
| S7 C1 `needle-common` | `Bitmap Heap Scan` on the trigram index | hit 11,205 | 10.8 ms | 10.8 ms | 11.6 ms |
| S8 C1 `DELETE`, no match | `Index Scan Backward` on `created_at_idx`, filter removes 5,000,000 rows | hit 22,252, read 89,231 | 376 ms | 386 ms | 391 ms |
| S9 C10 page 1 | `Index Scan` on `company_created_idx` | hit 13 | 0.008 ms | 0.45 ms | 0.07 ms |
| S10 3 companies, `DELETE` (7,500 matches) | `Index Scan Backward` on `created_at_idx`, filter removes about 41,900 rows | hit 934–938 | 2.2 ms | 7.1 ms | 6.8 ms |
| S11 C1 `needle-common` page 50 | `Bitmap Heap Scan` on the trigram index | hit 11,019, read 186 | 12.3 ms | 11.8 ms | 12.3 ms |

Plan cache proof. A statement prepared with SQL `PREPARE` ran 12 times on one connection, for C11 and for C1, in two
modes. `pg_prepared_statements` after the 12 runs:

| Mode | Company | Time of runs 1–12 | `custom_plans` / `generic_plans` | Plan of run 13 |
|---|---|---|---|---|
| `force_custom_plan` | C11 | 0.5, then 0.1 ms | 12 / 0 | `Index Scan` on `company_created_idx`, `Index Cond` has `'C11'`, hit 3 |
| `force_custom_plan` | C1 | 0.5, then 0.1 ms | 12 / 0 | `Index Scan Backward` on `created_at_idx`, hit 6 |
| `auto` (default) | C11 | 0.9, then 0.1 ms | 12 / 0 | same as above |
| `auto` (default) | C1 | 0.6, then 0.1 ms | 12 / 0 | same as above |

Findings for (a):

1. [Certain] (a) removes the failure for the empty and the small company: S1 364 ms → 0.42 ms, S2 77 ms → 0.40 ms. The
   planner sees the real constant, so it reads the company index. This does not depend on table statistics.
2. [Certain] The plan stays custom from the 6th execution on, with `force_custom_plan` (0 generic plans in 12 runs). In
   `auto` mode the plan also stayed custom in this test, because the generic plan costs more. [Likely] `auto` can
   switch to a generic plan for other parameter values, so the setting is needed, not optional.
3. [Certain] (a) does not fix a filter that matches few or no rows inside a dense company. S3 and S8 still read the
   whole `created_at_idx` (5,000,000 rows, 376 ms per statement). The planner assumes that `company_id` and `activity`
   are independent. The data of S3 and S8 breaks that assumption, so each statement scans the newest rows and finds
   none.
4. The batch is one round trip. The Go merge sorts at most companies × window rows; its cost is inside the batch
   time. For dense scopes the batch is slower than today by 0.4–0.5 ms (S5 0.46 ms against 0.03 ms): the
   transaction, `SET LOCAL`, and the extra round trips of the batch protocol cost more than the 0.011 ms scan.

### Option (b): make the planner take `logging_activities_company_created_idx`

Each variant ran the unchanged lateral statement of `ListActivityLogsScoped` through all scopes. Times are
`Execution Time` of the whole statement. The variants are scratch only; each one was reverted after its run.

| Variant | S1 | S2 | S3 / S10 | S4 | S5 | S6 | S7 | S8 | S9 | S11 | All-scope page 1 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| b0 baseline (today) | 364 | 77 | 1,100 / 6.8 | 1.1 | 0.03 | 0.46 | 11.6 | 391 | 0.07 | 12.3 | 0.02 |
| b1 `ALTER COLUMN company_id SET (n_distinct = 100000)` + `ANALYZE` | 0.01 | 0.02 | n/a / 0.79 | **684** | 0.02 | 0.23 | 1.3 | 160 | 0.02 | **65** | 0.02 |
| b2 `SET STATISTICS 10000` on `company_id` + `ANALYZE` | 367 | 77 | n/a / 6.8 | 1.2 | 0.03 | 0.47 | 11.5 | 390 | 0.07 | 12.5 | 0.02 |
| b3 `random_page_cost = 1.1` (session) | 0.01 | 0.02 | n/a / 0.26 | 1.1 | 0.02 | 0.22 | 1.4 | 11.1 | 0.02 | **33** | 0.01 |
| b4 second, partial index `(company_id, created_at DESC, id DESC) WHERE company_id IS NOT NULL` | 374 | 76 | n/a / 6.9 | 1.2 | 0.03 | 0.46 | 11.5 | 389 | 0.07 | 12.4 | 0.01 |
| b5 drop `logging_activities_created_at_idx` (diagnostic) | 0.01 | 0.02 | n/a / 0.26 | 1.1 | 0.02 | 0.22 | 10.8 | 19 | 0.02 | 12.8 | **149** |

Plans and buffers of the variants that change the plan (all numbers are `shared hit` unless marked):

| Variant | Plan change | Buffers |
|---|---|---|
| b1 | S1, S2, S5, S6, S9: lateral uses `company_created_idx` (hit 3, 6, 5, 111, 14). S4 changes **to** `company_created_idx` and reads all rows of three companies (hit 14,412, read 181,562, 684 ms). S8 uses `company_created_idx` and filters (hit 7,417, read 74,690, 160 ms). S11 uses `company_created_idx` (hit 16,462, 65 ms) | see plan |
| b3 | S1, S2, S5, S6, S7, S9: `company_created_idx`. S3, S8, S10: `Index Scan Backward` on `activity_created_at_idx` (hit 330 for S10 and S3, hit 12,476 and read 42 for S8). S11 uses a `BitmapAnd` of the trigram and company indexes (hit 7,925, read 3,720, 33 ms). All-scope page keeps `created_at_idx` (hit 16) | see plan |
| b5 | S1, S2, S5, S6, S9: `company_created_idx`. S8: `activity_created_at_idx` (hit 6,993, read 5,525, 19 ms). All-scope page 1 falls back to a `Parallel Seq Scan` (hit 15,890, read 59,782, 149 ms) | see plan |

Findings for (b):

1. [Certain] Statistics-only variants are not safe. b2 changes nothing. b1 fixes the empty and the small company, but the
   lower estimate also moves S4 (`needle-rare`) from the trigram index to a scan of the company index: 1.1 ms → 684 ms.
   `n_distinct` is a stored column setting that survives `ANALYZE`, so the regression would be permanent.
2. [Certain] A second index of another form (b4) does not change any plan. The planner prefers the `created_at` order
   when it can avoid a sort, and the estimate for the unknown lateral value stays at about 8% of the rows.
3. [Certain] b5 works for the company scopes, but it removes the index that the all-scope page needs: 0.02 ms →
   149 ms. Reject it.
4. [Certain] b3 (`random_page_cost = 1.1`) is the only variant that fixes S1, S2, S8, and S10 and keeps S4. It also
   made the correlated-filter cases fast (S8 391 ms → 11 ms; S10 6.8 ms → 0.26 ms). S3 (no match) was not run
   under b3 with the post-seed data; [Likely] it follows S8. b3 makes S11 slower (12 ms → 33 ms). It is a global planner setting for the whole database role, not a schema change,
   so it also changes the plans of every other query. This benchmark did not measure the other modules.

### Option (a) with `random_page_cost = 1.1` (a + b3)

`fixa3.txt`. The same per-company statements with `SET LOCAL random_page_cost = 1.1` in the same transaction.

| Scope | Statement | Batch | Plan |
|---|---|---|---|
| S1 | 0.019 ms | 0.39 ms | `company_created_idx` |
| S2 | 0.025 ms | 0.41 ms | `company_created_idx` |
| S3 / S10 (post-seed data, so both have matches) | 0.2 ms / 0.09 ms | 1.0 ms / 0.61 ms | `activity_created_at_idx` (hit 108) |
| S4 | 0.8 ms | 2.2 ms | trigram bitmap |
| S5 / S6 | 0.010 ms / 0.11 ms | 0.34 ms / 0.71 ms | `company_created_idx` |
| S7 | 1.3 ms | 1.6 ms | `company_created_idx` |
| S8 | 25 ms | 12 ms | `activity_created_at_idx` (hit 5,365, read 6,949) |
| S9 | 0.009 ms | 0.33 ms | `company_created_idx` |
| S11 | 111 ms | 66 ms | `company_created_idx` (hit 4,070, read 12,352) |

`SET LOCAL` in the service transaction limits the setting to this one statement group, so no other query changes. S11
(a deep page of a common search) is the weak scope: 12 ms → 66 ms. The window of 1,000 rows with a 5,000-match search
is the case where the trigram bitmap was already good.

### Retention delete with the new index

`DeleteOldActivityLogBatch` (1,000 rows per batch, cutoff after the oldest 200,000 rows). Run on the clone with
`logging_activities_company_created_idx` and without it. Each run: three `EXPLAIN (ANALYZE, BUFFERS)` of one batch
(rolled back), then 60 committed batches.

| | With the company index (7 indexes) | Without it (6 indexes) |
|---|---|---|
| `EXPLAIN ANALYZE` of one batch | 2.2 ms, buffers hit 5,075 | 1.9 ms, buffers hit 5,031 |
| Inner select | `Index Only Scan` on `company_created_idx` with skip scan (`Index Searches: 2`, `Heap Fetches: 1000`, hit 75) | `Index Scan` on `created_at_idx` (hit 31) |
| 60 batches, 60,000 rows | 158 ms in total | 88 ms in total |
| Time per batch (min / median / p90 / max) | 1.3 / 2.6 / 3.4 / 7.9 ms | 1.1 / 1.4 / 2.0 / 2.7 ms |

1. [Certain] The new index adds about 1.2 ms per batch of 1,000 rows (2.6 ms against 1.4 ms median). A cleanup of
   1,000,000 old rows (1,000 batches) takes about 2.6 s instead of 1.4 s of delete time. This closes the open row of
   `data.md` → Delete strategy: the cost is small and the batch plan stays an index plan.
2. [Likely] With the new index, the planner picks the inner select from `company_created_idx` and the batch takes the
   rows in company order, not oldest first. The cutoff guard in the DELETE keeps this correct. This test did not
   measure the effect of dead index entries after many batches or autovacuum.

### Recommendation

[Likely] Take option (a), with `SET LOCAL plan_cache_mode = force_custom_plan` in the read transaction, and add
`SET LOCAL random_page_cost = 1.1` only if ARC accepts the S11 loss. The reasons:

1. [Certain] (a) is the only variant that does not depend on table statistics for the empty and the small company
   (0.4 ms for S1 and S2, against 364 ms and 77 ms). It does not touch any index, any other module, or the plans of the
   all-companies reader.
2. [Certain] (a) alone leaves S3 and S8 slow (376 ms per statement). These are filters that match no row, or very
   few rows, in a dense company. [Likely] Real data correlates less than this data set, so these cases are rarer, but
   the cost is the full `created_at_idx` read, and a reader can ask for it.
3. [Certain] `random_page_cost = 1.1` with (a) fixes S8 (386 ms → 12 ms batch) and S10 (7.1 ms → 0.61 ms), and costs
   54 ms on the S11 deep page of a common search (12 ms → 66 ms). [Menebak] A statement timeout on the list route would cap the rest, but this was not measured.
4. [Certain] Do not use b1, b2, b4, or b5. b1 makes S4 about 600 times slower (1.1 ms → 684 ms). b5 makes the
   all-scope page about 7,000 times slower (0.02 ms → 149 ms). b2 and b4 change nothing.
5. [Certain] The retention delete cost of the new index is small (+1.2 ms per 1,000 rows). Keep the index.

What (a) changes in the design: `data.md` says "one statement, never a loop in Go" for the scoped list. (a) is a loop
of at most "number of companies of one reader" statements in one batch. ARC must decide that line. The count
statements keep their single statement (constant array, company index, 0.007 ms).

Not measured here: a `search` term that matches most rows, a cold cache, parallel load, a reader with many companies
(for example 50), and the effect of `random_page_cost` on the other modules.
