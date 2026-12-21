# Print and Report — Implementations and Drift

Checked against the code on 2026-12-21.

## Canonical

No HRIS module prints yet. The shared parts are the standard. The first module that uses them
becomes the canonical example; add it to this table.

| Side | Path | Why |
|---|---|---|
| BE table report | `apps/api/src/lib/table-report.ts`, `apps/api/src/middleware/report-rate-limit.ts` | Size cap, membership check, and rate limit for every report endpoint |
| BE document data | none yet; follow `backend.md` → Document print data | Dedicated print permission and a server-built DTO |
| FE table report | `apps/web/src/lib/utils/table-report.ts`, `apps/web/src/hooks/use-table-report-actions.ts` | Popup flow and action hook; no local copy |
| FE print host | `apps/web/src/lib/utils/print-host.ts`, `apps/web/public/print-host.html` | Noopener host tab (L057) |
| FE layout | `apps/web/src/lib/utils/print-report.ts` (`renderCanonicalPrintHtml`, `renderDocumentPrintHtml`) | One CSS and one escape function for every print |

## Rules for new work

| Rule | Standard |
|---|---|
| Own `escapeHtml`, own CSS, or literal slate colors outside the DS-P01 exception list | Never. Use `renderDocumentPrintHtml` or `renderCanonicalPrintHtml` (`./frontend.md` → Print layout rules) |
| `components/ui/print-report.tsx` (`PrintReport`) | Do not use it for new work. Popup HTML is the standard |
| GET `/export-rows` or client-row print paths | Never. New prints use `POST /report/print` |
| Renderer location | A renderer that a hook imports lives in the feature root: FA04 (`../../frontend-dev-flow/references/rules.md`) |
| `printTableReport` vs a document print | Table report opens the popup before the request; a document print loads data first, then opens on click. Both are valid: open in the click handler, never after an `await` |

Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
