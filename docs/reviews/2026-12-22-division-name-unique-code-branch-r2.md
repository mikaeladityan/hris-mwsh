# Review: division name unique — CODE r2 (delta after the staging merge)

Stage: CODE (Standard, whole branch, delta) · Reviewer: codex:gpt-6-luna medium, read-only · Reviewed commit: c305cfd · Diff: `git show --cc c305cfd -- apps/` and `git diff origin/staging c305cfd` for the two rbac service files · Date: 2026-12-22

Delta: c305cfd merges origin/staging (PR #6 moved `pgCode` to `db.ErrorCode`) and resolves the conflicts in `rbac/service.go` and `rbac/service_division.go`.

## Reviewer reply

```text
Verdict: APPROVED  
Summary: [Certain] The merge preserves BR8 conflict mapping, the slug conflict response, and the `UpdateDivision` mapping before error wrapping. `db.ErrorCode` matches the removed helper’s wrapped-error semantics, and `pgConstraint` remains local for its single use.

Findings:
- None.

Coverage: `/tmp/hris-audit/divname-code-r2.diff`; `apps/api/internal/platform/db/pgvalue.go`; `apps/api/internal/modules/rbac/service.go` lines 1–120; `apps/api/internal/modules/rbac/service_division.go` lines 150–310; `apps/api/internal/modules/rbac/division_name_test.go`.

Limitations: Did not run tests or inspect files outside the requested list.```

## Dispositions

No finding. The gate closes at c305cfd. Later commits add only this record and ledger rows.
