# L416 — Read a zDate request value as its UTC day

Retired: the Go API reads `date` fields from the OpenAPI spec, not `zDate` (2026-12-21, ADR 0032).

Date: 2026-12-02 · Area: backend · Source: review · Status: retired
Keywords: zDate, db.Date, UTC, timestamp, sameDay, date-compare, amend, po_date

## Symptom

An amend call compared a timestamp with a stored date and saw a false change.

## Cause

`zDate` accepted a timestamp, but the `@db.Date` column kept only the UTC day.

## Rule

Read a zDate request value as its UTC day; check that day with zDate before any write.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-dev-flow/references/rules/api.md`.
