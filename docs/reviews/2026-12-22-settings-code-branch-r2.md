# Settings CODE review, whole branch, round 2

- Stage: CODE (whole branch, O7), round 2 (delta only)
- Reviewed commit: `1137b66`; last reviewed SHA `b8a0d6e`
- Reviewer: Codex CLI, `gpt-6-luna`, effort `high`, `codex exec -s read-only`, `cli` transport
- Author: Claude Code (`claude:sonnet` workers)
- Prompt: `/tmp/settings-module/cr-br2/spec-v01.txt`; previous record `docs/reviews/2026-12-22-settings-code-branch-r1.md`
- Delta: round 1 fixes (w01-F1 migration `00004`, w10-F1, w11-F1) and the two O7 baseline fixes (422 in the spec, act-as guard order)

Round verdict: APPROVED. The whole-branch CODE review loop is closed at `1137b66` (2 rounds of cap 5).

## Raw reply

```text
Verdict: APPROVED  
Summary: [Certain] The reviewed delta fixes the two baseline issues and adds no high or medium finding. The new constraint matches the target scope rules, and the route chains retain authentication before permission checks.

Round 1 fixes: w01-F1: fixed, [00004_settings_change_target_scope.sql](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/migrations/00004_settings_change_target_scope.sql:10); w10-F1: fixed, [dbtest.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/platform/db/dbtest/dbtest.go:20); w11-F1: fixed, [README.md](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/docs/modules/README.md:13); baseline fix 1: fixed, [settings.yaml](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/packages/contract/openapi/paths/settings.yaml:32); baseline fix 2: fixed, [routes.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/modules/settings/routes.go:68)

Findings:
- None.

Coverage: [00004_settings_change_target_scope.sql](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/migrations/00004_settings_change_target_scope.sql), [change_scope_test.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/modules/settings/change_scope_test.go), [routes.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/modules/settings/routes.go), [dbtest.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/platform/db/dbtest/dbtest.go), [settings.yaml](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/packages/contract/openapi/paths/settings.yaml), [api.md](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/docs/modules/settings/api.md), [README.md](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/docs/modules/README.md), [routes_test.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/parity/routes_test.go), [main_test.go](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/apps/api/internal/parity/main_test.go), [rules.md](/Users/mandalika/orca/workspaces/hris-mwsh/settings-review/.agents/skills/backend-dev-flow/references/rules.md).

Limitations: I did not run tests or inspect files outside the requested review scope.```
