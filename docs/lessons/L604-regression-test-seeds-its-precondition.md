# L604 — A regression test seeds and asserts its own precondition

Date: 2026-12-24 · Area: backend · Source: review · Status: active
Keywords: regression, precondition, UPDATE, zero-rows, test-order, fixture, vacuous

## Symptom

The CODE reviewer found that `TestNewSEnvSeedsTheTemplateVersionsBeforeTheClock` shifted rows with an `UPDATE`. After an earlier test cleanup, that `UPDATE` touches zero rows, so the test passes also on the old fixture.

## Cause

The test changed rows that an earlier test or the migration left, and did not check the result. `mustExec` checks only the error, not the row count.

## Rule

In a regression test, seed the failing state yourself and assert it before the act.

## Guard

The test now deletes the versions, seeds them with `SyncCatalog` on 2026-12-24, and asserts the row counts before `newSEnv`. No skill line yet; the fold moves the rule into `backend-testing`.

## Evidence

`docs/reviews/2026-12-24-announcement-test-template-date-code-branch-r1.md` (F1); fix `94dfcc0b`.
