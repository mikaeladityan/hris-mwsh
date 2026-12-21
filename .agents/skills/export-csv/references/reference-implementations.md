# Export CSV — Reference Implementations and Drift

Checked 2026-10-19. Twelve datasets have the typed report endpoints
(`docs/modules/table-reports.md` → "Retained endpoints and authorization").

## Canonical

| Part | Copy from | Why |
|---|---|---|
| Shared report contract | `packages/shared/src/report/report.schema.ts` + `packages/shared/src/suppliers/supplier.schema.ts` (`SUPPLIER_REPORT_COLUMN_KEYS`, `RequestSupplierReportSchema`, `ResponseSupplierReportSchema`) | Generic union + strict per-dataset query; no paging fields |
| BE service, controller, route | `apps/api/src/modules/application/suppliers/` (`reportRows`, `reportCsv`, `reportCsvHandler`, `/report/csv`) | Smallest complete case: read-only `RepeatableRead`, cap, membership 409, escaping, BOM, CRLF, activity log, `bodyLimit`. Its `Promise.all` id chunks are an older pattern. A new report uses set-based statements (L392) |
| BE with a dedicated export key | `apps/api/src/modules/application/inventory/issuance/fg/` | `inventory:fg-issuance:export` on CSV, read key on print |
| BE with a reversible escape | `apps/api/src/modules/application/forecast/recipe/recipe-export.service.ts` | `encodeRecipeCsvText` keeps a formula-like cell importable |
| FE service, builder, hook, buttons | `apps/web/src/features/suppliers/` (`supplier.service.ts`, `use.supplier.ts`, `components/index.tsx`) | `apiFetchBlob` + shared parse, `useActionTableReport`, `useTableReportSelection`, `GenericReportActions` |
| FE separate CSV and print keys | `apps/web/src/features/inventory/issuance/fg/components/index.tsx` | Two `<Can>` blocks, one per key |

## Drift that affects new work

1. **Legacy paths.** Every report dataset still has a legacy `GET /export` (or `/export/csv`).
   Those handlers write no activity log, and the ExcelJS writer (supplier, fragrance, FG, RM) does
   not escape formula cells. New code uses `POST /report/csv` (`references/backend.md` → Legacy `GET /export` and `GET /export/print`).
2. **Cap constants.** Module copies of 50,000 exist (`EXPORT_MAX_ROWS`, `SUPPLIER_EXPORT_MAX_ROWS`,
   `RM_EXPORT_MAX_ROWS`). New code uses `REPORT_MAX_ROWS` through `assertReportSize`.
3. **Escaping marker.** Report writers prefix `'`. Only the recipe marker `'ERP-TEXT:` round-trips
   through the import.
4. **CSV writer copies.** Each service has its own `escape` function; no shared `src/lib/` writer.
5. **Permission style.** Report routes use string keys; new code uses `PERMISSIONS.*`.
6. **Rate limit (S15).** Only `sales-analytics.route.ts` and
   `forecast/discontinue/material/material.route.ts` have a report `rateLimiter`.
7. **Filenames.** Report hooks mix English (`suppliers.csv`) and Indonesian names. New code uses
   Indonesian kebab-case. Legacy FE mutations (`use.supplier.ts`, `use.fragrance.ts`, `use.fg.ts`,
   `use.rm.ts`) build the anchor inline; new code uses `downloadTableReportCsv`.
8. **Client helper.** `components/ui/table/export.ts` → `exportToCSV` has no caller, no formula
   escaping, and LF line ends (`references/frontend.md`).

No XLSX export exists. Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
