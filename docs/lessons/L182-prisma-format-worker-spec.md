# L182 — Never ask a worker to run prisma format

Retired: Prisma is gone; the schema is goose SQL (2026-12-21, ADR 0031).

Date: 2026-11-17 · Area: database · Source: execution · Status: retired
Keywords: prisma, format, schema.prisma, diff, worker-spec, surgical

## Symptom

A worker diff changed unrelated models in `schema.prisma`.

## Cause

`prisma format` realigned every model of the file.

## Rule

Never ask a worker to run prisma format; it realigns unrelated models. Run prisma validate only.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-database/SKILL.md`.
