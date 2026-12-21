# Frontend routes — list loading modes, route side

Rules: FD04, FD05, FU04.

One owner each:
- Table side (`DataTable` props, `loadMore`, sentinel, `maxPages`, virtual rows):
  `frontend-ui/references/data-table.md` → One core, three modes.
- Infinite query options (`feed`, `nextListPage`): `frontend-api-client/references/client.md` → Infinite query.
- Route code for each mode: `templates/list-route.md`.

This file holds the route-side facts only.

## Endpoint contract

- The API list endpoint is offset-based: `page` and `take` in the query, the list shape of the contract
  (`items`, `total`, `page`, `take`, `query`) in the response. One endpoint serves all modes.

## Route side per mode

- Mode 1: `page` and `take` live in the URL. `setPage` and `setPageSize` come from the table
  state hook (`search-state.md`). A page size change resets `page: 1`.
- Mode 1: `take` has a maximum in the shared query schema (for example 500). The page-size
  options never pass it.
- Modes 2 and 3: `stripSearchParams(["page", "take"])` removes both keys from the URL (FD04).
  A reload starts at page 1.
- Modes 2 and 3: the loader prefetches the first page with `infiniteQuery(...)` and the feature
  `feed` options. The key nests under the feature root key, so one root invalidation covers it (FD05).
