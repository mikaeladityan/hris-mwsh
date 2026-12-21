# 0022 One runtime list envelope: `zPaginated`

Status: Accepted (2026-11-29; superseded by [ADR 0032](0032-openapi-contract.md) on 2026-12-21; T13; proposed 2026-11-29, branch `refactor/zpaginated-list`; plan
`docs/plans/2026-11-29-zpaginated-list.md`, issue #537, milestone #46).
Module docs: none (contract hygiene across modules; no endpoint, screen, or data change).
Requirements: the plan → `## Discovery` (BR1–BR7, AC1–AC10).

## Context

- `PaginatedResponse<T, Q>` (`packages/shared/src/types.ts:1`) is a type only. The web parses list
  responses at runtime, so `packages/shared/src` holds 35 hand-written list schemas
  (inventory 2026-11-29, plan → Discovery F1).
- 22 of them are exactly `{ items, total, page, take, query }`. 10 add fields (for example
  `group_counts`, `period_finalized`, `total_capped`). 6 echo no `query`. 3 are `.strict()`.
- Paging numbers use three styles: `nonnegative()/positive()`, `min(0)/min(1)`, and bare `.int()`
  (4 inventory stock lists). Four local helpers build the same envelope: `prodevListShape`,
  `recipePaginationFields`, `pageInfo` (item issuance), and `PagingSchema` (purchase tracking).
- Nine exports use the name `ResponseList<F>Schema` or `Response<F>ListHistorySchema`. H01 says
  "No `ResponseList<F>Schema`" (`.agents/skills/backend-dev-flow/references/rules/api.md:65`).
- The integration API (`packages/shared/src/integration/**`) has 4 page envelopes (strict, no
  `query`, `items.max(MAX_TAKE)`, a `superRefine`) and 2 cursor envelopes
  (`integrationCatalogPageOf`). External clients read them.
- `outlet/view` (`rows`) and `outlet/safety-stock` (`data`) are paged reports with another item key.
- Google AIP-132: a List method returns one named response message per resource, with the items and
  the paging fields.

## Decision

### 1. One helper

`packages/shared/src/lib/paginated.ts` exports `zPaginated`:

```ts
zPaginated(item)          // z.object({ items: z.array(item), total, page, take })
zPaginated(item, query)   // the same, plus `query`
```

`total` is `z.number().int().min(0)`. `page` and `take` are `z.number().int().min(1)`. The object is
not strict. A list with a different shape derives from the helper:

- Extra fields: `zPaginated(item, query).extend({ ... })`.
- A strict list: `.strict()` after the helper (or after `.extend()`).
- A take cap: `.extend({ take: z.number().int().min(1).max(100) })`.
- A refine on a parent object stays on the parent (`outlet/upload`).

The overload without `query` serves the six lists that echo no query today. Adding `query` to them
would change six services and the wire. That is not part of this refactor.

### 2. Names

Each list keeps one named export pair per resource: `Response<F>ListSchema` and
`Response<F>ListDTO = z.infer<…>`. The nine names that break H01 are renamed:
`ResponseList<F>` → `Response<F>List` (8, RM buffer and prodev), and
`ResponseRmNoteListHistory` → `ResponseRmNoteHistoryList`. Every consumer in `apps/api` and
`apps/web` moves in the same PR (H06). Other existing names stay (H01 → existing names stay).

### 3. Scope limits

- The integration envelopes stay as they are. They are a separate, versioned contract for external
  clients (strict, `items.max`, no `query`). The new gate lists them as permanent exceptions.
- `rows` and `data` reports stay. A rename of the item key is a wire break.
- `PaginatedResponse<T, Q>` stays as the type for lists without a runtime schema (about 24 item
  types). A type test proves that `z.infer` of `zPaginated(item, query)` fits it.
- No new list schema for those 24 item types. That is new contract surface, not debt removal.

### 4. Gate

A new `packages/shared` convention check, R014 `list-envelope`, fails a `z.object({ ... })` literal
in `packages/shared/src` (tests and `*.frozen.ts` excluded) that has the keys `items` and `total`.
It also fails an exported object literal or function that returns the keys `items`, `total`, and
`page` outside `lib/paginated.ts` (a local paging helper such as `prodevListShape`).
`packages/shared/scripts/conventions/r014-baseline.ts` lists
every current hand-written envelope and local helper when the gate lands. Each migration
removes its rows in the same commit; a stale row fails. At the end only the 4 integration page
envelopes remain, each with a reason. A planted hand-written envelope
must fail the gate (L348).

H01 changes from "Target (decided 2026-11-29, not built)" to a required rule: a paged list response
schema is `zPaginated(...)`, or a derivation of it.

## Consequences

- One definition of the paging numbers. The 4 inventory lists get `min(0)`/`min(1)`. The API never
  returns a page below 1 or a negative total, so valid responses still parse (AC5).
- Four local helpers go away.
- The rename touches about 25 API files (services, routes, tests) and 3 web files.
- The integration envelopes and the `rows`/`data` reports keep their own shape. The gate names them.

## Rejected options

- Keep the hand-written schemas and add only a type test: the copies keep drifting (strict here,
  no query there). Rejected.
- Make every list echo `query`: wire change in six services. Rejected for this refactor.
- Migrate the integration envelopes: risk for external clients for no internal gain. Rejected.
- One PR per module (issue text): the user chose one PR for #537 (2026-11-29).
