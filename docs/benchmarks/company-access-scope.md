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
