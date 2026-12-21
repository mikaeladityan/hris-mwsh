# Table reports: global and selected CSV/print

This integration contract covers the twelve existing list datasets that already had CSV or print tools. Base URL is `/api/app`; backend sources are under `apps/api/src/modules/application/`, frontend consumers under `apps/web/src/features/`, and canonical Zod contracts under `packages/shared/src/`. Reports read inventory, supplier, forecast and recipe data; they do not change stock, forecasts, recipes, locks or planning settings. A successful POST records a metadata-only activity audit.

## Retained endpoints and authorization

Each row exposes exactly two POST endpoints: append `/report/csv` or `/report/print` to the base path. Both return HTTP 200. No report GET endpoint is replaced.

| Dataset | Base path | Print permission | CSV permission | SELECTED identity | Canonical Request/Response prefix |
| --- | --- | --- | --- | --- | --- |
| Master FG | `/inventory/fg` | `inventory:fg:read` | same | product `slug` | `FGReport` |
| Master RM | `/inventory/rm` | `inventory:rm:read` | same | product `slug` | `RMReport` |
| Item FG | `/item/fg` | `item:fg:read` | same | item `id` | `ReportFgItem` (print: `PrintFgItem`) |
| Item RM | `/item/rm` | `item:rm:read` | same | item `id` | `ReportRmItem` (print: `PrintRmItem`) |
| Item FG issuance (tab Per Periode and `/rekap`) | `/item/issuance/fg` | `item:fg-issuance:read` | `item:fg-issuance:export` | item `id` | `RequestItemIssuanceReportFg`, `RequestItemIssuanceRekapReportFg` (`@hris/shared/item/issuance/issuance.report.schema`) |
| Item RM issuance (tab Per Periode and `/rekap`) | `/item/issuance/rm` | `item:rm-issuance:read` | `item:rm-issuance:export` | item `id` | `RequestItemIssuanceReportRm`, `RequestItemIssuanceRekapReportRm` |
| Suppliers | `/suppliers` | `supplier:read` | same | supplier `slug` | `SupplierReport` |
| Fragrance suppliers | `/suppliers/fragrance` | `supplier:fragrance:read` | same | fragrance supplier `slug` | `SupplierReport` (BE Fragrance alias) |
| FG issuance | `/inventory/issuance/fg` | `inventory:fg-issuance:read` | `inventory:fg-issuance:export` | `fg_slug` | `FGIssuanceReport` |
| FG issuance rekap | `/inventory/issuance/fg/rekap` | `inventory:fg-issuance:read` | `inventory:fg-issuance:export` | `fg_slug` | `FGIssuanceRekapReport` |
| RM issuance | `/inventory/issuance/rm` | `inventory:rm-issuance:read` | `inventory:rm-issuance:export` | `rm_slug` | `RMIssuanceReport` |
| RM issuance rekap | `/inventory/issuance/rm/rekap` | `inventory:rm-issuance:read` | `inventory:rm-issuance:export` | `rm_slug` | `RMIssuanceRekapReport` |
| Forecast FG | `/forecast` | `forecast:read` | same | `fg_slug` | `ForecastReport` |
| Forecast Others | `/forecast/others` | `forecast:read` | same | Others `fg_slug` | `ForecastOthersReport` |
| Forecast RM / recommendations | `/forecast/rm` | `forecast:rm:read` | same | `rm_slug` | `ForecastRmReport` |
| FG recipe table | `/forecast/recipe` | `forecast:recipe:read` | same | `fg_slug` | `FGRecipeTableReport` |
| Sales Analytics | `/forecast/sales-analytics` | `forecast:read` | same | `fg_slug` (in the tab scope) | `SalesAnalyticsReport` |

CSV only, added later ([plan](../plans/2026-11-11-forecast-discontinue.md)): the Discontinue material view at `/forecast/discontinue/materials/report/csv`, permission `forecast:rm:read`, SELECTED identity `rm_slug`, prefix `DiscontinueMaterialReport`. It has no `/report/print` endpoint. The ALL query holds the period, the search, and the sort, without paging.

The same request shape works for CSV and print. Existing write/lock/import authorization is unchanged. Master FG/RM separately strip forecast columns without `inventory:fg-forecast:read` / `inventory:rm-forecast:read`; a projection containing no permitted columns is rejected. The dedicated Others endpoint forces the Others dataset. RM `group` selects FFO/FP_IMPORT/FP_LOCAL recommendations; omit it for Master RM. Supplier and Fragrance selections cannot cross their dataset boundary.

Excluded from this change: Stock, issuance Channel, Unit, Outlet, Warehouse, admin pages, Purchase, forecast Groups/History and material allocations. Their existing CRUD/import tools remain outside this report contract.

## Canonical request contract

Both consumers import shared `Request<Prefix>Schema`/`DTO` and `Response<Prefix>Schema`/`DTO`; the backend schema layer re-exports shared contracts. Request DTOs use `z.input`; validated response DTOs use `z.infer`. No frontend wire mirror exists.

The common request union is defined by [`createReportRequestSchema`](../../packages/shared/src/report/report.schema.ts):

```ts
return z.discriminatedUnion("scope", [
  z.object({ scope: z.literal(REPORT_SCOPE[0]), query: querySchema.optional(), columns }).strict(),
  z.object({
    scope: z.literal(REPORT_SCOPE[1]),
    query: querySchema.optional(),
    selected_ids: z.array(idSchema).min(1).max(REPORT_MAX_ROWS)
      .refine((values) => new Set(values).size === values.length, "Selected IDs must be unique"),
    columns,
  }).strict(),
]);
```

| Field | Meaning |
| --- | --- |
| `scope` | `ALL` reads the entire effective query; `SELECTED` intersects that query with stable IDs. |
| `query` | Dataset-specific strict JSON filters/order. Numeric periods and booleans are actual JSON numbers/booleans. Rekap requires explicit `year` and `month`. |
| `selected_ids` | Required only for SELECTED, nonempty and unique, maximum 50,000. Forbidden for ALL. |
| `columns` | Optional nonempty unique canonical key array, in display/export order. Defaults are dataset-specific. Selection/action columns are forbidden. |

No `page`, `take`, `visibleColumns`, `export_columns`, `selected_rm_slugs` or other legacy selection/presentation query keys enter the report snapshot. The frontend clears selection when membership filters, actor or dataset change, retains it across sorting/page/page-size changes, and clears all selected pages together. Global actions always build ALL even when selected rows exist. Existing bulk write actions continue to use their loaded-row scope.

ALL example, Master FG:

```json
{
  "scope": "ALL",
  "query": { "search": "parfum", "sortBy": "name", "sortOrder": "asc", "trash": false },
  "columns": ["code", "name", "uom"]
}
```

SELECTED example, FG issuance rekap (replace slugs with existing rows matching the query):

```json
{
  "scope": "SELECTED",
  "selected_ids": ["existing-fg-slug"],
  "query": { "year": 2026, "month": 10, "sortBy": "total_qty", "sortOrder": "desc" },
  "columns": ["fg_code", "fg_name", "total_qty", "locked"]
}
```

The local [Postman collection](../../apps/api/docs/postman/erp-flamboyan.postman_collection.json) contains the report POST requests of each dataset, with an ALL CSV body and SELECTED print body per dataset (Sales Analytics: folder Forecast → Sales Analytics); each description supplies the alternate scope. Set the existing collection slug variables and matching filters before executing. It uses existing `base_url` / Bearer `access_token` variables; no token or production data is embedded.

## Dataset filters, columns and metadata

Canonical sources, imported through `@hris/shared/<path>`:

| Dataset | Schema path | Filters and columns |
| --- | --- | --- |
| Master FG | `inventory/fg/fg.schema` | Existing search/trash/domain filters and sorting; `FG_REPORT_COLUMN_KEYS` matches existing export keys. |
| Master RM | `inventory/rm/rm.schema` | Existing search/trash/category/unit/supplier/domain filters and sorting; `RM_REPORT_COLUMN_KEYS` matches existing export keys. |
| Supplier / Fragrance | `suppliers/supplier.schema` | search/source/trash/sort; `SUPPLIER_REPORT_COLUMN_KEYS`. |
| FG/RM issuance | `inventory/issuance/fg/issuance.schema`, `inventory/issuance/rm/issuance.schema` | Normal: start/end year/month, product slug, channel_code, search and sort. Rekap: required year/month, product slug, search and sort. Static product/total/lock fields; dynamic `period_YEAR_MONTH` and `channel_CODE` keys are checked against returned periods/channels. |
| Forecast FG/Others | `forecast/forecast.schema` | search/status/sort, anchor period/horizon, is_others, PURE/DISPLAY. Existing macro columns expand into `sales-history:Y:M` / `forecast-values:Y:M`; safety ratio macros preserve their display projection. |
| Forecast RM | `forecast/rm/rm-forecast.schema` | search/status/sort, period/horizon, group/visibility/po_months/export_mode/is_others. Static planning keys plus sales-history/forecast-values/open_po_monthly period macros. Dataset selection is independent of export_mode. |
| Sales Analytics | `forecast/sales-analytics/sales-analytics.schema` | tab, start/end year/month (JSON numbers, ≤ 24 months), `channel_codes` (comma string), search, sort. Static FG keys plus `qty_YYYY_MM` and `mom_YYYY_MM` period keys checked against the resolved window (400 outside it). The TOTAL ALL row is the last CSV line and `total_row` in print, outside `rows`. 30 reports per minute per account ([module docs](forecast/sales-analytics/README.md)). |
| Recipe | `forecast/recipe/recipe.schema` | search/recipe_state/sort and period/horizon. `FG_RECIPE_TABLE_REPORT_COLUMN_KEYS` contains FG identity/description/item_count/date and optional ingredient columns. Ingredient projection expands each FG into its recipe-item rows; selection still uses FG slug. |

Request period limits, allowed sort values and exact column enums live in these schemas. Do not derive column names from arbitrary table labels. Dynamic period keys must reference the report's declared periods; invalid/unavailable columns fail instead of returning silently empty cells. Recipe report retains the legacy `ResponseFGRecipeReport` row export by naming the new table contract `FGRecipeTableReport`.

Print responds with the existing success envelope:

```json
{
  "status": "success",
  "data": {
    "title": "Finish Goods",
    "columns": [{ "key": "name", "label": "NAME" }],
    "rows": [{ "name": "Example FG" }],
    "total": 1
  }
}
```

Cells are finite numbers, strings, booleans or null; each row has exactly the returned column keys and `total === rows.length`. Responses contain all selected/global rows, never a current-page slice. Forecast FG/Others additionally return `periods`, `history_periods`, mode/active/safety-window metadata. RM returns periods/history/PO periods, group/visibility/source modes and validated row-aligned presentation flags for existing horizon, manual override, shortage and purchase styling. Issuance returns its periods/channels or rekap year/month/channels. These metadata fields support specialized print templates without treating flat rows as legacy list DTOs.

CSV is `text/csv; charset=utf-8` with attachment disposition, UTF-8 BOM, CRLF and quoted/escaped cells. Default master FG/RM/Supplier/Fragrance CSV headers reuse their canonical import/export contract. FG issuance normal/rekap defaults to `SKU` followed by channel-code headers with each channel quantity; normal multi-period quantities are aggregated within the requested period. Re-import assigns quantities to the chosen import period; historical/inactive/ALL channels retain their data in export but remain subject to the existing import validator. RM issuance retains barcode/quantity headers. Recipe with ingredients defaults to canonical import headers and one row per ingredient; missing-recipe CSV remains an FG follow-up list. Explicit display columns and forecast reports are display projections. PURE/DISPLAY forecast modes retain their existing meanings.

## Read flow and limits

```mermaid
flowchart LR
  UI[Picker and ALL/SELECTED snapshot] --> Shared[Canonical request validation]
  Shared --> Route[Explicit permission and 16 MiB body limit]
  Route --> Read[Read-only repeatable-read scope]
  Read --> Count[Count, membership and emitted-row cap]
  Count --> Rows[Bounded ID batches and existing row mappers]
  Rows --> Output[Allowed CSV or typed print projection]
  Output --> Audit[Metadata-only activity audit]
```

Maximum request body: 16 MiB. Maximum SELECTED IDs and emitted rows: 50,000. Recipe counts expanded ingredient rows before loading the full result. Reports count against their effective filtered scope before expensive row materialization, use parameterized SQL arrays or bounded ORM batches, and return a generic conflict if selection is stale or outside that scope. Tied ordering retains a stable identity tie-break. No new schema/index migration is required by this read-only report change; the removed report-only index migration is not part of the final scope.

The frontend opens a print popup synchronously before the async request, clears its opener, guards duplicate requests, escapes report content, and closes failed/empty popups. The Forecast RM print opens a noopener print host (`/print-host.html`) instead, so its print dialog does not freeze the ERP tab (L057; plan `docs/plans/2026-10-28-print-popup-low-spec-render.md`). CSV uses the authenticated blob client and releases object URLs. Existing specialized documents and preparer/signature sections remain the renderers' responsibility.

## Errors and verification

| Status | Trigger |
| --- | --- |
| 400 | Row cap exceeded (`Data terlalu besar. Persempit filter; maksimal 50.000 baris.`), no permitted columns, or unavailable/duplicate expanded period columns. |
| 401 | Missing/invalid authentication; existing auth flow applies. |
| 403 | Existing dataset read/export permission missing. |
| 409 | `Pilihan data berubah. Refresh dan pilih ulang.` for stale, missing or out-of-filter selected IDs. |
| 413 | `Report body exceeds 16 MiB.` before JSON validation. |
| 422 | Canonical strict JSON validation: mixed scope/selection, empty/duplicate IDs or columns, paging fields, invalid enums/types/periods, or missing rekap period. |

Backend evidence: `apps/api/src/test/reports/{master-reports,stock-issuance-reports,forecast-reports}.{service,routes}.test.ts`; the historical stock-issuance filenames now cover only retained FG/RM issuance scopes. Shared contract tests live next to retained module schemas. Frontend transport/snapshot/selection/report tests live in `apps/web/src/test/reports/`; actual service adapters use shared validation with authenticated `apiFetch`/`apiFetchBlob`. Runner evidence and final sign-off remain in the [verification artifact](../superpowers/reviews/2026-10-08-table-export-print-verification.md); manual checks are in the [UIT contract](../testing/table-export-print-fe-uit.md). See the [backend security evidence](../superpowers/reviews/2026-10-08-table-export-print-be-security-evidence.md) for review status.

Use scoped affected suites under the repository testing policy. New report changes must update shared contracts, scoped tests, this endpoint table, Postman examples, permission review and the UIT contract before final gates.

Global conventions: [boundary conventions](../../apps/api/docs/CONVENTIONS.md), [authentication](../../apps/api/docs/AUTH.md), [error handling](../../apps/api/docs/ERROR_HANDLING.md), [database context](../../apps/api/docs/DATABASE.md). Product rules remain in [product context](../product-context.md).

## RM supplier authorization

RM linked suppliers and supplier-derived prices are projected only for supplier categories the actor may read (`supplier:read` General, `supplier:fragrance:read` FFO). Search and supplier filtering follow that boundary. Material editing requires existing RM write access and, for any material linked to FFO or any incoming FFO association, fragrance read. RM responses expose optional `can_edit` for UI controls; backend guards direct update, bulk eligibility and import. System-position bypass follows hasPerm.

Legacy RM planning GET reports retain HTTP 400 for stale selections. Typed POST table reports use HTTP 409. Forecast Bulk Reset only acts on loaded selected rows and is disabled when none are loaded; report selection still persists across pagination.
