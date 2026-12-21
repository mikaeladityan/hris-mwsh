# L537 — Run one migration test file with NODE_ENV=test bun test

Retired: the API tests use `go test -run`, not `bun test` (2026-12-21, ADR 0031).

Date: 2026-12-09 · Area: tooling · Source: execution · Status: retired
Keywords: migration test, src/test/migration, path-ignore-patterns, test:migration, serial, single file, bun test

## Symptom

`bun test` found no migration test.

## Cause

The `test` script ignored the `src/test/migration/` folder.

## Rule

Run one migration test file with `NODE_ENV=test bun test --serial ./src/test/migration/<file>`; `test` ignores that folder.

## Guard

none. The tool no longer exists.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/backend-testing/SKILL.md`.
