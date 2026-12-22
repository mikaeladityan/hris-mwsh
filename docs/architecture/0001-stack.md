# 0001 Stack and repo shape

Status: Accepted (recorded 2026-10-19); superseded on 2026-12-21: the `apps/api` part by [ADR 0031](0031-go-api.md), the contract part by [ADR 0032](0032-openapi-contract.md), the frontend part by [ADR 0033](0033-bff-session.md). History only.

## Context

HRIS is a human resource information system with no built-in organization (`docs/product-context.md`).
One backend and one web app share one typed wire contract. This record describes the stack as
the code shows it on 2026-10-19.

## Decision

- One monorepo: Bun workspaces (`apps/*`, `packages/*`) + Turborepo. Bun is the package manager
  and the runtime, pinned in root `package.json` → `packageManager`.
- `apps/api` (`@hris/api`): Bun + Hono 4, Prisma 7 with `@prisma/adapter-pg` on PostgreSQL,
  ioredis + BullMQ, PASETO v3.local tokens, table-driven RBAC, envalid config, winston logs.
  A modular monolith by feature: `src/modules/application/<module>/` with
  `<feature>.{schema,service,controller,route}.ts`. No repository layer: only services use Prisma.
- `packages/shared` (`@hris/shared`): the wire contract. Zod 4 schemas, DTO types, enums, boundary
  helpers (`zQueryNumber`, `zQueryBool`, `zDate`), and the permission registry
  (`src/rbac/permissions.ts`). The API re-exports the schemas and validates with them.
- `apps/web` (`@hris/web`): TanStack Start + React 19 on Vite 8, TanStack Router (file routes in
  `src/app/`), TanStack Query, react-hook-form, shadcn/ui on Radix, Tailwind 4. It imports the
  `@hris/shared` schemas directly and calls the API through `apiFetch` (`src/lib/api.ts`) or the
  Hono RPC client (`hc<AppType>`, `src/lib/api-client.ts`).
- The contract flows one way: Prisma model → `@hris/shared` → API `validate(...)` and route types
  (`apps/api/src/rpc.ts`, exported as `@hris/api/client`) → React. The frontend never declares a
  local copy of a wire schema.
- Gates are scripts, not a framework: `check-conventions.ts` per package (ts-morph), archunit
  tests (`apps/api/src/test/arch/`, `apps/web/src/test/arch/`), and root `scripts/`
  (`check-parity.ts`, `check-workflow.ts`, `check-security-quality.ts`).

## Consequences

- A contract change touches `packages/shared` first. `bun run check:parity` keeps the Prisma
  enums and `packages/shared/src/enums.ts` equal, and the backend and frontend module lists aligned.
- `apps/api` and `apps/web` type-check against the same schemas, so drift shows at `typecheck`.
- The frontend is not a strict BFF: browser code calls the API through the Vite `/api` proxy
  (development) or `VITE_API_URL`. Server-side rendering uses `API_URL`.
- The Integration API (`src/modules/integration/`) has its own OpenAPI document,
  `docs/integration/openapi.v1.json`, for external clients. The internal app API has none.

## Revisit when

- A second client needs a machine-readable contract for the internal app API.
- The build or the type check gets slow enough to split a package.
