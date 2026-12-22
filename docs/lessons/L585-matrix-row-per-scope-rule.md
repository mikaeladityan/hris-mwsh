# L585 — A permission matrix row joins two actions only when one scope rule covers both

Date: 2026-12-22 · Area: docs · Source: QA finding · Status: active
Keywords: permission, matrix, ui.md, scope, company-access, template, br27, qa

## Symptom

The settings QA black box found that `ui.md` → Permission matrix let a maker without `company:access:all` submit a template version. The API answers 403, and the web showed "+ Tambah Versi" to that maker.

## Cause

One matrix row joined "a template version" and "a workflow version for a company in own scope". A template is global, so BR27 needs `company:access:all`; a company workflow version does not. The backend followed BR27 and the frontend followed the matrix. No DESIGN or CODE round compared the row with BR27.

## Rule

Join two actions in one matrix row only when one scope rule covers both actions.

## Guard

none yet. Fold into `feature-design` step 6 part A (matrix check) in a later fold.

## Evidence

`docs/qa/2026-12-22-settings.md` → Findings; `docs/modules/settings/ui.md` → Permission matrix; `apps/api/internal/modules/settings/service_template.go:67-100`.
