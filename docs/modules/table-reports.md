# Table reports: global and selected CSV/print

**Pattern (no HRIS dataset yet).** This contract sets the rules for the CSV and print reports of a list screen.
The frontend helpers exist (`apps/web/src/hooks/use-table-report-actions.ts`,
`apps/web/src/hooks/use-table-report-selection.ts`, `apps/web/src/lib/utils/table-report.ts`). No API endpoint and
no shared report schema exist yet. The first dataset adds them with the skills `export-csv` and `print-report`.

## Datasets

Each dataset exposes two POST endpoints: append `/report/csv` or `/report/print` to its list base path. Both return
HTTP 200. Add one row per dataset in the same change as its endpoints.

| Dataset | Base path | Print permission | CSV permission | SELECTED identity | Request and response names |
| --- | --- | --- | --- | --- | --- |

## Request contract

The request types come from the OpenAPI spec (`packages/contract/openapi/`). The frontend has no wire mirror.

| Field | Meaning |
| --- | --- |
| `scope` | `ALL` reads the entire effective query; `SELECTED` intersects that query with stable IDs. |
| `query` | Dataset-specific strict JSON filters and order. Numbers and booleans are JSON numbers and booleans. |
| `selected_ids` | Required only for `SELECTED`, nonempty and unique, at most 50,000. Forbidden for `ALL`. |
| `columns` | Optional nonempty unique canonical key array, in display and export order. Selection and action columns are forbidden. |

No `page`, `take`, or other presentation key enters the report. The frontend clears the selection when a filter, the
actor, or the dataset changes. It keeps the selection across sort, page, and page-size changes. A global action
always builds `ALL`, also when rows are selected.

Example (pattern):

```json
{
  "scope": "SELECTED",
  "selected_ids": ["existing-user-id"],
  "query": { "search": "budi", "sort_by": "name", "sort_order": "asc" },
  "columns": ["email", "name", "division"]
}
```

## Responses

Print answers the success envelope with `title`, `columns`, `rows`, and `total`. Cells are finite numbers, strings,
booleans, or null. Each row has exactly the returned column keys, and `total` equals the row count. A response holds
all selected or global rows, never one page.

CSV is `text/csv; charset=utf-8` with an attachment disposition, a UTF-8 byte-order mark, CRLF line ends, and
quoted and escaped cells (formula prefix included).

## Read flow and limits

```mermaid
flowchart LR
  UI[Picker and ALL/SELECTED snapshot] --> Spec[Request validation]
  Spec --> Route[Explicit permission and 16 MiB body limit]
  Route --> Read[Read-only repeatable-read scope]
  Read --> Count[Count, membership and emitted-row cap]
  Count --> Rows[Bounded ID batches]
  Rows --> Output[Allowed CSV or typed print projection]
  Output --> Audit[Metadata-only activity log]
```

Maximum request body: 16 MiB. Maximum `SELECTED` IDs and emitted rows: 50,000. A report counts its filtered scope
before it loads rows. It uses SQL arrays in bounded batches and a stable tie-break order. A stale selection or a
selection outside the scope answers a generic conflict.

The print opens a noopener print host (`/print-host.html`), so the print dialog does not freeze the app tab (L057).
CSV uses the authenticated blob client and releases its object URL.

## Errors

| Status | Trigger |
| --- | --- |
| 400 | Row cap exceeded (`Data terlalu besar. Persempit filter; maksimal 50.000 baris.`) or no permitted column. |
| 401 | Missing or invalid authentication. |
| 403 | Dataset read or export permission missing. |
| 409 | `Pilihan data berubah. Refresh dan pilih ulang.` for stale, missing, or out-of-filter selected IDs. |
| 413 | Body above 16 MiB, before JSON validation. |
| 422 | Strict JSON validation: mixed scope and selection, empty or duplicate IDs or columns, paging fields, invalid enums or types. |

A new dataset updates its contract, its scoped tests, the table above, and its QA cases before the final gates.
Global conventions: [authentication](../../apps/api/docs/AUTH.md), [error handling](../../apps/api/docs/ERROR_HANDLING.md).
Product rules: [product context](../product-context.md).
