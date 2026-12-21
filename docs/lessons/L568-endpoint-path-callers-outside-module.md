# L568 — Grep endpoint path callers

Date: 2026-12-16 · Area: process · Source: execution · Status: active
Keywords: endpoint, path, caller, fixture, benchmark, outlet-sales, plan-checks, N3

## Symptom

After S10 T7 moved the outlet upload lookup from `finish_goods` to FG items, two tests outside `test/outlet/` failed: `outlet-sales.isolation.test.ts` (NO_VALID_ROWS) and `benchmark-runner.test.ts` ("Outlet preview returned 400 … NO_VALID_ROWS").

## Cause

Both call the upload through its HTTP path and seed `finish_goods` rows. The plan N3 grep searched symbols, keys, and URLs of the web, not callers of the API path in tests and `apps/api/scripts/`.

## Rule

Before a plan changes what an endpoint accepts, grep tests and scripts outside the module for its path.

## Guard

`.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers: the endpoint path line (L568).

## Evidence

Fix commits `f4bc8bf41` and `2d35fb908`; BE security evidence finding 1 (`docs/reviews/2026-12-16-item-s10-be-security.md`).
