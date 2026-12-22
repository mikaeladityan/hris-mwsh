import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { DatePickerField } from "@/components/ui/form/date-picker";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseAssignmentDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { useAssignments } from "../use.organization";
import { AssignmentCancelDialog } from "./assignment-cancel-dialog";

type Props = {
    employeeId: string;
    /** The `Per tanggal` filter from the URL (`as_of`). Empty shows the full history (O-AC44). */
    asOf?: string;
    onAsOfChange: (asOf: string | undefined) => void;
};

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;
const calendarDate = (value: string | null) => (value ? formatCalendarDate(new Date(value)) : EMPTY);

const STATUS_STYLES = {
    live: "border-success/25 bg-success/10 text-success",
    ended: "border-border bg-muted text-muted-foreground",
    cancelled: "border-destructive/25 bg-destructive/10 text-destructive",
} as const;
const STATUS_LABELS = { live: "Berlaku", ended: "Ditutup", cancelled: "Dibatalkan" } as const;

/**
 * The label uses the data of the API only. The browser clock is not the business date of the deployment (23:30 UTC is
 * already the next day in WIB), so no label compares a row with "today". A row is cancelled, closed (it has an end date;
 * the column "Berakhir pada" shows it), or live. With a date set, the API sent only the rows that apply on that date (O-AC44).
 */
const statusOf = (row: ResponseAssignmentDTO, asOf: string | undefined): keyof typeof STATUS_LABELS =>
    row.cancelled ? "cancelled" : asOf === undefined && row.end_date !== null ? "ended" : "live";

type ColumnOptions = { asOf: string | undefined; onCancel: (row: ResponseAssignmentDTO) => void };

const columns = ({ asOf, onCancel }: ColumnOptions): ColumnDef<ResponseAssignmentDTO>[] => [
    { id: "type", meta: { label: "Tipe" }, header: () => plainHeader("Tipe"), cell: ({ row }) => <span className="text-sm font-bold text-foreground">{row.original.assignment_type.name}</span> },
    { id: "division", meta: { label: "Divisi" }, header: () => plainHeader("Divisi"), cell: ({ row }) => text(row.original.division.name) },
    { id: "position", meta: { label: "Posisi" }, header: () => plainHeader("Posisi"), cell: ({ row }) => text(row.original.position.name) },
    { id: "location", meta: { label: "Lokasi" }, header: () => plainHeader("Lokasi"), cell: ({ row }) => text(row.original.location.name) },
    { id: "employee_type", meta: { label: "Tipe Karyawan" }, header: () => plainHeader("Tipe Karyawan"), cell: ({ row }) => text(row.original.employee_type.name) },
    { id: "work_arrangement", meta: { label: "Mode Kerja" }, header: () => plainHeader("Mode Kerja"), cell: ({ row }) => text(row.original.work_arrangement.name) },
    { id: "manager", meta: { label: "Atasan" }, header: () => plainHeader("Atasan"), cell: ({ row }) => text(row.original.manager?.full_name ?? EMPTY) },
    { id: "start_date", meta: { label: "Mulai" }, header: () => plainHeader("Mulai"), cell: ({ row }) => text(calendarDate(row.original.start_date)) },
    { id: "end_date", meta: { label: "Berakhir pada" }, header: () => plainHeader("Berakhir pada"), cell: ({ row }) => text(calendarDate(row.original.end_date)) },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => {
            const status = statusOf(row.original, asOf);
            return (
                <div className="flex flex-col items-start gap-1">
                    <StatusPill className={STATUS_STYLES[status]}>{STATUS_LABELS[status]}</StatusPill>
                    {row.original.cancelled && <span className="text-[11px] text-muted-foreground">{row.original.cancelled.reason}</span>}
                </div>
            );
        },
    },
    {
        // A row has no edit action: a change adds a new row, and the service closes the previous one (BR8, O-AC10).
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) =>
            row.original.cancelled ? null : (
                <Can perm={PERMISSIONS.employee.manage}>
                    <Button type="button" variant="outline" size="sm" aria-label={`Batalkan penempatan ${row.original.division.name}`} onClick={() => onCancel(row.original)}>
                        Batalkan
                    </Button>
                </Can>
            ),
    },
];

/** Tab "Penempatan" of the employee page: the assignment history, the `Per tanggal` filter, and the add link. */
export function AssignmentTab({ employeeId, asOf, onAsOfChange }: Props) {
    const assignments = useAssignments(employeeId, asOf);
    const [cancelTarget, setCancelTarget] = useState<ResponseAssignmentDTO | null>(null);
    const tableColumns = useMemo(() => columns({ asOf, onCancel: setCancelTarget }), [asOf]);
    const items = assignments.data?.items ?? [];

    return (
        <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
                <div className="flex w-full max-w-xs flex-col gap-1.5">
                    <span className="text-[10px] font-extrabold uppercase text-muted-foreground">Per tanggal</span>
                    <DatePickerField value={asOf} onChange={onAsOfChange} onClear={() => onAsOfChange(undefined)} clearable placeholder="Semua riwayat" aria-label="Per tanggal" />
                </div>
                <Can perm={PERMISSIONS.employee.manage}>
                    <Button asChild>
                        <Link to="/employees/$id/assignments/new" params={{ id: employeeId }}>
                            <Plus aria-hidden className="size-4" /> Tambah Penempatan
                        </Link>
                    </Button>
                </Can>
            </div>

            {assignments.isError ? (
                <TableLoadError object="penempatan" onRetry={() => void assignments.refetch()} />
            ) : assignments.isLoading ? (
                <TableSkeleton />
            ) : items.length === 0 ? (
                <p className="py-10 text-center text-sm text-muted-foreground">
                    {asOf ? "Tidak ada penempatan yang berlaku pada tanggal itu." : "Belum ada penempatan."}
                </p>
            ) : (
                <DataTable
                    tableId="employee-assignments"
                    columns={tableColumns}
                    data={items}
                    getRowId={(row) => row.id}
                    page={1}
                    pageSize={items.length}
                    total={items.length}
                    showPagination={false}
                    onPageChange={() => undefined}
                    onPageSizeChange={() => undefined}
                />
            )}

            {cancelTarget && <AssignmentCancelDialog assignment={cancelTarget} open onClose={() => setCancelTarget(null)} />}
        </div>
    );
}
