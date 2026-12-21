# L567 — Move the parity entry with the route

Date: 2026-12-16 · Area: process · Source: execution · Status: active
Keywords: parity, allowlist, route, move, check-parity, module-parity, feature-plan

## Symptom

After S10 T16, `bun scripts/check-parity.ts --strict` failed: "ERROR path (application)/outlet/stock — should be features/inventory/fg/stock". T13 had moved the outlet item stock routes from `outlet/item-stock` to `outlet/stock`.

## Cause

The S7f allowlist entry `(application)/outlet/item-stock` in `scripts/parity/allowlist.ts` maps that route folder to the BE module `warehouse/stock`. The plan grepped only `apps/web/src` for the old path, so the entry outside the app was not in any task.

## Rule

When a plan moves a web route folder, list its scripts/parity/allowlist.ts entry in the same task.

## Guard

`.agents/skills/feature-plan/references/plan-checks.md` → Ownership and callers: the route move line (L567). `check-parity --strict` in the last `fe` task still catches a miss.

## Evidence

Fix commit `cb5722c7d` on `feature/item-s10-outlet`; ledger row "parity fix" in `docs/plans/2026-12-16-item-s10-outlet.md`.
