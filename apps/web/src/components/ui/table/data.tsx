import { listPageCount } from "@hris/shared/lib/boundary";
import { useEffect, useRef, useState, useMemo } from "react";
import {
    type ColumnDef,
    getCoreRowModel,
    getExpandedRowModel,
    type ExpandedState,
    type OnChangeFn,
    useReactTable,
    type VisibilityState,
    type RowSelectionState,
    type Updater,
    type ColumnOrderState,
} from "@tanstack/react-table";
import { measureElement as measureVirtualRow, useVirtualizer } from "@tanstack/react-virtual";
import { ArrowRightLeft as SwipeIcon } from "lucide-react";

import { Checkbox } from "@/components/ui/checkbox";

import { ColumnSettings } from "./column-settings";
import { DataTableGrid } from "./data-table-grid";
import { normalizePinning, type PinPreference } from "./column-pinning";
import { useColumnPinning, usePinnedColumnLayout } from "./use-column-pinning";
import { DataTablePagination } from "./data-table-pagination";
import { LoadMoreStatus, type LoadMoreState } from "./load-more-status";
import { useLoadMoreSentinel } from "./use-load-more-sentinel";
import { useLocalStorage } from "@/hooks/use-local-storage";

interface DataTableProps<TData, TValue> {
    tableId?: string;
    columns: ColumnDef<TData, TValue>[];
    data: TData[];
    page: number;
    pageSize: number;
    total: number;
    totalCapped?: boolean;
    onPageChange: (page: number) => void;
    onPageSizeChange: (size: number) => void;
    pageLength?: number[];
    state?: {
        columnVisibility?: VisibilityState;
    };
    onColumnVisibilityChange?: OnChangeFn<VisibilityState>;
    enableMultiSelect?: boolean;
    getRowId?: (row: TData, index: number, parent?: unknown) => string;
    rowSelection?: RowSelectionState;
    onRowSelectionChange?: (updater: Updater<RowSelectionState>) => void;
    sorting?: { id: string; desc: boolean } | null;
    onSortingChange?: (id: string, desc: boolean) => void;
    columnOrder?: ColumnOrderState;
    onColumnOrderChange?: (order: ColumnOrderState) => void;
    /** Actual rendered column order after visibility, reordering and pinning. */
    onVisibleColumnIdsChange?: (ids: string[]) => void;
    /** Render the table toolbar with its existing column settings control. */
    renderToolbar?: (columnSettings: React.ReactNode) => React.ReactNode;
    enableReorder?: boolean;
    persistState?: boolean;
    /** Pins of a browser without saved pins, and of "Reset ke Default". Pass a module constant. */
    defaultPinning?: PinPreference;
    selectedCount?: number;
    renderSelectedActions?: (selectedRows: TData[]) => React.ReactNode;
    /** When provided, table enables row expansion. Function returns React node to render
     *  beneath the row when expanded. Backward-compatible: omitting keeps default behavior. */
    renderSubComponent?: (row: TData) => React.ReactNode;
    showFooter?: boolean;
    showPagination?: boolean;
    stickyFirstColumn?: boolean;
    /** Render only the rows inside the scroll viewport (default on). Ignored with `renderSubComponent`. */
    virtualize?: boolean;
    /** Collapse the minimum scroll viewport height for compact tables. */
    fitContent?: boolean;
    /**
     * Infinite list: renders the counter, the busy text and a fallback button as the last row inside
     * the scroll container, and loads the next page when that row nears the view. Pair with `showPagination={false}`.
     */
    loadMore?: LoadMoreState;
}

/** Row height estimate until the first row is measured; then that height estimates unseen rows. */
const VIRTUAL_ROW_ESTIMATE = 41;
/** Matches the scroll container's 600px upper bound so the first render already shows a window of rows. */
const VIRTUAL_INITIAL_RECT = { width: 0, height: 600 };

const isColumnOrderState = (value: unknown): value is ColumnOrderState =>
    Array.isArray(value) && value.every((columnId) => typeof columnId === "string");

const isVisibilityState = (value: unknown): value is VisibilityState =>
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    Object.values(value).every((isVisible) => typeof isVisible === "boolean");

/** Keep 'select' pinned to the front of any column order. */
const withSelectFirst = (order: ColumnOrderState): ColumnOrderState =>
    order.includes("select") ? ["select", ...order.filter((id) => id !== "select")] : order;

/** Remounts per tableId so each table starts from its own saved preferences. */
export function DataTable<TData, TValue>(props: DataTableProps<TData, TValue>) {
    return <DataTableView key={props.tableId} {...props} />;
}

function DataTableView<TData, TValue>({
    tableId,
    columns: userColumns,
    data,
    page,
    pageSize,
    total,
    totalCapped,
    onPageChange,
    onPageSizeChange,
    state: externalState,
    onColumnVisibilityChange: externalOnColumnVisibilityChange,
    pageLength,
    enableMultiSelect = false,
    getRowId,
    rowSelection: controlledRowSelection,
    onRowSelectionChange,
    sorting,
    onSortingChange,
    renderToolbar,
    enableReorder = true,
    persistState = true,
    defaultPinning,
    renderSelectedActions,
    selectedCount,
    renderSubComponent,
    onVisibleColumnIdsChange,
    showFooter = false,
    showPagination = true,
    stickyFirstColumn = false,
    virtualize = true,
    fitContent = false,
    loadMore,
}: DataTableProps<TData, TValue>) {
    const { pinning, isReady: pinningReady, setPinning, reset: resetPinning } = useColumnPinning(tableId, persistState, defaultPinning);
    const containerRef = useRef<HTMLDivElement>(null);
    const sentinelRef = useRef<HTMLDivElement>(null);
    const [isOverflowing, setIsOverflowing] = useState(false);
    const [internalRowSelection, setInternalRowSelection] = useState<RowSelectionState>({});
    const [expanded, setExpanded] = useState<ExpandedState>({});

    const fallbackId = useRef(Math.random().toString(36).substring(7)).current;

    // Persistence
    const [persistedVisibility, setPersistedVisibility] = persistState
        ? useLocalStorage<VisibilityState>(
              tableId ? `${tableId}-visibility` : `unpersisted-vis-${fallbackId}`,
              externalState?.columnVisibility || {},
              isVisibilityState,
          )
        : [{} as VisibilityState, () => {}];
    const [localOrder, setLocalOrder] = useState<ColumnOrderState>([]);
    // The saved order may hold ids of columns not rendered yet (data-driven columns);
    // `columnOrder` is its projection onto the current columns.
    const [savedOrder, setSavedOrder] = persistState
        ? useLocalStorage<ColumnOrderState>(
              tableId ? `${tableId}-order` : `unpersisted-ord-${fallbackId}`,
              [],
              isColumnOrderState,
          )
        : [localOrder, setLocalOrder];

    const [columnVisibility, setColumnVisibility] = useState<VisibilityState>(persistedVisibility);
    const [columnOrder, setColumnOrder] = useState<ColumnOrderState>(() => withSelectFirst(enableReorder ? savedOrder : []));

    // Sync with persistence ONLY if fully controlled by parent
    useEffect(() => {
        if (externalState?.columnVisibility !== undefined && externalOnColumnVisibilityChange) {
            setColumnVisibility(externalState.columnVisibility);
        }
    }, [externalState?.columnVisibility, externalOnColumnVisibilityChange]);

    useEffect(() => {
        if (tableId) {
            setPersistedVisibility(columnVisibility);
        }
    }, [columnVisibility, tableId]);

    const totalPages = listPageCount(total, pageSize);

    const rowSelection =
        controlledRowSelection !== undefined ? controlledRowSelection : internalRowSelection;
    const effectiveSelectedCount = selectedCount ?? Object.values(rowSelection).filter((selected) => selected === true).length;
    const setRowSelection = onRowSelectionChange ?? setInternalRowSelection;

    const columns = useMemo(() => {
        let baseColumns = [...userColumns];

        // If multi-select is disabled, ensure no 'select' column exists
        if (!enableMultiSelect) {
            return baseColumns.filter((col) => col.id !== "select");
        }

        // Prevent duplicate 'select' column if it already exists in userColumns
        const hasSelectColumn = baseColumns.some((col) => col.id === "select");
        if (hasSelectColumn) return baseColumns;

        const selectColumn: ColumnDef<TData, unknown> = {
            id: "select",
            header: ({ table }) => (
                <Checkbox
                    checked={
                        table.getIsAllPageRowsSelected()
                            ? true
                            : table.getIsSomePageRowsSelected()
                              ? "indeterminate"
                              : false
                    }
                    onCheckedChange={(value) => table.toggleAllPageRowsSelected(!!value)}
                    aria-label="Select all"
                    className="translate-y-[2px]"
                />
            ),
            cell: ({ row }) => (
                <Checkbox
                    checked={row.getIsSelected()}
                    onCheckedChange={(value) => row.toggleSelected(!!value)}
                    aria-label="Select row"
                    className="translate-y-[2px]"
                />
            ),
            enableSorting: false,
            enableHiding: false,
        };

        return [selectColumn, ...baseColumns];
    }, [userColumns, enableMultiSelect]);

    // User reorder: saved ids of columns not rendered right now stay in the saved order.
    const updateColumnOrder = (updater: Updater<ColumnOrderState>) => {
        const next = withSelectFirst(typeof updater === "function" ? updater(columnOrder) : updater);
        setColumnOrder(next);
        if (enableReorder) setSavedOrder([...next, ...savedOrder.filter((id) => !next.includes(id))]);
    };

    const table = useReactTable({
        data,
        columns,
        manualPagination: true,
        manualSorting: true,
        pageCount: totalPages,
        state: {
            pagination: { pageIndex: page - 1, pageSize },
            columnVisibility,
            columnOrder,
            columnPinning: pinning,
            rowSelection,
            sorting: sorting ? [{ id: sorting.id, desc: sorting.desc }] : [],
            ...(renderSubComponent && { expanded }),
        },
        ...(renderSubComponent && {
            onExpandedChange: setExpanded,
            getRowCanExpand: () => true,
            getExpandedRowModel: getExpandedRowModel(),
        }),
        onColumnPinningChange: setPinning,
        enableRowSelection: enableMultiSelect,
        onRowSelectionChange: setRowSelection,
        onSortingChange: (updater) => {
            const next =
                typeof updater === "function"
                    ? updater(sorting ? [{ id: sorting.id, desc: sorting.desc }] : [])
                    : updater;
            if (next.length > 0) {
                onSortingChange?.(next[0].id, next[0].desc);
            } else {
                // If sorting cleared
                onSortingChange?.("", false);
            }
        },
        onColumnVisibilityChange: (updater) => {
            const next = typeof updater === "function" ? updater(columnVisibility) : updater;
            setColumnVisibility(next);
            externalOnColumnVisibilityChange?.(updater);
        },
        onColumnOrderChange: updateColumnOrder,
        getRowId,
        onPaginationChange: (updater) => {
            const next =
                typeof updater === "function" ? updater(table.getState().pagination) : updater;
            if (next.pageIndex !== page - 1) onPageChange(next.pageIndex + 1);
            if (next.pageSize !== pageSize) onPageSizeChange(next.pageSize);
        },
        getCoreRowModel: getCoreRowModel(),
    });

    const normalizedPinning = normalizePinning(pinning, table.getAllLeafColumns().map((column) => column.id), enableMultiSelect);
    table.setOptions((options) => ({ ...options, state: { ...options.state, columnPinning: normalizedPinning } }));
    const pinSignature = JSON.stringify(normalizedPinning);
    // Persist the normalized pins, keeping saved pins of columns not rendered yet.
    useEffect(() => {
        if (!pinningReady) return;
        const leafIds = new Set(table.getAllLeafColumns().map((column) => column.id));
        setPinning((saved) => ({
            left: [...normalizedPinning.left, ...(saved.left ?? []).filter((id) => !leafIds.has(id))],
            right: [...normalizedPinning.right, ...(saved.right ?? []).filter((id) => !leafIds.has(id))],
        }));
    }, [pinSignature, setPinning, pinningReady]);
    const rows = table.getRowModel().rows;
    const measuredRowHeight = useRef<number | undefined>(undefined);
    const rowVirtualizer = useVirtualizer({
        count: virtualize && !renderSubComponent ? rows.length : 0,
        getScrollElement: () => containerRef.current,
        estimateSize: () => measuredRowHeight.current ?? VIRTUAL_ROW_ESTIMATE,
        measureElement: (element, entry, instance) => {
            const height = measureVirtualRow(element, entry, instance);
            if (height > 0) measuredRowHeight.current ??= height;
            return height;
        },
        initialRect: VIRTUAL_INITIAL_RECT,
        overscan: 10,
    });
    const virtualItems = rowVirtualizer.getVirtualItems();
    // A container without measured height (e.g. hidden) yields no items: render every row instead.
    const isVirtual = virtualItems.length > 0;
    const virtualRows = isVirtual ? {
        items: virtualItems,
        paddingTop: virtualItems[0]?.start ?? 0,
        paddingBottom: rowVirtualizer.getTotalSize() - (virtualItems.at(-1)?.end ?? 0),
        measureElement: rowVirtualizer.measureElement,
    } : undefined;
    // Pin offsets are written per cell, so newly rendered virtual rows need a re-measure.
    const virtualRange = isVirtual ? `${virtualItems[0]?.index ?? 0}-${virtualItems.at(-1)?.index ?? 0}` : "";
    const layoutRevision = JSON.stringify([columnOrder, columnVisibility, page, virtualRange]);
    const visibleColumnIds = table.getHeaderGroups().at(-1)?.headers.map((header) => header.column.id) ?? [];
    const visibleColumnSignature = visibleColumnIds.join("|");
    useEffect(() => {
        onVisibleColumnIdsChange?.(visibleColumnIds);
    }, [visibleColumnSignature, onVisibleColumnIdsChange]);
    usePinnedColumnLayout(containerRef, normalizedPinning, layoutRevision, data);
    useLoadMoreSentinel({
        sentinelRef,
        rootRef: containerRef,
        enabled: Boolean(loadMore?.hasNextPage) && !loadMore?.isFetchingNextPage,
        loadedCount: data.length,
        onLoadMore: loadMore?.onLoadMore ?? (() => {}),
    });

    useEffect(() => {
        if (!containerRef.current) return;
        const { scrollWidth, clientWidth } = containerRef.current;
        setIsOverflowing(scrollWidth > clientWidth);
    }, [data, columns, columnVisibility]);

    // Project the saved order onto the actual columns (handling added/removed columns like 'select');
    // columns without a saved position are appended. Never writes back, so late columns keep their place.
    useEffect(() => {
        const allColumnIds = table.getAllLeafColumns().map((c) => c.id);
        const base = enableReorder ? savedOrder.filter((id) => allColumnIds.includes(id)) : [];
        const next = withSelectFirst([...base, ...allColumnIds.filter((id) => !base.includes(id))]);
        setColumnOrder((prevOrder) => (prevOrder.join("\u0000") === next.join("\u0000") ? prevOrder : next));
    }, [columns, enableMultiSelect, enableReorder, savedOrder]);

    const columnSettings = (
        <ColumnSettings table={table} columnOrder={columnOrder} enableReorder={enableReorder}
            compactTrigger={Boolean(renderToolbar)}
            onOrderChange={updateColumnOrder} onResetPinning={resetPinning} />
    );
    const scrollHint = isOverflowing && (
        <div className="flex items-center gap-2 lg:hidden">
            <div className="flex items-center justify-center bg-primary/10 text-primary rounded p-1 animate-pulse">
                <SwipeIcon size={12} />
            </div>
            <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
                Geser horizontal
            </span>
        </div>
    );

    return (
        <div className="flex flex-col gap-3 w-full">
            {renderToolbar ? (
                <>
                    {renderToolbar(columnSettings)}
                    {scrollHint}
                </>
            ) : (
                <div className="flex items-center justify-between px-1">
                    <div className="flex items-center gap-2">{scrollHint}</div>
                    {columnSettings}
                </div>
            )}

            {/* MAIN TABLE CONTAINER */}
            <div className="relative isolate overflow-hidden rounded border border-border bg-card shadow-sm">
                {/* Floating Selection toolbar */}
                {renderSelectedActions && effectiveSelectedCount > 0 && (
                    <div className="absolute left-14 top-16 z-50 animate-in fade-in slide-in-from-left-4 duration-300 pointer-events-none">
                        <div className="flex items-center gap-2 bg-card/95 backdrop-blur-sm border shadow-2xl rounded-2xl p-2 px-4 pointer-events-auto ring-1 ring-foreground/5">
                            <div className="flex items-center gap-3 pr-3 border-r">
                                <div className="size-6 bg-primary/10 text-primary rounded-lg flex items-center justify-center font-black text-[10px]">
                                    {effectiveSelectedCount}
                                </div>
                                <span className="text-[10px] font-bold text-muted-foreground uppercase tracking-widest whitespace-nowrap">
                                    Terpilih
                                </span>
                            </div>
                            <div className="flex items-center gap-1">
                                {renderSelectedActions(
                                    table.getSelectedRowModel().rows.map((r) => r.original)
                                )}
                            </div>
                        </div>
                    </div>
                )}

                <div
                    ref={containerRef}
                    // Short or landscape viewports: cap the box below the visible height so the footer and pagination stay reachable.
                    className={`overflow-auto max-h-[min(600px,calc(100dvh-14rem))] ${fitContent ? "" : "min-h-56"} scrollbar-thin scrollbar-thumb-border`}
                >
                    <DataTableGrid table={table} columnOrder={columnOrder} enableReorder={enableReorder}
                        setColumnOrder={updateColumnOrder} renderSubComponent={renderSubComponent}
                        showFooter={showFooter} stickyFirstColumn={stickyFirstColumn} virtualRows={virtualRows} />
                    {loadMore && (
                        <LoadMoreStatus {...loadMore} loaded={data.length} sentinelRef={sentinelRef}
                            className="sticky left-0 w-full border-t border-border bg-card" />
                    )}
                </div>
            </div>

            {showPagination && (
                <DataTablePagination
                    page={page}
                    take={pageSize}
                    total={total}
                    totalCapped={totalCapped}
                    pageLength={pageLength}
                    onPageChange={onPageChange}
                    onPageSizeChange={onPageSizeChange}
                />
            )}
        </div>
    );
}
