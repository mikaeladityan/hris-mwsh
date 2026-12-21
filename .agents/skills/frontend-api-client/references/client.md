# Data Layer — Source

Code shapes for the BFF transport and the real HRIS feature `rbac/division`
(`apps/web/src/features/rbac/division/`), with `apps/web/src/features/user/` for list URL state. A pattern that no
HRIS feature has yet uses the placeholders `X`, `x`, and `<feature>`; replace every one before use.

| File | Owns |
|---|---|
| `apps/web/src/lib/api.server.ts` | `createApiClient`, `ApiPathError`, `resolveClientIp`, the BFF secret and client IP header names |
| `apps/web/src/lib/api-paths.ts` | `API_PATH_METHODS`, `isApiPath`, `apiPathAllows` |
| `apps/web/src/lib/bff-input.ts` | `apiInput`, `ApiInput` |
| `apps/web/src/lib/bff-result.ts` | `BffResult`, `BffFailure`, `Wire`, `unwrapBff`, `setBffHandlers` |
| `apps/web/src/lib/api-error.ts` | `ApiClientError`, `ApiOutcomeUnknownError`, `apiErrorCode` |
| `apps/web/src/lib/contract-types.ts` | Names for the generated types of `@hris/contract` |
| `apps/web/src/lib/session-context.server.ts` | `bffCall`, `resolveSessionContext` |
| `apps/web/src/lib/session-call.server.ts` | `callAsSession`, `openActAs`, `closeActAs` |
| `apps/web/src/lib/session.middleware.ts` | `requireSessionMiddleware` |
| `apps/web/src/lib/query.ts` | `MakeQueryClient()` defaults |
| `apps/web/src/lib/utils/error.ts` | `handleApiFormError` |
| `apps/web/src/shared/store.ts` | `errorAtom`, `notificationAtom` |
| `apps/web/src/features/rbac/division/` | Real server functions, service, query factory, WRITE and ACTION hooks |
| `apps/web/src/features/rbac/rbac-keys.ts` | Real query roots and `invalidateKeys` across features |
| `apps/web/src/features/user/` | Real list hooks, table state, and an option list |

Owned elsewhere: the session, cookie, and guards (`frontend-auth`), route loaders and URL state
(`frontend-route`), form schemas and converters (`frontend-forms`).

## Contents

- [Contract imports](#contract-imports)
- [The BFF transport](#the-bff-transport)
- [Server functions — `division.functions.ts`](#server-functions--divisionfunctionsts)
- [Service — `division.service.ts`](#service--divisionservicets)
- [Query factory — `division.queries.ts`](#query-factory--divisionqueriests)
- [Feature hooks — `use.division.ts`](#feature-hooks--usedivisionts)
- [Option lists and pickers](#option-lists-and-pickers)
- [Infinite query](#infinite-query)
- [Idempotency key (FS10)](#idempotency-key-fs10)
- [Mutation outcome states (FS12)](#mutation-outcome-states-fs12)
- [Update a loaded list after a save](#update-a-loaded-list-after-a-save)
- [Cross-feature invalidation](#cross-feature-invalidation)
- [Tests outline](#tests-outline)

## Contract imports

```ts
import type {
    QueryDivisionDTO,
    RequestDivisionDTO,
    ResponseDivisionDTO,
    ResponseDivisionListDTO,
} from "@/lib/contract-types";
```

- Every DTO is an alias of a generated type: `Schema<"ResponseDivision">` or
  `OperationQuery<"/api/app/rbac/divisions", "get">`. The aliases live in `apps/web/src/lib/contract-types.ts`.
  A new alias goes there, in the group of its module. It holds no field list.
- The generated types come from `packages/contract/src/api.gen.ts`. Do not edit that file; change
  `packages/contract/openapi/` and generate it again.
- A list answer has the shape `{ items, total, page, take, query }`, defined once in the spec. The
  alias `ResponseXListDTO` names it.
- `Wire<T>` (`bff-result.ts`) turns an `unknown` field of a contract type into `Json`, because a
  server function result must be serializable. `Json` is assignable to `unknown`, so a service
  returns the contract DTO without a cast.
- Enums come from `@hris/shared/enums` for form options and from the contract for wire values.
  Never from a local copy.
- Zod schemas are for forms and URL filters only (`@hris/shared`, `frontend-forms`). The web app
  never parses a response with Zod.
- A list screen needs sort fields that the shared query schema lacks: `.merge()` a local sort
  schema in the FE schema file. This is the one allowed derivative, because `validateSearch`
  needs the full URL state.

Red flags — stop and fix:

| Found | Fix |
|---|---|
| Local `Request/Response/QueryXSchema` or an interface that copies a wire shape | Use the alias of `@/lib/contract-types` (FT02, F005) |
| An import of a `Response…` or `Param…` name from `@hris/shared` | Use the alias of `@/lib/contract-types` (F005) |
| A local file that only re-exports types | Delete it; import directly (FD01) |
| `ResponseXSchema.extend(...)` to "add missing fields" | Fix the contract (contract owner) |
| `export type RequestUpdateXDTO = ...` | Inline the derivative in the service or hook signature (FD01) |
| A field list in `contract-types.ts` | Use `Schema<"Name">` |
| `z.coerce.*` anywhere | Convert at the form boundary (FF04, F007) |

## The BFF transport

Do not edit it per feature. What a service and a server function rely on:

```ts
// apps/web/src/lib/api.server.ts (server only)
export function createApiClient(deps: { apiUrl: string; bffSecret: string; fetch?: typeof fetch }) {
    return {
        call<P extends ApiPath, M extends MethodsOf<P>>(path: P, method: M, options: CallOptions<P, M>): Promise<SuccessOf<...>>;
    };
}
// apps/web/src/lib/bff-result.ts (isomorphic)
export type BffResult<T> = { ok: true; data: T } | { ok: false; status: number; message: string; body?: Json; sessionKept?: true };
export function unwrapBff<T>(result: BffResult<T>): T; // throws ApiClientError after the global handlers ran
```

Behavior of `call`:
1. Check the path against `API_PATH_METHODS` and the method against the path. Throw `ApiPathError`
   before any network call when either is unknown.
2. Fill the `{param}` slots. Refuse an empty value, `.`, and `..`. Encode each value.
3. Build the query string from `query`. Skip `null` and `undefined` values.
4. Refuse a URL that leaves the API origin.
5. Send `Accept: application/json`, the BFF secret header, the client IP header (only a valid IP),
   and `Authorization: Bearer <token>` when the call has a token. `redirect: "error"`, timeout 30 s.
6. 2xx: return `payload.data` when the envelope has `data`, else the payload. 204 returns `null`.
7. Non-2xx: throw `ApiClientError(status, message, body)`.

`bffCall(context, path, method, options)` wraps `call` for a server function. It takes the token of
the session (the act-as token while act-as is open), runs the session rules, and returns a
`BffResult`. Pass `tokenKind: "own"` for a call that the API refuses with an act-as token. Pass
`keepSessionOn401: true` for a call whose 401 is a refused business action.

The API error body is `{ success: false, code, message, details?: [{ path, message }] }`. Check
`result.ok`, never a discriminator field of the body.

## Server functions — `division.functions.ts`

From `apps/web/src/features/rbac/division/division.functions.ts`:

```ts
export const divisionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions", "get", data));

export const divisionUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/{id}", "patch", data));
```

- Use the method and the path of the contract. A write is a `POST` server function even when the
  API method is `PATCH` or `DELETE`: the CSRF check relies on the server function method.
- `data` has the shape `{ params?, query?, body? }`, typed from the operation.
- A server function is named `<feature><Action>Fn` and is called only from the service of its feature.

## Service — `division.service.ts`

From `apps/web/src/features/rbac/division/division.service.ts`:

```ts
import { unwrapBff } from "@/lib/bff-result";
import type { QueryDivisionDTO, RequestDivisionDTO, ResponseDivisionDTO, ResponseDivisionListDTO } from "@/lib/contract-types";
import { divisionChangeVisibilityFn, divisionCreateFn, divisionListFn, divisionUpdateFn } from "./division.functions";

export const list = async (params: QueryDivisionDTO = {}): Promise<ResponseDivisionListDTO> =>
    unwrapBff(await divisionListFn({
        data: { query: { page: params.page, take: params.take, search: params.search, parent_id: params.parent_id, visibility: params.visibility } },
    }));
export const create = async (body: RequestDivisionDTO): Promise<ResponseDivisionDTO> =>
    unwrapBff(await divisionCreateFn({ data: { body } }));
export const update = async (id: string, body: Partial<RequestDivisionDTO>): Promise<ResponseDivisionDTO> =>
    unwrapBff(await divisionUpdateFn({ data: { params: { id }, body } }));
// hide = soft-delete, show = restore.
export const changeVisibility = async (id: string, action: "hide" | "show"): Promise<{ message: string }> =>
    unwrapBff(await divisionChangeVisibilityFn({ data: { params: { id }, query: { action } } }));
```

- The service does not parse the answer. The contract type is the check, and the Go API validates
  the response against the spec.
- Use the method that the contract declares. Read the operation in `packages/contract/openapi/`.
- An action without data returns `Promise<void>` or the small contract answer (`{ message }`).
- A file upload does not use a server function: call `postFile` from
  `apps/web/src/features/me/file-upload.ts` (`frontend-auth` → file routes).
- Always go through a service, never a `*Fn` in a component (FA02). The service is also the
  mock point for hook tests (FQ03).

## Query factory — `division.queries.ts`

From `apps/web/src/features/rbac/division/division.queries.ts`; the roots live in `apps/web/src/features/rbac/rbac-keys.ts`
(`RBAC_KEYS.division = ["rbac.division"]`):

```ts
import { queryOptions } from "@tanstack/react-query";
import { RBAC_KEYS } from "../rbac-keys";
import * as divisionService from "./division.service";

export const divisionQueries = {
    tree: () => queryOptions({ queryKey: [...RBAC_KEYS.division, "tree"] as const, queryFn: () => divisionService.tree(), staleTime: 30_000 }),
    hidden: () => queryOptions({
        queryKey: [...RBAC_KEYS.division, "hidden"] as const,
        queryFn: () => divisionService.list({ visibility: "hidden", take: 100 }),
        staleTime: 30_000,
    }),
};
```

Every key of the feature starts with its root, so one `invalidateQueries({ queryKey: root })`
reaches all of them (FD05). A list with params puts them in the key:
`[...USER_LIST_KEY, params]` in `apps/web/src/features/user/user.queries.ts`.

The loader and the hook call the same factory with the same input, so the hook hits the cache
that the loader filled. `setupRouterSsrQueryIntegration` handles hydration. A conditional
single query spreads the factory: `useQuery({ ...xQueries.detail(id), enabled: !!id })` is
fine only when nothing calls `.refetch()` on it (next section).

## Feature hooks — `use.division.ts`

READ — one hook per query is the simplest shape (`useUserList`, `useUserDetail` in
`apps/web/src/features/user/use.user.ts`). Gate a query that may not run with `skipToken`
(`useHiddenDivisions` in `apps/web/src/features/rbac/division/use.division.ts`):

```ts
export function useHiddenDivisions(canManage: boolean) {
    const options = divisionQueries.hidden();
    const q = useQuery({ ...options, queryFn: canManage ? options.queryFn : skipToken });
    return { items: q.data?.items ?? NO_DIVISIONS, isLoading: q.isLoading, isError: q.isError, refetch: q.refetch };
}
```

A combined list and detail hook gates both queries with `skipToken`, and `refetch` calls only
the active query. No HRIS hook combines them; `X`, `x`, and `xQueries` are placeholders:

```ts
export function useX(params?: QueryXDTO, id?: string) {
    const validId = typeof id === "string" && id.length > 0;
    const listActive = params !== undefined && !validId;
    const detailActive = validId && params === undefined;
    const list = useQuery({
        queryKey: xQueries.list(params ?? {}).queryKey,
        queryFn: listActive ? xQueries.list(params).queryFn : skipToken,
    });
    const detail = useQuery({
        queryKey: xQueries.detail(validId ? id : "").queryKey,
        queryFn: detailActive ? xQueries.detail(id).queryFn : skipToken,
    });
    return {
        items: list.data, item: detail.data,
        isLoading: list.isLoading || detail.isLoading, isError: list.isError || detail.isError,
        isFetching: list.isFetching || detail.isFetching,
        refetch: async () => {
            if (listActive) await list.refetch();     // never refetch a skipToken query
            if (detailActive) await detail.refetch();
        },
    };
}
```

**Combined hook `refetch`.** At most one of the two queries is active (`listActive`,
`detailActive` above). A `refetch()` on a `skipToken` query sends no request.
The query then goes to the `error` state with `Missing queryFn` (`ensureQueryFn`). The combined
`isError` turns true. Refetch only the active query:
`refetch: async () => { if (listActive) await list.refetch(); if (detailActive) await detail.refetch(); }`.

**Gotcha — `enabled: false` does not stop a manual `.refetch()`.** In TanStack Query v5,
`enabled` blocks only automatic fetches (mount, focus, interval). A combined hook exposes
`refetch` for both queries. With `enabled` gating, a "Refresh" click on the list also runs
`detail.refetch()` with an empty id (`detail(slug ?? "")`). That sends a server function call
with an empty path param, and the BFF refuses it, once per click. `skipToken` as `queryFn` blocks the request, but a manual
refetch of that query still sets its `error` state (bug above). So gate the query with
`skipToken` and gate the `refetch` call with the same condition. This bug happened in six
earlier list modules. Copy the gating of `queryFn` and the `refetch` from the example above.
HRIS code that gates with `skipToken`: `apps/web/src/features/rbac/account/use.account.ts`.

WRITE — create and update, from `useFormDivision`. The toast text follows DS-W03:

```ts
export function useFormDivision() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    // Create errors are mapped by the form (field errors) and the dialog (toast).
    const create = useMutation<ResponseDivisionDTO, ApiClientError, RequestDivisionDTO>({
        mutationFn: (body) => divisionService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah Divisi", message: "Divisi berhasil ditambahkan" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
    });
    const update = useMutation<ResponseDivisionDTO, ApiClientError, { id: string; body: Partial<RequestDivisionDTO> }>({
        mutationFn: ({ id, body }) => divisionService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Divisi", message: "Divisi berhasil diperbarui" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal memperbarui divisi" }),
    });
    return { create, update };
}
```

ACTION — non-CRUD verbs (delete, status, bulk, restore), from `useActionDivision`. An action
hook may set `errorAtom` in `onError` when no form shows the error:

```ts
const hide = useMutation<{ message: string }, ApiClientError, string>({
    mutationFn: (id) => divisionService.changeVisibility(id, "hide"),
    onSuccess: () => {
        setNotif({ title: "Sembunyikan Divisi", message: "Divisi disembunyikan" });
        invalidateKeys(qc, DIVISION_DEPENDENTS);
    },
    onError: (err) => setError({ message: err.message || "Gagal menyembunyikan divisi" }),
});
```

TABLE STATE and QUERY wrapper, shortened from `useUserTableState` and `useUserQuery` in
`apps/web/src/features/user/use.user.ts` (full URL-state rules: `frontend-route`
`references/search-state.md`):

```ts
// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/user/";
const ROUTE_PATH = "/user/";

export function useUserTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryUserDTO>) => navigate({ from: ROUTE_PATH, search: (prev: QueryUserDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    const commitSearch = useCallback((value: string) => {
        void patch({ search: value || undefined, page: 1 });
    }, [patch]);
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);
    // queryParams via useMemo; setPage, setPageSize (resets page: 1), filter setters
    // Never `useState(search.search)` + `useDebounce` + effect: see frontend-route search-state.md
}

export function useUserQuery(params: QueryUserDTO) {
    const q = useUserList(params);
    return { items: q.data?.items ?? [], total: q.data?.total ?? 0, isLoading: q.isLoading, isFetching: q.isFetching, isError: q.isError, refetch: q.refetch };
}
```

`mutate` vs `mutateAsync`:
- `mutate(data, { onSuccess: () => close() })` for simple event handlers.
- `mutateAsync` inside try/catch when the caller awaits: a form submit that maps errors with
  `handleApiFormError`, or chained mutations (`const parent = await createParent.mutateAsync(...)`).
- Optimistic updates use `onMutate` only when the UI must feel instant. Roll back in `onError`.

## Option lists and pickers

A picker hook loads its options with a longer `staleTime`, then maps them to
`{ value, label, description }`. HRIS example: `useRoleOptions` in `apps/web/src/features/user/use.user.ts`
with `roleOptionQueries` in `user.queries.ts`:

```ts
export const roleOptionQueries = {
    options: () => queryOptions({ queryKey: USER_ROLE_OPTIONS_KEY, queryFn: userService.listRoleOptions, staleTime: 5 * 60 * 1000 }),
};
export function useRoleOptions(options?: UseRoleOptionsOptions) {
    const { data, isLoading } = useQuery(roleOptionQueries.options());
    return { options: toRoleSelectOptions(data ?? [], options), isLoading };
}
```

- A new picker hook goes in its own file (`use.<feature>-picker.ts`, kebab-case leaf).
- When a picker loads one page of a paged list, explain in a comment why one page is complete
  (for example a server cap on the number of active rows).
- Merge the options the record already carries, so a retired option never blocks an edit.
- A small catalog may load all pages through an infinite query (§ Infinite query). `nextListPage`
  still bounds its pages. A screen may use it for a filter.
- A picker over a large list searches on the server and shows the first page
  (`useMasterUserSelect` in `apps/web/src/features/master/user/use.user.ts`).
- For list pagination, see `frontend-ui/references/data-table.md` → One core, three modes.
- A deliberate projection (selector fields only) uses a contract option type with its own alias in
  `contract-types.ts`.

## Infinite query

HRIS pagination is `page` / `take` with a `total`. An infinite list derives the next page with
`nextListPage` (`apps/web/src/features/me/notification/notification.queries.ts`):

```ts
list: () =>
    infiniteQueryOptions({
        queryKey: [NOTIFICATION_KEY, "list"],
        initialPageParam: 1,
        queryFn: ({ pageParam }) => notificationService.list({ page: pageParam, take: NOTIFICATION_LIST_TAKE_DEFAULT }),
        getNextPageParam: (last) => nextListPage(last),   // @hris/shared/lib/boundary (ADR 0013)
        staleTime: LIST_STALE_TIME,
    }),
```

A list screen `feed` takes the query without `page` and `take`, and sets `take` itself. No HRIS
list screen has one yet; `X` and `x` are placeholders:

```ts
feed: (query: Omit<QueryXDTO, "page" | "take"> = {}) =>
    infiniteQueryOptions({
        queryKey: xKeys.feed(query),   // nests under the feature root key (FD05)
        initialPageParam: 1,
        queryFn: ({ pageParam }) => xService.list({ ...query, page: pageParam as number, take: 25 }),
        getNextPageParam: (lastPage) => nextListPage(lastPage),
    }),
```

Read pages with `q.data?.pages.flatMap((page) => page.items)`. A table in mode 2 or 3
loads the next page through the `DataTable` `loadMore` prop. A card list (a list on mobile) uses
`LoadMoreStatus` and `useLoadMoreSentinel` (`frontend-ui` `references/data-table.md`).

## Idempotency key (FS10)

When the contract request has `idempotency_key`, the WRITE hook owns the key. No HRIS
feature has one yet:

1. `useState(() => crypto.randomUUID())` per hook instance.
2. A new key when the dialog opens (`open` goes from false to true).
3. A new key when the payload changes between attempts (compare a JSON key of the body without
   `idempotency_key`). A retry of the same payload reuses the key.
4. A new key after success.
5. The key goes in the JSON body as `idempotency_key`, as the contract declares.
6. Exception (FS12): while an outcome is uncertain, steps 2 and 3 do not apply. The pending key and payload stay
   until the outcome resolves or the user confirms the close. New code takes the key layer from
   `@/hooks/use-command-key` (key per payload, released on success or 409 `IDEMPOTENCY_CONFLICT`) instead of a copy.

## Mutation outcome states (FS12)

A write can commit while the answer is lost. Treat that answer as uncertain, never as a failure (ADR 0015). No HRIS
screen uses the layer yet. Its tests: `apps/web/src/test/hooks/use.command-outcome.test.tsx`, `apps/web/src/test/hooks/use.command-key.test.tsx`.

| Piece | Where | Rule |
|---|---|---|
| Lost-answer error | `ApiOutcomeUnknownError` (`@/lib/api-error`) | The outcome layer throws it with reason `identity` when the identity changed before the send. A server function call that fails without an `ApiClientError` (network, unreadable answer) is uncertain too |
| Classifier | `@/lib/mutation-outcome` | Fail-safe (L308). Confirmed failure: only a 4xx with a body, or a 5xx with a domain code other than `INTERNAL_SERVER_ERROR`. Uncertain: everything else after the send (`ApiOutcomeUnknownError`, a 5xx without the envelope or with `INTERNAL_SERVER_ERROR`, a 4xx without a body, any non-`ApiClientError`) |
| Key layer | `@/hooks/use-command-key` | Key per payload; the same payload reuses it; release on success or `IDEMPOTENCY_CONFLICT` |
| Outcome layer | `@/hooks/use-command-outcome` | States, "Kirim Ulang" with the same key and payload, a refused changed payload while uncertain |

- **Identity at the send.** Pass an identity reader. The hook reads it inside `mutationFn`, right before the service call.
  A mutation that waited offline (`networkMode` `online`) must not go out as another account:
  the API scopes the key per actor, so it would run as a new command. The BFF session decides the account at the send;
  an act-as start or end changes it.
- **Resend rejections.** List per command the error codes that the server raises after its replay check and nothing
  before it. Only those unlock the form (L305). These keep the outcome uncertain: a 429, a 401/403/404, a 409 `IDEMPOTENCY_CONFLICT`, and a 5xx.
  The generic 422 `VALIDATION_ERROR` also keeps it uncertain, because the route validator raises it too.
  So does a 400 outside the post-replay list. Prove each listed code by its
  throw sites, not by a module-wide grep.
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
  read-only.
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

A mutation that changes data of other features invalidates their roots. HRIS example:
`apps/web/src/features/rbac/rbac-keys.ts` and `use.division.ts`. A Division name shows in the tree, in
Role names, in account rows, and in the user Role dropdown:

```ts
// rbac-keys.ts
export function invalidateKeys(qc: QueryClient, keys: readonly (readonly string[])[]): void {
    for (const queryKey of keys) void qc.invalidateQueries({ queryKey, type: "all" });
}
// use.division.ts
const DIVISION_DEPENDENTS = [RBAC_KEYS.division, RBAC_KEYS.role, RBAC_KEYS.account, USER_ROLE_OPTIONS_KEY] as const;
```

Put a shared helper in `apps/web/src/lib/` when features outside one module need the same set.

## Tests outline

Recipes: `frontend-testing` `references/patterns.md`. Per feature, in `apps/web/src/test/<module>/`:

- `<feature>.service.test.ts` — `vi.mock("./<feature>.functions")` or the functions module. Assert the
  exact `{ data: { params, query, body } }` of each server function call (FQ07), and that a failure
  result throws `ApiClientError`.
- `use.<feature>.test.tsx` — `/** @vitest-environment jsdom */`, `vi.mock` the service module,
  `renderHook` with a fresh `QueryClient` (`retry: false`) and a `JotaiProvider` around it.
  Assert the service call and `invalidateQueries` with `{ queryKey: [ROOT], type: "all" }`.
- Combined hook: assert that a list `refetch()` does not call the detail service (skipToken)
  and that `isError` stays `false` after it.
- Idempotency: the same payload reuses the key; a changed payload and a success get a new key.
- Transport: `apps/web/src/test/lib/api.server.test.ts` owns the wrapper rules; do not repeat them per feature.
