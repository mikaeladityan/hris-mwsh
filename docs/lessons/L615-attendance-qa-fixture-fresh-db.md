# L615 — Live attendance QA on a fresh database needs the approval workflow and a backdated schedule

Date: 2026-12-26 · Area: process · Source: browser · Status: active
Keywords: browser, qa, attendance, fixture, seed-atasan, workflow, START_BEGUN, schedule

## Symptom

In a live browser re-run on `hris_qa_rerun` (a copy of a development database with only the superadmin), the out-of-zone Clock In with a note answered 500 "approval: no effective workflow version". Creating today's schedule through the API answered 422 `START_BEGUN`.

## Cause

The base seed does not write the approval workflows; `go run ./cmd/migrate seed-atasan` does. The schedule API refuses a period that starts today, by design.

## Rule

On a fresh QA database, run migrate seed-atasan before a live out-of-zone attendance punch.

## Guard

none yet. Follow-up: add a fixture section for live attendance QA to `docs/testing/browser-ui.md`.

## Evidence

Harness `.design-board/qa/attendance-mobile-rerun/` (`BB13_BB14b-attempt1-500.json`); report `docs/qa/2026-12-25-attendance-mobile-redesign.md` → Follow-up 2026-12-26 → Fixtures.
