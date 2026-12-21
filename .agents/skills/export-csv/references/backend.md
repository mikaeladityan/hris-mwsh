# Export CSV — Backend

Rules: S01, S02, S06, S15, S18, H05, D04, D05, D09, D10, C05, A04.
Reference implementation: `apps/api/src/modules/application/suppliers/` (`supplier.service.ts`
→ `reportRows`, `reportCsv`, `resolveSupplierExportRows`; `supplier.controller.ts`;
`supplier.route.ts`). Integration contract: `docs/modules/table-reports.md`.

A synchronous export runs in the request: count, read, render, return a file. A large or slow
export that must run in the background is a job (`backend-jobs` → long-running).

Shared parts (route, `reportRows`, print controller, tests): `table-report-core.md`.

## CSV controller

```ts
export const reportCsvHandler = async (c: Context) => {
    const request = getValidated<RequestSupplierReportDTO>(c, "json");
    const data = await supplierService.reportCsv(request);
    await logActivity(c, "CREATE", `Report supplier: csv, scope=${request.scope}, columns=${request.columns?.length ?? "default"}`);
    return csvResponse(data, "supplier-report.csv");          // src/lib/api.response.ts
};
```

`csvResponse` sets status 200, `Content-Type: text/csv; charset=utf-8`, and
`Content-Disposition: attachment; filename="…"` (H05). Log metadata only, never row data.

## Service: CSV writer (standard)

```ts
export const reportCsv = async (request: Request<X>ReportDTO): Promise<Buffer> => {
    const report = await reportRows(request);
    const escape = (value: string | number | boolean | null): string => {
        const text = value === null ? "" : String(value);
        const safe = typeof value === "string" && /^[=+\-@\t\r]/.test(text) ? `'${text}` : text;   // S18
        return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
    };
    const lines = [
        report.columns.map((column) => escape(column.label)).join(","),
        ...report.rows.map((row) => report.columns.map((column) => escape(row[column.key] ?? null)).join(",")),
    ];
    return Buffer.from(`\uFEFF${lines.join("\r\n")}\r\n`, "utf8");           // BOM + CRLF
};
```

- Numbers stay numbers, so a negative amount is not escaped.
- Round-trip escaping: when the file must re-import a text cell that starts with `=`, `+`,
  `-`, or `@`, use a reversible marker in the shared contract. Recipe uses
  `encodeRecipeCsvText` / `decodeRecipeCsvText` (`'ERP-TEXT:` prefix) in
  `packages/shared/src/forecast/recipe/import/import.schema.ts`. The plain `'` prefix does not
  round-trip.
- The writer is copied into each service today. No shared `src/lib/` CSV writer exists. Adding
  one is a `src/lib/` change (single-writer file, flow §6.3).

## Header round trip (critical)

An exported file must re-import without renamed columns. Export headers are **case-exact and
space-exact** copies of the import header constants.

```ts
// packages/shared/src/suppliers/import/import.schema.ts — single source
export const SUPPLIER_IMPORT_HEADERS = { slug: "SLUG", code: "CODE", name: "NAME", /* ... */ } as const;

// apps/api/.../suppliers/import/import.schema.ts — BE-internal display columns
export const SUPPLIER_EXPORT_DISPLAY_HEADERS = { updated_by: "UPDATED BY", created_at: "CREATED AT", updated_at: "UPDATED AT" } as const;
export const SUPPLIER_EXPORT_ALL_HEADERS = { ...SUPPLIER_IMPORT_HEADERS, ...SUPPLIER_EXPORT_DISPLAY_HEADERS } as const;
```

1. Every import header appears in the export with the same spelling.
2. Name display-only columns (not in the import) in the module `api.md`.
3. Numbers export as raw numbers (`60`, not `"60 ML"`).
4. Enums export as tokens (`LOCAL`, `IMPORT`), never translated labels.
5. Dates export as ISO strings (`toISOString()`).

## Limits

Shared limits (rows, selected ids, body): `table-report-core.md` → Contract. Legacy module
constants of 50,000: `EXPORT_MAX_ROWS` (FG, issuance, forecast, recipe), `SUPPLIER_EXPORT_MAX_ROWS`,
`RM_EXPORT_MAX_ROWS`. New code uses `REPORT_MAX_ROWS` through `assertReportSize`. Do not add a module constant.

## Legacy `GET /export` and `GET /export/print`

Nine modules still have them: `suppliers`, `suppliers/fragrance`, `inventory/fg`,
`inventory/rm` (each with `/export` + `/export/print`), `inventory/issuance/fg` and
`inventory/issuance/rm` (`/export`, `/rekap/export`), `forecast`, `forecast/rm` (`/export`),
and `forecast/recipe` (`/export/csv`, `/export/print`). They take the list query, often plus
`visibleColumns` (a comma list).

Writers differ. Supplier, fragrance, FG, and RM use ExcelJS + `workbookToCsvBuffer`
(`src/lib/csv.ts`) + a BOM; that writer does not escape formula cells. Issuance and forecast
use a manual writer with escaping. Recipe escapes with the reversible `'ERP-TEXT:` marker and
builds its own `Response` instead of `csvResponse`.

No legacy export handler calls `logActivity` (S18); every `/report/csv` handler does. Do not
add new legacy endpoints. When you touch one, move its caller to `/report/csv`, or fix the
escaping and the log in the same task.

## Rate limit (S15)

S15 asks for a rate limit on export endpoints. Put the module report limiter on every new report route.
Copy `limitReports` of `forecast/sales-analytics/sales-analytics.route.ts` (`rateLimiter`,
namespace `<x>-report`). One limiter can cover the CSV and print routes of one module. An older report
route without its own limiter has only the global limiter of `src/app.ts`. Record that gap in the
plan when you touch one.
