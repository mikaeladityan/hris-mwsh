# L608 — Lock widens a derived web type

Date: 2026-12-24 · Area: process · Source: review · Status: active
Keywords: contract-lock, enum, string, Record, exhaustive, derived-type, typecheck, L566

## Symptom

PLAN review r1 (slice 3, F1) found that `ImportIssueCode` in `import.labels.ts:109` derives from the issue item. The lock swaps the item to `ImportRowIssue`, whose `code` is a `string`. `IMPORT_ISSUE_MESSAGES` then loses its exhaustive check without a type error.

## Cause

The plan listed the lock callers from the typecheck errors of the draft lock (L566). A widened type compiles: `Record<string, string>` accepts the same object. Only reading the derived types shows the loss.

## Rule

When a lock widens a field to string, list each web type derived from it; a typecheck shows no error.

## Guard

Plan `docs/plans/2026-12-24-employee-import-platform.md` → T4 derives the type from the registered enum, and its Verification greps `contract-types.ts`. Skill line: none yet. Follow-up: extend the L566 line of `.agents/skills/feature-plan/SKILL.md` on a `docs/` branch.

## Evidence

`docs/reviews/2026-12-24-employee-import-platform-plan-r1.md` → slice 3 F1; the fix commit of PLAN review r1.
