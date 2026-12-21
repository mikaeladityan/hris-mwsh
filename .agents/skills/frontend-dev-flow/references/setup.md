# Setup — apps/web as it exists

`apps/web` exists and runs. This file records its setup facts, checked 2026-12-21 against the
files named below. It is not a scaffold. Before you change one of these files, read the real
file; they are "files with one writer" (flow §6.3).

## Contents

- Package and scripts
- Versions that matter
- Import alias
- `tsconfig.json`
- `vite.config.ts`
- Vitest configs
- Environment
- Router, root route, and query client
- `src/lib/` and `src/shared/`
- Convention scripts and architecture tests
- shadcn/ui
- Root workspace

## Package and scripts

`apps/web/package.json` → `"name": "@hris/web"`, `"type": "module"`, workspace deps
`@hris/contract` (generated wire types) and `@hris/shared` (form schemas). `ioredis` serves the BFF session store.

| Script | Command | Use |
|---|---|---|
| `dev` | `vite dev --port 3001` | Local dev server; drive the browser on `:3001` |
| `build` | `vite build` | Production build with the Nitro plugin |
| `start` | `bun dist/server/index.mjs` | Run the built server |
| `test` | `vitest run` | Every suite (base config) |
| `test:logic` | `vitest run --config vitest.logic.config.ts` | Logic suite (in the gate) |
| `test:ui` | `vitest run --config vitest.ui.config.ts` | Component suite (CI job `frontend-ui`) |
| `typecheck` | `tsc --noEmit` | Types |
| `check:conventions` | `bun scripts/check-conventions.ts` | F001–F008, FA01, FA02, FA05, FA06, FD04, FS1 (`--rule F00x` for one rule) |
| `check:arch` | `vitest run --testTimeout 60000 src/test/arch/` | FL1–FL3, FN1, FA01b, F005 contract, palette |
| `check` | conventions + arch + typecheck | `frontend-verify` step 1 |
| `gate` | `check` + `test:logic` | Turbo `gate` task, CI SOP Gate |

There is no `lint`, `format`, or E2E script.

## Versions that matter

| Package | Version | Note |
|---|---|---|
| `@tanstack/react-start` | 1.168 | `createServerFn`, `createMiddleware`, `createCsrfMiddleware`, `createIsomorphicFn` (`@/lib/store`) |
| `ioredis` | ^5.11 | Session store of the BFF (`session-context.server.ts`) |
| `@tanstack/react-router` | 1.170 | File routes in `src/app/` |
| `@tanstack/react-query` | 5.104.0 (pinned) | `ensureQueryData`, `fetchQuery`, `prefetchQuery` are deprecated in this version; use `queryClient.query` / `infiniteQuery` (FD05) |
| `@tanstack/react-router-ssr-query` | latest | `setupRouterSsrQueryIntegration` |
| `@tanstack/react-table` | ^8.21 | `useReactTable` + `getCoreRowModel` in `DataTable` |
| `@tanstack/react-virtual` | ^3.14 | `useVirtualizer` in `DataTable` |
| `react-hook-form` / `@hookform/resolvers` | ^7.76 / ^5.4 | Forms (FF01) |
| `zod` | ^4.4 | Shared schemas and form extensions |
| `jotai` | ^2.20 | App-wide atoms only (FT07) |
| `sonner` | ^2 | Toasts through the providers |
| `nitro` | nightly pin (`nitro-nightly@3.0.1-...`) | Update on purpose only |
| `vite` / `vitest` / `typescript` | ^8 / ^4.1 / ^6.0 | |

## Import alias

`package.json` `"imports": { "#/*": "./src/*" }` and `tsconfig.json` `paths` map both `#/*`
and `@/*` to `./src/*`. All code uses `@/` (FA05). Do not start using `#/` in one file.

## `tsconfig.json`

`strict`, `noUnusedLocals`, `noUnusedParameters`, `noFallthroughCasesInSwitch`,
`noUncheckedSideEffectImports`, `verbatimModuleSyntax` (use `import type`),
`moduleResolution: "bundler"`, `allowImportingTsExtensions`, `jsx: "react-jsx"`. Never turn
off `strict` or `noImplicitAny` (FT01).

## `vite.config.ts`

- `resolve.tsconfigPaths: true`.
- No `server.proxy`. The dev server forwards nothing to the Go API (ADR 0033). Only server code of this
  app reaches the API, through `API_URL`.
- Plugins in order: `devtools()`, `nitro({ rollupConfig: { external: [/^@sentry\//] } })`,
  `tailwindcss()`, `tanstackStart({ router: { routesDirectory: "app" } })`, `viteReact()`.

## Vitest configs

| File | Holds |
|---|---|
| `vitest.config.ts` | Base: `globals: true` (archunit matchers), `setupFiles: ["./src/test/setup.ts"]`, `testTimeout: 30_000`, `maxWorkers: 2` on CI |
| `vitest.logic.config.ts` | `**/*.{test,spec}.?(c|m)[jt]s` + `**/use.*.{test,spec}.?(c|m)[jt]sx`; excludes `src/test/arch/**` |
| `vitest.ui.config.ts` | `**/*.{test,spec}.?(c|m)[jt]sx` except `use.*` hook tests; excludes `src/test/arch/**` |

`src/test/setup.ts` installs an in-memory `localStorage` and, under jsdom, runs `cleanup()`
and flushes Radix timers after each test. Component and hook tests declare
`/** @vitest-environment jsdom */` at the top.

## Environment

`apps/web/.env.example` → copy to `apps/web/.env` (gitignored).

| Variable | Side | Use |
|---|---|---|
| `API_URL` | server | Absolute origin of the Go API (`127.0.0.1` bind). Origin only |
| `BFF_SECRET` | server | Shared secret that the Go API checks on every BFF call. At least 32 characters |
| `REDIS_URL` | server | Redis of the BFF session (`hris:bff:session:<sha256 of ID>`) |
| `APP_ORIGIN` | server | Public origin of this app. The CSRF check compares `Origin` with it |
| `TRUSTED_PROXY` | server | `true` only behind a reverse proxy that sets `X-Forwarded-For` |
| `VITE_BRAND_NAME`, `VITE_APP_ENV` | browser | Public deployment name and environment marker |
| `VITE_GOOGLE_FG_SHEET_URL`, `VITE_GOOGLE_RM_SHEET_URL` | browser | Public sheet links (ERP leftovers; no HRIS feature uses them) |

Server values have no `VITE_` prefix and are read only in `.server.ts` files through `readServerEnv`
(`apps/web/src/lib/app-env.ts`). Every `VITE_*` value ships in the client bundle (FS05). Tests must not depend on real env
values; stub them with `vi.stubEnv` (`frontend-testing`).

## Router, root route, and query client

- `src/start.ts` → `createStart` with `requestMiddleware: [securityHeaders, csrf]` (CSP, CSRF).
- `src/router.tsx` → `getRouter()`: `MakeQueryClient()`, `registerAuthHandlers()`, router
  context `{ queryClient, store: jotaiStore }`, the CSP nonce for `ssr`, `scrollRestoration: true`,
  `defaultPreload: "intent"`, `defaultPreloadStaleTime: 0`, `defaultNotFoundComponent`,
  `defaultErrorComponent`, then `setupRouterSsrQueryIntegration` and `registerAuthCrossTab`.
- `src/app/__root.tsx` → `createRootRouteWithContext<RouterContext>()`, Poppins font imports,
  `styles.css`, `RootProvider`, `TanStackDevtools` with the router panel, `HeadContent`,
  `Scripts`.
- `src/lib/query.ts` → `MakeQueryClient()`: `refetchOnWindowFocus: false`, no retry for
  401 / 403 / 429, otherwise 2 retries, `staleTime` 15 min, `gcTime` 5 min. A feature may set
  its own `staleTime` in its query options.

## `src/lib/` and `src/shared/`

| File | Owns |
|---|---|
| `lib/api.server.ts`, `lib/api-paths.ts` | `createApiClient` (the one caller of the Go API), the path allowlist (`frontend-api-client`) |
| `lib/bff-result.ts`, `lib/bff-input.ts`, `lib/api-error.ts` | `BffResult`, `unwrapBff`, `apiInput`, `ApiClientError` |
| `lib/contract-types.ts` | Names for the generated types of `@hris/contract` |
| `lib/session*.ts`, `lib/session.middleware.ts` | Redis session, cookie, guard, `requireSessionMiddleware`, `bffCall` (`frontend-auth`) |
| `lib/csrf.ts`, `lib/csp.ts`, `lib/csp-nonce.ts` | CSRF decision, CSP and security headers (`frontend-security-review`) |
| `lib/app-env.ts` | `appEnv` (browser), `readServerEnv` (server) |
| `lib/ssr.ts` | `isServer` (isomorphic) |
| `lib/query.ts`, `lib/store.ts` | `MakeQueryClient`, `jotaiStore` (per request on the server) |
| `lib/utils/index.ts` | `cn`, `ParseDate`, `formatWib`, `formatCurrency`, `formatNumber`, `formatQuantity`, `formatPercent`, `downloadBlob` (FD08) |
| `lib/utils/error.ts` | `handleApiFormError` (FF06); `FetchError` (legacy shape, kept for old callers) |
| `lib/utils/print-report.ts` | Print HTML builders (DS-P01) |
| `shared/hooks.ts` | `useDebounce`, `useDebouncedUrlInput`, `useQueryParams` |
| `shared/store.ts` | `errorAtom`, `notificationAtom`, `authErrorAtom` |
| `shared/permissions.ts` | `PERMISSIONS`, `PermissionKey` (from `@hris/contract/permissions.gen`), `WILDCARD_PERMISSION`, `SUPER_ADMIN_ROLES` |

## Convention scripts and architecture tests

- `scripts/check-conventions.ts` loads `tsconfig.json` with ts-morph, adds `src/**/*.{ts,tsx}`,
  and runs `scripts/conventions/*.ts`. Exit 1 on any `error`; `warn` never fails. Docs:
  `docs/conventions/frontend-check-conventions.md`.
- `src/test/arch/` (Vitest + archunit): `layers.arch.test.ts` (FL1–FL3),
  `naming.arch.test.ts` (FN1), `feature-folders.arch.test.ts` (FA01b), `f005-schema-contract.arch.test.ts`,
  `palette.arch.test.ts` (DS-C01, DS-C03, DS-C04, DS-T01). Docs: `docs/conventions/frontend-architecture-tests.md`.
- A new exception carries a one-line reason in the code. Never exclude a path silently.

## shadcn/ui

There is no `components.json`, so `bunx shadcn add` may not work. Copy the official registry
source into `src/components/ui/<name>.tsx`, add its `@radix-ui/react-*` dependency, and retune
it to the tokens (`frontend-ui` → `references/components.md`).

## Root workspace

Root `package.json`: Bun workspaces `apps/*`, `packages/*`; scripts `gate`
(`check:bun` + `turbo run gate`), `check`, `test`, `typecheck`, `check:parity`,
`check:security`, `check:workflow`. `turbo.json` tasks `typecheck`, `check`, `test`, `gate`,
`build` depend on `^build`. CI: `.github/workflows/sop-gate.yml` (SOP Gate with Turbo `gate`,
job `frontend-ui` runs `test:ui`). The contract gate is its own command: `bun run --cwd packages/contract gate`.
