import type { ColumnDef } from "@tanstack/react-table";
import { TableLoadError } from "@/components/table-load-error";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { ParseDate } from "@/lib/utils";
import type { ResponseEmployeeStatusHistoryItemDTO } from "@/lib/contract-types";
import { EMPLOYEE_STATUS_LABELS } from "../employee.labels";
import { useEmployeeStatusHistory } from "../use.employee";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;

// The full history, newest first from the API: no sort control and no paging (`employee/ui.md` → List mode).
const COLUMNS: ColumnDef<ResponseEmployeeStatusHistoryItemDTO>[] = [
    { id: "created_at", meta: { label: "Waktu" }, header: () => plainHeader("Waktu"), cell: ({ row }) => text(ParseDate(row.original.created_at)) },
    { id: "from_status", meta: { label: "Dari" }, header: () => plainHeader("Dari"), cell: ({ row }) => text(EMPLOYEE_STATUS_LABELS[row.original.from_status]) },
    { id: "to_status", meta: { label: "Ke" }, header: () => plainHeader("Ke"), cell: ({ row }) => <span className="text-sm font-bold text-foreground">{EMPLOYEE_STATUS_LABELS[row.original.to_status]}</span> },
    { id: "reason", meta: { label: "Alasan" }, header: () => plainHeader("Alasan"), cell: ({ row }) => text(row.original.reason.name) },
    { id: "note", meta: { label: "Catatan" }, header: () => plainHeader("Catatan"), cell: ({ row }) => text(row.original.note ?? EMPTY) },
    { id: "actor_name", meta: { label: "Oleh" }, header: () => plainHeader("Oleh"), cell: ({ row }) => text(row.original.actor_name) },
];

/** Tab "Riwayat Status": every status change of one employee. Mount it only while the tab is active. */
export function StatusHistory({ id }: { id: string }) {
    const history = useEmployeeStatusHistory(id);
    const items = history.data?.items ?? [];

    if (history.isError) return <TableLoadError object="riwayat status" onRetry={() => void history.refetch()} />;
    if (history.isLoading) return <TableSkeleton />;
    if (items.length === 0) return <p className="py-10 text-center text-sm text-muted-foreground">Belum ada riwayat status.</p>;

    return (
        <DataTable
            tableId="employee-status-history"
            columns={COLUMNS}
            data={items}
            getRowId={(row) => row.id}
            page={1}
            pageSize={items.length}
            total={items.length}
            showPagination={false}
            persistState={false}
            onPageChange={() => undefined}
            onPageSizeChange={() => undefined}
        />
    );
}
