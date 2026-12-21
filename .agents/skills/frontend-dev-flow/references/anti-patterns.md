# Anti-patterns — Habits That Do Not Port

Each row is a habit from a React SPA, Next.js, an older TanStack setup, or older code that is
wrong here. This is the only file in the skill that names banned APIs.

| Habit | Why it is wrong here | Do this | Rule |
|---|---|---|---|
| `fetch(...)` or a `*Fn` server function call in a component, hook, route, or loader | Untestable, duplicated keys, skips the service contract | `<feature>.service.ts` → query factory → feature hook | FA02 |
| `toast()` inside a service | A service has no UI channel; the message fires on every caller | `notificationAtom` / `errorAtom` in the hook or component | FD03 |
| axios instance, `setupCSRFToken`, or a browser `fetch` to the Go API in new code | The browser never calls the API; the BFF owns the transport and the CSRF check | A server function + `unwrapBff` + `ApiClientError`; `handleApiFormError` for forms | FA02, FD03, FS07 |
| Access, refresh, or act-as token in `localStorage` / `sessionStorage` / an atom / a server function result | Any XSS reads it | The tokens stay in the Redis session; the tab holds the cookie only (`frontend-auth`) | FS02 |
| `store.set(currentUserAtom, ...)` or user data in module-level state during SSR | A shared store leaks data between users | Use `context.store`; `jotaiStore` is per request on the server | FA07 |
| A server function without `requireSessionMiddleware` | The call runs with no session check | List the middleware, or build the session in the function and test it (`auth.functions.ts`) | FS01, FS07 |
| A generic server function or route that forwards a path from the request | The BFF can reach an unlisted API path | One server function per operation with a key of the contract `paths` (`api-paths.ts`) | FS07 |
| A state-changing server function with `method: "GET"` | The CSRF check skips a safe method | `method: "POST"` | FS07 |
| Server value (`BFF_SECRET`, `API_URL`) read in client code, or a `VITE_` prefix on it | The value ships to the browser | `serverEnv()` in a `.server.ts` file; no `VITE_` prefix | FS05 |
| Local `z.object({...})` or interface that copies a request or response shape | Two contracts that drift | Use the alias of `@/lib/contract-types` (the generated type) | FT02, FD01 |
| File that only re-exports contract types | Extra hop, hides the source | Import directly from `@/lib/contract-types` | FD01 |
| `export type RequestUpdateXDTO = Partial<RequestXDTO>` | Named derivative drifts and spreads | Inline `Partial<Omit<RequestXDTO, "status">>` in the signature | FD01 |
| A field list in `contract-types.ts`, or `ResponseXSchema.extend(...)` to "add a missing field" | Patches the contract locally | Fix `packages/contract/openapi/` (contract lock, flow §6.2) | FD01 |
| `z.coerce.number()` in a form or search schema | Hides bad input, turns `""` into `0` | Convert at the form boundary; `zQueryNumber` / `zQueryBool` | FF04 |
| `queryKey` / `queryFn` written inline in a hook and again in the loader | Two keys, double fetch, missed invalidation | One query factory in `<feature>.queries.ts` | FA06 |
| `enabled: !!id` on a combined list + detail hook that exposes `refetch()` | Manual `refetch()` ignores `enabled`; stray `GET /<feature>/` 404s (a real incident in six list modules) | `queryFn: id ? factory.detail(id).queryFn : skipToken` | FD10 |
| `refetch: () => Promise.all([list.refetch(), detail.refetch()])` in a combined hook | One query is always on `skipToken`; its `refetch()` sets the `error` state (`Missing queryFn`), so `isError` turns true after a "Refresh" click. | Call `refetch()` only on the active query, with the same condition as its `queryFn` (`frontend-api-client/references/client.md`) | FD10 |
| Search input `useState(search.search ?? "")` + `useDebounce` + an effect that patches the URL | `useState` reads the URL once: back or forward navigation leaves stale text in the input; the mount effect resets `page` to 1. (`frontend-route/references/search-state.md`) | `useDebouncedUrlInput(search.search ?? "", commitSearch)` from `@/shared/hooks` (`frontend-route/references/search-state.md`) | FD04, FT05 |
| `queryClient.ensureQueryData` / `fetchQuery` / `prefetchQuery` in new code | Deprecated in TanStack Query 5.104 | `queryClient.query({ ...opts, staleTime: "static" })`; `infiniteQuery` for infinite options | FD05 |
| `useMutation({ mutationFn })` with inferred generics | Silently widens when the service changes | `useMutation<ResponseDTO, ApiClientError, RequestDTO>` | FT09 |
| Mutation inside a hook named `use<X>` | Mixes read and write concerns | `useForm<X>` / `useAction<X>` | FD10 |
| `import ... from "@/features/<other>/<other>.service"` | Couples features through internals | Import the other feature's queries or hook | FA03 |
| `rbac.division.schema.ts` inside `features/rbac/division/` | Repeats the ancestor folder | `division.schema.ts` | FA09 |
| `useEffect(() => setB(a * 2), [a])` | Extra render, stale state | `const b = a * 2` during render | FT05 |
| `useEffect` + `fetch` + `useState` for data | Waterfalls, no cache, race conditions | Feature hook on the query factory | FT05, FA06 |
| Redux, Zustand, MobX, Valtio, or a new jotai atom for server data | Second source of truth | URL search params, TanStack Query; atoms only for app-wide state | FT07 |
| SWR, Apollo, or an ad-hoc `Map` cache | Second cache; drifts | TanStack Query only | FA06 |
| Filters in `useState`, or `URLSearchParams` by hand | Lost on reload; not shareable | `validateSearch` + `use<X>TableState` | FD04 |
| Client-side `.sort()` / `.filter()` on a page of API data | Sorts only the visible page | `sortBy` / `sortOrder` / filters in the URL → API | FU06 |
| React Hook Form `useState` mirror per field, or Formik | Second form model | react-hook-form + `zodResolver` + `*Form` wrappers | FF01 |
| Raw `<form>` | Skips `FormProvider` and the shared wrapper | `<Form methods={form}>` (`@/components/ui/form/main`) | FF01 |
| `window.confirm("Hapus?")` | Native UI, no tokens | `ConfirmDialog` with `variant="destructive"` | FF08, FU01 |
| Native `<select>`, `type="date"`, `type="radio"`, raw `<button>`, `title=` tooltip, raw `<table>` | Native UI ignores tokens and a11y | shadcn replacement (`docs/DESIGN.md` → DS-N02) | FU01 |
| AG Grid, MUI DataGrid, react-window, react-select, react-datepicker, another UI kit | Second component model | `DataTable`, `@tanstack/react-virtual`, shadcn primitives | FU01 |
| `slate-*`, `blue-500`, hex, `rgb()`, `bg-white` in screen UI | Breaks tokens and the dark-mode target | Semantic tokens from `src/styles.css` | FU02 |
| `beforeLoad` guard or hidden button as the only check | UI is not a security boundary | Go `RequirePerm` and `requireSessionMiddleware`; guard, `<Can>`, sidebar are UX | FS01 |
| Gated screen with a guard but no `<Can>` or no sidebar `perm:` | Read-only users see buttons that always 403 | All three UI layers (`frontend-auth` Checklist B) | FS01 |
| `navigate({ to: next })` with an unchecked `next` | Open redirect | Same-origin relative check from `login-form.tsx` | FS04 |
| Secret in `import.meta.env.VITE_*` | Inlined into the client bundle | Server env; the browser gets only public config | FS05 |
| `dangerouslySetInnerHTML={{ __html: note }}` | Stored XSS | Text rendering; print builders use `escapeHtml` | FS03 |
| Idempotency key created per click or per `mutate` call | A retry sends a new key; the server applies the action twice | The key lifecycle of `frontend-api-client/references/client.md` → Idempotency key | FS10, FS12 |
| Idempotency key made once per page | A second entry with the same key and payload receives the replay of the first entry | The key lifecycle of `frontend-api-client/references/client.md` → Idempotency key (FS10) | FS10 |
| A lost answer shown as a failure, with the form left editable or closable without a check | The user edits or reopens, the key renews, and the committed action runs twice | Outcome layer (`@/hooks/use-command-outcome`; `frontend-api-client/references/client.md` → Mutation outcome states); read-only rule: `docs/DESIGN.md` → DS-M07 | FS10, FS12 |
| `onSuccess: () => queryClient.refetchQueries(..., { throwOnError: true })` returned or awaited in the mutation | A failed refresh turns a committed save into a mutation error (`query-core` `mutation.ts`) | Refresh after `mutateAsync` resolves, outside the mutation; show the saved-but-stale notice | FS12 |
| `"use client"`, `"use server"`, Next.js server actions, `next/link`, `next/router` | Next.js APIs | `Link`, `useNavigate`, route `loader`; `createServerFn` for each API operation (`frontend-api-client`) | — |
| `process.env.NEXT_PUBLIC_*` | Next.js env | `import.meta.env.VITE_*` (public only) | FS05 |
| `new Date().toLocaleString()` in render | Hydration mismatch; inconsistent format | `@/lib/utils` formatters | FD08 |
| `#/` in one file while the rest uses `@/` | Two alias styles | `@/...` | FA05 |
| Component over 400 lines mixing list, form, and dialogs | Hard to test and review | Split per `frontend-ui` → "Splitting a large component (FA08)" | FA08 |
