# Activity log — data

Schema source: `apps/api/migrations/00001_hris_init.sql` (table `logging_activities`, later changes in `00011_logging_activities_company.sql` and `00012_logging_activities_company_idx.sql`) and `apps/api/internal/modules/activitylog/queries.sql`.
Latest migration: `20261125103308_logging_activities_trgm` adds the two GIN trigram indexes (plan `docs/plans/2026-11-25-large-data-benchmark.md`, Amendment 1).

## Model

| Prisma model (table) | Purpose | Index | Status |
|---|---|---|---|
| `LoggingActivity` (`logging_activities`) | One append-only row per mutation: `email`, `activity`, `description`, `created_at` | `[created_at]` (serves the retention delete), `[email, activity]`, `[activity, created_at]`; GIN `gin_trgm_ops` on `description` and on `email` for the `contains` search filters (plan `docs/plans/2026-11-25-large-data-benchmark.md`, Amendment 1, BR14) | implemented |

## Delete strategy (D11)

| Model | Strategy | Archive / retention | Reason | Status |
|---|---|---|---|---|
| `LoggingActivity` | Hard delete of rows with `created_at` older than 365 days, by the daily job, in batches of 1000 by `id` | 365 days rolling | User decision 2026-11-24; UU PDP Pasal 43(1)(a); PCI DSS 10.5.1 (12 months) | implemented |
| `LoggingActivity` | Manual clean: hard delete of rows older than N days, N >= 365 | – | BR5 | implemented |
| `LoggingActivity` | Full truncate twice a year (`TRUNCATE ... RESTART IDENTITY`) | – | Broke the audit trail | removed |

## Data rules

- Each batch reads at most 1000 `id` values with `created_at < cutoff`, then deletes
  `where id in (...) and created_at < cutoff`. The guard repeats in the delete (pattern of
  `auth/cleanup/cleanup.service.ts:11-25`).
- The cutoff is computed once per run: `now − 365 days`. A row written during the run is newer than the cutoff.
- The `id` sequence is never reset. A gap in `id` shows deleted rows.

## List read rules (implemented, `2026-11-25-activity-log-bounded-count`)

- Order: `created_at desc, id desc`. `id` is the unique tie-breaker (D10).
- Count: `count` with the same `where` as the rows. Without `search` or `email`, it has `take: MAX_LIST_WINDOW + 1`, so Postgres reads at most 10,001 matching rows. With `search` or `email`, it has no `take`: the trigram bitmap scan reads every match, as before this change. Reason: Prisma renders `take` as `ORDER BY id LIMIT`, and that order makes the planner scan the primary key (T14, `docs/benchmarks/2026-11-25-activity-log-bounded-count/plans/count-variants.out`).
- No new index. The T14 plan check passed (`docs/benchmarks/2026-11-25-activity-log-bounded-count/plans/plan-check.out`). Measured plans at 5,000,000 rows: without a filter, and with `activity` or a date range, `[created_at]` or `[activity, created_at]` gives `created_at` order, and an Incremental Sort orders `id` inside each equal `created_at` group. With `search` or `email`, the GIN trigram bitmap scan returns rows in no order, so a top-N Sort over the matched rows runs before and after this change.
- The plan check runs EXPLAIN (ANALYZE, BUFFERS) on the 5,000,000-row benchmark data for six filter groups: none, `activity`, date range, `activity` + date range, `search`, `email`. Each group runs with the old order (`created_at desc`) and the new order (`created_at desc, id desc`). A new full Sort over more than 10,000 rows that the old order does not have fails the check (README SOP D02).

## Delta: company access scope (implemented, design 2026-12-22, branch `feature/company-access-scope`)

Rules: [README → Delta](README.md#delta-company-access-scope-discovery-2026-12-22-branch-featurecompany-access-scope-tier-full)
(BR-L1 to BR-L9). The goose files in `apps/api/migrations/` are the schema source; the sections above that cite Prisma
describe the old schema. Every item here is `implemented`.

### Tables

| Table | Change | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `logging_activities` | New column `company_id` (text, nullable, no default). A NULL value means "no company" (BR-L2) | none. **No foreign key** to `companies` (see Data rules) | new `(company_id, created_at DESC, id DESC)` | two goose files, next numbers after `00010`: `<NNNNN>_logging_activities_company.sql` (the column) and `<NNNNN+1>_logging_activities_company_idx.sql` (the index, `-- +goose NO TRANSACTION`) | implemented |

| Existing index | Used by | Status |
|---|---|---|
| `logging_activities_created_at_idx`, `(activity, created_at)`, `(email, activity)`, two GIN trigram | the all-companies reader and the retention delete (unchanged) | implemented |

### Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `InsertActivity` (exists) | `Log`, `LogTx`, `LogFor`, `LogAs`, `LogAsTx` | Writes `company_id` NULL (untagged, fail closed) | implemented |
| `InsertActivityForCompanies` (new) | `LogCompanies`, `LogTxCompanies`, `LogAsTxCompanies` | One statement: `INSERT ... SELECT unnest(@company_ids::text[])` with the same email, activity, and description. No loop (N+1). An empty array writes one untagged row through `InsertActivity` | implemented |
| `ListActivityLogs`, `CountActivityLogs`, `CountActivityLogsCapped` (exist) | the all-companies reader | Unchanged text. `ListActivityLogs` adds a `LEFT JOIN companies` for `company_code` (at most 500 rows per page) | implemented |
| `ListActivityLogsScopedBranch` (new, replaces `ListActivityLogsScoped`), `CountActivityLogsScoped`, `CountActivityLogsCappedScoped` (new) | a reader without the all-companies scope | The list runs **one statement per company** of the reader scope: `SELECT id, created_at ... WHERE company_id = @company_id AND <filters> ORDER BY created_at DESC, id DESC LIMIT <window>`. A branch returns the key columns only, so a deep page holds small rows in memory (S22). The page rows, with `company_code`, come from one read, `ListActivityLogsByIDs` (new; at most 500 ids, taken from the branches only, so no row outside the scope shows). The statements go in one `pgx.Batch` inside one read transaction that starts with `SET LOCAL plan_cache_mode = force_custom_plan`. Go merges the per-company windows in the total order `created_at DESC, id DESC` (the unique id ends the order, so a page boundary never repeats or skips a row), then cuts `skip` and `take`. `<window>` is `skip + take` and at most 10,000 (ADR 0013). The count uses `company_id = ANY(@company_ids)` and the same bounded `LIMIT 10001` rule (BR8) | implemented |

The scoped list is a separate query because the shape would slow the all-companies reader, which keeps its plan
(AC-L6, D02). A scope with an empty `company_ids` returns an empty page without a query. A company with no row returns
no row from its statement and does not change the merge.

**Decision D02-A (2026-12-23, ARC).** The lateral single statement failed the plan check: for an unknown lateral
parameter the planner scans `logging_activities_created_at_idx` and filters by company (364 ms for an empty company and
1.1 s for three companies at 5,000,000 rows; `docs/benchmarks/company-access-scope.md`). The fix is the per-company
statement above. A constant company id lets the planner read the real selectivity: 0.42 ms for an empty company and
0.40 ms for a 100-row company (benchmark section Fix options, option (a)). `force_custom_plan` keeps the plan custom
from the 6th execution on.

- **Why this is not N+1 (D03).** The number of statements is bounded by the company list of the reader, not by the
  number of rows. All statements go in one `pgx.Batch`, so the cost is one round trip. A reader holds a small
  list of companies; a list that grows with the data is not allowed.
- **Rejected.** `random_page_cost` (global, and S11 gets slower), `n_distinct` (S4 684 ms), a statistics target and a
  second partial index (no plan change), and dropping `created_at_idx` (the all-scope page takes 149 ms).
- **Accepted residual risk.** A filter that matches no row (or very few rows) inside a dense company still reads the
  whole `created_at_idx`: about 376 ms per statement at 5,000,000 rows (benchmark scopes S3 and S8). The
  planner assumes `company_id` and `activity` are independent. AB-L6 keeps the count bounded; this cost is bounded by
  one scan per request and is accepted until real data shows otherwise.
- **Paging.** The contract keeps `page` and `take`. The merged order is the keyset order `created_at DESC, id DESC`, so
  consecutive pages never overlap. The branch limit is `skip + take`, which ADR 0013 caps at 10,000 rows per company.
  A branch returns the keys only (`id`, `created_at`), so the merge holds small rows: at most companies × 10,000 keys.
  One more read (`ListActivityLogsByIDs`, at most 500 ids) loads the page rows and the company code (S22, security review of T20).

### Normalization

No new table. `company_id` is a copy of the company of the action at write time. It is a stored derived value on purpose:
an audit row must not change when a list or a company changes later (BR-L1).

### Delete strategy (D11)

No change. The daily job and the manual clean delete by `created_at` and `id` only, for every company (BR-L6). The new
index adds write cost to the delete batches; the plan check measures it.

### Data rules

- **No foreign key** from `company_id` to `companies`. A foreign key with `RESTRICT` would block the deletion of a
  company for 365 days. `SET NULL` would update many rows of the largest table and turn them into untagged rows. A company
  cannot be deleted while an account or employee holds it (`account_companies` and `employees` are `RESTRICT`), so a
  dangling id appears only for a company that no scope holds. Such a row is then visible to the all-companies reader only,
  with an empty `company_code`.
- No CHECK on the column. The value comes from the server, from the company of the action (L261: the grep of the goose
  files shows no CHECK on `logging_activities`).
- Writers of the table, per L137: `apps/api/internal/platform/activity/activity.go` and test fixtures that insert rows by
  SQL (`modules/*/…_test.go`, `platform/db/db_test.go`). The column is nullable, so every fixture keeps working. No
  script or seed writes the table.
- **Index build.** `CREATE INDEX CONCURRENTLY` cannot run inside a transaction, so the index lives in its own goose file
  marked `-- +goose NO TRANSACTION` (goose docs, <https://github.com/pressly/goose#no-transaction>). The repo has no such
  file yet; the plan verifies that the pinned goose version and `cmd/migrate` run it. `ADD COLUMN` with no default is a
  metadata-only change. Fallback if the repo cannot run a no-transaction file: a plain `CREATE INDEX` in a maintenance
  window; the plan asks the user first.
- **Plan check (D02).** The plan runs `EXPLAIN (ANALYZE, BUFFERS)` on the 5,000,000-row benchmark data for six filter
  groups (none, `activity`, date range, `activity` and date range, `search`, `email`) and for scopes of one and of three
  companies, against the new scoped queries. A plan that adds a full Sort over more than 10,000 rows fails the check and
  goes to the user (README SOP D02). The all-companies reader reruns the old plan check: its plans must not change.
