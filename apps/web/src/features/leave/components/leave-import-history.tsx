import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Upload } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { LeaveAdjustmentRunRowDTO } from "@/lib/contract-types";
import { useReturnToLastPage } from "@/lib/list-page";
import { cn, formatNumber, formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_ADMIN_TAKE, toRunListQuery, type PagedSearch } from "../leave-list.search";
import { RUN_STATE_LABELS, RUN_STATE_STYLES } from "../leave.labels";
import { useLeaveImportList } from "../use.leave";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;

const columns: ColumnDef<LeaveAdjustmentRunRowDTO>[] = [
    {
        id: "created_at",
        meta: { label: "Waktu" },
        header: () => plainHeader("Waktu"),
        cell: ({ row }) => {
            const label = formatWib(row.original.created_at);
            // A run in progress links to its status page. A finished run has no page: its record is removed after 7 days.
            return row.original.state === "QUEUED" || row.original.state === "ACTIVE" ? (
                <Link to="/cuti/penyesuaian/$importId" params={{ importId: row.original.import_id }} className="text-sm font-bold text-foreground hover:underline">
                    {label}
                </Link>
            ) : (
                <span className="text-sm font-bold tabular-nums text-foreground">{label}</span>
            );
        },
    },
    { id: "actor_name", meta: { label: "Diunggah Oleh" }, header: () => plainHeader("Diunggah Oleh"), cell: ({ row }) => <span className="text-sm">{row.original.actor_name}</span> },
    {
        id: "reason",
        meta: { label: "Alasan" },
        header: () => plainHeader("Alasan"),
        cell: ({ row }) => <span className="block min-w-48 max-w-80 whitespace-normal text-sm">{row.original.reason}</span>,
    },
    {
        id: "applied_rows",
        meta: { label: "Baris Berhasil" },
        header: () => plainHeader("Baris Berhasil"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatNumber(row.original.applied_rows)}</span>,
    },
    {
        id: "skipped_rows",
        meta: { label: "Baris Dilewati" },
        header: () => plainHeader("Baris Dilewati"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatNumber(row.original.skipped_rows)}</span>,
    },
    {
        id: "state",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={cn(RUN_STATE_STYLES[row.original.state])}>{RUN_STATE_LABELS[row.original.state]}</StatusPill>,
    },
];

interface Props {
    search: PagedSearch;
    onSearch: (next: PagedSearch) => void;
}

/**
 * `/cuti/penyesuaian`: list report of the own uploads (leave ui.md → Upload history; DS-F02). A run shows only to the account
 * that made it, for every role (BR18). Paged with take 25.
 */
export function LeaveImportHistory({ search, onSearch }: Props) {
    usePageTitle("Riwayat Unggah");
    const runs = useLeaveImportList(toRunListQuery(search));
    const items = runs.data?.items ?? [];
    // A page behind the last page keeps its pager and moves to the last page (DS-F02).
    useReturnToLastPage({
        page: search.page,
        total: runs.data?.total,
        take: LEAVE_ADMIN_TAKE,
        settled: !runs.isFetching,
        onPage: (page) => onSearch({ ...search, page }),
    });

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Riwayat Unggah</h1>
                <Can perm={PERMISSIONS.leave.balanceAdjust}>
                    <Button asChild>
                        <Link to="/cuti/penyesuaian/unggah">
                            <Upload aria-hidden className="size-4" /> Unggah Penyesuaian
                        </Link>
                    </Button>
                </Can>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="p-4 md:p-6">
                    {runs.isError ? (
                        <TableLoadError object="riwayat unggah" onRetry={() => void runs.refetch()} />
                    ) : runs.isLoading ? (
                        <TableSkeleton />
                    ) : !runs.isFetching && runs.data?.total === 0 ? (
                        <p className="py-10 text-center text-sm text-muted-foreground">Belum ada unggahan</p>
                    ) : (
                        <DataTable
                            tableId="leave-import-history"
                            columns={columns}
                            data={items}
                            getRowId={(row) => row.import_id}
                            page={search.page}
                            pageSize={LEAVE_ADMIN_TAKE}
                            total={runs.data?.total ?? 0}
                            pageLength={[LEAVE_ADMIN_TAKE]}
                            onPageChange={(page) => onSearch({ ...search, page })}
                            onPageSizeChange={() => undefined}
                        />
                    )}
                </CardContent>
            </Card>
        </div>
    );
}
