# CODE review r1 — be-golang-bff config defaults test (CI fix)

- Reviewer: `codex:gpt-6-luna`, effort medium, `cli` read-only, review worktree detached at `532f4eb`
- Delta: `59e0853..532f4eb` (merge of `refactor/be-golang-bff-fix-configtest`), 33 lines, test file only
- Cause: CI run 50839824922 of PR #4 failed `TestLoadAppliesDefaults`; the CI job sets `NODE_ENV`, `REDIS_PORT`, and `REDIS_DB`
- Fix `6d0c72c`: the test sets each `envDefault` variable to empty with `t.Setenv` before `config.Load()` and asserts the Redis defaults
- Orchestrator check: `NODE_ENV=test REDIS_DB=1 REDIS_PORT=6381 PORT=3100 go test -count=1 ./internal/platform/config/` → ok
- Raw output: `/tmp/hris-gobff/review-r3/cfg.out`

Verdict: APPROVED, no finding. Loop closed.

## DESIGN review of lesson L579 and its `backend-verify` line

- Delta `532f4eb..5c0cea2`, 52 lines, review worktree at `5c0cea2`; raw output `/tmp/hris-gobff/review-r3/l579.out`
- Verdict: REVISE (1 medium)

| Finding | Severity | Path | Disposition | Evidence |
|---|---|---|---|---|
| l579-F1 | medium | `apps/api/internal/platform/config/config_test.go:39` | rejected | Every variable with an `envDefault` in `apps/api/internal/platform/config/config.go` is cleared by the test (a `comm` of the two name lists finds none left). `S3_ENDPOINT` has no default (`config.go:55`) and the test asserts no S3 value, so the rule "clear every variable with a default" holds |

Loop closed: APPROVED. No high or medium finding stays open.
