# L616 — A skill claimed POLICY.md recorded branch auto-delete as off

Date: 2026-12-26 · Area: process · Source: execution · Status: active
Keywords: auto-delete, delete_branch_on_merge, branch, cleanup, POLICY, stale, ls-remote

## Symptom

After PR #146 merged, `git push origin --delete docs/qa-records-tidy feature/time-off` failed: "remote ref does not exist". GitHub had already deleted both branches. The agent had asked the user `hapus branch?`, as `branch-finish` §6 said.

## Cause

`branch-finish` §6 and `github-tracking` → Branch cleanup said that `POLICY.md` records `delete_branch_on_merge` as off. `POLICY.md` did not record the setting, and GitHub had it on (`gh api` printed `true`).

## Rule

Check the live repo state before a step acts on a recorded repo setting.

## Guard

`branch-finish` §6 step 2 checks the remote branch after the merge. Step 3 reports a result that does not fit `POLICY.md`. `POLICY.md` → Repository settings now records the setting with its check date.

## Evidence

Branch `docs/branch-auto-delete-note`; plan `docs/plans/2026-12-26-branch-auto-delete-note.md`.
