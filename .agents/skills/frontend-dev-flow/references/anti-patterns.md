# Anti-patterns — Habits That Do Not Port

Each row is a habit from a React SPA, Next.js, an older TanStack setup, or old ERP code that is
wrong here. This is the only file in the skill that names banned APIs.

| Habit | Why it is wrong here | Do this | Rule |
|---|---|---|---|
| `fetch(...)` or `apiFetch(...)` in a component, hook, route, or loader | Untestable, duplicated keys, skips the service contract | `<feature>.service.ts` → query factory → feature hook | FA02 |
| `toast()` inside a service | A service has no UI channel; the message fires on every caller | `notificationAtom` / `errorAtom` in the hook or component | FD03 |
| axios instance, `setupCSRFToken`, or `FetchError` / `ResponseError` (axios shape) in new code | Legacy transport; the backend has no CSRF middleware | `apiFetch` + `ApiClientError`; `handleApiFormError` for forms | FA02, FD03, FS07 |
| Access or refresh token in `localStorage` / `sessionStorage` "to survive F5" | Any XSS reads it | In-memory `accessTokenAtom` + httpOnly refresh cookie + `resolveAuthToken` | FS02 |
| `store.set(currentUserAtom, ...)` or a token write during SSR | `jotaiStore` is shared by every server request: data leaks between users | Persist only in the browser (`if (!isServer)`) | FA07 |
| Local `z.object({...})` that copies a request or response shape | Two contracts that drift | Import from `@hris/shared/<module>/<feature>.schema` | FT02, FD01 |
| File that only re-exports shared schemas | Extra hop, hides the source | Import directly from `@hris/shared` | FD01 |
| `export type RequestUpdateXDTO = Partial<RequestXDTO>` | Named derivative drifts and spreads | Inline `Partial<Omit<RequestXDTO, "status">>` in the signature | FD01 |
| `ResponseXSchema.extend(...)` to "add a missing field" | Patches the contract locally | Fix the shared schema (contract lock, flow §6.2) | FD01 |
| `z.coerce.number()` in a form or search schema | Hides bad input, turns `""` into `0` | Convert at the form boundary; `zQueryNumber` / `zQueryBool` | FF04 |
| `queryKey` / `queryFn` written inline in a hook and again in the loader | Two keys, double fetch, missed invalidation | One query factory in `<feature>.queries.ts` | FA06 |
| `enabled: !!id` on a combined list + detail hook that exposes `refetch()` | Manual `refetch()` ignores `enabled`; stray `GET /<feature>/` 404s (real incident in `use.rm.ts` and five mirror modules) | `queryFn: id ? factory.detail(id).queryFn : skipToken` | FD10 |
| `refetch: () => Promise.all([list.refetch(), detail.refetch()])` in a combined hook | One query is always on `skipToken`; its `refetch()` sets the `error` state (`Missing queryFn`), so `isError` turns true after a "Refresh" click. | Call `refetch()` only on the active query, with the same condition as its `queryFn` (`frontend-api-client/references/client.md`) | FD10 |
| Search input `useState(search.search ?? "")` + `useDebounce` + an effect that patches the URL | `useState` reads the URL once: back or forward navigation leaves stale text in the input; the mount effect resets `page` to 1. (`forecast/recipe/use.recipe.ts` keeps a guarded manual debounce; `frontend-route/references/search-state.md`) | `useDebouncedUrlInput(search.search ?? "", commitSearch)` from `@/shared/hooks` (`frontend-route/references/search-state.md`) | FD04, FT05 |
| `queryClient.ensureQueryData` / `fetchQuery` / `prefetchQuery` in new code | Deprecated in TanStack Query 5.104 | `queryClient.query({ ...opts, staleTime: "static" })`; `infiniteQuery` for infinite options | FD05 |
| `useMutation({ mutationFn })` with inferred generics | Silently widens when the service changes | `useMutation<ResponseDTO, ApiClientError, RequestDTO>` | FT09 |
| Mutation inside a hook named `use<X>` | Mixes read and write concerns | `useForm<X>` / `useAction<X>` | FD10 |
| `import ... from "@/features/<other>/<other>.service"` | Couples features through internals | Import the other feature's queries or hook | FA03 |
| `inventory.fg.schema.ts` inside `features/inventory/fg/` | Repeats the ancestor folder | `fg.schema.ts` | FA09 |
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
| `beforeLoad` guard or hidden button as the only check | UI is not a security boundary | Backend `requirePerm`; guard, `<Can>`, sidebar are UX | FS01 |
| Gated screen with a guard but no `<Can>` or no sidebar `perm:` | Read-only users see buttons that always 403 | All three UI layers (`frontend-auth` Checklist B) | FS01 |
| `navigate({ to: next })` with an unchecked `next` | Open redirect | Same-origin relative check from `login-form.tsx` | FS04 |
| Secret in `import.meta.env.VITE_*` | Inlined into the client bundle | Backend env; the browser gets only public config | FS05 |
| `dangerouslySetInnerHTML={{ __html: note }}` | Stored XSS | Text rendering; print builders use `escapeHtml` | FS03 |
| Idempotency key created per click or per `mutate` call | A retry sends a new key; the server applies the action twice | The key lifecycle of `frontend-api-client/references/client.md` → Idempotency key | FS10, FS12 |
| Idempotency key made once per page | A second entry with the same key and payload receives the replay of the first entry | The key lifecycle of `frontend-api-client/references/client.md` → Idempotency key (FS10) | FS10 |
| A lost answer shown as a failure, with the form left editable or closable without a check | The user edits or reopens, the key renews, and the committed action runs twice | Outcome layer (`@/hooks/use-command-outcome`; `frontend-api-client/references/client.md` → Mutation outcome states); read-only rule: `docs/DESIGN.md` → DS-M07 | FS10, FS12 |
| `onSuccess: () => queryClient.refetchQueries(..., { throwOnError: true })` returned or awaited in the mutation | A failed refresh turns a committed save into a mutation error (`query-core` `mutation.ts`) | Refresh after `mutateAsync` resolves, outside the mutation; show the saved-but-stale notice | FS12 |
| `"use client"`, `"use server"`, Next.js server actions, `next/link`, `next/router` | Next.js APIs | `Link`, `useNavigate`, route `loader`; `createServerFn` only for server-only logic, never for CRUD | — |
| `process.env.NEXT_PUBLIC_*` | Next.js env | `import.meta.env.VITE_*` (public only) | FS05 |
| `new Date().toLocaleString()` in render | Hydration mismatch; inconsistent format | `@/lib/utils` formatters | FD08 |
| `#/` in one file while the rest uses `@/` | Two alias styles | `@/...` | FA05 |
| Component over 400 lines mixing list, form, and dialogs | Hard to test and review | Split per `frontend-ui` → "Splitting a large component (FA08)" | FA08 |
