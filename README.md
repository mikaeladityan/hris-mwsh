# hris-mwsh

HRIS monorepo (Bun workspaces + Turborepo).

- `apps/api`: Go API on `net/http`, PostgreSQL (`pgx`, `sqlc`, `goose`), Redis, and River jobs.
- `apps/web`: TanStack Start + React 19 frontend, a BFF that calls the API on the server.
- `packages/contract`: the OpenAPI spec and the permission catalog; the wire contract.
- `packages/shared`: Zod form and URL-filter schemas.

Product scope and vocabulary: `docs/product-context.md`.

## Quick start

1. Install dependencies: `bun install`.
2. Copy `apps/api/.env.example` to `apps/api/.env` and set `DATABASE_URL` and Redis.
3. Load the env into the shell: `set -a; . apps/api/.env; set +a`. Go loads no env file.
4. Apply the migrations: `bun run --cwd apps/api migrate`.
5. Seed RBAC and the first admin: `SEED_TARGET_DB=<dev database name> bun run --cwd apps/api seed`.
6. Copy `apps/web/.env.example` to `apps/web/.env`.
7. Start all apps: `bun run dev` (repo root).

`AGENTS.md` → Local setup has the full steps, the test database, and the env loading.

## Workflow

Read `AGENTS.md` and `docs/ai-development-flow.md` before you change code.
