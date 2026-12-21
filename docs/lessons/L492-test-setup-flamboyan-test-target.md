# L492 — Deploy to a track test database with an inline DATABASE_URL

Retired: `test:setup` sources `.env.test` and has no fixed database name (2026-12-21, ADR 0031).

Date: 2026-12-04 · Area: tooling · Source: execution · Status: retired
Keywords: test:setup, prisma-test-target, track, test-database, migrate deploy, worker, spec, env prefix, phase-B

## Symptom

`test:setup` migrated the wrong database in a track worktree.

## Cause

The old script accepted only the `flamboyan_test` database.

## Rule

Deploy to a track test database from the main session with an inline DATABASE_URL; test:setup accepts only flamboyan_test.

## Guard

none. The old script no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/orchestrator/SKILL.md`.
