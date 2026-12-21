# L570 — Commit the back-merge plan before its first port commit

Date: 2026-12-16 · Area: process · Source: verify · Status: active
Keywords: back-merge, port, plan-gate, plan, order, staging, commit

## Symptom

`check:plan-gate` failed on the back-merge of #990: "bebeb79 fix(warehouse): trim long file names in stock attachment downloads: apps/api/src/modules/application/warehouse/stock/condition/condition.service.ts changed before the plan is approved".

## Cause

The merge showed three staging-only services with the same bug. The port was written test-first and committed at once; the plan mini came after it. The user had asked for the back-merge, but the gate reads only the commit order.

## Rule

Commit the back-merge plan mini before the first port commit; run check:plan-gate before the push.

## Guard

`bun run check:plan-gate` (branch-finish §1). The fix was to replay the unpushed commits with the plan first; the tree stayed identical.

## Evidence

Plan `docs/plans/2026-12-17-back-merge-s3-presign-long-filename.md` (ledger row `reorder`); old head 1557a745d, new order from 026f440fe.
