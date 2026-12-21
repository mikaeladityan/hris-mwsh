---
name: print-report
description: 'Print and PDF output across backend and frontend — the typed table report (POST /report/print and its ALL/SELECTED request from @hris/shared/report/report.schema), src/lib/table-report.ts (row cap, selection membership), the read-only report service, the document print-data endpoint, the print HTML builders (renderCanonicalPrintHtml, renderDocumentPrintHtml, *-print.ts such as po-print.ts), the popup flow (useActionTableReport, printTableReport, GenericReportActions, useTableReportSelection), and the grayscale print rule DS-P01. Use when you add or change a print button, a report endpoint, a print layout, a signature block, or a selected-rows report, or when the user says "cetak", "print PDF", "laporan cetak", "cetak terpilih", "tanda tangan di print", "print popup diblokir", "kolom cetak". For the CSV half of a report, also load export-csv.'
---

# Print and Report Output

A print in ERP is HTML that the browser prints. The API returns data, never HTML or a PDF file.
The frontend writes escaped HTML into a popup window, and the user saves it as PDF.

Two shapes exist:

| Shape | Use for | Backend | Frontend renderer |
|---|---|---|---|
| **Table report** | A list dataset (ALL or SELECTED rows) | `POST <base>/report/print` with the shared report request | `renderCanonicalPrintHtml` via `printTableReport` |
| **Document print** | One business document (number, status, items, signatures) | Detail DTO, or `GET /:slug/print-data` when the print needs its own data or permission | `renderDocumentPrintHtml` |

| Reference | Read when |
|---|---|
| `../export-csv/references/table-report-core.md` | You add or change a report endpoint, its contract, its service, or its action hook |
| `references/backend.md` | You add or change a print-data endpoint |
| `references/frontend.md` | You add a print button, a renderer, a selection action, or a popup flow |
| `references/implementations.md` | You need the canonical files, the drift list, and the test files |

## 1. When to use

Use this skill for:
- a new dataset in the table report contract (`docs/modules/table-reports.md`);
- a new or changed print layout, header, column set, or signature block;
- a document print (PO, warehouse transfer, a new document type);
- a selected-rows action ("Cetak terpilih").

Do not use it for:
- the CSV file of a report → `export-csv` (same request contract; read both);
- a large background export → `backend-jobs` (`../backend-jobs/references/long-running.md`);
- screen tables and dialogs → `frontend-ui`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. A report endpoint adds an
export surface (S18). A new renderer for data that the page already has is **Fast** when no
endpoint, permission, or shared schema changes.

## 2. Shared contract, backend, and frontend

`export-csv` shares the contract, the backend, the frontend, and the tests with this skill. Read
`../export-csv/references/table-report-core.md` first. This skill adds the print parts.

| Item | Source | Notes |
|---|---|---|
| Document print data | `Response<X>PrintDataSchema` in the module's shared schema | No module has one now; the QC handover held the only example and was removed (2026-12-14) |
| Print permission key | `packages/shared/src/rbac/permissions.ts` | A document print uses a dedicated `*:print` key |

## 3. Backend (print only)

Details: `references/backend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Print data | `GET /:slug/print-data`: read key + print key, scope check in the service | `backend-endpoint`, `backend-auth` | S01, S05 |

## 4. Frontend (print only)

Details: `references/frontend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Gating | `<Can perm>` around print buttons; route guard already exists on the list | `frontend-auth` | FS01 |
| Renderer | `render<X>Report(report, preparedBy)`; location per FA04 (`references/frontend.md` → Renderer); escape every value | `frontend-ui` | FA04, FS03, DS-P01 |
| Print flow | Host flow (`printTableReportInHost`) for new and changed prints; legacy popup (`printTableReport`) | `frontend-ui` | L057 |
| Tests | Renderer escaping, popup or host helper | `frontend-testing` | FQ01, FQ07 |

**Print states.** `done`: the popup prints. Popup blocked → error "Izinkan pop-up untuk mencetak
laporan". Empty result → error "Tidak ada data untuk dicetak".

## 5. Tests

Shared cases: `../export-csv/references/tests.md`. Common rules
(test-first, QA black box): `../import-pipeline/references/cross-track-common.md`.
- **Frontend logic:** the renderer (escaping, `—` for null). Mock `window.open` in a renderer or
  popup test.
- **Presentation:** layout and page breaks get visual review, not unit tests.
- Before you approve A4 pagination of a PO print, render a short PO with supplier and third-party charges.
  The third-party table took the space of the signatures (L295).
- In Orca browser QA, capture the print HTML from the print-host `BroadcastChannel`; `window.print` blocks the print tab.
  Patch `BroadcastChannel.prototype.postMessage` in the ERP tab and read the `html` of the `report` message (L270).

## 6. Plan task rows

Copy and adjust. `Files` lists exact paths.

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | shared contract | `packages/shared/src/<module>/<scope>.schema.ts`, `.schema.test.ts` (`<X>_REPORT_COLUMN_KEYS`, `Request/Response<X>ReportSchema`) | `print-report`, `backend-module` | H01, D05 | `cd packages/shared && bun test src/<module>` (fails first); `bun run check:parity`; `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (L247) | – |
| T2 | be | BE | endpoint | `<module>.service.ts` (`reportRows`), `<module>.controller.ts`, `<module>.route.ts`, `apps/api/src/test/<module>/` | `print-report`, `backend-endpoint`, `backend-testing` | S01, S02, S06, S18, D04, H05 | `bun run --cwd apps/api test src/test/<module>/` (fails first) | T1 |
| T3 | fe | FE | api-client | `features/<module>/<scope>.service.ts`, `use.<scope>.ts`, `apps/web/src/test/<module>/` | `print-report`, `frontend-api-client`, `frontend-testing` | FA02, FT02, FD10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T1 |
| T4 | fe | FE | ui | `features/<module>/<x>-print.ts` (a hook imports it, FA04), `components/index.tsx` | `print-report`, `frontend-ui`, `frontend-auth` | FS01, FS03, FU01, DS-P01 | renderer test (fails first); `visual: print preview A4 landscape` | T3 |
| T5 | docs | ARC | docs | `docs/modules/table-reports.md`, `docs/modules/<module>/api.md`, Postman | `module-documentation` | – | links resolve; `bun run --cwd apps/api postman:validate` | T2, T4 |
| T6 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: print preview, over cap, no permission; WB row per BR; every row PASS | T5 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] The request comes from `createReportRequestSchema`; no local request type (H01, FT02).
- [ ] The service counts before it reads rows and calls `assertReportSize` (S18).
- [ ] SELECTED ids are checked with `assertSelectedMembership` inside the same transaction (S18).
- [ ] Sort columns come from a `z.enum` and end with a unique tie-break (D05).
- [ ] The route has `requirePerm`, `bodyLimit`, and `validate("json")` in this order (S01, S06, H02).
- [ ] The controller writes `logActivity` with scope and column count, never row data (S02).
- [ ] The popup opens synchronously in the click. A new or changed print uses the noopener print
      host (`printTableReportInHost`, L057); a legacy popup sets `opener = null`.
- [ ] Every interpolated value passes through an `escapeHtml` (FS03).
- [ ] Print CSS is grayscale; screen tokens are not used in print (DS-P01).
- [ ] Keep each quantity on one line when a wide print table gets a larger font (L097).
- [ ] Global actions send ALL; selected actions send SELECTED with the selected ids.
- [ ] `docs/modules/table-reports.md` lists the new dataset, and the QA report has its cases
  when `docs/qa/README.md` requires a report.

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Return HTML or a PDF from the API | Return `ResponseTableReportDTO` or a print-data DTO |
| Print only the current page | Send the effective query; the API returns all rows |
| Read rows, then check the cap | `count()` first, then `assertReportSize` |
| Open the popup after `await` | Open it in the click handler; popup blockers block late opens |
| Script-print a `document.write` popup in the ERP tab's browsing context group (it freezes the ERP tab while the dialog is open) | Print in the noopener host `print-host.html` (`references/frontend.md` → Host flow, L057) |
| Interpolate a value without escaping | `escapeHtml` on every value, also numbers and labels |
| Use `bg-primary` or brand colors in print | Grayscale only (DS-P01) |
| Add a new GET `/export-rows` print path | Use `POST /report/print` (the GET paths are legacy) |
| Write a new HTML builder with its own CSS for a list | Call `renderCanonicalPrintHtml` |
