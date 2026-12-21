# 0013 List window (end row)

Status: Accepted (2026-11-25, branch `bugfix/bound-list-page-offset`; plan
`docs/plans/2026-11-25-bound-list-page-offset.md`, issue #443).
Module docs: none (platform change). Requirements: the plan → `## Discovery` (BR1–BR7, AC0–AC15).

## Context

List queries bound `take` (100 or 500) but not `page`. `GetPagination`
(`apps/api/src/lib/utils/pagination.ts:1-9`) and several raw SQL readers compute the offset
`(page - 1) × take` with no upper bound. PostgreSQL computes every skipped row
([LIMIT and OFFSET](https://www.postgresql.org/docs/current/queries-limit.html)). The
development database runs with `statement_timeout = 0` (disabled). Elasticsearch caps
`from + size` at 10,000 by default for the same cost reason
([index.max_result_window](https://www.elastic.co/docs/reference/elasticsearch/index-settings/index-modules)).

Facts that shape the decision (2026-11-25):

- 78 exported `Query*` schemas in `packages/shared/src` have `page`; each has `take`. 11 already
  carry an object refinement. Three keep `page` and `take` optional without a default, and the
  service applies `take ?? 25`: `QueryForecastSchema`, `QueryForecastRmSchema`, `QueryRmNoteHistorySchema`.
- Zod 4.6.7: `.extend()`, `.safeExtend()`, and `.shape` work on a refined object.
  `.pick()`, `.omit()`, and `.partial()` throw on it. Callers on list query schemas:
  `forecast.route.ts` (`QueryForecastSchema.pick`), `rm-forecast.route.ts`
  (`QueryForecastRmSchema.pick`, `QueryRmPlanningSchema.pick`), `inventory/fg/fg.route.ts`
  (`QueryFGSchema.pick`), `supplier.route.ts` and `fragrance.route.ts` (`.omit({ page, take })`),
  the RBAC response meta (`QueryRoleSchema`, `QueryDivisionSchema`, `QueryRbacAccountSchema`
  `.partial()`), `po-list.schema.ts` (`QueryPurchaseOrderSchema.omit`), and
  `safety-stock-preferences.ts` (`QueryOutletSafetyStockEchoSchema.pick`). Most of them drop
  `page` and `take`.
- 26 web routes pass a shared `Query*` schema to `validateSearch`.
- The web computes the page count in two places (`data-table-pagination.tsx:31`,
  `data.tsx:177`). Four infinite queries repeat one next-page rule (`po.queries.ts:53,68`,
  `channel.queries.ts:16`, `stock-opname.queries.ts:38`).

## Decision

One list window for every list query, owned by `packages/shared/src/lib/boundary.ts`. The list
window is the end row of a page: `page × take` = the offset `(page - 1) × take` plus the `take`
rows the page reads. It is the Elasticsearch `from + size`. The bound caps the rows Postgres
computes for one request (skipped plus returned), not the offset alone.

| Name in `boundary.ts` | Meaning |
|---|---|
| `MAX_LIST_WINDOW = 10_000` | The largest end row `page × take` a list query accepts (BR1) |
| `LIST_WINDOW_MESSAGE = "Halaman melebihi batas data"` | The issue message, path `["page"]` (BR4) |
| `withListWindow(schema, { defaultTake? })` | Adds the window check to an object schema. It reads `(page ?? 1) × (take ?? defaultTake)`. A schema with optional `take` passes the service default (25 for forecast lists and RM work orders, 20 for RM note history) |
| `maxListPage(take)` | `max(1, floor(MAX_LIST_WINDOW / take))` |
| `listPageCount(total, take)` | `min(max(1, ceil(total / take)), maxListPage(take))` |
| `isListWindowCapped(total, take)` | `true` when `ceil(total / take) > maxListPage(take)` |
| `nextListPage({ page, take, total })` | `page + 1` while `page × take < total` and `(page + 1) × take ≤ MAX_LIST_WINDOW`; else `undefined` |

1. **Contract.** Every exported `Query*` schema with `page` is the result of `withListWindow`.
   The integration API schemas use it too; their `INT32_MAX` window check is removed (Q4). A
   schema that a caller derives with `.pick`, `.omit`, or `.partial` exports its unrefined
   fields as `Query<Name>FieldsSchema`. `Query<Name>Schema = withListWindow(Query<Name>FieldsSchema)`.
   The caller derives from the fields schema. A derived schema that keeps `page` calls
   `withListWindow` again.
2. **Gate (machine).** A `@hris/shared` test (`packages/shared/src/lib/list-window.gate.test.ts`)
   scans every exported object schema whose shape has `page` and `take`, whatever its name
   (`*FieldsSchema` and response schemas are named exceptions), and asserts that a window check is attached. The helper records each check object it
   creates (one per `defaultTake`), so the test compares identity and needs no fixture per
   schema. A new list schema without the helper fails the gate (BR3, AC7). Probe 2026-11-25
   (Zod 4.6.7): `schema.check(sharedCheck)` keeps the `ZodObject` type and `.shape`;
   `_zod.def.checks` holds the same object; `.extend()` keeps it.
3. **API.** No change to `validate()` or `GetPagination`. `validate("query", …)` already maps
   the issue to 422 `VALIDATION_ERROR` (`validator.ts:7-19`). A route that already passes a status
   (`validate("query", schema, 400)`, for example `rm-forecast.route.ts`) keeps it (H06). A route that derives a list query
   with `page` wraps it with `withListWindow`; its route test proves 422 (AC9).
4. **Web.** `DataTablePagination` and `DataTable` read `listPageCount`. When
   `isListWindowCapped` is true, the pagination area shows the muted text of BR7. The four
   infinite queries use `nextListPage`. `validateSearch` keeps the shared schemas. A hand-edited
   URL above the window shows the route error state; the UI never builds such a URL.
5. **Database.** No code change. The plan's Rollout note records the development value `0`
   and the server action `ALTER ROLE <api role> SET statement_timeout = '<value>'` (BR6).

## Alternatives

| Option | Cost | Risk | Why not |
|---|---|---|---|
| **A. Window in each shared query schema (chosen)** | About 60 schema files, 11 derived callers, one gate test | `.pick/.omit/.partial` throw if a caller uses the refined schema; the gate and typecheck show it at once | — |
| B. Check in `validate("query")` and `GetPagination` only | Two files | The contract does not state the rule. The web cannot share it. Three schemas leave `take` to the service, so `validate` cannot compute the window. Raw SQL readers skip `GetPagination` | Misses paths; breaks BR3 |
| C. Fixed `page` maximum per field | One helper, no refinement | `take=1` and `take=500` get the same page limit, so the cost is not bounded | Rejected by Q2 |

## Consequences

- Rows above 10,000 in one list need a search, a filter, or a sort. Export keeps its own cap (S18).
- When `take` does not divide 10,000 (for example 30), the last reachable row is
  `maxListPage(take) × take` (9,990). The BR7 text still names 10,000.
- New list schemas must use `withListWindow`; the gate enforces it. `backend-dev-flow`
  (`rules/api.md`, `rules/owasp.md` API4) and `backend-endpoint` gain the rule in this branch.
- Deep paging, cursors, and exact counts stay in #441.
