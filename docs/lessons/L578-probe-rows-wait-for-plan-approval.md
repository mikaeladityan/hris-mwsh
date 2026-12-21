# L578 — Probe rows wait for approval

Date: 2026-12-21 · Area: process · Source: verify · Status: active
Keywords: probe, smoke test, agent-transport-probes, plan-gate, check:plan-gate, roster, O0, O3, discovery

## Symptom

`bun run check:plan-gate` failed at `branch-finish` §1 of `refactor/be-golang-bff`: "778482e docs(plan): discovery round 1 for the Go API and the BFF: docs/testing/agent-transport-probes.md changed before the plan is approved". The branch then had 217 commits, so a history rewrite was not safe.

## Cause

The orchestrator ran the roster smoke tests during discovery and wrote the two pass rows to `docs/testing/agent-transport-probes.md`, as `transports.md` asks. That file is not a planning path of flow §5. No check runs before the push, and CI does not run `check:plan-gate`, so the slip showed only at the end.

## Rule

Before the plan approval, record a probe run in the plan ledger; copy it to the probes file afterward.

## Guard

`.agents/skills/orchestrator/references/transports.md` → the probe source paragraph: before the approval, write the run as a plan ledger row and copy it after the approval. `branch-finish` §1 still runs `check:plan-gate`. CI does not run it (follow-up).

## Evidence

Commit `778482e`; ledger row `plan gate deviation` in `docs/plans/2026-12-21-be-golang-bff.md`; the user chose to record the deviation and keep the history (2026-12-21).
