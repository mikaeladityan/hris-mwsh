# L573 — Serial test runs share fixture caches and leftover rows

Retired: the Bun `--serial` harness with one preload reset is gone; `dbtest` clones one database per Go package (2026-12-22, ADR 0031).

Date: 2026-12-17 · Area: backend · Source: verify · Status: retired
Keywords: serial, fixture, cache, leftover, size, 9961, readdir, ci, 890

## Symptom

CI run 49956644293 on `staging` failed 12 `backend-integration` tests (`items_unit_id_fkey` in `warehouse.service.test.ts`; `finish_good_sizes` delete in `import.forecast.test.ts`). The same tests passed locally.

## Cause

`bun test --serial` shares modules between files, and the preload reset runs once per process. A fixture kept a unit id in a cache after a later file deleted every unit. CI runs files in readdir order, so `production/recipe` left size 9961 rows before `import.forecast` deleted that size. Local Bun sorts paths and hid it.

## Rule

Cache no database id in a shared fixture, and give each test file its own finish good size.

## Guard

Test `setup.reset.test.ts` (a shared item fixture creates an item after the reset). A script check for a shared size is none yet.

## Evidence

Issue #890; fix commits on `bugfix/staging-ci-890` (T2 `item-planning.fixture.ts`, T3 `import.forecast.test.ts`). Companion: L369 for the 23001/23503 SQLSTATE part.
