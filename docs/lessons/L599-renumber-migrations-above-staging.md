# L599 — Renumber branch migrations above the staging maximum

Date: 2026-12-23 · Area: database · Source: execution · Status: active
Keywords: goose, migration, renumber, staging, version, parallel, merge

## Symptom

Parallel branches took migration numbers below a number that staging had already applied. Examples: 00013, and 00030 to 00033 after 00034. Goose refuses a missing lower version on a server.

## Cause

Each branch picked the next free number when it started. Staging then received other migrations with higher numbers before the branch merged.

## Rule

At the final staging merge, renumber branch migrations above the staging maximum and recreate the local databases.

## Guard

none yet. Follow-up: add the step to `branch-finish`, before the PR. Compare the branch migration numbers with the staging maximum. Renumber the branch files above it. Recreate the local databases. Related: L138.

## Evidence

User relay of the 2026-12-23 pipeline run. The staging server applied 00034 before the branch migrations.
