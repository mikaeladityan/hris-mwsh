# Frontend Architecture — Decisions and Reasons

Checked 2026-10-19 against `apps/web/package.json`, the source in `apps/web/src`, and
`@tanstack/query-core` 5.104 type declarations. Re-check the "Revisit when" column before you
propose a change. Versions and config: `setup.md`.

## Decisions

| # | Decision | Reason | Revisit when |
|---|---|---|---|
| 1 | **TanStack Start + React 19** on Vite 8, Nitro for the server build | Type-safe file routing, SSR, and one Vite app. Routes in `src/app/` (`routesDirectory: 'app'`) | — |
| 2 | **No BFF**: the browser calls the Hono API with `apiFetch` and a Bearer token | Auth is a PASETO Bearer token + refresh cookie (`docs/architecture/0001-stack.md`), not a server session. One API serves web and mobile clients. Dev uses the Vite proxy `/api` → `:3000` so the `SameSite=Strict` refresh cookie is same-origin | A deployment needs the API on a private network only |
| 3 | **Service layer** (`<feature>.service.ts`) with `apiFetch` | One place per endpoint, explicit DTO return types, easy to mock in tests (FA02, FQ03). `apiFetch` owns the envelope, auth header, cookie forwarding during SSR, and refresh on 401 | — |
| 4 | **TanStack Query** as the only server-data cache, wired with `@tanstack/react-router-ssr-query` | Loader prefetch and component hooks share one `queryOptions` factory; invalidation after mutations (FA06, FD05) | — |
| 5 | **`@hris/shared` Zod 4 schemas** as the contract | One schema validates the backend request and types the frontend. Contract drift fails `typecheck` (FT02, FF02). The typed Hono client `hc<AppType>` (`src/lib/api-client.ts`, `@hris/api/client`) exists; no feature uses it yet | The team moves services to the Hono RPC client |
| 6 | **Jotai** for app-wide client state only | One `jotaiStore` shared by React, router guards (`context.store`), and the API bridge: auth session atoms, `errorAtom` / `notificationAtom` toasts. URL holds list state; Query holds server data (FT07) | — |
| 7 | **react-hook-form 7 + `@hookform/resolvers/zod` + Zod 4** for forms | Existing form primitives in `src/components/ui/form/*` (`InputForm`, `SelectForm`, ...) wrap `Controller`. `handleApiFormError` maps backend `details` to fields (FF01, FF06) | — |
| 8 | **shadcn/ui on Radix** (per-primitive `@radix-ui/react-*` packages) + Tailwind 4 | Source in repo, tuned to `src/styles.css` tokens (FU01, FU02). No `components.json` yet; add components by copying the registry source (`frontend-ui`) | — |
| 9 | **TanStack Table 8** in one shared `DataTable` (`src/components/ui/table/data.tsx`) | Server-driven paging and sort through the URL; column visibility, order, pinning, selection, expanded rows, CSV and print report actions (FU06) | Table 9 is adopted on purpose |
| 10 | **List loading modes**: `paged` (default), `infinite`, `infinite-virtual`. The user picks per screen | Endpoint contract: `frontend-route/references/list-modes.md` → Endpoint contract. Which screens use which mode: `frontend-ui/references/data-table.md` → One core, three modes | — |
| 11 | **TanStack Virtual** (`@tanstack/react-virtual`) | `DataTable` renders only the rows in its scroll viewport (`virtualize`, on by default) | — |
| 12 | **No ESLint or Prettier** in `apps/web` | Lint-type rules run as ts-morph conventions (`scripts/check-conventions.ts`, F001–F008, FS1) and archunit tests (`src/test/arch/`) | The team adds a linter |
| 13 | **Vitest 4 + Testing Library + jsdom**, two suites | `test:logic` (services, queries, hooks, helpers) is in the gate; `test:ui` (component tests) is a separate CI job | — |
| 14 | **Protected shell `ssr: false`** | The refresh cookie path (`/api/auth`) is not sent with the page request, so a server-side refresh always fails. Guards run in the browser on hydration (FA07) | Auth moves to a cookie readable by the page server |
| 15 | **TanStack Devtools** (`@tanstack/react-devtools`, router panel) in `__root.tsx` | One dev panel. `@tanstack/devtools-vite` removes it from the production build [Likely] | — |

## Request flow (mode 1, `paged`)

The flow uses the target module `master/leave-type`; it is not existing code. HRIS code with the
same flow: `src/app/(application)/user/index.tsx` and `src/features/user/`.

```
GET /master/leave-type?search=tahun&page=2
  app/(application)/route.tsx  beforeLoad (ssr: false)                     (UX only)
    └─ resolveAuthToken(context.store) → in-memory token or one refresh from the cookie
       no token → redirect({ to: "/login", search: { next: location.href } })
       ensure /me → store.set(currentUserAtom, me.account)
  app/(application)/master/leave-type/index.tsx
    ├─ beforeLoad: requirePermission(context.store, PERMISSIONS.master.leaveTypeRead)  (FS01, UX)
    ├─ validateSearch: (search) => QueryLeaveTypeSchema.parse(search)           (FD04)
    ├─ loaderDeps: ({ search }) => ({ search })
    └─ loader: startQuery(context.queryClient, leaveTypeQueries.list(deps.search))   (FD05, never awaited)
         queryFn → service.list(params) → apiFetch("/master/leave-type", { searchParams })
           ├─ Authorization: Bearer <accessToken from authBridge>
           ├─ 401 → authBridge.refresh() once → retry; still 401 → onAuthFail (clear session)
           └─ non-2xx → throw ApiClientError(status, message, body)      (FD03)
  component: useLeaveTypeTableState() → useLeaveTypeQuery(params) → <DataTable />

POST create (react-hook-form → useMutation)
  form.handleSubmit(onSubmit) → toLeaveTypeRequest(values) → create.mutateAsync(body)
    service.create(body) → apiFetch(BASE, { method: "POST", json: body }) → Hono validate + requirePerm
      400/422 → ApiClientError with body.details → handleApiFormError(error, form.setError)  (FF06)
  onSuccess → notificationAtom toast + invalidateQueries({ queryKey: [LEAVE_TYPE_KEY], type: "all" })
```

## Infinite list (modes 2 and 3)

Owners: query options in `frontend-api-client/references/client.md` → Infinite query; table side in
`frontend-ui/references/data-table.md` → One core, three modes; route side in
`frontend-route/references/list-modes.md`. No HRIS list uses mode 2 or 3 yet.

## Contract chain

```
Prisma model ─► packages/shared/src/<module>/<feature>.schema.ts (Zod + DTO types, enums.ts)
   ├─► apps/api: re-export, validate(...), requirePerm(...) ─► src/rpc.ts (@hris/api/client)
   └─► apps/web: import type { ResponseXDTO } from "@hris/shared/<module>/<feature>.schema"
          → service signatures → query factory → hooks → components; form .extend() + converter
```

A contract change breaks the web app in `bunx turbo run typecheck --filter=@hris/api
--filter=@hris/web` (flow §6.2). `bun run check:parity` checks enum and module parity.

## Directory layout

```
apps/web/
├─ vite.config.ts            # devtools(), nitro(), tailwindcss(), tanstackStart({ router: { routesDirectory: "app" } }), viteReact(); /api proxy
├─ vitest.config.ts          # base: globals, setup file; vitest.logic.config.ts, vitest.ui.config.ts
├─ tsconfig.json             # paths "@/*" and "#/*" → ./src/* (code uses @/)
├─ scripts/check-conventions.ts + scripts/conventions/   # F001–F008, FS1
└─ src/
   ├─ router.tsx             # getRouter(): MakeQueryClient, registerAuthBridge, context { queryClient, store }
   ├─ routeTree.gen.ts       # generated by the router plugin; never edit
   ├─ styles.css             # Tailwind + design tokens
   ├─ app/
   │  ├─ __root.tsx          # document shell, RouterContext type, RootProvider, devtools
   │  ├─ (auth)/login.tsx    # public; ssr: false; `next` + `notice` search params
   │  └─ (application)/
   │     ├─ route.tsx        # protected shell: auth guard, Sidebar, Topbar, mobile Sheet
   │     └─ <module>/[<sub>/]index.tsx, $slug/..., create.tsx ...   # thin routes
   ├─ features/<module>/[<sub>/]
   │  ├─ <leaf>.schema.ts or <leaf>-form.schema.ts   # FE-only .extend() + converter (optional)
   │  ├─ <leaf>.labels.ts    # enum → label maps
   │  ├─ <leaf>.service.ts   # apiFetch functions
   │  ├─ <leaf>.queries.ts   # root key constant + queryOptions factory
   │  ├─ use.<leaf>.ts       # READ / WRITE / ACTION / TableState / Query hooks
   │  └─ components/         # index.tsx (list), *-form-dialog.tsx, table/columns.tsx, ...
   ├─ components/
   │  ├─ ui/                 # shadcn primitives, form/*, table/*, dialog/*, usage/*
   │  ├─ layout/             # sidebar, sidebar.config.ts (perm gates), topbar
   │  ├─ auth/can.tsx        # <Can perm anyOf allOf>
   │  ├─ providers/          # RootProvider: jotai, toasts, page title
   │  └─ route-error.tsx     # defaultErrorComponent
   ├─ hooks/                 # use-local-storage, use-mobile, use-table-report-*
   ├─ lib/                   # api.ts, api-client.ts, ssr.ts, query.ts, store.ts, utils/ (error, api.error, currency, print-report, ...)
   ├─ shared/                # hooks.ts (useDebounce, useDebouncedUrlInput, useQueryParams), store.ts (atoms), permissions.ts, types.ts
   └─ test/                  # setup.ts, arch/, conventions/, <module>/... (mirrors features)
```

Naming: folders and files are kebab-case. Feature files use the leaf folder name only
(`features/rbac/division/division.service.ts`), never the parent prefix (FA09). Plural and
singular follow the backend. Auxiliary widget files may carry their own name
(`features/rbac/division/division-tree.ts`).

## React and TanStack habits, mapped

The mapped habits are in `anti-patterns.md` (this folder), with their rule IDs. Loader prefetch: `frontend-route/SKILL.md` → Loaders and TanStack Query.

