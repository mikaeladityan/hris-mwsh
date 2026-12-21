# Export CSV — Reference Implementations and Drift

Checked 2026-12-21. No HRIS module has the typed report endpoints yet. The shared primitives
exist; the first module that adds a report becomes the reference. Record it here.

## Canonical primitives

| Part | Copy from | Why |
|---|---|---|
| Shared report contract | `packages/shared/src/report/report.schema.ts` | Generic union + strict per-dataset query; no paging fields |
| BE cap, membership, CSV writer | `apps/api/src/lib/table-report.ts` (`assertReportSize`, `assertSelectedMembership`, `escapeCell`, `serializeTableReportCsv`) | Cap before rows, membership 409, escaping, BOM, CRLF |
| BE report rate limit | `apps/api/src/middleware/report-rate-limit.ts` | S15 for report endpoints |
| FE hook and buttons | `apps/web/src/hooks/use-table-report-actions.ts` (`useActionTableReport`), `apps/web/src/hooks/use-table-report-selection.ts`, `apps/web/src/components/ui/table/report-actions.tsx` (`GenericReportActions`) | `apiFetchBlob` + shared parse, selection, one button block |
| FE download | `apps/web/src/lib/utils/table-report.ts` (`downloadTableReportCsv`) | One anchor download path |

A new report service is read-only with `RepeatableRead`, checks the cap and the membership,
escapes cells, writes BOM and CRLF, logs the activity, and sets a `bodyLimit`. It uses set-based
statements for selected ids, not `Promise.all` over id chunks (L392). A dataset with a dedicated
export key gates CSV with `*:export` and print with the read key, with one `<Can>` block per key.

## Rules for new work

1. **No legacy paths.** New code uses `POST /report/csv`, never a `GET /export`
   (`references/backend.md` → Legacy `GET /export` and `GET /export/print`). A legacy handler
   writes no activity log, and an ExcelJS writer does not escape formula cells.
2. **One cap constant.** New code uses `REPORT_MAX_ROWS` through `assertReportSize`, never a module copy.
3. **Escaping marker.** Report writers prefix `'`. A dataset that the import reads back needs a
   reversible marker; design it with the import.
4. **One CSV writer.** Use `serializeTableReportCsv`; do not add a module `escape` function.
5. **Permission style.** New routes use `PERMISSIONS.*`, not string keys.
6. **Rate limit (S15).** A report route that reads a large dataset adds the report rate limiter.
7. **Filenames.** New code uses Indonesian kebab-case file names and `downloadTableReportCsv`,
   not an inline anchor.
8. **Client helper.** `components/ui/table/export.ts` → `exportToCSV` has no formula escaping
   and writes LF line ends. Do not use it for a dataset (`references/frontend.md`).

No XLSX export exists. Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
