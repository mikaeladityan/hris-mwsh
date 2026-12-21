# Print and Report — Implementations and Drift

**Pattern (no HRIS implementation yet).** Checked against the code on 2026-12-21.

## Existing parts

No HRIS module prints. The frontend helpers exist and have tests. The Go side has none. The first
module that uses them becomes the canonical example; add it to this table.

| Side | Path | Why |
|---|---|---|
| FE table report | `apps/web/src/lib/utils/table-report.ts`, `apps/web/src/hooks/use-table-report-actions.ts` | Popup flow and action hook; no local copy |
| FE print host | `apps/web/src/lib/utils/print-host.ts`, `apps/web/public/print-host.html` | Noopener host tab (L057) |
| FE layout | `apps/web/src/lib/utils/print-report.ts` (`renderCanonicalPrintHtml`, `renderDocumentPrintHtml`) | One CSS and one escape function for every print |
| FE tests | `apps/web/src/test/lib/print-host.test.ts`, `print-report.test.ts`, `table-report.test.ts`, `apps/web/src/test/hooks/use-table-report-actions.test.tsx` | Evidence to extend |
| BE table report | none yet; follow `../../export-csv/references/table-report-core.md` | Cap, membership check, rate limit, activity log |
| BE document data | none yet; follow `backend.md` → Document print data | Dedicated print permission and a server-built response |
| BFF | none yet; a server function with `bffCall` | The only way to the Go API |

## Rules for new work

| Rule | Standard |
|---|---|
| Own `escapeHtml`, own CSS, or literal slate colors outside the DS-P01 exception list | Never. Use `renderDocumentPrintHtml` or `renderCanonicalPrintHtml` (`./frontend.md` → Print layout rules) |
| `apps/web/src/components/ui/print-report.tsx` (`PrintReport`) | Do not use it for new work. Print window HTML is the standard |
| `GET /export-rows` or client-row print paths | Never. New prints use `POST /report/print` |
| Renderer location | A renderer that a hook imports lives in the feature root: FA04 (`../../frontend-dev-flow/references/rules.md`) |
| `printTableReport` vs a document print | Table report opens the window before the request; a document print loads data first, then opens on click. Both are valid: open in the click handler, never after an `await` |

Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
