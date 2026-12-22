import type { ReactNode } from "react";
import type { InfiniteData } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { Button } from "@/components/ui/button";
import { DataTable } from "@/components/ui/table/data";
import { ListReportToolbar } from "@/components/ui/table/list-report-toolbar";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";

const noop = () => undefined;

/** The part of an infinite query that the table reads. */
export interface RowFeed<TRow> {
    data: InfiniteData<{ items: TRow[]; total: number }> | undefined;
    isLoading: boolean;
    isError: boolean;
    isFetching: boolean;
    hasNextPage: boolean;
    isFetchingNextPage: boolean;
    fetchNextPage: () => unknown;
    refetch: () => unknown;
}

interface Props<TRow> {
    feed: RowFeed<TRow>;
    columns: ColumnDef<TRow>[];
    /** The object name of messages: "Belum ada <objek>". */
    object: string;
    /** The title of the table toolbar. */
    title: string;
    tableId: string;
    /** A search or a filter is active: an empty result shows "tidak ditemukan" with a reset. */
    filtered: boolean;
    onReset: () => void;
    /** Set only when the actor may create: the empty state then shows "+ Tambah". */
    onCreate?: () => void;
}

/** The data region of a master data list: skeleton, error, empty, and the infinite table (DS-G06, `ui.md` → States). */
export function MasterDataTable<TRow>({ feed, columns, object, title, tableId, filtered, onReset, onCreate }: Props<TRow>): ReactNode {
    const { rows, total } = feedRows(feed.data);

    if (feed.isLoading) return <TableSkeleton />;
    if (feed.isError) return <FeedError message={`${object} gagal dimuat.`} onRetry={() => void feed.refetch()} />;
    if (total === 0) {
        return filtered ? (
            <FeedEmpty
                title={`${object} tidak ditemukan`}
                action={
                    <Button type="button" variant="outline" size="sm" onClick={onReset}>
                        Reset Filter
                    </Button>
                }
            />
        ) : (
            <FeedEmpty
                title={`Belum ada ${object}`}
                action={
                    onCreate && (
                        <Button type="button" variant="outline" size="sm" onClick={onCreate}>
                            + Tambah
                        </Button>
                    )
                }
            />
        );
    }
    return (
        <DataTable
            tableId={tableId}
            columns={columns}
            data={rows}
            page={1}
            pageSize={Math.max(rows.length, 1)}
            total={total}
            onPageChange={noop}
            onPageSizeChange={noop}
            showPagination={false}
            persistState={false}
            loadMore={{
                total,
                hasNextPage: feed.hasNextPage,
                isFetchingNextPage: feed.isFetchingNextPage,
                onLoadMore: () => void feed.fetchNextPage(),
            }}
            renderToolbar={(columnSettings) => (
                <ListReportToolbar
                    entityLabel={object}
                    title={title}
                    total={total}
                    selectedCount={0}
                    columnSettings={columnSettings}
                    isFetching={feed.isFetching}
                    onClearSelection={noop}
                    onRefresh={() => void feed.refetch()}
                />
            )}
        />
    );
}
