# Table report core (shared by `export-csv` and `print-report`)

**Pattern (no HRIS implementation yet).** One typed request serves the CSV file
(`POST /report/csv`) and the print data (`POST /report/print`). This file owns the contract, the
shared backend and frontend code, and the shared tests. `export-csv` adds the CSV writer and the
header round trip. `print-report` adds the renderers, the host flow, and the document print data.

Existing frontend primitives (checked 2026-12-21; they have no HRIS caller yet):
`apps/web/src/hooks/use-table-report-actions.ts`, `apps/web/src/hooks/use-table-report-selection.ts`,
`apps/web/src/lib/table-report-selection.ts`, `apps/web/src/lib/utils/table-report.ts`,
`apps/web/src/lib/utils/print-report.ts`, `apps/web/src/components/ui/table/report-actions.tsx`.
No Go report primitive exists. Integration notes: `docs/modules/table-reports.md`. That file
describes the old API; check it against the spec before you rely on it.

## Contract

The `contract` task commits these before the `fe` task starts (flow §6.2, H07). They live in the
OpenAPI spec (`packages/contract/openapi/`, ADR 0032).

| Item | Standard | Notes |
|---|---|---|
| Request | One schema per dataset: `scope` = `ALL` or `SELECTED`, `query`, `selected_ids` (1–50,000, unique), optional unique `columns` | `additionalProperties: false`. `selected_ids` only with `SELECTED` (`oneOf`) |
| Scope enum | `ReportScope`: `ALL`, `SELECTED` | One schema in `components/`, shared by all datasets |
| Limits | 50,000 rows, 16 MiB body | `maxItems: 50000` in the spec. A Go constant holds the same numbers |
| Response (print) | `ResponseTableReport`: `title`, `columns[{key,label}]`, `rows`, `total` | Cells: string, finite number, boolean, null. `total` equals the row count. Row keys equal column keys: give each projection value its own column (L440). The schema is strict and caps rows at 50,000: put a summary row (for example a grand total) in its own response field, never in `rows` (L189) |
| Column keys | An enum per dataset, in the default display order | Same keys as the export columns |
| Report query | Filter and sort fields only | No `page`, `take`, or `visibleColumns`. JSON numbers and booleans |
| Permission keys | `packages/contract/permissions.yaml` | Report: the dataset read key, or a dedicated `*:export` key. Document print: `print-report` §2 |

Error statuses: 400 (no permitted column, row cap), 401, 403, 409 (a selected id is gone or outside
the filter), 413 (body over 16 MiB), 422 (spec validation). Success is 200 with the file or the print JSON.

Contract-lock order:
1. Add the column enum, the query schema, and the request and response schemas to the spec. A report
   reads data only, so it has no migration.
2. Add a permission key only when the dataset needs one (`*:export`). A document print key is a `print-report` item.
3. Run `bun run --cwd packages/contract gate`. Run `bun run --cwd apps/api gate` and `bun run --cwd apps/web gate` to check the consumers (L247).
4. Commit as flow §6.2 step 5 says. Record the SHA.

The report path returns a file, not the JSON envelope. The CSV operation answers with
`text/csv` in the spec. Check that the generated types and `API_PATH_METHODS` in
`apps/web/src/lib/api-paths.ts` handle a non-JSON success before you rely on them.

## Backend

| Layer | Work | Skill | Rules |
|---|---|---|---|
| Route | `RequirePerm` → rate limit → `BodyLimit(16 MiB)` → `Validate` → handler | `backend-endpoint`, `backend-auth` | S01, S06, S15 |
| Handler | Decode → service → activity log (metadata only) → response | `backend-endpoint` | H05, S02 |
| Service | `reportRows(ctx, req)` (below) | `backend-endpoint`, `backend-database` | S18, D09, C05 |
| Queries | `queries.sql`: one count and one read statement per scope | `backend-database` | D09 |

### Route

```go
route("POST /api/app/<module>/report/csv",   h.reportCSV,   rateLimit, middleware.BodyLimit(reportMaxBodyBytes, "Report body exceeds 16 MiB."))
route("POST /api/app/<module>/report/print", h.reportPrint, rateLimit, middleware.BodyLimit(reportMaxBodyBytes, "Report body exceeds 16 MiB."))
```

- `RequirePerm` comes after `RequireActive`. The 401 and the 403 come before the body is read.
- `BodyLimit` runs before the request validator, so an oversize body returns 413, not 422 (S06).
- A 16 MiB JSON body is over the 1 MiB default of `DefaultBodyLimit`. An outer cap cannot be raised by
  an inner one. Add both report paths to the exemption list `uploadPaths` in `apps/api/internal/app/app.go`.
- Use a dedicated `*:export` key when the business wants a report separate from screen read. A print
  route uses the read key unless the plan says otherwise.
- Rate limit (S15): `export-csv/references/backend.md` → Rate limit.
- Register both routes before any `{slug}` route of the same module.

### Handler

The activity line holds metadata only: dataset, format, scope, and column count. No ids, no rows.
The print handler returns `httpx.WriteSuccess(w, http.StatusOK, report)`. The CSV handler writes
the file (`export-csv/references/backend.md`).

### Service: `reportRows`

Steps, in one read-only `RepeatableRead` transaction:

1. Resolve the allowed columns (a permission projection when the dataset has one). None → 400 "Tidak ada kolom laporan yang diizinkan."
2. ALL: one count of the filter. SELECTED: one set-based count over all ids (`= ANY($1)`, L392).
3. Check the cap against the count of output rows → 400. Never read 200,000 rows and then refuse.
4. SELECTED: matched ids differ from the selected count → 409.
5. Read the rows in one set-based statement. Order by a whitelisted column and a unique tie-break (the id).
6. Map rows to exactly the returned column keys; null for empty cells.
7. Return `{ title, columns, rows, total }`.

Rules:
- **One snapshot.** The count and the rows run in the same transaction. `db.InTx` in
  `apps/api/internal/platform/db/db.go` takes no options. A read-only `RepeatableRead` transaction
  needs `pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})`
  or a new `platform/db` helper. That is an open item for the first export.
- **Count first** (S18). The cap counts output rows: count expanded rows before you load them.
- **Membership** (S18). A gone id or an id outside the filter gives 409. Never drop ids silently.
- **No query per row** (D09). Bind the id list in one parameterized statement per step.
- **Fixed statement count** (L392). Never fan out id chunks with goroutines on one transaction.
- **SQL** only in `queries.sql`, parameterized. Sort only by a whitelisted column. Do not build SQL from the column keys.
- A permission that hides columns is checked in the service, not only in the route (S05). For
  example, a report strips salary columns without a dedicated salary read key.
- The report types are generated from the spec. A new shared report helper goes to
  `apps/api/internal/platform/` once a second dataset needs it (A08).

## Frontend

The browser calls only the BFF (ADR 0033). A report call is a BFF call that returns a file or JSON.

| Layer | Work | Skill | Rules |
|---|---|---|---|
| Server function (print) | `createServerFn({ method: "POST" })` with `requireSessionMiddleware` and `bffCall` to `/report/print` | `frontend-api-client` | FA02 |
| Server route (CSV) | A route under `apps/web/src/app/api/` that checks CSRF and the session, calls the Go API, and streams the CSV | `frontend-api-client` | FS01 |
| Service | `exportReportCsv(body)` returns a `Blob`; `report(body)` returns the print data | `frontend-api-client` | FA02, FD02 |
| Request builder | `build<X>ReportRequest(options)`: drops `page`, `take`, `visibleColumns`; keeps only known column keys | `frontend-api-client` | FD03 |
| Action hook | `useAction<X>Report()` on `useActionTableReport({ csv, report, filename, render })` | `frontend-api-client` | FD10 |
| Selection | `useTableReportSelection({ actor, dataset, query })` | `frontend-api-client`, `frontend-ui` | FD04 |
| Buttons | `GenericReportActions` (`scope="ALL"` in the toolbar, `scope="SELECTED"` in `renderSelectedActions`) inside `<Can perm={…}>` | `frontend-ui`, `frontend-auth` | FU01, FU04, FU05, FS01 |

Open item (ADR 0033 does not decide it): `callApi` in `apps/web/src/lib/api.server.ts` parses a JSON
body (`response.json()`). A CSV answer needs a raw-response call, or a new method of that wrapper.
Decide it in the `contract` or the first `fe` task. Keep the rule of the wrapper: a path from the
contract only, never a string from user input (BR6).

The BFF CSV route checks CSRF (`isCsrfAllowed` in `apps/web/src/lib/csrf.ts`) and the session, then
calls the Go API with the Bearer token of the session. It answers with `text/csv` and
`Cache-Control: private, no-store`. Pattern: `apps/web/src/features/me/file-route.server.ts`.

### Request builder and action hook

```ts
export function buildXReportRequest(options: XReportOptions): RequestXReportDTO {
    const { page: _p, take: _t, visibleColumns: _v, ...query } = options.query;
    const columns = [...new Set(options.columnIds.filter(isXReportColumn))];
    return {
        scope: options.scope, query, columns,
        ...(options.scope === "SELECTED" ? { selected_ids: [...new Set(options.selectedIds)] } : {}),
    };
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

- `RequestXReportDTO` and `ResponseXReportDTO` come from `apps/web/src/lib/contract-types.ts`. No local copy (FD01).
- The snapshot function runs at click time, so the request uses the current filters.
- Column ids come from the table's visible columns. Selection and action column ids drop out.
- The global (ALL) action always sends `scope: "ALL"`, even when rows are selected.

### Selection and buttons

```tsx
const selection = useTableReportSelection({
    actor: user?.id ?? null,
    dataset: "<dataset>",
    query: Object.fromEntries(Object.entries(table.queryParams).filter(([key]) => key !== "visibleColumns")),
});

<Can perm="<module>:export">
    <GenericReportActions scope="ALL" isPending={report.isPending}
        onCsv={() => void report.exportCsv(reportOptions("ALL"))}
        onPrint={() => void report.printPdf(reportOptions("ALL"))} />
</Can>
<DataTable …
    renderSelectedActions={() => <Can perm="<module>:export">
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
  `getRowId` = the report id.
- `GenericReportActions` labels: "CSV", "Cetak / PDF", "CSV Terpilih", "Batal pilih". It disables
  both buttons while pending, and SELECTED at 0 rows.
- When CSV and print need different keys, render separate `Button`s inside two `<Can>` blocks.
- The `<Can>` key equals the backend `RequirePerm` key (FS01).

**States.** `idle` → `pending` (`isPending` disables both buttons; a `busy` ref drops a second
click) → `done` or `error` (`errorAtom` toast with the server message). No polling and no query
invalidation: a report changes no data.

## Tests

Shared and CSV cases: `tests.md`. Print renderer cases: `print-report/references/frontend.md` → Tests.
