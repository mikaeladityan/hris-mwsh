# 0026 Paged list take 1–500, default 25

Status: Accepted (2026-12-04, implemented on branch `bugfix/warehouse-stock-page-size`; plan
`docs/plans/2026-12-04-datatable-page-size-cap.md`, issue #694).
Module docs: deltas in prodev, act-as, warehouse (access-scope, stock-opname), forecast
(anchor-group, buffer). Requirements: the plan → `## Discovery` (BR1–BR6, AC1–AC9).

## Context

- The `DataTable` page-size select offers 10/25/50/100/250/500 by default
  (`apps/web/src/components/ui/table/data-table-pagination.tsx:30`).
- 13 paged lists cap `take` at 100 in `@hris/shared`. A choice of 250 or 500 there throws in the
  route `validateSearch`, resets the QC filters, or returns 422 (issue #694 and the audit in the
  plan → Codebase findings).
- The Forecast lists already take 1–500 (`packages/shared/src/forecast/forecast.schema.ts:62`,
  user decision 2026-11-11 in `docs/modules/forecast/README.md:80`).
- The user decided on 2026-12-04: every paged list takes 1–500 with default 25, with the query
  optimized for 500 rows.
- No shared `take` primitive exists in `packages/shared/src/lib/boundary.ts`. `GetPagination`
  does not clamp (`apps/api/src/lib/utils/pagination.ts:1`), so the schema is the only cap (D10).

## Decision

### 1. One shared take field

`packages/shared/src/lib/boundary.ts` exports `LIST_TAKE_MAX = 500`, `LIST_TAKE_DEFAULT = 25`,
and `zListTake`: `zQueryNumber` piped to an integer 1–500 with default 25 and Indonesian
messages. Each list below uses `zListTake` and keeps `withListWindow` (ADR 0013: at take 500 the
last page is 20). A response schema with `take` `.max(100)` changes to `.max(LIST_TAKE_MAX)`.
A value above 500 stays a `VALIDATION_ERROR` with status 422. The anchor group list keeps its route-level status 400 (`anchor-group.route.ts:17`, `validate("query", ..., 400)`; unchanged).

### 2. Lists in scope

| List | Query schema (`packages/shared/src/`) | Before → after |
|---|---|---|
| Warehouse stock | `warehouse/stock/stock.schema.ts` (query and response) | 1–100, 25 → 1–500, 25 |
| Outlet stock summary and detail | `outlet/stock/stock.schema.ts` (shared field; detail response) | 1–100, 25 → 1–500, 25 |
| Stock Opname list | `warehouse/stock-opname/stock-opname.schema.ts` (`QueryStockOpnameSchema` only) | 1–100, 25 → 1–500, 25 |
| QC incoming, issue, handover | `qc/{incoming,issue,handover}/*.schema.ts` (list query only) | 1–100, 25 → 1–500, 25 |
| Forecast settings history | `forecast/settings/history.schema.ts` | 1–100, 25 → 1–500, 25 |
| Anchor group list | `forecast/rm/anchor-group.schema.ts` | 1–100 → 1–500, 25 |
| Buffer list | `forecast/rm/buffer.schema.ts` | 1–100 → 1–500, 25 |
| Prodev projection list and recommendation tab | a new list field next to `prodevPageFields` in `prodev/prodev.fields.ts` | 1–100, 20 → 1–500, 25 |
| Integration client list | `integration/client/client.schema.ts` (list only) | 1–100, 25 → 1–500, 25 |
| Act-as targets | `me/act-as/act-as.schema.ts` | 1–100, 20 → 1–500, 25 |

Out of scope: the Prodev option lookups (comboboxes, fixed takes 20–100), the Stock Opname item
query, the integration outlet-option search, and the integration API v1 cursor lists. The
`/user` list keeps cap 500 and changes its default 20 → 25, because the act-as table reads the
same URL `take` (`apps/web/src/features/user/components/index.tsx:77`).

### 3. Query cost at take 500 (BR5, D09, D10, S22, L132, L302)

| List | Change |
|---|---|
| QC handover | The list read selects only the columns the list row shows and computes `item_count` and `total_qty` without the detail graph. The detail read keeps `handoverInclude` |
| QC issue | The list read selects only the list columns and computes every list aggregate of today's mapper (`issued_qty`, `returned_qty`, `settled_qty`, `outstanding_qty`, `item_count`, `issue.service.ts:122`) from the item, return, and settlement rows, with the same status and type rules. The response stays the same. The detail read keeps `issueInclude` |
| QC incoming | The list read loads only the list fields. The coverage read passes the page `po_item_id` values as one array parameter (`= ANY(${ids}::<type>[])`), not one bind per id (L132) |
| QC issue, QC handover (count and page, Q1) | The category-scope filter `items: { every: { lot.incoming.po.supplier ∈ readable categories } }` (`issue.service.ts:319`, `handover.service.ts:374`) costs a hash anti-join over items, lots, incomings, POs, and suppliers (20–50 ms at 20k documents). When `readablePurchaseCategories(actor)` holds all three categories (FRAGRANCE, IMPORT, LOCAL; `is_system` included), the service omits that filter. It is a tautology then: `SupplierSource` is only LOCAL or IMPORT, `is_fragrance` is a non-null boolean, and every item → lot → incoming → PO → supplier relation is required (`schema.prisma`). An actor with one or two categories keeps the filter. The authorization result does not change (user decision 2026-12-04, QA Q1) |
| Stock Opname list | `loadListAccuracies` stays one `GROUP BY` per page. EXPLAIN the default sort `updated_at desc` and the `document_number` search |
| Prodev recommendation | `groupByRm` appends in place instead of a copy per push (linear, not quadratic) |
| Forecast settings history | No SQL change. EXPLAIN the `actor` search |
| Warehouse stock, outlet stock, integration client, act-as, anchor group, buffer, projection | No change needed: a fixed number of queries per request and no per-row read (audit); EXPLAIN only |

Index rule: EXPLAIN (ANALYZE, BUFFERS) the page query and the count query of each list at take
500, with each filter, search, and sort of that list, on the test database with the seeded
volume of its service test. Result (2026-12-04, plan ledger rows `explain T7` and `build T7`): migration
`20261204045617_paged_list_indexes` adds `stock_opnames(updated_at)`, `qc_incomings(created_at)`, and
trigram GIN indexes on `stock_opnames.document_number` and `forecast_config_histories.actor_email`.
Add an index migration when a plan shows a sequential scan or a
full sort on a table that grows with use (documents, stock, logs) for one of those inputs. A
small master table (for example integration clients) may keep a sequential scan; the ledger says why. The migration only adds indexes (no data change)
and runs `test:migration` on a disposable `_test` database. The EXPLAIN output goes into the
plan ledger. ERP has no statement-count helper (T09), so the N+1 review is by hand and recorded.

### 4. Web

- The `DataTable` default page sizes stay 10–500 (BR6). The screens of §2 drop their capped
  `pageLength` (anchor group, buffer, Prodev recommendation `PAGE_SIZES`, warehouse
  `STOCK_PAGE_SIZES`).
- `apps/web/src/lib/list-search.ts` exports `parseListSearch(schema, search)`: `safeParse`; on
  failure drop each top-level key that has an issue and parse again; then `schema.parse({})`.
  It replaces `parseStockSearch` (`$slug/index.tsx`) and the `.parse` or full-reset
  `safeParse` of the routes of §2 (BR4). A route that already falls back per field keeps it
  (`prodev/$id.tsx` → `parseProdevDetailSearch`, default 20 → 25).
- Web response checks with `take` `.max(100)` change to 500
  (`apps/web/src/features/forecast/settings/settings.service.ts:92`). Hard-coded default takes
  of the §2 lists change to 25.

## Consequences

- One field sets the cap and default of every paged list in §2. A later change edits one place.
- A user can read 500 rows per request on 13 more lists. The QC list reads get cheaper per row
  than today. Rate limits stay as they are (warehouse and outlet stock: 30 per 60 s).
- A 500-row page renders 500 table rows without virtualization. The list mode stays `paged`.
- Lists outside §2 keep their caps. A new paged list should use `zListTake`.

## Alternatives

- Cut the page-size choices to 100 on these screens: rejected by the user (2026-12-04,
  "kebutuhan listing hingga 500").
- A required `pageLength` prop on `DataTable`: not needed once every paged list accepts 500.
