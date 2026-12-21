# L424 — Pass the git identity to every git call in a script test

Date: 2026-12-04 · Area: tooling · Source: verify · Status: active
Keywords: git, identity, user.email, spawnSync, merge, runner, check-positions, test:scripts

## Symptom

CI job `workflow` (`test:scripts`) failed on PR #719 and on `main`: `mergeResolutionFiles (real git)` in `scripts/__tests__/check-positions.test.ts` stopped with "Aborting commit due to empty commit message". The red job cancelled `sop-gate`, `backend-integration`, and `frontend-ui`.

## Cause

The conflict merge called `Bun.spawnSync` directly without the identity env of the `run` helper. A GitHub-hosted runner has no `user.email`, so `git merge` refused before it wrote `MERGE_MSG`; the next `commit --no-edit` had no message. A Mac with a global identity hid it.

## Rule

Pass the git author and committer env to every git call in a script test; hosted runners have no user.email.

## Guard

The test now shares one `gitEnv` for every git call. Repro command: `GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=user.useConfigOnly GIT_CONFIG_VALUE_0=true bun test scripts/__tests__/check-positions.test.ts`. No lint yet.

## Evidence

CI run 47289297197 (PR #719) and 47273259422 (`main`); local repro red before, 60 pass after; `bun run test:scripts` 260 pass.
