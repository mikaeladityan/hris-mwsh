---
name: frontend-api-client
description: 'The data layer of apps/web (BFF): contract types from @hris/contract, server functions, services with unwrapBff, ApiClientError, query factories, and the READ, WRITE, and ACTION hooks. Use when frontend code calls an endpoint, a contract changed, or types are stale; "panggil endpoint", "data tidak refresh".'
---

# Frontend — Contract, Server Functions, Services, Query Factory, and Hooks

The web app is a BFF (`docs/architecture/0033-bff-session.md`). The browser never calls the Go API.
A service in the browser calls a server function of its feature. The server function reads the
session and calls the API through `apps/web/src/lib/api.server.ts`.
The wire contract is `@hris/contract` (`packages/contract/openapi/`). The web app imports it; it
never writes a copy (FT02, FD01).

```
packages/contract/openapi/                       → the contract source (spec-first, ADR 0032)
packages/contract/src/api.gen.ts                 → generated `paths` and `components` types
apps/web/src/lib/contract-types.ts               → names for the generated types (`ResponseXDTO`, `RequestXDTO`, `QueryXDTO`)
packages/shared/src/<module>/                    → form-only Zod schemas that `satisfies` the contract types
apps/web/src/lib/api.server.ts                   → server-only `createApiClient`: the one caller of the Go API
apps/web/src/lib/api-paths.ts                    → allowlist of API paths and methods (one entry per contract path)
apps/web/src/lib/bff-input.ts                    → `apiInput<Path, Method>()` validator of a forwarding server function
apps/web/src/lib/bff-result.ts                   → `BffResult`, `unwrapBff`, `Wire`
apps/web/src/lib/api-error.ts                    → `ApiClientError`, `ApiOutcomeUnknownError`, `apiErrorCode`
apps/web/src/lib/session-context.server.ts       → `bffCall(context, path, method, options)`
apps/web/src/lib/session.middleware.ts           → `requireSessionMiddleware`
src/features/<module>/<feature>.functions.ts     → one `createServerFn` per endpoint (FA02)
src/features/<module>/<feature>.service.ts       → one exported function per endpoint; calls a server function
src/features/<module>/<feature>.queries.ts       → root key constant + queryOptions factory (FA06)
src/features/<module>/use.<feature>.ts           → READ / WRITE / ACTION / TableState / Query wrapper (FD10)
```

Full source patterns: `references/client.md`.

## 1. Check the contract first

1. Find the operation in `packages/contract/openapi/` (paths per module). Note the method, the
   path, the request body, the query, and the response.
2. Find the generated type name in `apps/web/src/lib/contract-types.ts`. If no alias exists, add one
   there. Each alias points to `Schema<"Name">` or `OperationQuery<path, method>`. Never write a field list.
3. Operation missing or wrong → stop. The contract owner changes `packages/contract/openapi/` first
   and runs `bun run --cwd packages/contract gate` (`docs/ai-development-flow.md` §6.2 contract lock).
4. Check that the path is a key of `API_PATH_METHODS` in `apps/web/src/lib/api-paths.ts`. A path of
   the contract that the table lacks is a type error.

Never write an interface or `z.object` that copies a wire shape (FT02, F005). Never import a
`Response…` or `Param…` name from `@hris/shared`: that package holds forms only.

## 2. The BFF transport

Do not change `api.server.ts` per feature. Rules that every feature relies on:

- The server function names the path as a key of the contract `paths`. A string built from user
  input never selects the target. The wrapper throws `ApiPathError` before any network call for an
  unknown path, an unsafe path param, or a URL outside the API origin.
- The wrapper adds `Authorization: Bearer`, the BFF secret header, and the client IP header. The
  browser never sees any of them.
- Success: the wrapper returns `data` of the `{ data }` envelope.
- A non-2xx answer throws `ApiClientError(status, message, body)` on the server. `bffCall` turns it
  into a value: `{ ok: false, status, message, body }`. The service calls `unwrapBff`, which throws
  `ApiClientError` again in the browser (FD03).
- `bffCall` ends the session state that a 401 proves dead and clears the cookie. A 401 for an
  act-as token ends only the act-as state.
- A refresh of the access token runs under a Redis lock inside `requireSessionMiddleware`.
  `frontend-auth` owns the session.
- A file upload goes to one server route under `apps/web/src/app/api/files/` through `postFile`
  (`apps/web/src/features/me/file-upload.ts`). It does not use a server function.

## 3. Server functions — `<feature>.functions.ts`

One `createServerFn` per endpoint. A read uses `method: "GET"`. A state-changing call uses
`method: "POST"`, so the CSRF middleware of `apps/web/src/start.ts` checks it.

```ts
export const userListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users", "get", data));
```

- Always list `requireSessionMiddleware`. A route guard is UX only (FS01).
- `apiInput` keeps only `params`, `query`, and `body`. The browser cannot add another option.
- A call that is not a plain forward (login, logout, shell session) lives in
  `src/features/auth/auth.functions.ts`. Add such a function only with `frontend-auth`.
- Only a `.service.ts` or `.functions.ts` file may call a `*Fn` (F-rule FA02).

## 4. Services — `<feature>.service.ts`

Exported functions, not a static class. Callers import the namespace:
`import * as userService from "./user.service"`.

```ts
export const list = async (params: QueryUserDTO = {}): Promise<ResponseUserListDTO> =>
    unwrapBff(await userListFn({ data: { query: toUserQuery(params) } }));
export const detail = async (id: string): Promise<ResponseUserDTO> =>
    unwrapBff(await userDetailFn({ data: { params: { id } } }));
```

Rules:
- One function per endpoint. No try/catch: errors bubble to the hook (FD03).
- Explicit return type on every function (FT09, FD02). The type is a DTO of `@/lib/contract-types`.
- Ids are raw `string` / `number`. Pass them in `params`; the wrapper encodes them.
- Derivative types stay inline: `body: Partial<Omit<RequestXDTO, "status">>` (FD01).
- A list filter that the URL holds converts to the query with a `to<X>Query` helper of
  `@hris/shared` (`toUserQuery`).
- No cross-feature service import (FA03, FS1). Import the other feature's queries or hooks.

## 5. Query factory — `<feature>.queries.ts`

The only place for `queryKey` and `queryFn` (FA06). The route loader and the READ hook both use it.

```ts
export const USER_LIST_KEY = ["user"] as const;
export const userQueries = {
    list: (params: QueryUserDTO) => queryOptions({ queryKey: [...USER_LIST_KEY, params], queryFn: () => userService.list(params) }),
};
```

- Key root: one exported constant. A sub-module uses a dot prefix (`"rbac.division"`,
  `"me.notification"`). List key `[ROOT, params]`; detail key `[ROOT, id]`.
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

## 6. Feature hooks — `use.<feature>.ts`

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
  in a combined hook; `references/client.md` → Feature hooks shows the fix.
- Debounce the search input with `useDebouncedUrlInput` from `@/shared/hooks`. Never
  `useState(search.search)` + `useDebounce` + an effect: the input does not follow back and
  forward navigation (`frontend-route/references/search-state.md`).
- Prefer `mutate` with callbacks. Use `mutateAsync` in a try/catch when the caller must await
  (form submit, chained mutations).
- Before a plan names query keys to invalidate, grep the tests that assert those keys stay valid (L113).
- Read the worker enqueue code before you key on a job id. Add a per-submission key when the job id is deterministic (L179).

## 7. Error mapping

| API result | The service throws | Surfaces in |
|---|---|---|
| 2xx | Nothing; returns `data` (`null` for 204) | Caller |
| 401, no session or refresh rejected | `ApiClientError` 401; the BFF cleared the cookie; `onSessionEnded` runs | Shell guard redirects to `/login` (`frontend-auth`) |
| 401 with `body.code` `ACT_AS_ENDED` | `ApiClientError` 401; `onActAsEnded` runs; the own session stays | Notice and reload of the own account |
| 401 with `sessionKept` (a refused business action, such as a wrong current password) | `ApiClientError` 401; no handler runs | Form message |
| 403 `Account is not active` | `ApiClientError` 403; the BFF ended the session; `onAccountInactive` runs | Redirect `/login?notice=inactive` |
| 403 `ACT_AS_BLOCKED` | `ApiClientError` 403 with `ACT_AS_BLOCKED_MESSAGE`; `onActAsBlocked` runs | Toast; the session stays |
| 403 permission | `ApiClientError` 403 | `RouteError` "Akses Ditolak", or toast |
| 503 `SESSION_BUSY` | `ApiClientError` 503; the cookie stays | Toast; the user retries |
| 400 / 422 with `details` | `ApiClientError` with `body.details[{ path, message }]` | Form fields via `handleApiFormError` (FF06) |
| 404, 409, other 4xx | `ApiClientError` with the API message | Toast (`errorAtom`) or form message |
| 429 | `ApiClientError` 429 | Toast; never a logout |
| 5xx, unparsable body | `ApiClientError` with `API request failed (<status>)` or the API message | Toast or `RouteError` (FS06) |
| A lost answer of a write (a failed server function call, an identity change before the send) | An error that is not an `ApiClientError`, or `ApiOutcomeUnknownError` (reason `identity`) from the outcome layer | Outcome layer: uncertain state, "Kirim Ulang" (FS12) |

A loader error that leaves the route active goes to its `errorComponent`; `RouteError` is the default.
Details: `frontend-route/references/errors-and-pending.md` → Errors, not found, and loading. Use the
Surfaces column above for mutation errors. For a widget or in-page query error, follow
`frontend-route/references/errors-and-pending.md` → Placement.

- Catch as `unknown`, then narrow with `instanceof ApiClientError` (FT03). A write with an
  idempotency key narrows through `classifyMutationOutcome` (`@/lib/mutation-outcome`) and
  `instanceof ApiOutcomeUnknownError` instead.
- A write whose contract request has `idempotency_key` uses the outcome layer (FS12). The classifier
  rules: `references/client.md` → Mutation outcome states.
- `FetchError` / `ResponseError` (`@/lib/utils/error`) keep a legacy axios shape. Do not use
  them in new code.

## 8. Parallel and batched calls

Run independent queries in parallel: `Promise.all` in a loader, or one hook per query (FD06).
A call per row in a loop is an HTTP N+1. Ask the API owner for a batch endpoint (`backend-endpoint`).

## 9. Contract change checklist

- [ ] The contract changed in `packages/contract/openapi/` and `bun run --cwd packages/contract gate` passed (flow §6.2).
- [ ] `apps/web/src/lib/api-paths.ts` has the new path and methods.
- [ ] `bun run --cwd apps/web typecheck` shows every broken use. Fix each one; never loosen a type.
- [ ] A form schema with `satisfies ContractSchema<...>` fails for a changed request → fix the form (`frontend-forms`).
- [ ] A labels file (`Record<XEnum, ...>`) fails for a new enum value → add the Indonesian label (FU07).
- [ ] A removed field is removed from services, components, columns, and converters.
- [ ] A new endpoint has a server function, a service function with an explicit return type, and a service test (FQ01, FQ07).
- [ ] A changed list query keeps the params in the key, so cached pages do not mix (FD05).
- [ ] Every mutation invalidates the root key with `type: "all"` (sign-in and logout remove `AUTH_ME_KEY` instead, FD05).
- [ ] A list endpoint split per permission key: grep every reader of its `queryKey` and gate each with `skipToken` by the key, in every feature (L073).

## References

| File | Read when |
|---|---|
| `references/client.md` | Writing a server function, service, query factory, or feature hook; infinite queries; idempotency keys; cross-feature invalidation; their tests |
