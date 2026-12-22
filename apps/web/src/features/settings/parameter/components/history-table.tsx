import { useMemo } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseSettingsHistoryDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { formatParameterValue } from "../parameter-value";
import { CHANGE_ACTION_LABELS, formatScope } from "../parameter.labels";
import { useParameterHistory } from "../use.parameter";

const noop = () => undefined;

function historyColumns(unit: string | null): ColumnDef<ResponseSettingsHistoryDTO>[] {
    return [
        { id: "created_at", header: "Waktu", cell: ({ row }) => <span className="tabular-nums">{formatWib(row.original.created_at)}</span> },
        { id: "action", header: "Aksi", cell: ({ row }) => <span>{CHANGE_ACTION_LABELS[row.original.action]}</span> },
        {
            id: "scope",
            header: "Cakupan",
            cell: ({ row }) => <span>{formatScope(row.original.scope)}</span>,
        },
        { id: "old_value", header: "Nilai Lama", cell: ({ row }) => <span className="tabular-nums">{formatParameterValue(row.original.old_value, unit)}</span> },
        { id: "new_value", header: "Nilai Baru", cell: ({ row }) => <span className="tabular-nums">{formatParameterValue(row.original.new_value, unit)}</span> },
        {
            id: "effective_from",
            header: "Berlaku Mulai",
            cell: ({ row }) => <span className="tabular-nums">{row.original.effective_from ? formatCalendarDate(new Date(row.original.effective_from)) : "—"}</span>,
        },
        {
            id: "effective_to",
            header: "Berlaku Sampai",
            cell: ({ row }) => <span className="tabular-nums">{row.original.effective_to ? formatCalendarDate(new Date(row.original.effective_to)) : "Tanpa batas"}</span>,
        },
        { id: "reason", header: "Alasan", cell: ({ row }) => <span className="whitespace-normal">{row.original.reason}</span> },
        { id: "maker", header: "Pengaju", cell: ({ row }) => <span>{row.original.maker.name}</span> },
        { id: "checker", header: "Penyetuju", cell: ({ row }) => <span>{row.original.checker?.name ?? "—"}</span> },
        {
            id: "decided_at",
            header: "Diputuskan",
            cell: ({ row }) => <span className="tabular-nums">{row.original.decided_at ? formatWib(row.original.decided_at) : "—"}</span>,
        },
    ];
}

/** Tab "Riwayat Perubahan": the append-only history of one parameter (BR19). */
export function HistoryTable({ paramKey, unit }: { paramKey: string; unit: string | null }) {
    const history = useParameterHistory({ target_type: "parameter", target_key: paramKey });
    const columns = useMemo(() => historyColumns(unit), [unit]);
    const { rows, total } = feedRows(history.data);

    if (history.isLoading) return <TableSkeleton />;
    if (history.isError) return <FeedError message="Riwayat gagal dimuat." onRetry={() => void history.refetch()} />;
    if (total === 0) return <FeedEmpty title="Belum ada riwayat perubahan" />;
    return (
        <DataTable
            tableId="settings-parameter-history"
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
                hasNextPage: history.hasNextPage,
                isFetchingNextPage: history.isFetchingNextPage,
                onLoadMore: () => void history.fetchNextPage(),
            }}
        />
    );
}
