# L614 — A bugfix that closes a QA finding left the QA report FAIL

Date: 2026-12-26 · Area: process · Source: execution · Status: active
Keywords: qa, finding, bugfix, status, report, stale, prd

## Symptom

PRs #135 to #138 fixed Q1 to Q4 on `staging`. One day later, `docs/qa/2026-12-25-attendance-mobile-redesign.md` still showed them open. 19 rows of `docs/prd/README.md` still said "QA review pending" after their QA reports had passed.

## Cause

Each bugfix branch updated its own module docs and plan, but no step names the QA report that holds the finding. The records task of a feature sets the PRD row. No step rewrites the row text when the QA report passes later.

## Rule

In the bugfix PR that closes a QA finding, set its status in that QA report to fixed.

## Guard

none yet. Follow-up: add this rule to the `bug-fix` report step and to `branch-finish` §3. That agent-doc change needs a reviewer of another model family.

## Evidence

Branch `docs/qa-records-tidy`: commits `85ccc763` (PRD rows) and `76a2cdd2` (finding status); plan `docs/plans/2026-12-26-qa-records-tidy.md`.
