# L603 — Read the push runs of the PR base after a merge

Date: 2026-12-24 · Area: process · Source: user · Status: active
Keywords: ci, push-run, staging, backend-integration, skipped, ci-ok, merge

## Symptom

Three docs PRs showed `ci-ok` green. The push runs on `staging` after each merge failed in `backend-integration`. The user saw it first: "CI saya banyak failed loh".

## Cause

The agent read only the PR checks. A docs PR skips `backend-integration`, so only the push run on `staging` ran the backend tests.

## Rule

After a PR merges, read the push run on staging; PR runs skip the backend integration job.

## Guard

None yet. The fold moves the rule into `branch-finish` §6.

## Evidence

The user's message in this session; push runs 51393106976 (`b6f35660`), 51395695513 (`f2e455a0`), and 51402305884 (`825c714d`).
