# L086 — Run every Prisma CLI command from apps/api

Retired: Prisma is gone; migrations use goose through `bun run --cwd apps/api migrate` (2026-12-21, ADR 0031).

Date: 2026-11-06 · Area: tooling · Source: execution · Status: retired
Keywords: prisma, bunx, COMMAND_MOVED, migration status, apps/api, worker, cwd

## Symptom

`bunx prisma` from the repo root answered `COMMAND_MOVED`.

## Cause

From the root, `bunx` resolved another Prisma version.

## Rule

Run every Prisma CLI command from apps/api; from the repo root bunx resolves another Prisma version.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/orchestrator/references/transports.md`.
