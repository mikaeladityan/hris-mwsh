# L593 — A contract lock also updates the web path and type files

Date: 2026-12-23 · Area: frontend · Source: review · Status: active
Keywords: contract, lock, api-paths, contract-types, parity, web

## Symptom

A contract lock changed the OpenAPI spec and the generated types. The web track then found stale paths and types, because the lock left two web files unchanged.

## Cause

The lock task listed only `packages/contract` and the generated files. `apps/web/src/lib/api-paths.ts` and `apps/web/src/lib/contract-types.ts` hold the web view of the contract.

## Rule

A contract lock also updates apps/web/src/lib/api-paths.ts and contract-types.ts in the same commit.

## Guard

`bun scripts/check-parity.ts --strict` checks spec, Go, and web parity. A line in `feature-plan` and `orchestrator` for the lock task is a follow-up.

## Evidence

User relay of 2026-12-23, "Process lessons". Flow: `docs/ai-development-flow.md` §6.2 (contract lock).
