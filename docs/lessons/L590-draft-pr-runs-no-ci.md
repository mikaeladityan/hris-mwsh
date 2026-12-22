# L590 — A draft PR runs no CI

Date: 2026-12-23 · Area: process · Source: user · Status: active
Keywords: draft, pr, ci, ready, github-actions

## Symptom

A branch had an open draft PR. No CI job ran on it. The branch showed no CI result, so the work had no CI evidence.

## Cause

The CI workflow does not run on a draft PR. The agent treated "PR open" as "CI runs".

## Rule

Mark the PR ready for review when you need CI evidence; a draft PR runs no CI.

## Guard

none yet. Follow-up: a line in `branch-finish` and `orchestrator` that asks for "ready" before the CI check.

## Evidence

User relay of 2026-12-23, "Process lessons" (orchestrator session of the legacy-gap job). Related: PR #88.
