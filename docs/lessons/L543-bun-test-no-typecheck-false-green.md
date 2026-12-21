# L543 — Type-check a new test file before its first green run

Retired: Go compiles and type-checks a test package at every `go test` run (2026-12-21, ADR 0031).

Date: 2026-12-10 · Area: backend · Source: execution · Status: retired
Keywords: bun test, typecheck, tsc, undefined, prisma where, false green, fixture, DTO

## Symptom

A new test passed while its query matched every row.

## Cause

`bun test` does not type-check, and Prisma dropped a `where` field that was `undefined`.

## Rule

Run the API type check on a new test file before you count its first green run as evidence.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
