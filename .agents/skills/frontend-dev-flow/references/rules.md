# Frontend SOP — Rule Index

This is the binding rule catalog for `apps/web`. Every rule has an ID. Skills, plans, specs,
and reviews cite the ID (for example "violates FD03"). Backend rule IDs are in
`backend-dev-flow/references/rules.md`. Frontend IDs all start with `F`.

- **MUST** / **MUST NOT** — hard rule. A violation is a Critical review finding.
- **SHOULD** / **SHOULD NOT** — default. Deviate only with a code comment that gives the reason.
- **Enforced by** — `compiler` (`bun run typecheck`), `conventions` (`bun run check:conventions`,
  rule F00x / FS1), `arch` (`bun run check:arch`, rule FLx / FNx / palette), `test`, `verify`
  (`frontend-verify` step 6 greps on added lines), `security` (`bun run check:security` at the
  repo root), or `review`. Prefer rules that a tool enforces.

Machine rule IDs from the existing gates (keep them; they appear in tool output):

| Tool ID | Gate | Catalog rule |
|---|---|---|
| F001 no explicit `any` | conventions, error | FT01 |
| F002 mutation hook naming | conventions, error | FD10 |
| F003 component ≤ 400 lines | conventions, warn | FA08 |
| F004 `useMutation` explicit generic | conventions, error | FT09 |
| F005 no local schema mirror | conventions, warn + arch test | FT02, FD01 |
| F006 no `unknown` in exported return types | conventions, warn | FT03 |
| F007 no `z.coerce.*` | conventions, error | FF04 |
| F008 renderer header has `meta.label` | conventions, error | FU09 |
| FS1 no cross-feature `.service.ts` import | conventions, error | FA03 |
| FA01 route file shape | conventions, error (`fa01-route-file-shape.ts`) | FA01 |
| FA02 a `<name>Fn` server function called only in `*.service.ts` or `*.functions.ts` | conventions, error (`fa02-api-call-in-service.ts`) | FA02 |
| FA05 deep relative import | conventions, error (`fa05-deep-relative-import.ts`) | FA05 |
| FA06 literal query key | conventions, error (`fa06-literal-query-key.ts`) | FA06 |
| FD04 no `.parse(search)` in `validateSearch` | conventions, error (`fd04-validate-search-parse.ts`) | FD04 |
| FL1–FL3 layer direction | arch (`layers.arch.test.ts`) | FA04 |
| FN1 leaf-prefix file names | arch (`naming.arch.test.ts`) | FA09 |
| FA01b no `shared/` folder under `src/features` | arch (`feature-folders.arch.test.ts`) | FA01b |
| F005 contract (no wire schema in the web) | arch (`f005-schema-contract.arch.test.ts`) | FT02, FD01 |
| DS-C01, DS-C03, DS-C04, DS-T01 | arch (`palette.arch.test.ts`) | FU02 |

Docs for the existing gates: `docs/conventions/frontend-check-conventions.md` and
`docs/conventions/frontend-architecture-tests.md`.

Terms used below:
- **server function** — a `createServerFn` in `<feature>.functions.ts`. It runs on the BFF, reads the
  session, and calls the Go API through `bffCall` (`apps/web/src/lib/session-context.server.ts`).
- **service** — an exported function in `<feature>.service.ts`. It calls a server function of its feature
  and returns the data through `unwrapBff` (`@/lib/bff-result`).
- **query factory** — the `queryOptions` object in `<feature>.queries.ts`.
- **feature hook** — a hook in `use.<feature>.ts` that consumes the query factory or wraps a
  mutation.

## FA — Architecture

| ID | Rule | Enforced by |
|---|---|---|
| FA01 | MUST put feature logic in `src/features/<module>/` (sub-module: `src/features/<module>/<sub>/`), named like the Go module in `apps/api/internal/modules/<module>/`. Route files in `src/app/(application)/<module>/` only declare `beforeLoad`, `validateSearch`, `loaderDeps`, `loader`, `pendingComponent`, and a page component that renders the feature component. A route file has no helper export and no business component | conv (route-file shape check, T8) + review |
| FA01b | MUST NOT create a `shared/` folder under `src/features`. A helper lives at the root of its feature or in the one sub-feature that uses it. The one existing folder sits in the baseline of `feature-folders.arch.test.ts` and only shrinks. (The app-wide `@/shared/*` folder is not under `src/features`.) | arch (`feature-folders.arch.test.ts`) |
| FA02 | MUST call the API only through a server function of the feature (`<feature>.functions.ts`, `createServerFn` + `requireSessionMiddleware` + `bffCall`), and call that server function only from the feature service (`<feature>.service.ts`). The browser never calls the Go API. Auth endpoints go only through `features/auth/auth.service.ts` and `auth.functions.ts`. Components, hooks, routes, and loaders never call `fetch`, a `*Fn` server function, or `axios` directly. The one exception is `postFile` in `features/me/file-upload.ts`, which posts to the file routes of this app | conventions (FA02) + verify (6e) + review |
| FA03 | MAY import another feature's queries, hooks, labels, types, and components. MUST NOT import another feature's `.service.ts`. Keep feature dependencies acyclic | conventions (FS1) + review |
| FA04 | MUST keep the layer direction: `@hris/shared` schema (+ FE `*.schema.ts` / `*.labels.ts`) → `<feature>.service.ts` → `<feature>.queries.ts` → `use.<feature>.ts` → components → route files. A lower layer never imports an upper layer. Keep a renderer that a hook imports at the feature root, not in `components/` (L191) | arch (FL1–FL3) + review |
| FA05 | MUST import across folders with the `@/` alias (`@/features/master/unit/unit.queries`). `tsconfig.json` also maps `#/`, but no code uses it; do not mix the two. A relative import is `./x` or `../x` only; `../../` and deeper are banned everywhere in `apps/web/src` | conv (FA05 deep relative import check, T8) |
| FA06 | MUST use TanStack Query as the only cache for server data. `getRouter()` (`src/router.tsx`) creates the `QueryClient` with `MakeQueryClient()` and wires `setupRouterSsrQueryIntegration`. `queryKey` and `queryFn` live only in the query factory. A string literal as `queryKey` fails also in `invalidateQueries`, `refetchQueries`, and `setQueryData`: use the root constants of the factories. No SWR, no Apollo, no module-level data cache | conv (FA06 literal key check, T8) + review (the other points) |
| FA07 | MUST NOT write request or user data into module-level state on the server. `jotaiStore` (`@/lib/store`) is one instance in the browser and one instance per request on the server; on the server without a request context it throws. The protected shell `(application)/route.tsx` and `(auth)/login.tsx` render on the server and send `Cache-Control: private, no-store` (`userDataHeaders`). A route with user data sets the same header | test (`store.request-scope.test.ts`) + review |
| FA08 | SHOULD keep a component file at 400 lines or less. Split it with `frontend-ui` → "Splitting a large component (FA08)" | conventions (F003, warn) |
| FA09 | MUST name feature files with the leaf folder name only: `<leaf>.schema.ts`, `<leaf>.service.ts`, `<leaf>.queries.ts`, `use.<leaf>.ts`, `<leaf>.labels.ts`. Never repeat an ancestor folder (`rbac.division.schema.ts` inside `features/rbac/division/` is wrong). Folders and files are kebab-case | arch (FN1) |
| FA10 | MAY round a number for display (`toFixed`, `Intl.NumberFormat`, `Math.round` of a progress percent). MUST NOT compute a business value (a total, a salary, a rate, a leave balance) on the client. The client shows the value that the backend sends. The backend number types and their exceptions are in D07 and ADR 0016 | review |

## FT — TypeScript and React

| ID | Rule | Enforced by |
|---|---|---|
| FT01 | MUST NOT use `any`, `as any`, `Record<string, any>`, a bare `Function` type, or `@ts-ignore`. `as unknown as X` needs a `// reason: ...` comment. Accepted exceptions: the `control?: any` / `UseFormReturn<any>` prop of the generic form primitives in `src/components/ui/form/*.tsx`, and mock plumbing in test files | conventions (F001) + review |
| FT02 | MUST take API types from `@/lib/contract-types` (aliases of the generated types of `@hris/contract`: `ResponseUnitDTO`, `QueryUnitDTO`) and enums from `@hris/shared/enums`. Never write a local `z.object` or interface that copies a wire shape. Never import a `Response…` or `Param…` name from `@hris/shared`. Never use an index-signature type (`{ [key: string]: unknown }`) to avoid a missing contract | conventions (F005) + arch + review |
| FT03 | MUST narrow `unknown` data (`ApiClientError.body`, `JSON.parse`, `localStorage`) with Zod `safeParse` or a type guard before use. An exported function return type does not contain `unknown` | conventions (F006, warn) + review |
| FT04 | MUST write function components and custom hooks only. Error boundaries come from the router (`defaultErrorComponent: RouteError`, `CatchBoundary`). MUST follow the Rules of Hooks | compiler + review (no ESLint in `apps/web`) |
| FT05 | MUST NOT use `useEffect` to derive or copy state, or to fetch data. Compute during render, handle it in the event handler, or use TanStack Query. Accepted effects: the debounce timer (`useDebounce`), the URL commit of a debounced search (prefer `useDebouncedUrlInput`), `form.reset(...)` when a dialog opens with loaded data, the idempotency key reset when a dialog opens (FS10; not while an outcome is uncertain, FS12), and DOM listeners with a cleanup | review |
| FT06 | MUST type props with a named `Props` type or interface in the component file. No `React.FC`. Callback props are `onX` | compiler + review |
| FT07 | MUST NOT add a state library (Redux, Zustand, MobX, Valtio). Jotai atoms exist only for app-wide state: the auth session (`features/auth/auth.store.ts`), `errorAtom` / `notificationAtom` (`@/shared/store`), and import-sheet state. Server data stays in TanStack Query; list state stays in the URL | review |
| FT08 | MUST give every list item a stable `key` from the data id (`key={row.id}`). Never the array index for data rows | review |
| FT09 | MUST declare `useMutation<ResponseDTO, ApiClientError, RequestDTO>` with explicit generics, and an explicit return type on every service (`Promise<ResponseUnitDTO>`, `Promise<PaginatedResponse<...>>`, `Promise<void>`) | conventions (F004) + review |

## FD — Data and contract

| ID | Rule | Enforced by |
|---|---|---|
| FD01 | MUST change a wire shape only in `packages/contract/openapi/`, before the frontend uses it (contract lock, flow §6.2). `apps/web/src/lib/contract-types.ts` holds only aliases (`Schema<"Name">`, `OperationQuery<path, method>`), never a field list. A FE `*.schema.ts` file holds only form extensions (`RequestXBaseSchema.extend(...)`) and form converters. No file that only re-exports contract types. No named derivative DTO export (`export type RequestUpdateXDTO`); write `Partial<Omit<RequestXDTO, "status">>` inline in the function signature. Services take raw `string` / `number` ids | conventions (F005) + arch + review |
| FD02 | MUST give every service an explicit DTO return type from `@/lib/contract-types`. The BFF unwraps the `{ data }` envelope and `unwrapBff` returns it, so the service returns `data`. A paged list returns `ResponseXListDTO` (`items`, `total`, `page`, `take`, `query`). A non-paged option list returns the contract `ResponseXOptionDTO[]`; never a local list wrapper. The web app does not parse a response at runtime | compiler + review |
| FD03 | MUST let API errors surface: a failed call is a `BffResult` value, and `unwrapBff` throws `ApiClientError(status, message, body)` for every non-2xx. Services have no try/catch. Feature hooks type the error as `ApiClientError`. Forms map field errors with `handleApiFormError` (FF06); other mutations show `errorAtom` toasts; route loaders fall to `RouteError` (403 shows "Akses Ditolak"). Never swallow an error | review |
| FD04 | MUST keep list state in URL search params. Call the one lenient search helper of `@/lib/list-search` in `validateSearch`, with the shared query schema. Never call `<Schema>.parse(search)`. Set `loaderDeps: ({ search }) => ({ search })`. Add a `use<X>TableState` hook that reads `useSearch({ from })`. It writes `navigate({ search: (prev) => ({ ...prev, ...next }) })`. Mode 1 (`paged`) keeps `page`, `take`, filters, and sort in the URL. Modes 2 (`infinite`) and 3 (`infinite-virtual`) keep only filters and sort. Remove dropped URL keys with `stripSearchParams` in `search.middlewares`. `validateSearch` adds defaults to the URL but never removes keys (L254). The helper returns every known key. It uses the schema default for a missing or invalid value. It never throws, so a bad URL value never shows the route error page. A parent route merges the raw search (L324). A filter or sort change resets `page: 1`. A search input that mirrors a URL param uses `useDebouncedUrlInput` from `@/shared/hooks` (500 ms). Never use `useState(search.x)` + `useDebounce` + an effect (`anti-patterns.md`) | conv (no `.parse(search)` in `validateSearch`, T8) + review (the rest) |
| FD05 | MUST refresh data through TanStack Query: after a mutation, `invalidateQueries({ queryKey: [FEATURE_KEY], type: "all" })` with the root key constant from the query factory. Exception: remove a server-hydrated query with no observer with `removeQueries`; never refetch it with `type: "all"`. Example: a sign-in or logout removes the `AUTH_ME_KEY` entry (L600). New or changed loaders prefetch with `context.queryClient.query({ ...opts, staleTime: "static" })` (or `infiniteQuery`). A list that follows the URL search never waits: start it with `startQuery` / `startInfiniteQuery` (`@/lib/loader-prefetch`), and show `TableSkeleton` and `TableLoadError` in the table (`frontend-route` → Loaders). `ensureQueryData`, `fetchQuery`, `prefetchQuery`, and their infinite forms are deprecated in TanStack Query 5.104; existing routes still use `ensureQueryData` — replace it when you touch the line | verify (6d, added lines) + review |
| FD06 | MUST run independent calls in parallel (`Promise.all` in a loader). MUST NOT call the API in a loop per row (HTTP N+1); ask the backend for a batch endpoint (`backend-endpoint`) | review |
| FD07 | MUST treat loaders and `beforeLoad` as code that can run on the server and in the browser. They call the query factory through `context.queryClient` and guards through `context.store`. They never call a service or a server function directly and never read `process.env` | review |
| FD08 | MUST format dates, numbers, and money with the helpers in `@/lib/utils` (`formatWib`, `formatNumber`, `formatQuantity`, `formatCurrency`, `formatPercent`). No ad-hoc `toLocaleString()` in render | review |
| FD09 | MUST NOT treat a total computed in the browser as the saved value. Browser totals are display only; the API response is the value the page shows after submit | review |
| FD10 | MUST split feature hooks by purpose. READ `use<X>`: list and detail. Gate it with `skipToken` in `queryFn`, never `enabled`. Its `refetch` calls only the active query. WRITE `useForm<X>`: create and update. ACTION `useAction<X>`: status, bulk, delete, and custom verbs. `use<X>TableState` holds the URL state. `use<X>Query` flattens `items` and `meta`. Name a hook that calls `useMutation` `useForm*` or `useAction*`. This holds for a direct call and for a call through a local `use*Mutation` wrapper. F002 checks both forms. `f002-baseline.ts` holds the existing violations, the existing direct hooks included. It only shrinks | conventions (F002) + review |

## FF — Forms

| ID | Rule | Enforced by |
|---|---|---|
| FF01 | MUST build forms with `react-hook-form` (`useForm` + `zodResolver` from `@hookform/resolvers/zod`), the `<Form methods={form}>` wrapper (`@/components/ui/form/main`), and the `*Form` field wrappers (`InputForm`, `SelectForm`, `DatePickerForm`, `CheckboxForm`, ...). One Zod schema per form: the shared request schema, or a FE `.extend()` of it | review |
| FF02 | MUST derive the form schema from the form-only schema of `@hris/shared` (`RequestXBaseSchema.extend({...})`), which declares its contract request with `satisfies ContractSchema<"RequestX">`. MUST type the converter with the contract DTO (`toXRequest(values): RequestXDTO`), so contract drift fails `typecheck` | compiler |
| FF03 | MUST use the contract request field names (snake_case) as form field names. No rename layer | review |
| FF04 | MUST NOT use `z.coerce.*` anywhere. Convert at the form boundary: `numberAsString` input plus a converter, `Number(...)`, or the shared `zQueryNumber` / `zQueryBool` for URL values | conventions (F007) |
| FF05 | MUST treat client validation as UX only. The Go API validates each request against the OpenAPI spec; never skip error handling because "the form already checked it" | review |
| FF06 | MUST map API errors back onto the form: `handleApiFormError(error, form.setError, { mapPath, onUnmappedIssue })` from `@/lib/utils/error` for 400 / 422 `details`. An unmapped issue becomes a form message. Other errors go to the `errorAtom` toast | review |
| FF07 | MUST submit through a `useForm<X>` / `useAction<X>` mutation hook (`mutateAsync` in a try/catch, or `mutate` with callbacks). No raw `fetch` in a click handler | review |
| FF08 | MUST confirm destructive actions with `ConfirmDialog` (`@/components/ui/dialog/dialog.confirm`, `variant="destructive"`) and send them through an action hook. A link or a GET request never mutates. Never `window.confirm` | verify (6c) + review |

## FU — UI and accessibility

When a change removes or disables working behavior, ask the user first or keep it (L030).

When a fix restores a removed section, remove or merge the section that replaced it in the same plan (L200).

| ID | Rule | Enforced by |
|---|---|---|
| FU01 | MUST use the shadcn primitives in `@/components/ui` (Radix per-primitive packages `@radix-ui/react-*`). No native `<select>`, date / time / checkbox / radio / range inputs, raw `<button>` / `<textarea>`, `<details>`, `<progress>`, `<dialog>`, `alert` / `confirm` / `prompt`, `title=` tooltips, or raw `<table>` in features and routes (DS-N01–N05). Data tables use `DataTable` (`@/components/ui/table/data`, TanStack Table v8). Long lists use `@tanstack/react-virtual`. No other UI kit | verify (6c) + review |
| FU02 | MUST use semantic color tokens (`bg-primary`, `text-muted-foreground`, `border-info/25`). No palette classes, hex, `rgb()`, `oklch()`, or inline `style` colors (DS-C01–C07) | arch (palette) + verify (6a, 6b) + review |
| FU03 | MUST build mobile-first, full-width page roots (`flex w-full flex-col gap-5`). Wide tables scroll inside their own container, never the page (DS-L01–L05) | review |
| FU04 | MUST show loading (`TableSkeleton` / `Skeleton`, or the route `pendingComponent`), empty, and error states for every data view. Disable submit while a mutation is pending. Infinite lists keep a visible "Muat lagi" button | review |
| FU05 | MUST make every interactive element keyboard-reachable with an accessible name. Icon buttons have `aria-label`. Dialogs and sheets have a title (`sr-only` allowed) (DS-A02–A05) | review |
| FU06 | MUST NOT sort, filter, or paginate API page data in the browser. The API owns it through `sortBy`, `sortOrder`, `page`, `take`, and filters; the table writes URL changes | review |
| FU07 | MUST map enum values to labels in `<feature>.labels.ts` typed `Record<XEnumDTO, ...>` with the shared enum type (`leave-type.labels.ts` in `frontend-ui/references/data-table.md`), so a new enum value fails `typecheck` | compiler |
| FU08 | MUST write user-facing text in Indonesian. Identifiers stay English. Use the glossary terms of `docs/DESIGN.md` (DS-W06–W11) | review |
| FU09 | MUST set `meta.label` on a table column whose `header` is a renderer: a function, a helper call, or a spread that replaces `header`. An empty string `header` (action column) needs it too. Use the first line of the header text the table shows, dynamic parts included. The column settings panel shows it; without it the panel shows the raw column id (L100) | conventions (F008) |
| FU10 | MUST follow the screen patterns in `docs/DESIGN.md` → Screen Patterns for a new screen and for the part a change touches: one floorplan, side panel or page by the side-panel test (DS-F04; a Dialog only for decisions and confirmations), at most one primary action, the message channel by situation, the standard action labels (DS-F01–F06, DS-G01–G06, DS-O01–O06, DS-B01–B05, DS-M01–M07, DS-W01–W11; `frontend-design`) | review |

## FS — Security

| ID | Rule | Enforced by |
|---|---|---|
| FS01 | MUST treat the Go API `RequirePerm` on every route, and `requireSessionMiddleware` on every server function, as the security boundary. Every gated screen still needs all three UI layers. Without them it is broken for non-admin users. Layer 1: route `beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.<module>.<key>)`. Layer 2: `<Can perm={...}>` around write controls. Layer 3: a `perm:` on the sidebar entry. These layers are UX only. Exception, authenticated-only (backend S01): a self-service screen under `(application)/me/` has the shell guard only. It calls only `/api/app/me/*` | test + review |
| FS02 | MUST keep every token (access, refresh, act-as) in the Redis session of the BFF. The browser holds only the cookie `__Host-hris_session` (random ID, `Secure`, `HttpOnly`, `Path=/`, no `Domain`, `SameSite=Lax`, set only through `SESSION_COOKIE_OPTIONS`). No token in an atom, `localStorage`, `sessionStorage`, a URL, a log, a query cache, or a server function result. Sign-in and act-as start or end rotate the session ID | verify (6f) + security (FSEC001) + test (`session*.test.ts`) + review |
| FS03 | MUST NOT use `dangerouslySetInnerHTML` (none exists today; DOMPurify is not installed). Print HTML builders (`*-print.ts`, `@/lib/utils/print-report`) MUST pass every interpolated value through their `escapeHtml`. User data in `href` / `src` needs an `http:` / `https:` check | security (FSEC002) + review |
| FS04 | MUST accept a redirect target (`next` search param) only when it is a same-origin relative path: `next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login")` (`login-form.tsx`) | security (FSEC004) + review |
| FS05 | MUST NOT put a secret in `import.meta.env.VITE_*`. Allowed public values are the `VITE_*` entries of `apps/web/.env.example` (`VITE_BRAND_NAME`, `VITE_APP_ENV`, and the sheet links). The server values `BFF_SECRET`, `API_URL`, `REDIS_URL`, `APP_ORIGIN`, and `TRUSTED_PROXY` have no `VITE_` prefix and are read only in `.server.ts` files through `readServerEnv` (`@/lib/app-env`) | security (FSEC003) + test (`server-env.test.ts`) + review |
| FS06 | MUST NOT render a stack trace. Unknown errors show a generic Indonesian message; `RouteError` strips ANSI codes from messages. Never log tokens or full request bodies with `console.*` | review |
| FS07 | MUST keep the CSRF model of ADR 0033 §4: `createCsrfMiddleware` with the options of `csrfMiddlewareOptions` in the `requestMiddleware` of `apps/web/src/start.ts`. It checks `Sec-Fetch-Site`, then an exact `Origin` match, and refuses a request with neither. No `Referer` fallback. A state-changing server function uses `method: "POST"`. A file route also calls `isCsrfAllowed`. MUST NOT add a server function or route that skips the session check, or a generic proxy that forwards a path from the request | test (`csrf.test.ts`, `start.wiring.test.ts`) + review |
| FS08 | MUST NOT weaken the transport setup: the BFF sends the BFF secret header, the client IP header (only a valid IP, from the socket or from the last `X-Forwarded-For` value when `TRUSTED_PROXY` is `true`), and the Bearer token; `redirect: "error"` and a 30 s timeout stay. No API response header reaches the browser. `start.ts` sets the CSP (nonce per request in production, no `'unsafe-inline'` or `'unsafe-eval'` in `script-src`), `X-Content-Type-Options`, and `Referrer-Policy` on every answer. The query client does not retry 401 / 403 / 429 (`@/lib/query`) | test (`api.server.test.ts`, `csp.test.ts`) + review |
| FS09 | MUST NOT send owner, permission, role, status-of-approval, or computed totals from client state as an authority. The Go API computes and checks them. Ids and slugs come from route params or loaded data | review |
| FS10 | MUST send an `idempotency_key` for every mutation whose contract request has one (for example a leave request): one `crypto.randomUUID()` per dialog open, a new key when the payload changes, a reset after success (`frontend-api-client/references/client.md` → Idempotency key). Exception: while an outcome is uncertain (FS12), keep the key and the payload; never renew the key on a reopen, a payload edit, or a rejection that does not prove the first attempt failed. A disabled button is not the double-submit guard | test + review |
| FS11 | MUST keep personal data out of URLs, query keys, and logs: search params hold ids, slugs, filters, sort, and paging only | review |
| FS12 | MUST give a write hook with an `idempotency_key` the outcome states of the shared outcome layer (`@/hooks/use-command-outcome`, ADR 0015): idle, saving, confirmed success, confirmed failure, uncertain, and refresh failed after success. The hook reads the identity at each send and throws `ApiOutcomeUnknownError` (reason `identity`) when it changed. The classifier (`@/lib/mutation-outcome`) is fail-safe: only a 4xx with a body, or a 5xx with a domain code other than `INTERNAL_SERVER_ERROR`, is a confirmed failure. Every other error after the send is uncertain: `ApiOutcomeUnknownError` (identity change before the send), a failed server function call that is not an `ApiClientError`, a 5xx without the API envelope or with `INTERNAL_SERVER_ERROR`, a 4xx without a body, and any error that is not an `ApiClientError`. While uncertain (DS-M07): the form is read-only, "Kirim Ulang" resends the same key and payload, the identity is checked at each send, and a resend rejection resolves the outcome only for a code the server raises after its replay check and nothing before it (the caller lists these per command). The refresh after a commit runs outside the mutation and never changes the outcome. The pending attempt lives in the component that stays mounted while the data hides, from the moment the send starts (an in-flight lock), as one attempt slot whose transitions apply only for the attempt key they name; while it exists, the other write forms that share that slot are read-only. Other write forms of the page keep their own rules. Reference: `apps/web/src/test/hooks/use.command-outcome.test.tsx`; no HRIS screen uses the layer yet | review (`frontend-code-review`); no machine gate |

## FQ — Tests and quality

| ID | Rule | Enforced by |
|---|---|---|
| FQ01 | MUST write tests first for services, query factories, feature hooks, FE schemas and converters, and pure helpers. Tests live in `src/test/<module>/...` (the path mirrors `src/features/`) and run in `bun run test:logic` | test + review |
| FQ02 | SHOULD add component tests (RTL + jsdom, `bun run test:ui`) only for behavior risk: permission gating, submit and error states, keyboard flows, critical conditional rendering. No snapshot tests for styling | review |
| FQ03 | MUST mock only the boundary below the layer under test: `vi.mock("@/features/<x>/<x>.functions")` for a service test, a fake `fetch` and a fake Redis for BFF server code, `vi.mock("@/features/<x>/<x>.service")` for a hook test, the feature hook module for a component test. Never mock shadcn primitives | review |
| FQ04 | MUST test permission gating for each gated screen: `requirePermission(store, key)` throws for a user without the key, passes with it, and does not throw before the user loads; the sidebar filter hides the entry | test |
| FQ05 | MUST NOT skip, `.only`, or weaken a test or a convention rule to get green | review |
| FQ06 | MUST ask before browser or Playwright runs; they hit the dev database | review |
| FQ07 | MUST assert the exact server function calls: `expect(vi.mocked(fns.xListFn).mock.calls).toEqual([[{ data: { params, query, body } }]])`. One call per list or detail; no call per row. Mutations with an `idempotency_key` assert the key reuse and reset | test |
| FQ08 | MUST test each write hook that uses the outcome layer (FS12) on these paths: a server rejection (the form unlocks, no uncertain state); a commit whose answer is lost, then "Kirim Ulang" with the same key and payload that gets the replay; a rejected resend that keeps the uncertain state (429, generic 422); an identity change before a resend, including a send that waited offline (zero requests); and a commit whose refresh fails or stays paused (the success stays, the saved-but-stale notice shows). The UI suite proves the hand-off from the closed dialog to the page that stays (`frontend-testing/references/patterns.md` → Mutation outcome) | review (`frontend-code-review`); no machine gate |
