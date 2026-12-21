# hris-mwsh

HRIS monorepo (Bun workspaces + Turborepo).

- `apps/api`: Bun + Hono + Prisma 7 + BullMQ backend.
- `apps/web`: TanStack Start + React 19 frontend.
- `packages/shared`: Zod wire contract shared by the API and the web app.

This codebase starts from a snapshot of ERP-FLAMBOYAN branch `staging` (2026-12-21).
It keeps only login, RBAC, user management, the user profile, notifications, and the
activity log. All ERP transaction modules were removed. See `docs/product-context.md`.

## Quick start

1. Install dependencies: `bun install`.
2. Copy `apps/api/.env.example` to `apps/api/.env` and set `DATABASE_URL` and Redis.
3. Apply the schema: `cd apps/api && bunx prisma migrate deploy`.
4. Seed RBAC and the first admin: `bun run db:seed` (in `apps/api`).
5. Start all apps: `bun run dev` (repo root).

## Workflow

Read `AGENTS.md` and `docs/ai-development-flow.md` before you change code.
