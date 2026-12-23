# L601 — Absence concluded from a grep cut by head

Date: 2026-12-24 · Area: process · Source: review · Status: active
Keywords: grep, head, truncated, absence, not-found, verify

## Symptom

The coordinator wrote in `docs/modules/auth/ui.md` that `AccountHubPage` has no sessions card. The DESIGN review (F1) showed `account-hub.tsx:79` renders `<MeProfilePage compact />`, which renders `SessionsCard`.

## Cause

The check was `grep -n 'MeProfilePage\|SessionsCard\|import' account-hub.tsx | head -10`. The ten import lines filled the cut, so the match on line 79 never printed. The coordinator read the cut output as "not found".

## Rule

Never conclude that code lacks a symbol from output cut by head or tail; rerun the search uncut.

## Guard

none yet. The cross-model review caught it before the push. Fold into `docs/conventions/discovery.md` §1 (codebase search) in a later fold: a "Not found" line needs an uncut search.

## Evidence

Commit `946eac0b` (wrong claim); `docs/reviews/2026-12-24-module-docs-stale-paths-design-r1.md` → F1; fix in the commit that adds this lesson.
