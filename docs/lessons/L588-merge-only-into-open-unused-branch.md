# L588 — Merge only into an open branch that no other session uses

Date: 2026-12-22 · Area: process · Source: user · Status: active
Keywords: merge, worktree, session, branch, pr, checked-out, reset

## Symptom

An agent merged `feature/settings-erp-cleanup` into `feature/settings` in the worktree of another session. That session was finishing the Settings PR. It reset the branch to `origin/feature/settings` and dropped the merge.

## Cause

The agent checked only that the target worktree was clean. A clean worktree does not show an active session or a PR that is about to merge.

## Rule

Merge only into a branch whose PR is still open, and only when no other session has it checked out.

## Guard

none yet. Before a merge, run `git worktree list` and ask the user when another worktree holds the target branch. Fold into `branch-finish` in a later fold.

## Evidence

`feature/settings` reflog 2026-12-22: merge `d07d1a3` at 16:02, reset to `1808390` at 16:09; PR #76.
