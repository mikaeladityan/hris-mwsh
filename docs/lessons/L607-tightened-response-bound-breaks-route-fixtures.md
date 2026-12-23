# L607 — Tightened response bound breaks route tests

Date: 2026-12-24 · Area: process · Source: review · Status: active
Keywords: ValidateResponses, respcheck, minimum, contract-lock, fixture, response, row_number, plan

## Symptom

PLAN review r1 (slice 3, F2) found that the contract lock raises the `row_number` minimum from 1 to 2. The direct test fixture still inserts rows numbered from 1. The employee route tests check every response against the spec, so they would fail.

## Cause

The plan checked only the Go and web typecheck errors of the draft lock (L566). A tightened `minimum` gives no type error. `dbtest.ValidateResponses` (`apps/api/internal/platform/db/dbtest/respcheck.go`) enforces it at test run time, and fixtures write the old values directly.

## Rule

Before a lock tightens a response bound, grep ValidateResponses route tests and direct fixtures that write the old values.

## Guard

Plan `docs/plans/2026-12-24-employee-import-platform.md` → N1 and N5 list the route tests and the fixture renumbering in T9. Skill line: none yet. Follow-up: add the grep to `.agents/skills/feature-plan/references/plan-checks.md` on a `docs/` branch.

## Evidence

`docs/reviews/2026-12-24-employee-import-platform-plan-r1.md` → slice 3 F2; the fix commit of PLAN review r1.
