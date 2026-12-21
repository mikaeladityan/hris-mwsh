# L489 — Put each local track test database on localhost:5432

Retired: the Prisma test guards are gone; `dbtest` refuses only a template name without `_test` (2026-12-21, ADR 0031).

Date: 2026-12-04 · Area: database · Source: execution · Status: retired
Keywords: test-database, 5432, port, guard, test:migration, parallel, worktree, track

## Symptom

A track test database on another local port was refused by the test guards.

## Cause

The old guards accepted only `localhost:5432` as a local target.

## Rule

Put each local track test database on localhost:5432; the test guards refuse every other local target.

## Guard

none. `dbtest` has no host or port guard.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/orchestrator/references/worktree-env.md`.
