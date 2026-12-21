# 0002 Local services

Status: Accepted (recorded 2026-10-19); the BullMQ worker part superseded by [ADR 0034](0034-river-jobs.md) on 2026-12-21.

## Context

The API needs PostgreSQL, Redis, a background worker, and object storage. Developers run the
services on their own machine; CI runs on GitHub-hosted runners.

## Decision

- No Docker setup in the repo for local work. PostgreSQL (14 or later) and Redis (7 or later)
  run on the host (`apps/api/README.md`, `AGENTS.md` → Local setup).
- Databases: the development database comes from `apps/api/.env` → `DATABASE_URL`. Tests use a
  database whose name contains `_test` (`flamboyan_test` in the main checkout), set in the
  gitignored `apps/api/.env.test`. `src/test/test-environment.ts` refuses any other target.
- Redis: one host, one `REDIS_DB` index per use. Tests use an index that differs from the
  development index; the test guard refuses an equal index. Track worktrees use their own
  index (`docs/ai-development-flow.md` §6.4).
- Worker: `src/worker.ts` is a separate process from the API (`src/server.ts`).
  `bun run --cwd apps/api dev` starts both.
- Object storage: any S3-compatible service through `Bun.S3Client` (`src/lib/s3.ts`,
  `S3_*` variables; `S3_ENDPOINT` selects R2, MinIO, or another non-AWS service). It stores
  profile photos, signatures, purchase term documents, QC attachments, and stock reject files.
- Local file storage: outlet sales JSON files go to `OUTLET_JSON_STORAGE_DIR`, an absolute
  path outside the repo. Empty disables the feature.
- Google Sheets sync is off by default (`*_SHEET_SYNC_ENABLED=false`).
- CI uses service containers (`postgres:16`, `redis:7`), because the runner has no host
  services (`docs/testing/ci.md`).

## Consequences

- A test must never write to the development database or Redis index. `resetDatabase()` and
  `flushRedis()` in `src/test/setup.ts` clear the target before and after each run.
- `prisma.config.ts` loads only `.env`. Every Prisma CLI command against a test database needs
  the test `DATABASE_URL` inline.
- The repo defines no local S3 emulator. Without `S3_*` credentials, upload features fail locally.

## Revisit when

- A second developer cannot reproduce the setup, or a service version must differ per project.
- Local tests need an S3 emulator.
