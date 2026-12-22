# CODE review — settings be, QA fix delta, round 2

- Stage: CODE (be track, QA fix delta), round 2 (delta only)
- Reviewed commit: `fadbc70`; delta `30f1aa5..fadbc70`, test-only
- Reviewer: `codex:gpt-6-luna` effort high (cli, read-only, detached review worktree)
- Author: `claude:sonnet` worker (orca dispatch `ctx_e4c938dc9a84`)

Round verdict: REVISE (0 high, 1 medium). F1 is fixed for the create and correct rows and the workflow steps, but the cancel row and parts of the workflow row still miss BR19 fields. The round 1 fix dispatch did not name the cancel row (orchestrator spec gap).

## Disposition

| ID | Severity | Decision | Action |
|---|---|---|---|
| F1 | medium | Accepted | Fix dispatch spec `/tmp/settings-module/specs/be-qa3.md`: every BR19 field on the cancel and workflow rows |

## Raw reply

Verdict: REVISE  
Summary: The create and correct rows now assert the fields missing from F1, and workflow step values are compared by content. F1 remains open because the cancel and workflow rows still omit BR19 fields.

Round 1 fixes: [F1: not fixed, with apps/api/internal/modules/settings/history_reader_test.go:169]

Findings:
- id: F1
  severity: medium
  rule: T01
  path: apps/api/internal/modules/settings/history_reader_test.go:169
  evidence: The cancel row checks scope level and key, but not target type/key, scope label, maker email, checker fields, version ID, or change ID. The workflow row also omits scope label and version ID. These fields can be wrong while the test passes.
  fix: Assert the expected value or NULL for every BR19 field on the cancel and workflow rows.

Coverage: `/tmp/settings-module/cr-qa-be2/r1-record.md`; `/tmp/settings-module/cr-qa-be2/delta.diff`; `apps/api/internal/modules/settings/history_reader_test.go`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/backend-testing/SKILL.md`; `docs/modules/settings/README.md` (BR19).
Limitations: I did not run tests.