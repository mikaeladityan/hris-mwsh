# L584 — A disposition that names a pattern must cite the rule row that owns it

Date: 2026-12-22 · Area: process · Source: review finding · Status: active
Keywords: disposition, orchestrator, fs12, outcome, uncertain, idempotency, pattern

## Symptom

The fe CODE review round 1 of the settings module found three high findings (FS12). Eight write forms used a local helper `useUncertainWrite` instead of the shared outcome layer `@/hooks/use-command-outcome`. Two fix dispatches moved every form.

## Cause

The orchestrator disposition of the T27 security finding F3 told the worker to copy `useUncertainWrite` from `reject-dialog.tsx`. The orchestrator did not read the FS12 row (`frontend-dev-flow/references/rules.md`). The worker followed the disposition, and the security review accepted the local pattern.

## Rule

Before a disposition names a fix pattern, cite its owning rule row; copy a neighbor only when that row agrees.

## Guard

none yet. Fold into `orchestrator` → O6 (disposition step) in a later fold.

## Evidence

`docs/reviews/2026-12-22-settings-code-fe-r1.md` → Disposition; `docs/plans/2026-12-22-settings.md` → Ledger rows "disposition T27" and "disposition fe r1".
