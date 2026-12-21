# Table report core (shared by `export-csv` and `print-report`)

One typed request serves the CSV file (`POST /report/csv`) and the print data
(`POST /report/print`). This file owns the contract, the shared backend and frontend code, and
the shared tests. `export-csv` adds the CSV writer and the header round trip. `print-report`
adds the renderers, the popup and host flows, and the document print data.

Canonical implementation: the supplier list. Backend: `apps/api/src/modules/application/suppliers/`
(`supplier.route.ts`, `supplier.controller.ts`, `supplier.service.ts` → `reportRows`). Frontend:
`apps/web/src/features/suppliers/` (`supplier.service.ts`, `use.supplier.ts`,
`components/index.tsx`). Integration contract: `docs/modules/table-reports.md`.

## Contract

The `contract` task commits these before the `fe` task starts (flow §6.2, H07).

| Item | Source | Notes |
|---|---|---|
| Request union | `createReportRequestSchema(idSchema, querySchema, columnSchema)` in `packages/shared/src/report/report.schema.ts` | `scope: "ALL"` or `"SELECTED"` + `selected_ids` (1–50,000, unique) + optional unique `columns`. Strict objects |
| Scope enum | `REPORT_SCOPE` in `packages/shared/src/enums.ts` | `["ALL", "SELECTED"]` |
| Limits | `REPORT_MAX_ROWS = 50_000`, `REPORT_MAX_BODY_BYTES = 16 MiB` | Same file as the request union |
| Response | `ResponseTableReportSchema` → `{ title, columns[{key,label}], rows, total }` | Cells: string, finite number, boolean, null. `total === rows.length`. Row keys equal column keys: give each projection value its own column. Strict, rows capped at 50,000: return a total row in its own field (L189, L440) |
| Dataset schema | `Request<X>ReportSchema`, `Response<X>ReportSchema`, `<X>_REPORT_COLUMN_KEYS` in `packages/shared/src/<module>/<scope>/<scope>.schema.ts` | Example: `packages/shared/src/suppliers/supplier.schema.ts`. Column keys are a `z.enum` (D05). Template: `export-csv/templates/export.schema.md` |
| Report query | Strict `z.object` of filter and sort fields only | No `page`, `take`, `visibleColumns`, or legacy selection keys. JSON numbers and booleans; no `z.coerce` (H02) |
| Permission keys | `packages/shared/src/rbac/permissions.ts` | Report: the dataset read key, or a dedicated `*:export` key. Document print: `print-report` §2 → Print permission key row |

The request DTO uses `z.input`; the response DTO uses `z.infer` (`docs/modules/table-reports.md`).

Error statuses and conditions: `docs/modules/table-reports.md` → Errors and verification owns them
(400, 401, 403, 409, 413, 422). Success is 200 with the file or the print JSON. The cap and
membership helpers are in `src/lib/table-report.ts`. Local detail: a 400 for no permitted column uses
`Tidak ada kolom laporan yang diizinkan.`

Contract-lock order:
1. Add `<X>_REPORT_COLUMN_KEYS`, the query schema, and the request and response schemas with
   their `.schema.test.ts`. A report reads data only, so it has no migration.
2. Add a permission key only when the dataset needs one (`*:export`). A document print key is a
   `print-report` item.
3. Verify as flow §6.2 step 4 says: the shared gate, `bun run check:parity`, and
   `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (L247).
4. Commit as flow §6.2 step 5 says. Record the SHA.

```ts
// packages/shared/src/<module>/<scope>.schema.ts
import { createReportRequestSchema, ResponseTableReportSchema } from "../report/report.schema.js";

export const X_REPORT_COLUMN_KEYS = ["code", "name", /* … */] as const;
const xReportColumns = z.enum(X_REPORT_COLUMN_KEYS);
const xReportQuery = z.object({ /* filters + sortBy (z.enum) + sortOrder; no page/take */ }).strict();

export const RequestXReportSchema = createReportRequestSchema(z.string().trim().min(1), xReportQuery, xReportColumns);
export type RequestXReportDTO = z.input<typeof RequestXReportSchema>;

export const ResponseXReportSchema = ResponseTableReportSchema.superRefine((report, context) => {
  report.columns.forEach((column, index) => {
    if (!xReportColumns.safeParse(column.key).success) context.addIssue({ code: "custom", path: ["columns", index, "key"], message: "Unknown column" });
  });
});
export type ResponseXReportDTO = z.infer<typeof ResponseXReportSchema>;
```

## Backend

| Layer | Work | Skill | Rules |
|---|---|---|---|
| Schema | BE `<scope>.schema.ts` re-exports `Request/Response<X>Report*` | `backend-module` | H01 |
| Service | `reportRows(request)` (below) | `backend-endpoint`, `backend-database` | S18, D04, D05, D09, C05 |
| Controller | `getValidated` → service → `logActivity` (metadata only) → response | `backend-endpoint` | H02, H05, S02 |
| Route | `requirePerm` → `bodyLimit(REPORT_MAX_BODY_BYTES)` → `validate("json", …)`, before `/:slug` | `backend-endpoint`, `backend-auth` | S01, S06 |

### Route

```ts
xRoute.post("/report/csv",
    requirePerm("x:read"),                       // CSV: the read key, or the dataset *:export key
    limitReports,                                // module report limiter (S15)
    bodyLimit({ maxSize: REPORT_MAX_BODY_BYTES, onError: () => { throw new PayloadTooLargeError("Report body exceeds 16 MiB."); } }),
    validate("json", RequestXReportSchema),
    reportCsvHandler,
);
xRoute.post(
    "/report/print",
    requirePerm("x:read"),                       // print: the dataset read key (docs/modules/table-reports.md)
    limitReports,
    bodyLimit({ maxSize: REPORT_MAX_BODY_BYTES, onError: () => { throw new PayloadTooLargeError("Report body exceeds 16 MiB."); } }),
    validate("json", RequestXReportSchema),
    reportPrintHandler,
);
```

- Register both before any `/:slug` route in the same router.
- `bodyLimit` comes before `validate`, so an oversize body returns 413, not 422 (S06).
- New code uses `requirePerm(PERMISSIONS.<group>.<key>)` from `@hris/shared/rbac/permissions`.
- Use a dedicated `*:export` key when the business wants a report separate from screen read
  (issuance: `inventory:fg-issuance:export`). Most existing print routes use the read key.
- Rate limit (S15): `export-csv/references/backend.md` → Rate limit.

### Controller

```ts
export const reportPrintHandler = async (c: Context) => {
    const request = getValidated<RequestXReportDTO>(c, "json");
    const data = await xService.reportRows(request);
    await logActivity(c, "CREATE", `Report x: print, scope=${request.scope}, columns=${request.columns?.length ?? "default"}`);
    return sendSuccess(c, data, 200);
};
```

The activity line holds metadata only: dataset, format, scope, and column count. No ids, no
rows. The CSV handler logs `…: csv, …` and returns `csvResponse` (`export-csv/references/backend.md`).

### Service: `reportRows`

```ts
export const reportRows = async (request: RequestXReportDTO): Promise<ResponseXReportDTO> => prisma.$transaction(async (tx) => {
    await tx.$executeRaw`SET TRANSACTION READ ONLY`;
    // one where builder for list, export, and print, so they never disagree
    // 1. resolve allowed columns (permission projection when the dataset has one)
    // 2. ALL: one count of the filter. SELECTED: one set-based count over all ids (L392)
    // 3. assertReportSize(outputRowCount)
    // 3b. SELECTED: matched ids !== selected.length → assertSelectedMembership(selected, [])
    // 4. read rows in one set-based statement; SELECTED → assertSelectedMembership(selected, foundIds)
    // 5. order: whitelisted column + unique tie-break ("slug" ASC); Prisma.sql only
    // 6. map rows to exactly the returned column keys; null for empty cells
    return { title, columns, rows, total: rows.length };
}, { isolationLevel: Prisma.TransactionIsolationLevel.RepeatableRead, maxWait: 10_000, timeout: 120_000 });
```

- **Count first** (S18). `assertReportSize(count)` from `src/lib/table-report.ts` throws 400 above
  `REPORT_MAX_ROWS`. The cap counts output rows: count expanded rows (recipe ingredients) before
  you load them. Membership counts identities, not output rows (`recipe.service.ts` keeps both).
  Never read 200,000 rows and then refuse.
- **One snapshot.** The count and the rows run in the same read-only `RepeatableRead` transaction.
- **Membership** (S18). `assertSelectedMembership(selected, found)` throws 409 when an id is gone
  or outside the current filter. Never silently drop ids.
- **No query per row** (D09). Bind the id list in one parameterized statement per step (D04).
- **Fixed statement count** (L392). Build the report rows in a fixed number of set-based statements.
  Never fan out id chunks with `Promise.all` on one transaction.
- The supplier report still counts and reads `SELECTED` ids in chunks of 1,000 with `Promise.all`
  (`supplier.service.ts` → `resolveSupplierExportRows`). Do not copy that pattern into a new report.
- **Raw SQL** only as a tagged template (D04). Inside it, bind an id list with `Prisma.join` in an
  `IN (...)` list, or with `ANY(...)`. Cast the `ANY` value to the array type of the id column (`::text[]` for a slug).
  Sort only by a whitelisted column (D05).
- **No columns allowed** → `BadRequestError("Tidak ada kolom laporan yang diizinkan.")`.
- A permission that hides columns is checked in the service, not only in the route (S05). FG and
  RM strip forecast columns without `inventory:fg-forecast:read` / `inventory:rm-forecast:read`.

## Frontend

Shared building blocks (do not copy them):

| File | Holds |
|---|---|
| `src/lib/utils/print-report.ts` | `renderCanonicalPrintHtml` (list), `renderDocumentPrintHtml` (one document), types `PrintReportColumn`, `PrintReportIdentity`, `PrintDocumentOptions` |
| `src/lib/utils/table-report.ts` | `renderTableReport`, `printTableReport` (popup flow), `downloadTableReportCsv` |
| `src/hooks/use-table-report-actions.ts` | `useActionTableReport` (busy guard, error toast, CSV + print) |
| `src/hooks/use-table-report-selection.ts` | `useTableReportSelection` (row selection with a context fingerprint) |
| `src/lib/table-report-selection.ts` | `selectedReportIds`, `reportSelectionFingerprint` |
| `src/components/ui/table/report-actions.tsx` | `GenericReportActions` (CSV / Cetak / Batal pilih buttons) |

| Layer | Work | Skill | Rules |
|---|---|---|---|
| Service | `exportReportCsv(body)` and `report(body)` (below) | `frontend-api-client` | FA02, FT02, FT03, FD02 |
| Request builder | `build<X>ReportRequest(options)`: drops `page`, `take`, `visibleColumns`; keeps only known column keys | `frontend-api-client` | FD03 |
| Action hook | `useAction<X>Report()` on `useActionTableReport({ csv, report, filename, render })` | `frontend-api-client` | FD10 |
| Selection | `useTableReportSelection({ actor, dataset, query })` | `frontend-api-client`, `frontend-ui` | FD04 |
| Buttons | `GenericReportActions` (`scope="ALL"` in the toolbar, `scope="SELECTED"` in `renderSelectedActions`) inside `<Can perm={…}>` | `frontend-ui`, `frontend-auth` | FU01, FU04, FU05, FS01 |

### Service

```ts
export const exportReportCsv = async (body: RequestXReportDTO): Promise<Blob> =>
    apiFetchBlob(`${BASE}/report/csv`, { method: "POST", json: RequestXReportSchema.parse(body) });

export const report = async (body: RequestXReportDTO): Promise<ResponseXReportDTO> =>
    ResponseXReportSchema.parse(await apiFetch<unknown>(`${BASE}/report/print`, {
        method: "POST", json: RequestXReportSchema.parse(body),
    }));
```

- Parse the request before the call.
- In the print service, parse the response after the call. A drifted response fails there, not in
  the renderer. The CSV service returns a `Blob`.
- `apiFetchBlob` (`@/lib/api`) returns the raw `Blob` and throws `ApiClientError` for a non-2xx
  response, with the JSON error message. No try/catch in the service (FD03).

### Request builder and action hook

```ts
export function buildXReportRequest(options: XReportOptions): RequestXReportDTO {
    const { page: _p, take: _t, visibleColumns: _v, ...query } = QueryXSchema.parse(options.query);
    const columns = [...new Set(options.columnIds.filter(isXReportColumn))];
    return RequestXReportSchema.parse({
        scope: options.scope, query, columns,
        ...(options.scope === "SELECTED" ? { selected_ids: [...new Set(options.selectedIds)] } : {}),
    });
}

export function useActionXReport() {
    const action = useActionTableReport<RequestXReportDTO, ResponseXReportDTO>({
        csv: xService.exportReportCsv, report: xService.report, filename: "<nama-dataset>.csv", render: renderXReport,
        print: printTableReportInHost,                 // new and changed prints (print-report → Host flow, L057)
    });
    return {
        isPending: action.isPending,
        exportCsv: (o: XReportOptions) => action.exportCsvSnapshot(() => buildXReportRequest(o)),
        printPdf: (o: XReportOptions) => action.printPdfSnapshot(() => buildXReportRequest(o), o.preparedBy),
    };
}
```

- The snapshot function runs at click time, so the request uses the current filters.
- Column ids come from the table's visible columns; selection and action column ids drop out.
- The global (ALL) action always sends `scope: "ALL"`, even when rows are selected.

### Selection and buttons

```tsx
const selection = useTableReportSelection({
    actor: user?.id ?? null,
    dataset: "<dataset>",
    query: Object.fromEntries(Object.entries(table.queryParams).filter(([key]) => key !== "visibleColumns")),
});

<Can perm={PERMISSIONS.<group>.<readOrExportKey>}>
    <GenericReportActions scope="ALL" isPending={report.isPending}
        onCsv={() => void report.exportCsv(reportOptions("ALL"))}
        onPrint={() => void report.printPdf(reportOptions("ALL"))} />
</Can>
<DataTable …
    renderSelectedActions={() => <Can perm={PERMISSIONS.<group>.<readOrExportKey>}>
        <GenericReportActions scope="SELECTED"
            selectedCount={selection.selectedCount} isPending={report.isPending}
            onClear={selection.clearSelection}
            onCsv={() => void report.exportCsv(reportOptions("SELECTED"))}
            onPrint={() => void report.printPdf(reportOptions("SELECTED"))} />
    </Can>} />
```

- The selection resets when the filters, the actor, or the dataset change. It stays across sort,
  page, and page-size changes (`reportSelectionFingerprint` ignores `page`, `take`, `sortBy`,
  `sortOrder`, `columns`).
- Pass `selection.rowSelection` and `selection.onRowSelectionChange` to `DataTable`, with
  `getRowId` = the report id (`slug`).
- `GenericReportActions` labels: "CSV", "Cetak / PDF", "CSV Terpilih", "Batal pilih". It disables
  both buttons while pending, and SELECTED at 0 rows.
- When CSV and print need different keys (issuance), render separate `Button`s inside two
  `<Can>` blocks, as `features/inventory/issuance/fg/components/index.tsx` does.
- The `<Can>` key equals the backend `requirePerm` key (FS01).

**States.** `idle` → `pending` (`isPending` disables both buttons; a `busy` ref drops a second
click) → `done` or `error` (`errorAtom` toast with the server message). No polling and no query
invalidation: a report changes no data.

## Tests

Shared and CSV cases: `tests.md`. Print renderer cases: `print-report/references/frontend.md` → Tests.
