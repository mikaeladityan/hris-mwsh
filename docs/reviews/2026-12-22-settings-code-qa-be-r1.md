# CODE review — settings be, QA fix delta, round 1

- Stage: CODE (be track, QA fix delta)
- Reviewed commit: `30f1aa5` (branch `feature/settings-be`); delta `8f51d0e..30f1aa5`, test-only
- Reviewer: `codex:gpt-6-luna` effort high (cli, read-only, detached review worktree)
- Author: `claude:sonnet` worker (orca dispatch `ctx_43111eac4855`)
- Scope: new tests for the QA gaps of T32 and T33 (BR15, BR19, BR21, BR27, BR37; AC20, AC23, AC32, AC44; permission cells)

Round verdict: REVISE (0 high, 1 medium, 0 low). The review worktree had no change after the review.

## Disposition

| ID | Severity | Decision | Action |
|---|---|---|---|
| F1 | medium | Accepted. The title claims every BR19 field; the correct row and the workflow row miss assertions | Fix dispatch `ctx_e4c938dc9a84` (spec `/tmp/settings-module/specs/be-qa2.md`) |

## Raw reply

Verdict: REVISE  
Summary: The new tests use the real `dbtest` environment helpers and contain no `t.Skip`. The BR19 test titled “holdsEveryBR19Field” leaves fields and values unverified, so it does not prove every clause it claims.

Findings:
- id: F1
  severity: medium
  rule: T01
  path: apps/api/internal/modules/settings/history_reader_test.go:71
  evidence: `TestTheHistoryRowOfANonSensitiveSubmitHoldsEveryBR19Field` never asserts `change_id` for the create row. Its correct-row assertions also omit target, scope, maker email, checker fields, version ID, and change ID; the workflow row only checks that `old_value` and `new_value` are non-null, not that they contain the expected step values. These rows can therefore violate those claimed BR19 fields while the test passes.
  fix: Assert every BR19 field for each row covered, including expected values or NULLs for `change_id`, checker fields, scope, maker, and workflow steps.

Coverage: `apps/api/internal/modules/settings/history_reader_test.go`; `apps/api/internal/modules/settings/scope_permission_test.go`; `apps/api/internal/modules/settings/actas_version_test.go`; `apps/api/internal/modules/settings/workflow_limit_test.go`; `apps/api/internal/modules/settings/version_test.go` (AC44 section); `docs/reviews/2026-12-22-settings-be-security.md` (Re-review line); `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/backend-testing/SKILL.md`; `docs/modules/settings/api.md`.

Limitations: I did not run tests. I reviewed only the AC44 section of `version_test.go`, as requested.