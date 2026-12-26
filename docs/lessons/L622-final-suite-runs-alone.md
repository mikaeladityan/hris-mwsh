# L622 — The final API suite failed under load from parallel gates

Date: 2026-12-26 · Area: tooling · Source: verify · Status: active
Keywords: go test, dbtest, clone, timeout, parallel, background, suite, branch-finish

## Symptom

Final suite run 1 failed with `dbtest: drop old clone: timeout`. Run 2 was stopped by a 10-minute command limit with 20 packages ok. Run 3 passed: 64 ok.

## Cause

Run 1 ran next to other gates, and the clone drop of `dbtest` timed out under the load. Run 2 had a time limit shorter than the full suite.

## Rule

Run the final API suite alone, with no parallel gate and a time limit of 30 minutes or more.

## Guard

none yet. The leftover `hris_test_*` clones of a failed run must be dropped before the next run.

## Evidence

Plan `docs/plans/2026-12-26-session-persistence-retro-defects.md` → ledger row `verify` (final).
