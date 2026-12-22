# L586 — The final verify runs the script tests that CI runs

Date: 2026-12-22 · Area: tooling · Source: failed CI · Status: active
Keywords: ci, test:scripts, workflow, parity, module, verify, branch-finish

## Symptom

PR #76 (settings) failed the CI job `workflow`. `bun run test:scripts` failed in `scripts/__tests__/module-parity.test.ts`. The test lists the Go module folders, and the branch added `settings`.

## Cause

The local final verify ran `backend-verify` and `frontend-verify` steps only. Neither skill runs `bun run test:scripts`, but the CI job `workflow` of `.github/workflows/sop-gate.yml` runs it.

## Rule

Run `bun run test:scripts` in the final verify; the CI workflow job runs it.

## Guard

none yet. Fold into `branch-finish` §2 (repo checks) in a later fold.

## Evidence

CI job `workflow` of PR #76; `docs/plans/2026-12-22-settings.md` → Ledger row "CI".
