# L610 — A dispatched worker commits the plan mini before its first code commit

Date: 2026-12-24 · Area: process · Source: verify · Status: active
Keywords: check:plan-gate, plan-mini, worker, commit

## Symptom

`bun run check:plan-gate` exited 1 on two branches of 2026-12-24. It named the test commits as "changed before the plan is approved". The user had approved both plans before the code.

## Cause

The check reads the commit order, not the consent. On `refactor/employee-import-limit-tests` the worker left the plan mini untracked and committed it after the tests. On `bugfix/employee-import-term-mismatch` the worker committed the approval line together with the fix. A dispatched worker did not apply L347.

## Rule

In a Fast or Bug job, commit the plan mini with its Plan approved line before the first code commit.

## Guard

Run `bun run check:plan-gate` after the first code commit. L347 holds the rule in `.agents/skills/feature-plan/SKILL.md`. Dispatch prompts for Fast and Bug workers still need a line that names it.

## Evidence

Commits `74065179` and `7d3b6cde` precede `f6b915e2`, the first commit that holds `docs/plans/2026-12-24-employee-import-limit-tests.md`. The user accepted both failures as a recorded deviation on 2026-12-24.
