import { Fragment, memo, useId, type ReactNode } from "react";
import { flexRender, type Cell, type ColumnDef, type ColumnOrderState, type Header, type Row, type RowData, type Table, type Updater } from "@tanstack/react-table";
import type { VirtualItem } from "@tanstack/react-virtual";
import { ArrowUp, ArrowDown, Inbox } from "lucide-react";
import { Reorder } from "framer-motion";
import { ColumnPinControl } from "./column-pin-control";
import { cn } from "@/lib/utils";
import { reorderByHeaderRow, type HeaderRowItem } from "./column-order";

declare module "@tanstack/react-table" {
    interface ColumnMeta<TData extends RowData, TValue> {
        getCellClassName?: (row: TData, cell: Cell<TData, TValue>) => string;
        /** Optional static class applied to this column's header cell, e.g. table-scoped vertical padding. */
        headerClassName?: string;
        /** Header text for the column settings panel. Required when `header` is a renderer (FU09). */
        label?: string;
    }
}

/**
 * Pin side of one header cell, from the leaves of its own segment. A group column's `getIsPinned()`
 * reports the pin of any leaf, so a center segment of a split group would turn sticky without this.
 * `anchor` is the leaf whose measured offset the cell uses: the first leaf on the left, the last on the right.
 */
function headerPin<TData>(header: Header<TData, unknown>): { side: false | "left" | "right"; anchor?: string } {
    if (header.subHeaders.length === 0) return { side: header.column.getIsPinned() };
    const leaves = header.getLeafHeaders().filter((leaf) => leaf.subHeaders.length === 0);
    const side = leaves[0]?.column.getIsPinned() ?? false;
    if (!side || leaves.some((leaf) => leaf.column.getIsPinned() !== side)) return { side: false };
    return { side, anchor: (side === "left" ? leaves[0] : leaves.at(-1))?.column.id };
}

function pinClass(side: false | "left" | "right", header: boolean): string {
    return cn(side && "sticky", side === "left" && "left-[var(--column-pin-offset,0px)]", side === "right" && "right-[var(--column-pin-offset,0px)]",
        side && (header ? "z-20" : "z-10 bg-[linear-gradient(var(--column-pin-tint,transparent),var(--column-pin-tint,transparent)),linear-gradient(var(--card),var(--card))]"));
}

export interface VirtualRows {
    items: VirtualItem[];
    paddingTop: number;
    paddingBottom: number;
    measureElement: (element: HTMLTableRowElement | null) => void;
}

function SpacerRow({ height, colSpan }: { height: number; colSpan: number }) {
    if (height <= 0) return null;
    return <tr aria-hidden="true"><td colSpan={colSpan} className="p-0" style={{ height }} /></tr>;
}

interface BodyRowProps<TData> {
    row: Row<TData>;
    measureElement?: (element: HTMLTableRowElement | null) => void;
    renderSubComponent?: (row: TData) => ReactNode;
    stickyFirstColumn: boolean;
    /** Row-level table state read by cells; with `columns` and `layoutKey` they decide when the row re-renders. */
    selected: boolean;
    expanded: boolean;
    columns: ColumnDef<TData, unknown>[];
    /** Visible column ids and pin sides. */
    layoutKey: string;
}

/** Memoized so scrolling a virtualized table renders only the rows entering the viewport. */
const BodyRow = memo(function BodyRow<TData>({ row, measureElement, renderSubComponent, stickyFirstColumn }: BodyRowProps<TData>) {
    return (
        <Fragment>
            <tr
                ref={measureElement}
                data-index={measureElement ? row.index : undefined}
                className="group transition-colors hover:bg-muted/50"
            >
                {row.getVisibleCells().map((cell, index) => (
                    <td
                        key={cell.id}
                        data-column-id={cell.column.id}
                        data-pin-side={cell.column.getIsPinned() || undefined}
                        className={cn(
                            "border-b border-r border-border px-4 py-3 text-[11px] whitespace-nowrap text-foreground/80",
                            cell.column.id === "select" ?
                                "w-10 px-2 text-center bg-card group-hover:bg-muted transition-colors shadow-card" :
                                "",
                            cell.column.columnDef.meta?.getCellClassName?.(row.original, cell),
                            pinClass(cell.column.getIsPinned(), false),
                            stickyFirstColumn && index === 0 && "sticky left-0 z-10 bg-card",
                        )}
                    >
                        {flexRender(
                            cell.column.columnDef.cell,
                            cell.getContext(),
                        )}
                    </td>
                ))}
            </tr>
            {renderSubComponent && row.getIsExpanded() && (
                <tr>
                    <td
                        colSpan={row.getVisibleCells().length}
                        className="border-b border-r border-border bg-muted/50 p-0"
                    >
                        {renderSubComponent(row.original)}
                    </td>
                </tr>
            )}
        </Fragment>
    );
}) as <TData>(props: BodyRowProps<TData>) => ReactNode;

function ColumnHeader({ pinned, value, drag, children, ...props }: {
    pinned: boolean;
    value: string;
    drag: false | "x";
    className: string;
    "aria-labelledby"?: string;
    "data-column-id": string;
    "data-pin-side"?: string;
    "data-pin-anchor"?: string;
    colSpan?: number;
    rowSpan?: number;
    children: ReactNode;
}) {
    return pinned ? <th {...props}>{children}</th> : <Reorder.Item as="th" value={value} drag={drag} {...props}>{children}</Reorder.Item>;
}

export function DataTableGrid<TData>({ table, columnOrder, enableReorder, setColumnOrder, renderSubComponent, showFooter = false, stickyFirstColumn = false, virtualRows }: {
    table: Table<TData>;
    columnOrder: ColumnOrderState;
    enableReorder: boolean;
    setColumnOrder: (updater: Updater<ColumnOrderState>) => void;
    renderSubComponent?: (row: TData) => ReactNode;
    showFooter?: boolean;
    stickyFirstColumn?: boolean;
    virtualRows?: VirtualRows;
}) {
    const headerId = useId();
    const rows = table.getRowModel().rows;
    const renderedRows = virtualRows ? virtualRows.items.map((item) => rows[item.index]) : rows;
    const colSpan = table.getVisibleLeafColumns().length;
    const layoutKey = table.getVisibleLeafColumns().map((column) => `${column.id}:${column.getIsPinned() || ""}`).join("|");
    // Grouped headers: an ungrouped leaf column spans every header row (rowSpan), so only the group
    // label sits above its leaf columns. Drag reorder works only on a single header row.
    // Build each header row from the left, center, and right header groups, so one group cell never
    // spans leaves of two pin sides. `getHeaderGroups()` merges adjacent siblings across sides.
    const leftGroups = table.getLeftHeaderGroups();
    const rightGroups = table.getRightHeaderGroups();
    const headerGroups = table.getCenterHeaderGroups().map((group, depth) => ({
        id: group.id,
        headers: [...(leftGroups[depth]?.headers ?? []), ...group.headers, ...(rightGroups[depth]?.headers ?? [])],
    }));
    const headerDepth = headerGroups.length;
    // Resolve each header row first: a placeholder over an ungrouped leaf becomes that leaf with a
    // rowSpan, and the leaf is skipped in the rows below it.
    const spanned = new Set<string>();
    const headerRows = headerGroups.map((headerGroup, groupIndex) => ({
        id: headerGroup.id,
        cells: headerGroup.headers.flatMap((placed) => {
            if (placed.isPlaceholder) {
                let leaf = placed;
                while (leaf.isPlaceholder && leaf.subHeaders.length === 1) leaf = leaf.subHeaders[0]!;
                if (!leaf.isPlaceholder && leaf.subHeaders.length === 0) {
                    spanned.add(leaf.column.id);
                    return [{ header: leaf, rowSpan: headerDepth - groupIndex }];
                }
                return [{ header: placed, rowSpan: 1 }];
            }
            return spanned.has(placed.column.id) ? [] : [{ header: placed, rowSpan: 1 }];
        }),
    }));
    // Drag reorder works on every header row, grouped headers included: a group header moves its
    // leaves together, and a leaf moves only inside its group segment. Pinned headers and `select`
    // stay put. The drag identity is the header id: one group column can render as several segments.
    const parentSegment = new Map<string, string>();
    for (const group of headerGroups) {
        for (const parent of group.headers) {
            if (parent.isPlaceholder) continue;
            for (const child of parent.subHeaders) parentSegment.set(child.id, parent.id);
        }
    }
    const dragItems = (cells: typeof headerRows[number]["cells"]): HeaderRowItem[] => cells.flatMap(({ header }) =>
        enableReorder && !header.isPlaceholder && header.column.id !== "select" && !headerPin(header).side
            ? [{ value: header.id, leafIds: header.getLeafHeaders().filter((leaf) => leaf.subHeaders.length === 0).map((leaf) => leaf.column.id), parentId: parentSegment.get(header.id) }]
            : []);
    const firstLeafId = table.getVisibleLeafColumns()[0]?.id;
    return (
        <table className="w-full border-collapse border border-border">
            <thead className="sticky top-0 z-30 bg-card border-b shadow-sm">
                {headerRows.map((headerRow, groupIndex) => {
                    const items = dragItems(headerRow.cells);
                    const draggable = new Set(items.map((item) => item.value));
                    return (
                    <Reorder.Group
                        key={headerRow.id}
                        axis="x"
                        values={items.map((item) => item.value)}
                        onReorder={(sequence) => {
                            if (!enableReorder) return;
                            const next = reorderByHeaderRow(columnOrder, items, sequence);
                            if (next !== columnOrder) setColumnOrder(next);
                        }}
                        as="tr"
                    >
                        {headerRow.cells.map(({ header, rowSpan }, index) => {
                            const pin = headerPin(header);
                            const canDrag = draggable.has(header.id);
                            return (
                            <ColumnHeader
                                key={header.id}
                                value={header.id}
                                pinned={!canDrag}
                                drag={canDrag ? "x" : false}
                                aria-labelledby={header.isPlaceholder ? undefined : `${headerId}-${groupIndex}-${index}`}
                                data-column-id={header.column.id}
                                data-pin-side={pin.side || undefined}
                                data-pin-anchor={pin.anchor}
                                colSpan={header.colSpan}
                                rowSpan={rowSpan}
                                className={cn(
                                    "whitespace-nowrap px-4 py-3 text-left text-[10px] font-black uppercase tracking-wider",
                                    headerDepth === 1 && "sticky top-0",
                                    "border-b border-r border-border bg-muted text-muted-foreground",
                                    "transition-colors duration-200",
                                    canDrag && "cursor-grab active:cursor-grabbing",
                                    header.column.id === "select" ?
                                        "w-10 px-2 text-center bg-muted" :
                                        "z-1",
                                    index === 0 && "rounded-tl",
                                    index === headerRow.cells.length - 1 &&
                                        "rounded-tr",
                                    header.colSpan > 1 && "py-1.5 text-center",
                                    header.column.columnDef.meta?.headerClassName,
                                    pinClass(pin.side, true),
                                    stickyFirstColumn && ((index === 0 && groupIndex === 0) || header.column.id === firstLeafId) && "sticky left-0 z-20 bg-muted",
                                )}
                            >
                                {header.isPlaceholder ? null : (
                                    <div className="flex items-center gap-1.5">
                                        <div
                                            id={`${headerId}-${groupIndex}-${index}`}
                                            className={cn(
                                                "flex flex-1 items-center gap-1",
                                                header.colSpan > 1 && "justify-center",
                                                header.column.getCanSort() &&
                                                    "cursor-pointer select-none",
                                            )}
                                            onClick={header.column.getToggleSortingHandler()}
                                        >
                                            {flexRender(
                                                header.column.columnDef.header,
                                                header.getContext(),
                                            )}
                                            {{
                                                asc: <ArrowUp className="size-3" />,
                                                desc: <ArrowDown className="size-3" />,
                                            }[header.column.getIsSorted() as string] ??
                                                null}
                                        </div>
                                        {header.column.id !== "select" && header.column.columns.length === 0 && header.column.getCanPin() && <ColumnPinControl column={header.column} />}
                                    </div>
                                )}
                            </ColumnHeader>
                            );
                        })}
                    </Reorder.Group>
                    );
                })}
            </thead>
            <tbody className="bg-background">
                {rows.length ? (
                    <>
                    {virtualRows && <SpacerRow height={virtualRows.paddingTop} colSpan={colSpan} />}
                    {renderedRows.map((row) => (
                        <BodyRow key={row.id} row={row} measureElement={virtualRows?.measureElement}
                            renderSubComponent={renderSubComponent} stickyFirstColumn={stickyFirstColumn}
                            selected={row.getIsSelected()} expanded={row.getIsExpanded()}
                            columns={table.options.columns} layoutKey={layoutKey} />
                    ))}
                    {virtualRows && <SpacerRow height={virtualRows.paddingBottom} colSpan={colSpan} />}
                    </>
                ) : (
                    <tr>
                        <td
                            colSpan={table.getAllLeafColumns().length}
                            className="h-40 border-b border-r border-border text-center"
                        >
                            <div className="flex flex-col items-center justify-center gap-2 text-muted-foreground">
                                <Inbox className="h-8 w-8 opacity-30" />
                                <p className="text-sm font-medium">
                                    Tidak ada data ditemukan.
                                </p>
                            </div>
                        </td>
                    </tr>
                )}
            </tbody>
            {showFooter && <tfoot className="sticky bottom-0 z-20 bg-muted font-bold">
                {table.getFooterGroups().map((group) => <tr key={group.id}>
                    {group.headers.map((header, index) => <td key={header.id} colSpan={header.colSpan} className={cn("border border-border px-4 py-3 text-sm text-foreground", stickyFirstColumn && index === 0 && "sticky left-0 z-10 bg-muted")}>
                        {header.isPlaceholder ? null : flexRender(header.column.columnDef.footer, header.getContext())}
                    </td>)}
                </tr>)}
            </tfoot>}
        </table>
    );
}
