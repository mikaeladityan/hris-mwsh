# Export CSV — Frontend (BFF)

**Pattern (no HRIS implementation yet).** Rules: FA02, FA04, FT03, FT09, FD02, FD03, FU01, FU04,
FU05, FU06, FU08, FS01, FS11, FQ01, FQ03, FQ07.

A feature adds `exportReportCsv` and `report` to its `.service.ts`, a `build<X>ReportRequest`
builder and a `useAction<X>Report` hook to its `use.<feature>.ts`, and the buttons to its list
component. The CSV call goes through a BFF server route. The browser never calls the Go API (ADR 0033).

Shared parts (building blocks, service, request builder, action hook, selection, buttons,
states): `table-report-core.md` → Frontend.

## CSV download

`useActionTableReport` takes `csv: (body) => Promise<Blob>`. The service posts the request to the BFF
CSV route and returns `await response.blob()`. A non-2xx answer throws `ApiClientError` with the server
message. The BFF route is described in `table-report-core.md` → Frontend (open item: a raw-response
call in `apps/web/src/lib/api.server.ts`).

`useActionTableReport` shows the success notification "CSV berhasil diunduh".
`downloadTableReportCsv` (`apps/web/src/lib/utils/table-report.ts`) creates the object URL, clicks a
temporary anchor, and revokes the URL in `finally`.

## Client-side helper (`components/ui/table/export.ts`)

`exportToCSV(filename, data, columns, selectedIds, getRowId)` and `getSelectedIds` have **no
caller** (checked 2026-12-21). Treat the file as review only:

- It exports only rows already in the browser, so for API data it exports one page (FU06).
- It does not escape formula cells (S18) and joins lines with LF, not CRLF.
- It reads `ColumnDef` headers, so a JSX header falls back to the accessor key.

Allowed only for small data that has no API source (for example a computed table in the
browser), after a task fixes the escaping. `apps/web/src/components/ui/` is a single-writer
area (flow §6.3), so the plan names one owner for that fix. The report path uses
`selectedReportIds` (`apps/web/src/lib/table-report-selection.ts`).
