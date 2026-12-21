# L050 — Write test hooks as async functions that await each Prisma call

Retired: the API tests use Go `testing` and pgx, with no lazy query objects (2026-12-21, ADR 0031).

Date: 2026-10-26 · Area: backend · Source: execution · Status: retired
Keywords: bun test, beforeEach, afterEach, prisma, thenable, lazy, cleanup

## Symptom

A test cleanup hook did not delete its rows.

## Cause

An arrow hook returned a lazy Prisma query that nothing awaited.

## Rule

Write test hooks as async functions that await each Prisma call; never return the Prisma query from an arrow.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
