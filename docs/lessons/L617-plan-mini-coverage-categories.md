# L617 — Plan minis used the Coverage line as a list of checked files, or left it out

Date: 2026-12-26 · Area: process · Source: execution · Status: active
Keywords: coverage, plan

## Symptom

Three plan minis of 2026-12-26 ended `## Design` with `Coverage:` and a list of checked files. Three others had no `Coverage:` line. Flow §2 means the discovery coverage of `feature-discovery`. One review asked for the line but did not check its content.

## Cause

The plan mini template had no `Coverage:` placeholder, and no file defined the line. The author guessed its meaning from the word.

## Rule

Write the Fast plan mini Coverage line with the C1–C13 categories of feature-discovery coverage.md, grouped by status.

## Guard

The `Coverage:` placeholder in `.agents/skills/feature-plan/templates/plan-mini.md` and `feature-plan` → Plan mini step 2.

## Evidence

File lists: `2026-12-26-plan-mini-ledger-last`, `2026-12-26-bug-report-before-approval`, `2026-12-26-fast-verify-after-approval`. No line: `2026-12-26-qa-records-tidy`, `2026-12-26-branch-auto-delete-note`, `2026-12-26-policy-ruleset`. Fix branch `docs/plan-mini-coverage`.
