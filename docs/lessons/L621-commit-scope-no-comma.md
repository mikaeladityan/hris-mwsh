# L621 — A comma in a commit scope forced a history rewrite

Date: 2026-12-26 · Area: process · Source: verify · Status: active
Keywords: commit-msg, scope, comma, conventional-commits, worker, filter-branch, branch-finish

## Symptom

`branch-finish` §1 failed on 2 worker commits with the subject `test(me,settings): …`. The fix rewrote 55 commits. It also remapped 142 SHA citations in the plan, reviews, and QA report.

## Cause

The scope regex in `scripts/check-commit-msg.ts` allows `[a-z0-9.\-_/]` and no comma. CI does not run the check. The worker specs did not state the scope format, so the failure showed only at the finish.

## Rule

For a commit that touches two modules, write the scope with a slash (`me/settings`), never a comma.

## Guard

none yet. Follow-up: add the scope format to the worker spec template (`orchestrator/references/worker-spec.md`), or run `check-commit-msg` in CI. Both are agent-doc or CI changes that need a reviewer of another family.

## Evidence

`docs/reviews/2026-12-26-session-persistence-retro-defects-sha-map.md`; plan ledger row `rewrite`.
