# CODE review — bugfix/login-me-cache, whole branch, round 4

- Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in a detached review worktree at `424f688a`. Run by the orchestrator session (claude:opus) on 2026-12-23.
- Scope: the full branch diff against `origin/staging` (`4595153f`) after the staging merge `616145f1` (PRs 99, 101 to 107), the lesson renumber L598 to L600, and the test fix `424f688a` (login field `email` became `identifier` on staging).
- Reason: `POLICY.md` → Manual merge rule, item 3. Round 3 approved `004d6dd`; later staging merges changed the base.

## Verdict

APPROVED. No finding.

- The fix still holds: sign-in removes every `auth.me` query, and `resolveShell` reads `/me` through its own query factory.
- The regression test keeps its meaning after the rename: it signs in with `identifier`, and the guard calls `/me` once and reaches `ready`.
- L600 is consistent in the lesson file, the index, and the frontend guidance.
