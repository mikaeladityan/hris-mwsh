# Review: announcement test template date — CODE round 1

- Reviewed commit: `fcc2a557` (code diff `5d3b39c4..5199a7d4`)
- Reviewer: Codex CLI, model `gpt-6.1-sol`, effort `high`, `codex exec -s read-only`
- Builder: claude:sonnet (executor), claude:opus-5-5 (coordinator)
- Stage: CODE, one slice of 48 diff lines pasted inline (L597)
- Verdict: APPROVED (one low finding)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: APPROVED. The root cause is correct, and the re-seed in `newSEnv` removes the migrate-date dependency for the announcement template readers. The LIFO cleanup is safe, and L602 matches the code path. Coverage: the plan Design and Record, the migrate and notify business dates, `syncTemplates`, `GetEffectiveTemplate`, `newEnv` and `newPEnv`, the notify, remind, and due tests, `catalog_test.go`, the `template_versions` constraints, and L602. Limitations: no tests run; commit identity not checked (no `git`).

## Findings

### F1 — low — `apps/api/internal/modules/announcement/service_draft_test.go:68`

Evidence: the cleanup of `newSEnv` deletes every announcement template version, and `newEnv` does not seed them again. After an earlier test, the regression `UPDATE` can touch zero rows; `mustExec` checks only the error. The regression test then runs on an empty catalog and passes also on the old fixture.

Disposition: **accepted, fixed in `94dfcc0b`.** The test deletes the announcement versions, runs `SyncCatalog` on 2026-12-24 as `cmd/migrate` does, and asserts 3 versions with none effective on 2026-12-23 before `newSEnv`. Lesson L604. The fix changes the reviewed code, so round 2 reviews the delta.

Candidate lessons: L604.
