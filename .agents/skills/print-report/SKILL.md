---
name: print-report
description: 'Print output in the Go API and the web BFF: the table report for print (ALL or SELECTED), document print data, print HTML builders, the print host flow, and the grayscale rule DS-P01. Use to add or change a print button or layout; "cetak", "print PDF", "cetak terpilih".'
---

# Print and Report Output

**Pattern (no HRIS implementation yet).** No HRIS module prints. The frontend helpers exist and
have tests, but no feature calls them. The Go side has no report code. This skill describes the
target design. The first print becomes the reference (`references/implementations.md`).

A print in HRIS is HTML that the browser prints. The Go API returns data, never HTML or a PDF file.
The frontend writes escaped HTML into a print window, and the user saves it as PDF. The browser
reaches the data only through the BFF (ADR 0033).

Two shapes exist:

| Shape | Use for | Backend | Frontend renderer |
|---|---|---|---|
| **Table report** | A list dataset (ALL or SELECTED rows) | `POST <base>/report/print` with the shared report request | `renderCanonicalPrintHtml` via `printTableReport` or `printTableReportInHost` |
| **Document print** | One business document (number, status, items, signatures) | The detail response, or `GET /{slug}/print-data` when the print needs its own data or permission | `renderDocumentPrintHtml` |

| Reference | Read when |
|---|---|
| `../export-csv/references/table-report-core.md` | You add or change a report endpoint, its contract, its service, or its action hook |
| `references/backend.md` | You add or change a print-data endpoint |
| `references/frontend.md` | You add a print button, a renderer, a selection action, or a print flow |
| `references/implementations.md` | You need the existing files and the rules for new work |

## 1. When to use

Use this skill for:
- a new dataset in the table report contract (`docs/modules/table-reports.md`);
- a new or changed print layout, header, column set, or signature block;
- a document print (an employment contract, a leave letter, a new document type);
- a selected-rows action ("Cetak terpilih").

Do not use it for:
- the CSV file of a report → `export-csv` (same request contract; read both);
- a large background export → `backend-jobs`;
- screen tables and dialogs → `frontend-ui`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. A report endpoint adds an
export surface (S18). A new renderer for data that the page already has is **Fast** when no
endpoint, permission, or contract schema changes.

## 2. Shared contract, backend, and frontend

`export-csv` shares the contract, the backend, the frontend, and the tests with this skill. Read
`../export-csv/references/table-report-core.md` first. This skill adds the print parts.

| Item | Source | Notes |
|---|---|---|
| Document print data | A `Response<X>PrintData` schema in `packages/contract/openapi/` | No module has one yet; follow `references/backend.md` → Document print data |
| Print permission key | `packages/contract/permissions.yaml` | A document print uses a dedicated `*:print` key |

## 3. Backend (print only)

Details: `references/backend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Print data | `GET /{slug}/print-data`: read key + print key, scope check in the service | `backend-endpoint`, `backend-auth` | S01, S05 |

## 4. Frontend (print only)

Details: `references/frontend.md`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Gating | `<Can perm>` around print buttons; the route guard already exists on the list | `frontend-auth` | FS01 |
| Renderer | `render<X>Report(report, preparedBy)`; location per FA04 (`references/frontend.md` → Renderer); escape every value | `frontend-ui` | FA04, FS03, DS-P01 |
| Print flow | Host flow (`printTableReportInHost`) for new and changed prints; legacy popup (`printTableReport`) | `frontend-ui` | L057 |
| Tests | Renderer escaping, popup or host helper | `frontend-testing` | FQ01, FQ07 |

**Print states.** `done`: the print window prints. Window blocked → error "Izinkan pop-up untuk mencetak
laporan". Empty result → error "Tidak ada data untuk dicetak".

## 5. Tests

Shared cases: `../export-csv/references/tests.md`. Common rules
(test-first, QA black box): `../import-pipeline/references/cross-track-common.md`.
- **Frontend logic:** the renderer (escaping, `—` for null). Mock `window.open` in a renderer or
  popup test.
- **Presentation:** layout and page breaks get visual review, not unit tests.
- Before you approve A4 pagination of a document print, render a short document with every
  optional table. An optional table once took the space of the signatures (L295).
- In Orca browser QA, capture the print HTML from the print-host `BroadcastChannel`; `window.print` blocks the print tab.
  Patch `BroadcastChannel.prototype.postMessage` in the app tab and read the `html` of the `report` message (L270).

## 6. Plan task rows

Copy and adjust. `Files` lists exact paths.

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | contract | `packages/contract/openapi/` (report request and response schemas, column enum), `packages/contract/permissions.yaml` (only for a new key) | `print-report`, `backend-module` | H01, S18 | `bun run --cwd packages/contract gate`; `bun run --cwd apps/api gate`; `bun run --cwd apps/web gate` (L247) | – |
| T2 | be | BE | endpoint | `apps/api/internal/modules/<module>/` (`report.go`, `routes.go`, handler, `queries.sql`, `*_test.go`), `uploadPaths` in `apps/api/internal/app/app.go` | `print-report`, `backend-endpoint`, `backend-testing` | S01, S02, S06, S18, H05 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate` | T1 |
| T3 | fe | FE | BFF, api-client | `apps/web/src/features/<module>/<module>.functions.ts`, `<module>.service.ts`, `use.<module>.ts`, `apps/web/src/lib/api-paths.ts`, `apps/web/src/test/<module>/` | `print-report`, `frontend-api-client`, `frontend-testing` | FA02, FT02, FD10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T1 |
| T4 | fe | FE | ui | `apps/web/src/features/<module>/<x>-print.ts` (a hook imports it, FA04), `components/index.tsx` | `print-report`, `frontend-ui`, `frontend-auth` | FS01, FS03, FU01, DS-P01 | renderer test (fails first); `visual: print preview A4 landscape` | T3 |
| T5 | docs | ARC | docs | `docs/modules/table-reports.md`, `docs/modules/<module>/api.md` | `module-documentation` | – | links resolve | T2, T4 |
| T6 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: print preview, over cap, no permission; WB row per BR; every row PASS | T5 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] The request and the response come from the spec; no local request type (H01, FT02).
- [ ] The service counts before it reads rows and checks the cap (S18).
- [ ] SELECTED ids are checked for membership inside the same transaction (S18).
- [ ] Sort columns come from an enum whitelist and end with a unique tie-break.
- [ ] The route has `RequirePerm`, `BodyLimit`, and the validator in this order (S01, S06).
- [ ] The handler writes the activity log with scope and column count, never row data (S02).
- [ ] The print window opens synchronously in the click. A new or changed print uses the noopener print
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
| Return HTML or a PDF from the API | Return the report response or a print-data response |
| Print only the current page | Send the effective query; the API returns all rows |
| Read rows, then check the cap | Count first, then check the cap |
| Open the print window after `await` | Open it in the click handler; pop-up blockers block late opens |
| Script-print a `document.write` popup in the app tab's browsing context group (it freezes the app tab while the dialog is open) | Print in the noopener host `print-host.html` (`references/frontend.md` → Host flow, L057) |
| Interpolate a value without escaping | `escapeHtml` on every value, also numbers and labels |
| Use `bg-primary` or brand colors in print | Grayscale only (DS-P01) |
| Add a new `GET /export-rows` print path | Use `POST /report/print` |
| Write a new HTML builder with its own CSS for a list | Call `renderCanonicalPrintHtml` |
| Call the Go API from the browser | A BFF server function (ADR 0033) |
