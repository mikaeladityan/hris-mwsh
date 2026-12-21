# L042 — Start a Prisma query before you wait for its lock

Retired: Prisma queries are lazy objects; pgx calls run at the call (2026-12-21, ADR 0031).

Date: 2026-10-26 · Area: backend · Source: execution · Status: retired
Keywords: PrismaPromise, lazy, executeRaw, race, lockWaiters, timed out

## Symptom

A race test timed out while it waited for a lock waiter.

## Cause

A stored PrismaPromise never reached the database until code awaited it.

## Rule

In a race test, start a Prisma query with .then() before you wait for its lock.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/references/integrity.md`.
