# Activity log — data

Schema source: `apps/api/prisma/schema.prisma` → `LoggingActivity` (`logging_activities`), enum `LogActivities`.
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

## List read rules (implemented, [2026-11-25-activity-log-bounded-count](../../plans/2026-11-25-activity-log-bounded-count.md))

- Order: `created_at desc, id desc`. `id` is the unique tie-breaker (D10).
- Count: `count` with the same `where` as the rows. Without `search` or `email`, it has `take: MAX_LIST_WINDOW + 1`, so Postgres reads at most 10,001 matching rows. With `search` or `email`, it has no `take`: the trigram bitmap scan reads every match, as before this change. Reason: Prisma renders `take` as `ORDER BY id LIMIT`, and that order makes the planner scan the primary key (T14, `docs/benchmarks/2026-11-25-activity-log-bounded-count/plans/count-variants.out`).
- No new index. The T14 plan check passed (`docs/benchmarks/2026-11-25-activity-log-bounded-count/plans/plan-check.out`). Measured plans at 5,000,000 rows: without a filter, and with `activity` or a date range, `[created_at]` or `[activity, created_at]` gives `created_at` order, and an Incremental Sort orders `id` inside each equal `created_at` group. With `search` or `email`, the GIN trigram bitmap scan returns rows in no order, so a top-N Sort over the matched rows runs before and after this change.
- The plan check runs EXPLAIN (ANALYZE, BUFFERS) on the 5,000,000-row benchmark data for six filter groups: none, `activity`, date range, `activity` + date range, `search`, `email`. Each group runs with the old order (`created_at desc`) and the new order (`created_at desc, id desc`). A new full Sort over more than 10,000 rows that the old order does not have fails the check (README SOP D02).

## Delta: company access scope (planned, design 2026-12-22, branch `feature/company-access-scope`)

Rules: [README → Delta](README.md#delta-company-access-scope-discovery-2026-12-22-branch-featurecompany-access-scope-tier-full)
(BR-L1 to BR-L9). The goose files in `apps/api/migrations/` are the schema source; the sections above that cite Prisma
describe the old schema. Every item here is `planned`.

### Tables

| Table | Change | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `logging_activities` | New column `company_id` (text, nullable, no default). A NULL value means "no company" (BR-L2) | none. **No foreign key** to `companies` (see Data rules) | new `(company_id, created_at DESC, id DESC)` | two goose files, next numbers after `00010`: `<NNNNN>_logging_activities_company.sql` (the column) and `<NNNNN+1>_logging_activities_company_idx.sql` (the index, `-- +goose NO TRANSACTION`) | planned |

| Existing index | Used by | Status |
|---|---|---|
| `logging_activities_created_at_idx`, `(activity, created_at)`, `(email, activity)`, two GIN trigram | the all-companies reader and the retention delete (unchanged) | implemented |

### Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `InsertActivity` (exists) | `Log`, `LogTx`, `LogFor`, `LogAs`, `LogAsTx` | Writes `company_id` NULL (untagged, fail closed) | implemented |
| `InsertActivityForCompanies` (new) | `LogCompanies`, `LogTxCompanies`, `LogAsTxCompanies` | One statement: `INSERT ... SELECT unnest(@company_ids::text[])` with the same email, activity, and description. No loop (N+1). An empty array writes one untagged row through `InsertActivity` | planned |
| `ListActivityLogs`, `CountActivityLogs`, `CountActivityLogsCapped` (exist) | the all-companies reader | Unchanged text. `ListActivityLogs` adds a `LEFT JOIN companies` for `company_code` (at most 500 rows per page) | planned |
| `ListActivityLogsScoped`, `CountActivityLogsScoped`, `CountActivityLogsCappedScoped` (new) | a reader without the all-companies scope | Rows come from a top-N-per-company lateral read over `unnest(@company_ids)`, each branch `WHERE company_id = c.id AND <filters> ORDER BY created_at DESC, id DESC LIMIT <window>`, merged with `ORDER BY created_at DESC, id DESC LIMIT take OFFSET skip`. `<window>` is `skip + take` and at most 10,000 (ADR 0013). One statement, never a loop in Go. The count uses `company_id = ANY(@company_ids)` and the same bounded `LIMIT 10001` rule (BR8) | planned |

The scoped list is a separate query because the lateral shape would slow the all-companies reader, which keeps its plan
(AC-L6, D02). A scope with an empty `company_ids` returns an empty page without a query.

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
