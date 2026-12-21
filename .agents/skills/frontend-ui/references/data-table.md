# Data Table — TanStack Table v8, Server-Driven, Three Loading Modes

The shared table is `DataTable` in `src/components/ui/table/data.tsx`. It runs on
`@tanstack/react-table` 8 (`useReactTable`, `getCoreRowModel`, `getExpandedRowModel`) and
`@tanstack/react-virtual` 3 (`useVirtualizer`). Features never build their own table core.
`components/ui/table/` is a one-writer area (flow §6.3).

## Contents

- Files in `components/ui/table/`
- `DataTable` props
- One core, three modes
- Table toolbar
- Trash views
- Feature columns — `components/table/columns.tsx`
- Labels — `<feature>.labels.ts`
- List component wiring
- Row selection and table reports (CSV / print)
- Long comboboxes
- Checklist

## Files in `components/ui/table/`

| File | Owns |
|---|---|
| `data.tsx` | `DataTable`: core table, select column, expanded rows, column visibility / order / pinning state, virtualization, footer |
| `data-table-grid.tsx` | Header and body rendering with borders, sticky header, pinned columns |
| `data-table-pagination.tsx` | `DataTablePagination`: page buttons, "x–y dari total", page size select (`pageLength` default `[10, 25, 50, 100, 250, 500]`). The page count is `listPageCount(total, take)`; above the list window it shows the muted text "Hanya 10.000 data pertama yang bisa dibuka. …" (ADR 0013) |
| `column-settings.tsx` | `ColumnSettings`: visibility, reorder, pinning reset |
| `column-pinning.ts`, `use-column-pinning.ts`, `column-pin-control.tsx` | Left / right pinning, persisted per `tableId` |
| `sortable.tsx` | `SortableHeader` |
| `report-actions.tsx` | `GenericReportActions` (CSV and Cetak / PDF buttons) |
| `export.ts` | `getSelectedIds`, `exportToCSV` (client CSV of the selected loaded rows) |

## `DataTable` props

| Prop | Use |
|---|---|
| `columns`, `data` | `ColumnDef<TData>[]` and the current page items |
| `page`, `pageSize`, `total`, `onPageChange`, `onPageSizeChange`, `pageLength?` | Server paging from the TableState hook (FD04). `total` comes from `PaginatedResponse.total` |
| `tableId` | Stable id; keys the persisted visibility, order, and pinning in `localStorage` |
| `persistState` (default `true`) | Persist UI state per `tableId` through `useLocalStorage`. UI state only, never data or auth (FS02) |
| `getRowId` | Row id from the data id (`(row) => String(row.id)`) (FT08) |
| `enableMultiSelect`, `rowSelection`, `onRowSelectionChange`, `selectedCount`, `renderSelectedActions` | Row selection and bulk actions |
| `state.columnVisibility`, `onColumnVisibilityChange` | Controlled visibility when the feature owns it |
| `columnOrder`, `onColumnOrderChange`, `enableReorder`, `onVisibleColumnIdsChange` | Column order; the visible ids feed CSV / print column lists |
| `sorting`, `onSortingChange` | Header sort events; the feature writes them to the URL (FU06) |
| `renderSubComponent` | Expanded row content (turns off virtualization) |
| `showFooter`, `stickyFirstColumn` | Footer row; sticky first column for wide tables |
| `virtualize` (default `true`) | Render only the rows inside the `max-h-[600px]` scroll viewport |

The table registers no client sort, filter, or pagination row model. The API sorts, filters,
and pages (FU06).

- Give a DataTable a `pageLength` whose largest choice is at most the query `take` cap (L129). When sections share one URL search field, raise its cap in every section schema that reads it (L430).

## One core, three modes

| Mode | URL state | Query | Table |
|---|---|---|---|
| 1 `paged` (default; every HRIS list uses it today) | `page`, `take`, filters, sort | `queryOptions` list → `ResponseXListDTO` | `DataTable` with paging props |
| 2 `infinite` | filters, sort | `infiniteQueryOptions` with `initialPageParam: 1`, `getNextPageParam: (last) => nextListPage(last)` from `@hris/shared/lib/boundary` (stops at the end of the data and at the list window, ADR 0013; `notification.queries.ts`) | `DataTable virtualize={false}` + the `loadMore` prop |
| 3 `infinite-virtual` | filters, sort | same as mode 2 | `DataTable` (virtualize on) + the `loadMore` prop |

Modes 2 and 3 use the `loadMore` prop of `DataTable`. Build them from these parts:
- Flatten `data.pages.flatMap((page) => page.items)` in `useMemo`, in the feature hook or the component that uses the rows.
- Hide the paging footer: pass `showPagination={false}`, and `page={1}`, `pageSize={rows.length}`,
  `total={rows.length}`.
- Pass `loadMore={{ total, hasNextPage, isFetchingNextPage, onLoadMore: fetchNextPage }}`. `DataTable`
  renders the last row inside the scroll container: an `aria-live="polite"` text "Menampilkan N dari total",
  the busy text "Memuat...", and a fallback "Muat lagi" `Button` for keyboard and screen reader users (FU04).
- The last row holds a sentinel. `useLoadMoreSentinel` (`components/ui/table/use-load-more-sentinel.ts`)
  watches it with an `IntersectionObserver` (root = the scroll container, `rootMargin` 200px) and loads one
  page per intersection while `hasNextPage && !isFetchingNextPage`. A card list outside `DataTable` uses
  `LoadMoreStatus` and the same hook with the viewport as root.
- `maxPages` is optional. A cap drops the first pages from the list.
- With cached pages, a refetch reloads at most those pages. With an empty cache, it starts at the first page.
- Set `maxPages` only for a list that keeps many pages in memory (for example 10 for a long item list).
- Record the `maxPages` choice in `ui.md`.
- Never auto-fetch every page in an effect for a list screen. Only a small catalog (for example
  the columns of a pivot) may load all its pages.
- Record the mode, page size, and the reason in `docs/modules/<module>/ui.md`.

## Table toolbar

Follow DS-B02 and DS-B04. Use `renderToolbar(columnSettings)` to compose a toolbar in the feature.
Put bulk actions beside the selected count, in one selection menu "Aksi". With selected rows the
"CSV" and "Print PDF" buttons read "CSV (<n>)" and "Print PDF (<n>)" and report those rows (DS-B02). Place the supplied settings control before the "CSV" and "Print PDF"
buttons in the table tools group. Keep the result count and the selected count separate. Build the
report columns from `DataTable` `onVisibleColumnIdsChange` (no HRIS list has a report yet).
Omit `renderToolbar` when the default settings row meets the screen's needs.

## Trash views

Follow DS-B06 and the [Trash view design](../../frontend-design/references/list-and-table.md#trash-views).

- Pass `showTableTools={!isTrashMode}` when the feature uses `ListReportToolbar`.
- Pass supported and permitted cleanup to `ListReportToolbar` through `trashAction`.
- In Trash, omit `columnSettings` from custom toolbars. Use `renderToolbar={() => null}` to suppress the default settings row.
- Use distinct `tableId` values for the active list and Trash. This keeps active-list preferences from hiding Trash row actions.
- Enable multi-select only for supported and permitted bulk Trash actions. Otherwise, omit selection props and selected reports.
- Clear selection when switching views. Include the `trash` filter in the `useTableReportSelection` query.
- Confirm permanent cleanup with `ConfirmDialog`. State whether cleanup includes rows outside the current filter.
- Verify that switching views restores the saved active columns and keeps permitted Trash actions accessible.

## Feature columns — `components/table/columns.tsx`

A function that takes sort state and callbacks, and returns `ColumnDef<ResponseXDTO>[]`
(HRIS code: `src/features/user/components/table/columns.tsx`,
`src/features/activity-log/components/table/columns.tsx`). The example below uses the target
module `master/leave-type`.

```tsx
import type { ColumnDef } from "@tanstack/react-table";
import { SortableHeader } from "@/components/ui/table/sortable";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import type { ResponseLeaveTypeDTO } from "@/lib/contract-types";
import { LEAVE_PAY_LABELS } from "../../leave-type.labels";

interface Props {
    sortBy?: string;
    sortOrder?: "asc" | "desc";
    onSort: (key: string) => void;
    onEdit: (id: number) => void;
    onDelete: (id: number) => void;
}

export const LeaveTypeColumns = ({ sortBy, sortOrder, onSort, onEdit, onDelete }: Props): ColumnDef<ResponseLeaveTypeDTO>[] => [
    {
        id: "name",
        meta: { label: "Nama" },
        header: () => <SortableHeader label="Nama" sortKey="name" activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />,
        cell: ({ row }) => <span className="text-sm font-bold text-foreground">{row.original.name}</span>,
    },
    {
        id: "pay",
        meta: { label: "Status Bayar" },
        header: () => <span className="text-[9px] uppercase">Status Bayar</span>,
        cell: ({ row }) => <span className="text-sm text-foreground">{LEAVE_PAY_LABELS[row.original.pay].label}</span>,
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => <span className="text-[9px] font-black uppercase">Aksi</span>,
        cell: ({ row }) => (
            <Can perm={PERMISSIONS.master.leaveTypeUpdate}>
                <Button variant="outline" size="sm" onClick={() => onEdit(row.original.id)}>Ubah</Button>  {/* DS-W01 */}
            </Can>
        ),
    },
];
```

- Header text: `text-[9px] uppercase`. Main cell: `text-sm font-bold text-foreground`.
  Metadata: `text-[9px] text-muted-foreground`. Numbers: `tabular-nums`, right-aligned (DS-T02).
- Column settings label (FU09, F008): a column whose `header` is a function, or a helper call
  such as `plainHeader("Grup")`, sets `meta.label`. A spread that replaces `header` sets it too:
  `{ ...column, meta: { ...column.meta, label }, header: () => ... }`.
  Use the first line of the header text the table shows, with its dynamic parts (`(3 bln)`).
  Never use a tooltip title or the id:
  `{ id: "remaining_days", meta: { label: "Sisa Cuti" }, header: () => <FormulaHeader title="Sisa Cuti" ... /> }`.
  A string `header` needs no label, except an empty one: `{ id: "actions", meta: { label: "Aksi" }, header: "" }`. A dynamic header uses the same expression: `meta: { label: name }`.
  A leaf text that repeats under several group headers uses `"<group> · <leaf>"`. Build the group
  part from the text the group header shows, never from a nullable field.
  The panel (`column-settings.tsx`) reads `meta.label`, then a string `header`, then `column.id`.
- Sortable columns use `SortableHeader` with a `sortKey` that the shared query schema allows in
  `sortBy`. The TableState hook ignores other keys.
- Row actions sit behind `<Can perm>` (FS01). Delete goes through `ConfirmDialog` (FF08).
- When a list gains a column, add its value to the narrow-screen card view too; test both (L554).
- In the list component, wrap the call in `useMemo` with the sort state and callbacks as
  dependencies, so the `columns` array is stable.

## Labels — `<feature>.labels.ts`

```ts
import type { LeavePayDTO } from "@/lib/contract-types";

export const LEAVE_PAY_LABELS: Record<LeavePayDTO, { label: string; description: string }> = {
    PAID: { label: "Dibayar", description: "Gaji tetap dibayar selama cuti" },
    UNPAID: { label: "Tidak dibayar", description: "Gaji dipotong sesuai hari cuti" },
};
```

A new enum value in the contract fails `typecheck` here (FU07). Select options come from
`Object.entries(LABELS)`.

## List component wiring

The one list example is `frontend-route/templates/list-route.md` → Mode 1 `paged` — list component.
The TableState and Query hooks come from `frontend-api-client` (FD10).

## Row selection and table reports (CSV / print)

Selection for reports is bound to the current filter set, so ids from an old filter never
leak into a report:

```tsx
const reportSelection = useTableReportSelection({ actor: user?.id ?? null, dataset: "employee", query: table.queryParams });

<GenericReportActions
    scope="SELECTED"
    selectedCount={reportSelection.selectedCount}
    isPending={report.isPending}
    onClear={reportSelection.clearSelection}
    onCsv={() => void report.exportCsv(...)}
    onPrint={() => void report.printPdf(...)}
/>
<DataTable enableMultiSelect rowSelection={reportSelection.rowSelection} onRowSelectionChange={reportSelection.onRowSelectionChange} ... />
```

- `useTableReportSelection` (`@/hooks/use-table-report-selection`) resets the selection when
  the fingerprint (`@/lib/table-report-selection`: actor, dataset, query without
  `page` / `take` / `sortBy` / `sortOrder` / `columns`) changes.
- `useActionTableReport` (`@/hooks/use-table-report-actions`) takes a `csv` callback that returns a `Blob`
  and a `report` callback that returns the report data. It guards double clicks with a ref and renders print HTML
  through `@/lib/utils/table-report` → `print-report`. A server function result must be serializable, so a `Blob`
  cannot come from a server function. The ADRs do not decide a BFF path for a CSV download.
  Design a server route for it with `export-csv` before you use the `csv` callback.
- Prefer the API report endpoints: they apply the export permission and the full filter
  set. `exportToCSV` in `export.ts` exports only loaded rows.
- No HRIS screen uses table reports yet. Hook tests: `src/test/hooks/use.table-report-selection.test.tsx`,
  `src/test/hooks/use-table-report-actions.test.tsx`.

## Long comboboxes

A select with many options uses `SelectForm` with `canSearching`, or server search through
`onSearchChange` (the caller filters the options). For more than about 200 loaded options, use
`useVirtualizer` from `@tanstack/react-virtual` inside the `Command` list. Never use a second
virtualization library. A server-searched `SelectFilter` also needs the `serverSearch` prop; without it the picker filters server results by label (L539).

## Checklist

- [ ] `DataTable` from `@/components/ui/table/data`; no raw `<table>` in features (FU01).
- [ ] Paging, sort, and filters from the URL through the TableState hook (FD04, FU06).
- [ ] `getRowId` from the data id; stable `tableId` (FT08).
- [ ] Columns in `components/table/columns.tsx`, memoized in the list component.
- [ ] Row actions behind `<Can>`; delete through `ConfirmDialog` (FS01, FF08).
- [ ] Labels from `<feature>.labels.ts` (FU07).
- [ ] `meta.label` on every column with a renderer `header` (FU09, F008).
- [ ] Check sticky table dividers at fractional display scales after resetting filters and scrolling the table (L127).
- [ ] `TableSkeleton` while loading; an empty message; errors through toasts or `RouteError` (FU04).
- [ ] Mode recorded in `ui.md`; modes 2 and 3 pass `loadMore` (auto-load, in-table "Muat lagi", live count).
- [ ] `ui.md` records the `maxPages` choice, also "none".
