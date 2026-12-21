# Frontend Architecture — Decisions and Reasons

Checked 2026-12-21 against `apps/web/package.json`, the source in `apps/web/src`, and
`docs/architecture/0031-go-api.md` to `0034-river-jobs.md`. Re-check the "Revisit when" column before you
propose a change. Versions and config: `setup.md`.

## Decisions

| # | Decision | Reason | Revisit when |
|---|---|---|---|
| 1 | **TanStack Start + React 19** on Vite 8, Nitro for the server build | Type-safe file routing, SSR, and one Vite app. Routes in `src/app/` (`routesDirectory: 'app'`) | — |
| 2 | **BFF**: the browser calls only this app. Server functions and file routes call the Go API (ADR 0033) | The browser holds no token. A session cookie maps to a Redis session. The Go API listens on loopback and trusts only the BFF secret. No generic proxy: the BFF cannot forward an unlisted path | A second web app needs its own origin and cookie; the API moves to another host |
| 3 | **Three-layer data path**: `<feature>.functions.ts` (server functions) ← `<feature>.service.ts` (browser side, `unwrapBff`) ← queries and hooks | One place per endpoint, explicit DTO return types, easy to mock in tests (FA02, FQ03). `bffCall` owns the session, the token, the refresh, and the 401 rules | — |
| 4 | **TanStack Query** as the only server-data cache, wired with `@tanstack/react-router-ssr-query` | Loader prefetch and component hooks share one `queryOptions` factory; invalidation after mutations (FA06, FD05) | — |
| 5 | **`@hris/contract` (OpenAPI) as the wire contract**; `@hris/shared` keeps form-only Zod 4 schemas (ADR 0032) | The spec is the one source for the Go API and the web. `contract-types.ts` names the generated types. A form schema declares the request type with `satisfies`, so contract drift fails `typecheck` (FT02, FF02). No runtime Zod parse of a response | A third client needs the contract |
| 6 | **Jotai** for app-wide client state only | One `jotaiStore` shared by React and router guards (`context.store`): the user and act-as atoms, `errorAtom` / `notificationAtom` toasts. One instance per request on the server (FA07). URL holds list state; Query holds server data (FT07) | — |
| 7 | **react-hook-form 7 + `@hookform/resolvers/zod` + Zod 4** for forms | Existing form primitives in `src/components/ui/form/*` (`InputForm`, `SelectForm`, ...) wrap `Controller`. `handleApiFormError` maps API `details` to fields (FF01, FF06) | — |
| 8 | **shadcn/ui on Radix** (per-primitive `@radix-ui/react-*` packages) + Tailwind 4 | Source in repo, tuned to `src/styles.css` tokens (FU01, FU02). No `components.json` yet; add components by copying the registry source (`frontend-ui`) | — |
| 9 | **TanStack Table 8** in one shared `DataTable` (`src/components/ui/table/data.tsx`) | Server-driven paging and sort through the URL; column visibility, order, pinning, selection, expanded rows, CSV and print report actions (FU06) | Table 9 is adopted on purpose |
| 10 | **List loading modes**: `paged` (default), `infinite`, `infinite-virtual`. The user picks per screen | Endpoint contract: `frontend-route/references/list-modes.md` → Endpoint contract. Which screens use which mode: `frontend-ui/references/data-table.md` → One core, three modes | — |
| 11 | **TanStack Virtual** (`@tanstack/react-virtual`) | `DataTable` renders only the rows in its scroll viewport (`virtualize`, on by default) | — |
| 12 | **No ESLint or Prettier** in `apps/web` | Lint-type rules run as ts-morph conventions (`scripts/check-conventions.ts`, F001–F008, FA01, FA02, FA05, FA06, FD04, FS1) and archunit tests (`src/test/arch/`) | The team adds a linter |
| 13 | **Vitest 4 + Testing Library + jsdom**, two suites | `test:logic` (services, queries, hooks, helpers, server code) is in the gate; `test:ui` (component tests) is a separate CI job | — |
| 14 | **Protected shell renders on the server** | The session cookie reaches page requests, so the guard runs on the server and redirects before the HTML is sent (ADR 0033 §9). The shell and `/login` send `Cache-Control: private, no-store` (FA07) | — |
| 15 | **CSRF and CSP as request middleware** in `src/start.ts` | One place covers each server function, server route, and page. CSRF checks `Sec-Fetch-Site`, then `Origin`. CSP uses a nonce per request (FS07, FS08) | — |
| 16 | **TanStack Devtools** (`@tanstack/react-devtools`, router panel) in `__root.tsx` | One dev panel. `@tanstack/devtools-vite` removes it from the production build [Likely] | — |

## Request flow (mode 1, `paged`)

The flow uses the target module `master/leave-type`; it is not existing code. HRIS code with the
same flow: `src/app/(application)/user/index.tsx` and `src/features/user/`.

```
GET /master/leave-type?search=tahun&page=2
  app/(application)/route.tsx  beforeLoad (server render)                  (UX only)
    └─ resolveShell(context.store, context.queryClient) → shellSessionFn
       no session → redirect({ to: "/login", search: { next: location.href } })
       /me → store.set(currentUserAtom, me.account)
  app/(application)/master/leave-type/index.tsx
    ├─ beforeLoad: requirePermission(context.store, PERMISSIONS.master.leaveTypeRead)  (FS01, UX)
    ├─ validateSearch: lenient helper of @/lib/list-search with the shared query schema (FD04)
    ├─ loaderDeps: ({ search }) => ({ search })
    └─ loader: startQuery(context.queryClient, leaveTypeQueries.list(deps.search))   (FD05, never awaited)
         queryFn → service.list(params) → leaveTypeListFn({ data: { query } })    (server function, GET)
           ├─ requireSessionMiddleware: cookie → Redis session; refresh under a lock when the token is near expiry
           ├─ bffCall → api.server.ts → Go API (Bearer, BFF secret, client IP)
           └─ non-2xx → BffResult { ok: false, status, message, body } → unwrapBff throws ApiClientError  (FD03)
  component: useLeaveTypeTableState() → useLeaveTypeQuery(params) → <DataTable />

POST create (react-hook-form → useMutation)
  form.handleSubmit(onSubmit) → toLeaveTypeRequest(values) → create.mutateAsync(body)
    service.create(body) → leaveTypeCreateFn({ data: { body } })  (server function, POST: the CSRF check applies)
      400/422 → ApiClientError with body.details → handleApiFormError(error, form.setError)  (FF06)
  onSuccess → notificationAtom toast + invalidateQueries({ queryKey: [LEAVE_TYPE_KEY], type: "all" })
```

## Infinite list (modes 2 and 3)

Owners: query options in `frontend-api-client/references/client.md` → Infinite query; table side in
`frontend-ui/references/data-table.md` → One core, three modes; route side in
`frontend-route/references/list-modes.md`. No HRIS list uses mode 2 or 3 yet.

## Contract chain

```
packages/contract/openapi/ (spec-first, ADR 0032) ─► bundle + generate (bun run --cwd packages/contract generate)
   ├─► apps/api/internal/contract/api.gen.go + rbac/permissions_gen.go ─► Go handlers, request validator
   └─► packages/contract/src/api.gen.ts + permissions.gen.ts
          ├─► apps/web/src/lib/contract-types.ts ─► service signatures → query factory → hooks → components
          └─► packages/shared form schemas (`satisfies ContractSchema<...>`) → form .extend() + converter
```

A contract change breaks the web app at type check (flow §6.2): run `bun run --cwd packages/contract gate`, then
`bun run --cwd apps/web typecheck`. `bun scripts/check-parity.ts --strict` checks module and enum parity.

## Directory layout

```
apps/web/
├─ vite.config.ts            # devtools(), nitro(), tailwindcss(), tanstackStart({ router: { routesDirectory: "app" } }), viteReact(); no /api proxy
├─ vitest.config.ts          # base: globals, setup file; vitest.logic.config.ts, vitest.ui.config.ts
├─ tsconfig.json             # paths "@/*" and "#/*" → ./src/* (code uses @/)
├─ scripts/check-conventions.ts + scripts/conventions/   # F001–F008, FA01, FA02, FA05, FA06, FD04, FS1
└─ src/
   ├─ start.ts               # createStart: request middleware (security headers, CSRF)
   ├─ router.tsx             # getRouter(): MakeQueryClient, registerAuthHandlers, context { queryClient, store }
   ├─ routeTree.gen.ts       # generated by the router plugin; never edit
   ├─ styles.css             # Tailwind + design tokens
   ├─ app/
   │  ├─ __root.tsx          # document shell, RouterContext type, RootProvider, devtools
   │  ├─ (auth)/login.tsx    # public; server render; `next` + `notice` search params
   │  ├─ api/files/          # one server route per file action (avatar, signature)
   │  └─ (application)/
   │     ├─ route.tsx        # protected shell: session guard, Sidebar, Topbar, mobile Sheet
   │     └─ <module>/[<sub>/]index.tsx, $slug/..., create.tsx ...   # thin routes
   ├─ features/<module>/[<sub>/]
   │  ├─ <leaf>.schema.ts or <leaf>-form.schema.ts   # FE-only .extend() + converter (optional)
   │  ├─ <leaf>.labels.ts    # enum → label maps
   │  ├─ <leaf>.functions.ts # createServerFn per endpoint (server side)
   │  ├─ <leaf>.service.ts   # browser side: server function call + unwrapBff
   │  ├─ <leaf>.queries.ts   # root key constant + queryOptions factory
   │  ├─ use.<leaf>.ts       # READ / WRITE / ACTION / TableState / Query hooks
   │  └─ components/         # index.tsx (list), *-form-dialog.tsx, table/columns.tsx, ...
   ├─ components/
   │  ├─ ui/                 # shadcn primitives, form/*, table/*, dialog/*, usage/*
   │  ├─ layout/             # sidebar, sidebar.config.ts (perm gates), topbar
   │  ├─ auth/can.tsx        # <Can perm anyOf allOf>
   │  ├─ providers/          # RootProvider: jotai, toasts, page title
   │  └─ route-error.tsx     # defaultErrorComponent
   ├─ hooks/                 # use-local-storage, use-mobile, use-command-*, use-table-report-*
   ├─ lib/                   # api.server.ts, api-paths.ts, bff-*.ts, session*.ts, csrf.ts, csp.ts, contract-types.ts, query.ts, store.ts, utils/ (error, currency, print-report, ...)
   ├─ shared/                # hooks.ts (useDebounce, useDebouncedUrlInput, useQueryParams), store.ts (atoms), permissions.ts, types.ts
   └─ test/                  # setup.ts, arch/, conventions/, <module>/... (mirrors features)
```

Naming: folders and files are kebab-case. Feature files use the leaf folder name only
(`features/rbac/division/division.service.ts`), never the parent prefix (FA09). Plural and
singular follow the Go module name. Auxiliary widget files may carry their own name
(`features/rbac/division/division-tree.ts`).

## React and TanStack habits, mapped

The mapped habits are in `anti-patterns.md` (this folder), with their rule IDs. Loader prefetch: `frontend-route/SKILL.md` → Loaders and TanStack Query.
