# L155 — Export a base pair for a field with a different update bound

Retired: wire schemas live in the OpenAPI spec, not in `@hris/shared` base pairs (2026-12-21, ADR 0032).

Date: 2026-11-13 · Area: backend · Source: review · Status: retired
Keywords: H01, RequestUpdate, derived, partial, extend, shared schema, base pair, update, limit, max

## Symptom

A review found an update schema that derived its body from a create schema with a different bound.

## Cause

The shared schema file had no base pair for the field whose update bound differed.

## Rule

Export a base pair for a field whose update bound differs; derive the update body inline in the route.

## Guard

none. The spec and the generated types replace the shared wire schemas.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-code-review/SKILL.md`.
