# CODE review — settings fe, QA fix delta, round 1

- Stage: CODE (fe track, QA fix delta)
- Reviewed commit: `b0cbcf9` (branch `feature/settings-fe`); delta `23c1e20..b0cbcf9`
- Reviewer: `codex:gpt-6-luna` effort high (cli, read-only, detached review worktree)
- Author: `claude:sonnet` worker (orca dispatch `ctx_181d94f48adb`)
- Scope: the QA fixes of T32: the template version gate on `settings:manage` and `company:access:all` (BR27), and new state, shell, and no-session tests

Round verdict: APPROVED, 0 findings. The review worktree had no change after the review.

## Raw reply

Verdict: APPROVED  
Summary: The template version controls and panel require both `settings:manage` and `company:access:all`. The added permission cases would fail if that gate were removed; no high or medium findings remain.

Findings:
- None.

Coverage: `apps/web/src/features/settings/template/components/template-detail.tsx`; `apps/web/src/test/settings/template-detail.test.tsx`; `apps/web/src/test/settings/settings-shell.test.tsx`; `apps/web/src/test/system-settings/no-session.test.ts`; `apps/web/src/test/settings/parameter-detail.test.tsx`; `apps/web/src/test/settings/workflow-detail.test.tsx`; `apps/web/src/test/settings/master-data-list.test.tsx`; `apps/web/src/test/settings/parameter-list.test.tsx`; `apps/web/src/test/settings/approval-worklist.test.tsx`; `apps/web/src/test/settings/parameter-version-form.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md`; `docs/DESIGN.md`; `/tmp/settings-module/cr-qa-fe/delta.diff`.

Limitations: I did not run tests or inspect runtime behavior.