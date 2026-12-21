# Export CSV — Frontend

Rules: FA02, FA04, FT03, FT09, FD02, FD03, FU01, FU04, FU05, FU06, FU08, FS01, FS11, FQ01,
FQ03, FQ07.
Reference implementation: `apps/web/src/features/suppliers/` (`supplier.service.ts` →
`exportReportCsv`, `report`; `use.supplier.ts` → `buildSupplierReportRequest`,
`useActionSupplierReport`; `components/index.tsx`).

Shared parts (building blocks, service, request builder, action hook, selection, buttons,
states): `table-report-core.md` → Frontend.

## CSV download

`useActionTableReport` gives the success notification "CSV berhasil diunduh".
`downloadTableReportCsv` creates the object URL, clicks a temporary anchor, and revokes the URL
in `finally`.

## Client-side helper (`components/ui/table/export.ts`)

`exportToCSV(filename, data, columns, selectedIds, getRowId)` and `getSelectedIds` have **no
caller** (checked 2026-10-19). Treat the file as review only:

- It exports only rows already in the browser, so for API data it exports one page (FU06).
- It does not escape formula cells (S18) and joins lines with LF, not CRLF.
- It reads `ColumnDef` headers, so a JSX header falls back to the accessor key.

Allowed only for small data that has no API source (for example a computed table in the
browser), after a task fixes the escaping. `apps/web/src/components/ui/` is a single-writer
area (flow §6.3), so the plan names one owner for that fix. Use `getSelectedIds` only if you
need it; the report path uses `selectedReportIds` (`@/lib/table-report-selection`).

## Legacy path

Some modules still have a `exportCsv` mutation that calls `GET /export` with `visibleColumns`
and saves the blob with an inline anchor (`use.supplier.ts` → `exportCsv`). The supplier
button calls the report path when `onReport` is passed and the legacy mutation only as a
fallback. Do not add new callers of the legacy path.
