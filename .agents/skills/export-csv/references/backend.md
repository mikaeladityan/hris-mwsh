# Export CSV — Backend

Rules: S01, S02, S06, S15, S18, H05, D04, D05, D09, D10, C05, A04.
Shared primitives: `apps/api/src/lib/table-report.ts`, `apps/api/src/middleware/report-rate-limit.ts`.
No HRIS module has a report yet (`reference-implementations.md`). The examples use an `employee`
module as a pattern. Integration contract: `docs/modules/table-reports.md`.

A synchronous export runs in the request: count, read, render, return a file. A large or slow
export that must run in the background is a job (`backend-jobs` → long-running).

Shared parts (route, `reportRows`, print controller, tests): `table-report-core.md`.

## CSV controller

```ts
export const reportCsvHandler = async (c: Context) => {
    const request = getValidated<RequestEmployeeReportDTO>(c, "json");
    const data = await employeeService.reportCsv(request);
    await logActivity(c, "CREATE", `Report karyawan: csv, scope=${request.scope}, columns=${request.columns?.length ?? "default"}`);
    return csvResponse(data, "laporan-karyawan.csv");        // src/lib/api.response.ts
};
```

`csvResponse` sets status 200, `Content-Type: text/csv; charset=utf-8`, and
`Content-Disposition: attachment; filename="…"` (H05). Log metadata only, never row data.

## Service: CSV writer (standard)

```ts
import { serializeTableReportCsv } from "../../../lib/table-report.js";

export const reportCsv = async (request: Request<X>ReportDTO): Promise<Buffer> => {
    const report = await reportRows(request);
    return serializeTableReportCsv(report);                  // escaping (S18), BOM + CRLF
};
```

- `escapeCell` keeps numbers as numbers, so a negative amount is not escaped.
- Round-trip escaping: when the file must re-import a text cell that starts with `=`, `+`,
  `-`, or `@`, use a reversible marker in the shared contract, with an encode and a decode
  function next to the import headers. The plain `'` prefix does not round-trip.
- Use the one shared writer. Do not copy an `escape` function into a service. A change to the
  writer is a `src/lib/` change (single-writer file, flow §6.3).

## Header round trip (critical)

An exported file must re-import without renamed columns. Export headers are **case-exact and
space-exact** copies of the import header constants.

```ts
// packages/shared/src/employee/import/import.schema.ts — single source
export const EMPLOYEE_IMPORT_HEADERS = { slug: "SLUG", code: "CODE", name: "NAME", /* ... */ } as const;

// apps/api/.../employee/import/import.schema.ts — BE-internal display columns
export const EMPLOYEE_EXPORT_DISPLAY_HEADERS = { updated_by: "UPDATED BY", created_at: "CREATED AT", updated_at: "UPDATED AT" } as const;
export const EMPLOYEE_EXPORT_ALL_HEADERS = { ...EMPLOYEE_IMPORT_HEADERS, ...EMPLOYEE_EXPORT_DISPLAY_HEADERS } as const;
```

1. Every import header appears in the export with the same spelling.
2. Name display-only columns (not in the import) in the module `api.md`.
3. Numbers export as raw numbers (`60`, not `"60 hari"`).
4. Enums export as tokens (`PERMANENT`, `CONTRACT`), never translated labels.
5. Dates export as ISO strings (`toISOString()`).

## Limits

Shared limits (rows, selected ids, body): `table-report-core.md` → Contract. Use
`REPORT_MAX_ROWS` through `assertReportSize`. Do not add a module constant.

## Legacy `GET /export` and `GET /export/print`

Do not add a `GET /export` or `GET /export/print` endpoint. A legacy handler takes the list query
plus `visibleColumns`, writes no activity log (S18), and an ExcelJS writer
(`workbookToCsvBuffer`, `src/lib/csv.ts`) does not escape formula cells. Every `/report/csv`
handler logs. When a change meets a legacy endpoint, move its caller to `/report/csv`, or fix the
escaping and the log in the same task.

## Rate limit (S15)

S15 asks for a rate limit on export endpoints. Put the report limiter on every new report route:
`limitTableReports("<x>-report")` from `src/middleware/report-rate-limit.ts`. One limiter can
cover the CSV and print routes of one module. A report route without its own limiter has only the
global limiter of `src/app.ts`. Record that gap in the plan when you touch one.
