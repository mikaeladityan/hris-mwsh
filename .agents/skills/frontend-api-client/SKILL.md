---
name: frontend-api-client
description: 'The typed contract and data layer of apps/web (TanStack Start): DTOs imported directly from @hris/shared (no local mirror), the feature .service.ts file with apiFetch / apiFetchBlob from @/lib/api, ApiClientError, the queryOptions factory in .queries.ts, and the use.<feature>.ts hooks split into READ / WRITE / ACTION / TableState / Query wrapper. Use whenever frontend code needs backend data, an endpoint or DTO changed, types are missing or stale ("property does not exist on type"), a mutation must refresh a list, or the user says "panggil endpoint X", "ambil data produk", "kontrak API berubah", "tipe dari backend", "hook query", "data tidak refresh".'
---

# Frontend — Contract, Services, Query Factory, and Hooks

The contract lives in `@hris/shared`. The frontend imports it; it never writes a copy (FT02, FD01).
ERP has no BFF: the browser calls the Hono API through `apiFetch` with a Bearer token. In dev the
Vite proxy forwards `/api` to `:3000`.

```
packages/shared/src/<path>/<feature>.schema.ts → Request/Response/Query<Feature>Schema + DTO types
@hris/shared                                    → PaginatedResponse, enums, zQueryNumber / zQueryBool / zDate
apps/web/src/lib/api.ts                        → apiFetch, apiFetchBlob, ApiClientError, ApiOutcomeUnknownError, apiErrorCode, setAuthBridge
apps/web/src/lib/utils/error.ts                → handleApiFormError (forms), FetchError (legacy)
src/features/<module>/<feature>.service.ts     → one exported function per endpoint (FA02, FD02)
src/features/<module>/<feature>.queries.ts     → root key constant + queryOptions factory (FA06)
src/features/<module>/use.<feature>.ts         → READ / WRITE / ACTION / TableState / Query wrapper (FD10)
```

Full source patterns of every file above: `references/client.md`.

## 1. Check the contract first

1. Find the shared schema: `packages/shared/src/<path>/<feature>.schema.ts`. `<path>` mirrors
   the backend module tree (`master/charge-category/charge-category.schema`).
2. Find the route in `apps/api/src/modules/application/<module>/<feature>.route.ts`: method,
   path, `validate(...)` schema, `requirePerm(...)` key. Before the `be` track merges, the route
   may not exist yet (flow §6.2): take method, path, and permission key from
   `docs/modules/<module>/api.md` or the plan, and type against the `@hris/shared` DTOs.
3. Shared schema missing or wrong → stop. The backend owner changes the contract first
   (`backend-endpoint`, `backend-module`, flow §6.2 contract lock).
4. Import the DTO types you need: `ResponseXDTO`, `RequestXDTO`, `QueryXDTO`, and
   `PaginatedResponse` from `@hris/shared`. A list with a runtime schema exports
   `Response<F>ListSchema` + `Response<F>ListDTO` (built by `zPaginated`); use that DTO.

Never write an interface or `z.object` that copies a wire shape (FT02, F005). Never re-export a
shared schema from a local file. `src/lib/api-client.ts` exports a typed Hono client
(`hc<AppType>` from `@hris/api/client`). No feature uses it yet; `apiFetch` is the standard
transport (flow §6.2).

## 2. The transport — `apiFetch`

`apiFetch<T>(path, options)` in `@/lib/api`. Do not change it per feature.

- Base URL: `${backendOrigin()}${VITE_API_PREFIX ?? "/api/app"}`. Services pass a relative path.
- `Authorization: Bearer <token>` comes from the auth bridge (`frontend-auth`). No CSRF token (FS07).
- 401 → refresh once through the bridge → retry once. A failed retry calls `onAuthFail`.
- A 429 from refresh is not a logout. The caller sees the 429 (FS08).
- 403 with message `Account is not active` → `onAccountInactive` (clear session, `/login?notice=inactive`).
- Success unwraps the `{ status, data }` envelope and returns `data`.
- Non-2xx throws `ApiClientError(status, message, body)` (FD03).
- SSR: `forwardedCookieHeader()` forwards the incoming `Cookie` header (`@/lib/ssr`).
- Options: `json` (stringified body), `formData` (upload, no manual `Content-Type`),
  `searchParams` (null / undefined skipped), `isCurrent` (identity guard), `throwOnUnknownOutcome`
  (S11 writes, FS12), plus `method` and other `RequestInit` fields.
- `apiFetchBlob` uses the same auth pipeline and returns a `Blob` (CSV / Excel exports).

## 3. Services — `<feature>.service.ts`

Exported functions, not a static class. Callers import the namespace:
`import * as chargeCategoryService from "./charge-category.service"`.

```ts
const BASE = "/master/charge-category";

export const list = (params: QueryChargeCategoryDTO = {}): Promise<PaginatedResponse<ResponseChargeCategoryDTO, QueryChargeCategoryDTO>> =>
    apiFetch<PaginatedResponse<ResponseChargeCategoryDTO, QueryChargeCategoryDTO>>(BASE, { searchParams: params });
export const detail = (id: number): Promise<ResponseChargeCategoryDTO> => apiFetch<ResponseChargeCategoryDTO>(`${BASE}/${id}`);
```

Rules:
- One function per endpoint. One line each. No try/catch: errors bubble to the hook (FD03).
- Explicit return type on every function (FT09, FD02). A list returns its `Response<F>ListDTO`, or
  `PaginatedResponse` when the list has no runtime schema.
  A non-paged option list returns the shared `ResponseXOptionDTO[]`.
- Ids are raw `string` / `number`. Never import `ParamXSchema` / `ParamXDTO` (FD01).
- Derivative types stay inline: `body: Partial<Omit<RequestXDTO, "status">>`. Never
  `export type RequestUpdateXDTO` (FD01).
- No `createServerFn` for CRUD. Server functions are only for server-only logic.
- No cross-feature service import (FA03, FS1). Import the other feature's queries or hooks.

## 4. Query factory — `<feature>.queries.ts`

The only place for `queryKey` and `queryFn` (FA06). The route loader and the READ hook both use it.

```ts
export const CHARGE_CATEGORY_KEY = "master.charge-category";
export const chargeCategoryQueries = {
    list: (params: QueryChargeCategoryDTO) => queryOptions({ queryKey: [CHARGE_CATEGORY_KEY, params], queryFn: () => service.list(params) }),
    detail: (id: number) => queryOptions({ queryKey: [CHARGE_CATEGORY_KEY, id], queryFn: () => service.detail(id) }),
};
```

- Key root: one exported constant. A sub-module uses a dot prefix (`"master.charge-category"`,
  `"inventory.fg.issuance.channel"`). List key `[ROOT, params]`; detail key `[ROOT, id]`.
- Mutations do not go in the factory. They live in `useForm*` / `useAction*` hooks.
- An infinite list uses `infiniteQueryOptions` with a page number param (`references/client.md`).
- Global defaults (`@/lib/query`): `staleTime` 15 min, `gcTime` 5 min, no refetch on focus, no
  retry for 401 / 403 / 429, two retries otherwise. A feature overrides `staleTime` only with a reason.
- Never set retry in a shared queryOptions factory; the screen that needs a rule passes it (L165).
- Hold an action that needs fresh data while its query is in error, including during the retry fetch (L197).
- Loaders: `context.queryClient.query({ ...opts, staleTime: "static" })` in new code. A list that follows
  the URL search starts with `startQuery` (`@/lib/loader-prefetch`) and is never awaited (FD05).
  `ensureQueryData` is deprecated in TanStack Query 5.104; existing routes still use it (FD05).
  Loader wiring: `frontend-route`.

## 5. Feature hooks — `use.<feature>.ts`

Strict split (FD10). A hook that calls `useMutation` is named `useForm*` or `useAction*` (F002).

| Hook | Owns | Used by |
|---|---|---|
| `use<X>` | READ list + detail; each `useQuery` gated with `skipToken` in `queryFn` | List and detail views |
| `useForm<X>` | WRITE create / update mutations | Form dialog or page |
| `useAction<X>` | ACTION: delete, status, bulk, custom verbs | Row actions, bulk bar |
| `use<X>TableState` | URL search, sort, filters, page, take (FD04) | List component |
| `use<X>Query` | Wraps `use<X>`; returns `data` (`items`) and `meta` | List component |

- Every mutation: `useMutation<ResponseDTO, ApiClientError, RequestDTO>` (FT09, F004).
- `onSuccess`: `setNotif(...)` (`notificationAtom`) and
  `invalidateQueries({ queryKey: [ROOT_KEY], type: "all" })` (FD05).
- For immediate changes in a loaded list, follow
  [Update a loaded list after a save](references/client.md#update-a-loaded-list-after-a-save).
- Global error toasts: `errorAtom`. Form field errors map in the component with
  `handleApiFormError` (FF06, `frontend-forms`). Hooks never call `toast()` directly.
- **`skipToken`, never `enabled`, in a combined list + detail hook.** `enabled: false` blocks
  only automatic fetches. A manual `.refetch()` always runs. Details: `references/client.md`.
- **`refetch` calls only the active query.** A `refetch()` on a `skipToken` query sets its
  `error` state (`Missing queryFn`). Never `Promise.all([list.refetch(), detail.refetch()])`
  in a combined hook; `use.charge-category.ts` shows the fix (`references/client.md`).
- Debounce the search input with `useDebouncedUrlInput` from `@/shared/hooks`. Never
  `useState(search.search)` + `useDebounce` + an effect: the input does not follow back and
  forward navigation (`frontend-route/references/search-state.md`).
- Prefer `mutate` with callbacks. Use `mutateAsync` in a try/catch when the caller must await
  (form submit, chained mutations).
- Before a plan names query keys to invalidate, grep the tests that assert those keys stay valid (L113).
- Read the backend enqueue code before you key on a job id. Add a per-submission key when the job id is deterministic (L179).

## 6. Error mapping

| API result | `apiFetch` throws | Surfaces in |
|---|---|---|
| 2xx | Nothing; returns `data` (`null` for 204) | Caller |
| 401 | Refresh + retry; then `ApiClientError` 401 and `onAuthFail` | Shell guard redirects to `/login` (`frontend-auth`) |
| 403 `Account is not active` | `ApiClientError` 403 + `onAccountInactive` | Hard redirect `/login?notice=inactive` |
| 403 permission | `ApiClientError` 403 | `RouteError` "Akses Ditolak", or toast |
| 400 / 422 with `details` | `ApiClientError` with `body.details[{ path, message }]` | Form fields via `handleApiFormError` (FF06) |
| 404, 409, other 4xx | `ApiClientError` with the backend message | Toast (`errorAtom`) or form message |
| 429 | `ApiClientError` 429 | Toast; never a logout |
| 5xx, unparsable body | `ApiClientError` with `Request gagal (<status>)` or the backend message | Toast or `RouteError` (FS06) |
| Rejected `fetch`, unreadable 2xx body, session change after the send — only with `throwOnUnknownOutcome: true` | `ApiOutcomeUnknownError` (without the flag: a raw `TypeError`, `null` data, or a 401) | Outcome layer: uncertain state, "Kirim Ulang" (FS12) |

A loader error that leaves the route active goes to its `errorComponent`; `RouteError` is the default.
The session redirects above still apply. Details: `frontend-route/references/errors-and-pending.md` →
Errors, not found, and loading. Use the Surfaces column above for mutation errors. For a widget or in-page
query error, follow `frontend-route/references/errors-and-pending.md` → Placement.

- Catch as `unknown`, then narrow with `instanceof ApiClientError` (FT03). An S11 write narrows through
  `classifyMutationOutcome` (`@/lib/mutation-outcome`) and `instanceof ApiOutcomeUnknownError` instead.
- An S11 write (shared request schema with `idempotency_key`) uses the outcome layer and `throwOnUnknownOutcome`
  (FS12). The classifier rules: `references/client.md` → Mutation outcome states.
- `FetchError` / `ResponseError` (`@/lib/utils/error`) keep a legacy axios shape. Do not use
  them in new code.

## 7. Parallel and batched calls

Run independent queries in parallel: `Promise.all` in a loader, or one hook per query (FD06).
A call per row in a loop is an HTTP N+1. Ask the backend for a batch endpoint (`backend-endpoint`).

## 8. Contract change checklist

- [ ] The shared schema changed and `bun run --cwd packages/shared gate` passed (flow §6.2).
- [ ] `bun run --cwd apps/web typecheck` shows every broken use. Fix each one; never loosen a type.
- [ ] A labels file (`Record<XEnumDTO, ...>`) fails for a new enum value → add the Indonesian label (FU07).
- [ ] A removed field is removed from services, components, columns, and converters.
- [ ] A new endpoint has a service function with an explicit return type and a service test (FQ01, FQ07).
- [ ] A changed list query keeps the params in the key, so cached pages do not mix (FD05).
- [ ] Every mutation invalidates the root key with `type: "all"`.
- [ ] A list endpoint split per permission key (for example `supplier:read` vs `supplier:fragrance:read`): grep every reader of its `queryKey` and gate each with `skipToken` by the key, in every feature (L073).

## References

| File | Read when |
|---|---|
| `references/client.md` | Writing a service, query factory, or feature hook; infinite queries; idempotency keys; cross-feature invalidation; their tests |
