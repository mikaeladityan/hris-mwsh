# Review: lessons.ts local date — CODE round 1

- Reviewed commit: `9745291f` (diff `dcc8c1a3..9745291f`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.1-sol`, effort `high`, `codex exec -s read-only`
- Builder: claude:sonnet (executor), claude:opus-5-5 (coordinator)
- Stage: CODE, one slice of 72 diff lines pasted inline (L597)
- Verdict: APPROVED (no finding)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: APPROVED. The fix targets the UTC root cause. The test reproduces the WIB date difference, checks both outputs, and the `Security:` section covers the diff. Coverage: `AGENTS.md`, the plan mini, both files, every caller of `today()`, month and padding, the explicit date removal, and the `TZ` and time restore in `finally`. No other UTC date write in the script. Limitations: no tests run; commit identity not checked (no `git`).

## Coordinator finding after the approval

### C1 — medium — `.agents/skills/lessons-learned/scripts/lessons.test.ts:70`

Evidence: `bun test` starts with `TZ` unset. `process.env.TZ = savedTz` with `savedTz === undefined` stores the string `"undefined"` (probe `/tmp/lessons-date/probe/tz.test.ts`: `TZ= undefined`, then `after= "undefined"`). Later test files in the same process run with `TZ="undefined"`.

Disposition: **accepted, fixed in `45dd84d1`.** The `finally` block deletes `TZ` when it was unset, and the test asserts that `process.env.TZ` equals the saved value. Lesson L605 (created as L602). The fix changes the reviewed code, so round 2 reviews the delta.

Candidate lessons: L605 (created as L602).
