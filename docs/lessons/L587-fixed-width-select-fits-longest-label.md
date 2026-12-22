# L587 — A fixed-width select trigger fits its longest option label

Date: 2026-12-22 · Area: frontend · Source: browser · Status: active
Keywords: select, trigger, width, truncate, label, filter, sm:w, poppins

## Symptom

A screenshot of the Settings parameter list at 1440 x 900 showed the sensitivity filter as "Semua Sensit". No test failed, because jsdom has no layout.

## Cause

The trigger had `sm:w-36` (144px). Its padding, gap, and icon take 48px, so the value had 94px. "Semua Sensitif" needs 103px in Poppins 14px.

## Rule

Size a fixed-width Select trigger for its longest option label plus 48px of padding, gap, and icon.

## Guard

none yet. Fold into `frontend-ui` (filters and selects) in a later fold.

## Evidence

Commit 2c6df21; `docs/plans/2026-12-22-settings-ui-truncation.md` → Record; `docs/reviews/2026-12-22-settings-ui-truncation-code-branch-r1.md`.
