# L577 — A skill rewrite deleted the lines of folded lessons

Date: 2026-12-21 · Area: docs · Source: verify · Status: active
Keywords: fold, folded, rewrite, skill, owner, lessons.ts check, docs worker, citation

## Symptom

After six docs workers rewrote the skills for Go and the BFF, `lessons.ts check` failed with 53 errors. The rewrite deleted 51 folded lesson lines; each owner file no longer cited its lesson id. The DESIGN docs review r1 did not report it.

## Cause

The docs track checks were only `links resolve` and `git diff --check`. A worker that rewrites a skill section does not see that a `(L0NN)` line is the only home of a folded rule. The reviewer read the new text, not the removed lines.

## Rule

In a skill rewrite, keep every folded lesson line and run lessons.ts check in the docs track checks.

## Guard

`.agents/skills/orchestrator/references/worker-spec.md` → Track checks, row `docs`: run `check:skills` and `lessons.ts check` when the change touches `.agents/` or the agent docs. `branch-finish` §3 still runs `check` once per job. CI does not run `lessons.ts check` (follow-up).

## Evidence

Plan ledger row `lessons restore` in `docs/plans/2026-12-21-be-golang-bff.md`; fixes `ab2e3ac`, `e176c13`, `e1e855d`, `e965f08`, `b25c6f9` (merge `f361590`); review `docs/reviews/2026-12-21-be-golang-bff-design-docs-r1.md`.
