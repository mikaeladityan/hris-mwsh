# QA final review — settings, round 2

- Stage: QA final review, round 2 (delta only)
- Reviewed commit: `5897d84`; delta `b031812..5897d84 -- docs/qa`
- Reviewer: `codex:gpt-6-luna` effort high (cli, read-only, detached review worktree)

Round verdict: REVISE (0 high, 2 medium). All five round 1 findings are fixed. The review worktree had no change after the review.

## Disposition

| ID | Severity | Decision | Action |
|---|---|---|---|
| F1 | medium | Accepted. BB97 said "other accounts leave"; the tests check the key sets | Expected narrowed to the tested key sets |
| F2 | medium | Accepted. BB101 listed roles; the tests check keys | Expected states the per-key check and points to the role-to-key map in `ui.md` |

## Raw reply

Verdict: REVISE  
Summary: **[Certain]** The cited titles and round 1 title fixes are present. BB97 and BB101 still state broader role coverage than their cited tests assert.

Round 1 fixes: f01-F1: fixed, f02-F1: fixed, f02-F2: fixed, f02-F3: fixed, f02-F4: fixed

Findings:
- id: F1
  severity: medium
  row: BB97
  path: docs/qa/2026-12-22-settings.md:114
  evidence: Expected says “other accounts leave,” while the cited `it.each` cases check only `settings:read`, `master-data:manage` only, and no permissions. They do not establish the behavior for every other account.
  fix: Narrow Expected to the tested permission sets, or cite tests that cover the other account cases.
- id: F2
  severity: medium
  row: BB101
  path: docs/qa/2026-12-22-settings.md:118
  evidence: Expected claims viewer, maker, checker, and group maker allow, and master data admin, account admin, and other account deny. The cited route guard tests check `settings:read`, `master-data:manage` only, and no permissions; the API tests check accounts without `settings:read`. They do not assert the full role matrix.
  fix: Narrow Expected to the permission cases asserted by the cited tests, or add exact test evidence for the remaining role cases.

Coverage: Checked BB2, BB85, BB97, BB98, and BB101. Read `apps/api/internal/modules/settings/version_test.go`, `change_test.go`, and `template_test.go`; `apps/web/src/test/settings/approval-worklist.test.tsx`, `approval-tabs.test.ts`, and `system-settings/routes.test.ts`.
Limitations: Read-only review; tests were not run.