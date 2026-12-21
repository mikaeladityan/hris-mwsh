# L476 — Check previewFeatures before a plan calls an index hand-written SQL

Retired: Prisma is gone; every index is goose SQL (2026-12-21, ADR 0031).

Date: 2026-12-04 · Area: database · Source: review · Status: retired
Keywords: partialIndexes, partial unique, where raw, schema.prisma, migration, hand-written, D13, plan

## Symptom

A plan called a partial index hand-written SQL, but Prisma could express it.

## Cause

Nobody checked `previewFeatures` and the neighbor partial index in `schema.prisma`.

## Rule

Before a plan calls an index hand-written SQL, check previewFeatures and a neighbor partial index in schema.prisma.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-database/SKILL.md`.
