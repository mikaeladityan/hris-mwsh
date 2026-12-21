# Data Layer — Source

Code shapes for the shared transport and one example feature (`master/charge-category`). Every
example is taken from the real files. Read those files before you copy a pattern.

| File | Owns |
|---|---|
| `src/lib/api.ts` | `apiFetch`, `apiFetchBlob`, `ApiClientError`, `ApiOutcomeUnknownError`, `apiErrorCode`, `ApiEnvelope`, `AuthBridge`, `setAuthBridge`, `RequestOptions` |
| `src/lib/ssr.ts` | `isServer`, `backendOrigin()`, `forwardedCookieHeader` (isomorphic) |
| `src/lib/query.ts` | `MakeQueryClient()` defaults |
| `src/lib/api-client.ts` | `api = hc<AppType>("/")` typed Hono client (available; no feature uses it yet) |
| `src/lib/utils/error.ts` | `handleApiFormError`, legacy `FetchError` / `ResponseError` |
| `src/shared/store.ts` | `errorAtom`, `notificationAtom`, `authErrorAtom` |
| `src/features/master/charge-category/*` | Example service, queries, hooks, labels, picker |

Owned elsewhere: the auth bridge and session (`frontend-auth`), route loaders and URL state
(`frontend-route`), form schemas and converters (`frontend-forms`).

## Contents

- [Contract imports (`@hris/shared`)](#contract-imports-erpshared)
- [`src/lib/api.ts`](#srclibapits)
- [Service — `charge-category.service.ts`](#service--charge-categoryservicets)
- [Query factory — `charge-category.queries.ts`](#query-factory--charge-categoryqueriests)
- [Feature hooks — `use.charge-category.ts`](#feature-hooks--usecharge-categoryts)
- [Option lists and pickers](#option-lists-and-pickers)
- [Infinite query](#infinite-query)
- [Idempotency key (FS10)](#idempotency-key-fs10)
- [Mutation outcome states (FS12)](#mutation-outcome-states-fs12)
- [Update a loaded list after a save](#update-a-loaded-list-after-a-save)
- [Cross-feature invalidation](#cross-feature-invalidation)
- [Tests outline](#tests-outline)

## Contract imports (`@hris/shared`)

```ts
import type { PaginatedResponse } from "@hris/shared";
import type { PurchaseChargeBilledByDTO, PurchaseChargeTreatmentDTO } from "@hris/shared";
import {
    QueryChargeCategorySchema,
    type QueryChargeCategoryDTO,
    type RequestChargeCategoryDTO,
    type ResponseChargeCategoryDTO,
} from "@hris/shared/master/charge-category/charge-category.schema";
```

- `@hris/shared` exports `.` (`src/index.ts`) and `./*` (`src/*.ts`). The path mirrors the
  backend module tree.
- Request JSON DTOs use `z.input<>`. Query, Param, and Response DTOs use `z.infer<>` (the
  validated output). The shared file exports both the schema and the DTO type.
- Request numbers and booleans are strict `z.number()` / `z.boolean()`. Forms convert before
  the service call (FF04). URL values use `zQueryNumber` / `zQueryBool`. Response dates use
  `zDate` (accepts `Date` or an ISO wire string, outputs `Date`).
- `PaginatedResponse<T, Q>` = `{ items: T[]; total: number; page: number; take: number; query: Q }`.
- Enums come from `@hris/shared`. Never from `@/shared/types`, never a local copy.
- Param schemas stay in shared. The frontend never imports `ParamXSchema` or `ParamXDTO`.
- A list screen needs sort fields that the shared query schema lacks: `.merge()` a local sort
  schema in the FE schema file. This is the one allowed derivative, because `validateSearch`
  needs the full URL state. Never push UI-only sort fields up to shared.

Red flags — stop and fix:

| Found | Fix |
|---|---|
| Local `Request/Response/QueryXSchema` | Import it from `@hris/shared` (FT02, F005) |
| A local file that only re-exports shared | Delete it; import directly (FD01) |
| `ResponseXSchema.extend(...)` to "add missing fields" | Fix the shared schema (backend owner) |
| `.partial()` / `.pick()` / `.omit()` on a shared schema in a FE schema file | Inline `Partial<Omit<...>>` in the function signature |
| `export type RequestUpdateXDTO = ...` | Inline the derivative in the service or hook signature (FD01) |
| `z.input<>` for a Query or Param DTO | The shared contract must use `z.infer<>` |
| Raw `transform(Number)` for URL values | Shared `zQueryNumber` |
| Local `ResponseXListSchema` or `{ items }` wrapper | `PaginatedResponse<T, Q>`; options use the shared item schema array |
| `z.coerce.*` anywhere | Convert at the form boundary (FF04, F007) |

## `src/lib/api.ts`

Do not edit it per feature. The shape that services rely on:

```ts
export class ApiClientError extends Error {
    constructor(public readonly status: number, message: string, public readonly body?: unknown) {
        super(message);
        this.name = "ApiClientError";
    }
}

export interface RequestOptions extends Omit<RequestInit, "body"> {
    json?: unknown;                 // stringified; sets Content-Type
    formData?: FormData;            // upload; the browser sets the boundary
    searchParams?: Record<string, string | number | boolean | null | undefined>;
    isCurrent?: () => boolean;      // identity guard: false once the identity that asked is gone
    throwOnUnknownOutcome?: boolean; // S11 writes: a lost answer throws ApiOutcomeUnknownError (FS12)
}

export async function apiFetch<T>(path: string, options?: RequestOptions): Promise<T>;
export async function apiFetchBlob(path: string, options?: RequestOptions): Promise<Blob>;
```

Behavior (`requestWithAuth`):
1. Build the URL from `backendOrigin()` + `VITE_API_PREFIX` (default `/api/app`). On the server
   the origin is `API_URL` (default `http://localhost:3000`). In the browser it is
   `VITE_API_URL`; an empty value resolves through the Vite proxy.
2. Send `Accept: application/json`, `Authorization: Bearer <token>` from the bridge, and on the
   server the forwarded `Cookie` header. `credentials: "include"`.
3. On 401: `authBridge.refresh()` once, then retry once. A refresh 429 rethrows (no logout).
   A second 401 calls `authBridge.onAuthFail()`.
4. Non-2xx: read `message` from the JSON body (fallback `Request gagal (<status>)`), call
   `onAccountInactive` for 403 `Account is not active`, throw `ApiClientError`.
5. 2xx: return `payload.data` when the envelope has `data`, else the payload. 204 returns `null`.

The backend error body is `{ message, details?: [{ path, message }] }`. Check `res.ok`, never a
discriminator field.

## Service — `charge-category.service.ts`

```ts
import { apiFetch } from "@/lib/api";
import type { PaginatedResponse } from "@hris/shared";
import type { QueryChargeCategoryDTO, RequestChargeCategoryDTO, ResponseChargeCategoryDTO } from "@hris/shared/master/charge-category/charge-category.schema";

const BASE = "/master/charge-category";

export const list = (params: QueryChargeCategoryDTO = {}): Promise<PaginatedResponse<ResponseChargeCategoryDTO, QueryChargeCategoryDTO>> =>
    apiFetch<PaginatedResponse<ResponseChargeCategoryDTO, QueryChargeCategoryDTO>>(BASE, { searchParams: params });
export const detail = (id: number): Promise<ResponseChargeCategoryDTO> => apiFetch<ResponseChargeCategoryDTO>(`${BASE}/${id}`);
export const create = (body: RequestChargeCategoryDTO): Promise<ResponseChargeCategoryDTO> => apiFetch<ResponseChargeCategoryDTO>(BASE, { method: "POST", json: body });
export const update = (id: number, body: Partial<RequestChargeCategoryDTO>): Promise<ResponseChargeCategoryDTO> => apiFetch<ResponseChargeCategoryDTO>(`${BASE}/${id}`, { method: "PUT", json: body });
export const remove = (id: number): Promise<{ deleted: number }> => apiFetch<{ deleted: number }>(`${BASE}/${id}`, { method: "DELETE" });
```

- Use the method the backend route declares (`PUT` or `PATCH`). Read the route file, or
  `docs/modules/<module>/api.md` and the plan before the `be` track merges.
- An action without data returns `Promise<void>`. An export returns `Promise<Blob>` through
  `apiFetchBlob`; save it with `downloadBlob` from `@/lib/utils`.
- Always go through a service, never `apiFetch` in a component (FA02). The service is also the
  mock point for hook tests (FQ03).

## Query factory — `charge-category.queries.ts`

```ts
import { queryOptions } from "@tanstack/react-query";
import * as service from "./charge-category.service";
import type { QueryChargeCategoryDTO } from "@hris/shared/master/charge-category/charge-category.schema";

export const CHARGE_CATEGORY_KEY = "master.charge-category";
export const chargeCategoryQueries = {
    list: (params: QueryChargeCategoryDTO) => queryOptions({ queryKey: [CHARGE_CATEGORY_KEY, params], queryFn: () => service.list(params) }),
    detail: (id: number) => queryOptions({ queryKey: [CHARGE_CATEGORY_KEY, id], queryFn: () => service.detail(id) }),
};
```

The loader and the hook call the same factory with the same input, so the hook hits the cache
that the loader filled. `setupRouterSsrQueryIntegration` handles hydration. A conditional
single query spreads the factory: `useQuery({ ...xQueries.detail(id), enabled: !!id })` is
fine only when nothing calls `.refetch()` on it (next section).

## Feature hooks — `use.charge-category.ts`

READ — list and detail in one hook, gated with `skipToken`. `refetch` calls only the active
query:

```ts
export function useChargeCategory(params?: QueryChargeCategoryDTO, id?: number) {
    const validId = typeof id === "number" && Number.isFinite(id) && id > 0;
    const listActive = params !== undefined && !validId;
    const detailActive = validId && params === undefined;
    const list = useQuery({
        queryKey: chargeCategoryQueries.list(params ?? {}).queryKey,
        queryFn: listActive ? chargeCategoryQueries.list(params).queryFn : skipToken,
    });
    const detail = useQuery({
        queryKey: chargeCategoryQueries.detail(validId ? id : 0).queryKey,
        queryFn: detailActive ? chargeCategoryQueries.detail(id).queryFn : skipToken,
    });
    return {
        chargeCategories: list.data, chargeCategory: detail.data,
        isLoading: list.isLoading || detail.isLoading, isError: list.isError || detail.isError,
        isFetching: list.isFetching || detail.isFetching,
        refetch: async () => {
            if (listActive) await list.refetch();     // never refetch a skipToken query
            if (detailActive) await detail.refetch();
        },
    };
}
```

**Combined hook `refetch`.** At most one of the two queries is active (`isListActive`,
`isDetailActive` in `use.charge-category.ts`). A `refetch()` on a `skipToken` query sends no request.
The query then goes to the `error` state with `Missing queryFn` (`ensureQueryFn`). The combined
`isError` turns true. Refetch only the active query:
`refetch: async () => { if (isListActive) await list.refetch(); if (isDetailActive) await detail.refetch(); }`.

**Gotcha — `enabled: false` does not stop a manual `.refetch()`.** In TanStack Query v5,
`enabled` blocks only automatic fetches (mount, focus, interval). A combined hook exposes
`refetch` for both queries. With `enabled` gating, a "Refresh" click on the list also runs
`detail.refetch()` with an empty id (`detail(slug ?? "")`). That sends a stray `GET /<feature>/`
that returns 404, once per click. `skipToken` as `queryFn` blocks the request, but a manual
refetch of that query still sets its `error` state (bug above). So gate the query with
`skipToken` and gate the `refetch` call with the same condition. This happened in
`inventory/rm/use.rm.ts` and five mirror modules (`fg`, `suppliers`, `suppliers/fragrance`,
`outlet`, `warehouse`). Copy the gating of `queryFn` from `master/unit/use.unit.ts` and
`use.charge-category.ts`, and the `refetch` from the example above, not from those files.

WRITE — create and update:

Adapted from `use.charge-category.ts`: the toast text follows DS-W03, the source still says "berhasil".

```ts
export function useFormChargeCategory() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const invalidate = () => qc.invalidateQueries({ queryKey: [CHARGE_CATEGORY_KEY], type: "all" });

    const create = useMutation<ResponseChargeCategoryDTO, ApiClientError, RequestChargeCategoryDTO>({
        mutationKey: [CHARGE_CATEGORY_KEY, "create"],
        mutationFn: (body) => chargeCategoryService.create(body),
        onSuccess: () => {
            setNotif({ title: "Jenis Biaya PO", message: "Jenis biaya ditambahkan" });
            void invalidate();
        },
    });
    const update = useMutation<ResponseChargeCategoryDTO, ApiClientError, { id: number; body: Partial<RequestChargeCategoryDTO> }>({
        mutationKey: [CHARGE_CATEGORY_KEY, "update"],
        mutationFn: ({ id, body }) => chargeCategoryService.update(id, body),
        onSuccess: () => { setNotif({ title: "Jenis Biaya PO", message: "Jenis biaya diperbarui" }); void invalidate(); },
    });
    return { create, update };
}
```

ACTION — non-CRUD verbs (delete, status, bulk, restore). An action hook may set `errorAtom` in
`onError` when no form shows the error:

```ts
const remove = useMutation<{ deleted: number }, ApiClientError, number>({
    mutationFn: (id) => chargeCategoryService.remove(id),
    onSuccess: () => {
        setNotif({ title: "Jenis Biaya PO", message: "Jenis biaya dihapus" });
        void qc.invalidateQueries({ queryKey: [CHARGE_CATEGORY_KEY], type: "all" });
    },
    onError: (err) => setError({ message: err.message || "Gagal menghapus jenis biaya" }),
});
```

TABLE STATE and QUERY wrapper (full URL-state rules: `frontend-route`
`references/search-state.md`):

```ts
const ROUTE_ID = "/(application)/master/charge-category/";
const ROUTE_PATH = "/master/charge-category/";

export function useChargeCategoryTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = QueryChargeCategorySchema.parse(useSearch({ from: ROUTE_ID }));
    const patch = useCallback(
        (next: Partial<QueryChargeCategoryDTO>) =>
            navigate({ from: ROUTE_PATH, search: (prev: QueryChargeCategoryDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    const commitSearch = useCallback((value: string) => {
        void patch({ search: value.trim() || undefined, page: 1 });
    }, [patch]);
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);
    // sortBy / sortOrder; filters; queryParams via useMemo; setPage, setPageSize (resets page: 1)
    // Never `useState(search.search)` + `useDebounce` + effect: see frontend-route search-state.md
}

export function useChargeCategoryQuery(params: QueryChargeCategoryDTO) {
    const q = useChargeCategory(params);
    return { data: q.chargeCategories?.items ?? [], meta: q.chargeCategories, ...q };
}
```

`mutate` vs `mutateAsync`:
- `mutate(data, { onSuccess: () => close() })` for simple event handlers.
- `mutateAsync` inside try/catch when the caller awaits: a form submit that maps errors with
  `handleApiFormError`, or chained mutations (`const parent = await createParent.mutateAsync(...)`).
- Optimistic updates use `onMutate` only when the UI must feel instant. Roll back in `onError`.

## Option lists and pickers

A picker hook in its own file (`use.<feature>-picker.ts`, kebab-case leaf) loads one page of
options with a longer `staleTime`, then maps to `{ value, label, description }`:

```ts
const query = useQuery({ ...chargeCategoryQueries.list({ is_active: true, sortBy: "name", sortOrder: "asc", take: 500 }), staleTime: 5 * 60_000 });
```

- Explain in a comment why one page is complete (here: the server caps active categories at 200).
- Merge the options the record already carries, so a retired option never blocks an edit.
- `useActiveChannels` (`inventory/issuance/fg/use.issuance.ts`) is the existing small-catalog case. It loads
  active channels through the `channelQueries.all` infinite query of § Infinite query. `nextListPage` still bounds its pages.
  A screen may use it for a filter.
- A picker over a large list searches on the server and shows the first page (`rm-picker.tsx`).
- For list pagination, see `frontend-ui/references/data-table.md` → One core, three modes.
- A deliberate projection (selector fields only) uses the shared `ResponseXOptionDTO`. Parse
  `ResponseXOptionSchema.array()` at the service or query boundary.

## Infinite query

ERP pagination is `page` / `take` with a `total`. An infinite list derives the next page with `nextListPage`
(`inventory/issuance/channel/channel.queries.ts`):

```ts
all: (params: Omit<QueryIssuanceChannelDTO, "page"> = {}) =>
    infiniteQueryOptions({
        queryKey: ["inventory.fg.issuance.channel", "all", params],
        initialPageParam: 1,
        queryFn: ({ pageParam }) => channelService.list({ ...params, page: pageParam, take: 100 }),
        getNextPageParam: (lastPage) => nextListPage(lastPage),   // @hris/shared/lib/boundary (ADR 0013)
    }),
```

A list screen `feed` takes the query without `page` and `take`, and sets `take` itself
(`purchase/po/po.queries.ts`):

```ts
feed: (query: Omit<QueryPurchaseOrderDTO, "page" | "take"> = {}) =>
    infiniteQueryOptions({
        queryKey: purchasePoKeys.feed(query),   // nests under the feature root key (FD05)
        initialPageParam: 1,
        queryFn: ({ pageParam }) => poService.list({ ...query, page: pageParam as number, take: 25 }),
        getNextPageParam: (lastPage) => nextListPage(lastPage),
    }),
```

Read pages with `q.data?.pages.flatMap((page) => page.items)`. A table in mode 2 or 3
loads the next page through the `DataTable` `loadMore` prop. A card list (PO lists on mobile) uses
`LoadMoreStatus` and `useLoadMoreSentinel` (`frontend-ui` `references/data-table.md`).

## Idempotency key (FS10)

When the shared request schema has `idempotency_key`, the WRITE hook owns the key
(`useFormFGStockAdjust` in `features/inventory/fg/stock/use.stock.ts`):

1. `useState(() => crypto.randomUUID())` per hook instance.
2. A new key when the dialog opens (`open` goes from false to true).
3. A new key when the payload changes between attempts (compare a JSON key of the body without
   `idempotency_key`). A retry of the same payload reuses the key.
4. A new key after success.
5. The key goes in the JSON body as `idempotency_key`, as the shared schema declares.
6. Exception (FS12): while an outcome is uncertain, steps 2 and 3 do not apply. The pending key and payload stay
   until the outcome resolves or the user confirms the close. New code takes the key layer from
   `@/hooks/use-command-key` (key per payload, released on success or 409 `IDEMPOTENCY_CONFLICT`) instead of a copy.

## Mutation outcome states (FS12)

A write can commit while the answer is lost. Treat that answer as uncertain, never as a failure (ADR 0015). Reference
implementation: `useFormTrackingShipment` and the tracking shipment sheet.

| Piece | Where | Rule |
|---|---|---|
| Lost-answer error | `apiFetch` opt-in flag `throwOnUnknownOutcome: true` in `RequestOptions` (`@/lib/api`) | The service of an S11 write passes it. A rejected or aborted `fetch`, an unreadable 2xx body, or a session check that fails after the send throws `ApiOutcomeUnknownError` |
| Classifier | `@/lib/mutation-outcome` | Fail-safe (L308). Confirmed failure: only a 4xx with a body, or a 5xx with a domain code other than `INTERNAL_SERVER_ERROR`. Uncertain: everything else after the send (`ApiOutcomeUnknownError`, a 5xx without the envelope or with `INTERNAL_SERVER_ERROR`, a 4xx without a body, any non-`ApiClientError`) |
| Key layer | `@/hooks/use-command-key` | Key per payload; the same payload reuses it; release on success or `IDEMPOTENCY_CONFLICT` |
| Outcome layer | `@/hooks/use-command-outcome` | States, "Kirim Ulang" with the same key and payload, a refused changed payload while uncertain |

- **Identity at the send.** Pass an identity reader. The hook reads it inside `mutationFn`, right before `apiFetch`,
  and passes `isCurrent`. A mutation that waited offline (`networkMode` `online`) must not go out as another account:
  the backend scopes the key per actor, so it would run as a new command.
- **Resend rejections.** List per command the error codes that the server raises after its replay check and nothing
  before it. Only those unlock the form (L305). These keep the outcome uncertain: a 429, a 401/403/404, a 409 `IDEMPOTENCY_CONFLICT`, and a 5xx.
  The generic 422 `VALIDATION_ERROR` also keeps it uncertain, because the route validator raises it too.
  So does a 400 outside the post-replay list. Prove each listed code by its
  throw sites, not by a module-wide grep (review r3 F10 of the reference plan).
- **Refresh after the commit.** Never return or await a refresh in `onSuccess`: a rejected `onSuccess` promise turns
  the committed mutation into `error`. Refresh after `mutateAsync` resolves. A refresh is fresh only when each target
  query ends in `success` with new data from a fetch this refresh started (L306). `refetchQueries` resolves for a
  paused query, so a paused read counts as failed. A failed refresh shows the saved-but-stale notice on the screen that stays. Refresh only the reads that stay mounted after the dialog or sheet closes; an unmounted read is cancelled and counts as failed (L547).
- **Owner of the pending attempt.** Keep the pending payload and key in the component that stays mounted while the
  data hides (a route component above its terminal-read switch), in React state only. No Web Storage, no local
  server-state cache (L472).
- **Not sent is not saved.** A write hook returns an explicit sent result. A call that refuses to send (in flight,
  identity changed) reports that it sent nothing (L309). The caller shows success only after the server answer
  confirms the save. After a replayed answer, load the current record before the page chooses its mode (L465).
- **Owner holds the attempt from the send.** The component that stays mounted holds the attempt from the moment the
  send starts (an in-flight lock), not only after a failure, so an unmount during the send cannot reopen a new
  command. Claim the slot with the key before the mutation is queued; every slot transition names the attempt key and
  applies only when the slot still holds it (L307). While an attempt exists, the write forms that share the slot are
  read-only (pilot: the other shipment sheets of the PO).
- **Multi-read recovery.** Model a recovery that waits on several reads as one state machine; test its
  response orders as one table (L541).
- Tests: FQ08 (`frontend-testing/references/patterns.md` → Mutation outcome).

## Update a loaded list after a save

Use this pattern when a loaded list must show a confirmed change immediately.

- Apply confirmed field values to affected cached rows before invalidating a loaded list (L130).
- Patch rows that the response identifies or guarantees have the saved value.
- Revalidate ambiguous bulk results. Let the server supply the order, page boundaries, and total.
- Respect each cached query's filters. Remove a cached row when its confirmed value excludes it.
- Let revalidation insert rows into filtered pages.
- Table visibility during revalidation: `frontend-route/references/errors-and-pending.md` → Pending (DS-M04).
- Hold the list response in a regression test. Assert the new value, the mounted table, and the idle refresh indicator.

## Cross-feature invalidation

A mutation that changes data of other features invalidates their roots. Put a shared helper in
`src/lib/` when two features need the same set (`src/lib/recipe-bom-cache.ts`):

```ts
export const invalidateRecipeBom = async (client: QueryClient): Promise<void> => {
    await Promise.all([
        client.invalidateQueries({ queryKey: ["forecast.recipes"], type: "all" }),
        client.invalidateQueries({ queryKey: ["forecast.recipe.bom"], type: "all" }),
        client.invalidateQueries({ predicate: (query) => query.queryKey[0] === "forecast-rm" && query.queryKey[1] !== "run", type: "all" }),
    ]);
};
```

## Tests outline

Recipes: `frontend-testing` `references/patterns.md`. Per feature, in `src/test/<module>/`:

- `<feature>.service.test.ts` — `vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }))`. Assert the
  exact calls: `expect(apiFetchMock.mock.calls).toEqual([["/master/unit", { searchParams: {...} }], ...])` (FQ07).
- `use.<feature>.test.tsx` — `/** @vitest-environment jsdom */`, `vi.mock` the service module,
  `renderHook` with a fresh `QueryClient` (`retry: false`) and a `JotaiProvider` around it.
  Assert the service call and `invalidateQueries` with `{ queryKey: [ROOT], type: "all" }`.
- Combined hook: assert that a list `refetch()` does not call the detail service (skipToken)
  and that `isError` stays `false` after it.
- Idempotency: the same payload reuses the key; a changed payload and a success get a new key.
