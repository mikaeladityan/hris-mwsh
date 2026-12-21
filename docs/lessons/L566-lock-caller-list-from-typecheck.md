# L566 — Contract-lock caller list missed four files

Date: 2026-12-16 · Area: process · Source: execution · Status: active
Keywords: contract-lock, caller, typecheck, hand-off, N3, feature-plan

## Symptom

The S9 contract lock (S9a T4) stopped before its commit. The API typecheck showed errors in four caller files that the plan note N3 did not list: `purchase/internal/prodev-projection.shared.ts`, `test/forecast/sign-off/sign-off.writer-gates.test.ts`, `test/forecast/rm/work-order-source.test.ts`, `test/inventory/fg/prodev-guard.test.ts`. ARC extended N3 and the task file lists during the build.

## Cause

The plan wrote N3 from the module folders that the change owns (`prodev/**`, `forecast/discontinue/**`, their tests and web features). Callers in other modules were outside those folders. Tests that build Prodev bodies were outside them too. No typecheck of the draft contract ran before the plan commit.

## Rule

Build the contract-lock caller list from a typecheck of the draft lock, not from module folders.

## Guard

`.agents/skills/feature-plan/SKILL.md` task rule 2, next to the contract-lock typecheck line (L247).

## Evidence

S9a ledger rows T4 and the ARC decision on the four files (`docs/plans/2026-12-16-item-s9a-prodev.md`); the per-file error list of the lock (`/tmp/item-s9-prodev/t4-tc-files.txt`, 2026-12-16).
