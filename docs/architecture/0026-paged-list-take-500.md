# 0026 Paged list take 1–500, default 25

Status: Accepted (2026-12-04, issue #694).
Module docs: delta in act-as. Requirements: BR1–BR6, AC1–AC9 of the original plan.

## Context

- The `DataTable` page-size select offers 10/25/50/100/250/500 by default
  (`apps/web/src/components/ui/table/data-table-pagination.tsx`).
- Paged lists capped `take` at 100 in `@hris/shared`. A choice of 250 or 500 there threw in the
  route `validateSearch`, reset the list filters, or returned 422 (issue #694).
- The user decided on 2026-12-04: every paged list takes 1–500 with default 25, with the query
  optimized for 500 rows.
- No shared `take` primitive existed in `packages/shared/src/lib/boundary.ts`, so the schema is
  the only cap (D10).

## Decision

### 1. One shared take field

`packages/shared/src/lib/boundary.ts` exports `LIST_TAKE_MAX = 500`, `LIST_TAKE_DEFAULT = 25`,
and `zListTake`: `zQueryNumber` piped to an integer 1–500 with default 25 and Indonesian
messages. Each paged list uses `zListTake` and keeps `withListWindow` (ADR 0013: at take 500 the
last page is 20). A response schema with `take` `.max(100)` changes to `.max(LIST_TAKE_MAX)`.
A value above 500 stays a `VALIDATION_ERROR` with status 422.

### 2. Lists in scope

Every paged list. In HRIS today: the `/user` list (`packages/shared/src/user/user.schema.ts`) and
the act-as targets (`GET /me/act-as/targets`). The `/user` list changes its default 20 → 25,
because the act-as table reads the same URL `take`. Option lookups (comboboxes with a fixed
take) are out of scope.

### 3. Query cost at take 500 (BR5, D09, D10, S22, L132, L302)

- A list read selects only the columns the list row shows. It computes list aggregates in the
  same query, not one read per row (no N+1).
- A read that filters by the ids of one page passes them as one array parameter
  (`= ANY($1::<type>[])`), not one bind per id (L132).
- Index rule: EXPLAIN (ANALYZE, BUFFERS) the page query and the count query of each list at take
  500, with each filter, search, and sort of that list, on the test database with the seeded
  volume of its service test. Add an index migration when a plan shows a sequential scan or a
  full sort on a table that grows with use (documents, logs) for one of those inputs. A small
  master table may keep a sequential scan; the ledger says why. The migration only adds indexes
  (no data change). The EXPLAIN output goes into the plan ledger. The API has no
  statement-count helper (T09), so the N+1 review is by hand and recorded.

### 4. Web

- The `DataTable` default page sizes stay 10–500 (BR6). A screen does not cap its `pageLength`.
- `apps/web/src/lib/list-search.ts` exports `parseListSearch(schema, search)`: `safeParse`; on
  failure drop each top-level key that has an issue and parse again; then `schema.parse({})`.
  Every list route uses it in `validateSearch` (BR4, FD04).
- Web response checks with `take` `.max(100)` change to 500. Hard-coded default takes change
  to 25.

## Consequences

- One field sets the cap and default of every paged list. A later change edits one place.
- A user can read 500 rows per request. Rate limits stay as they are.
- A 500-row page renders 500 table rows without virtualization. The list mode stays `paged`.
- A new paged list uses `zListTake`.

## Alternatives

- Cut the page-size choices to 100 on these screens: rejected by the user (2026-12-04,
  "kebutuhan listing hingga 500").
- A required `pageLength` prop on `DataTable`: not needed once every paged list accepts 500.
