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
