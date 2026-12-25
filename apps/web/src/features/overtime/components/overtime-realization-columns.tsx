import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { StatusPill } from "@/components/ui/status-pill";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import type { OvertimeRealizationRowDTO } from "@/lib/contract-types";
import { formatClockRangeInZone } from "../overtime.format";
import { REALIZATION_STATUS_CLASSES, REALIZATION_STATUS_LABELS } from "../overtime.labels";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm">{value}</span>;

/**
 * Columns of `/lembur/verifikasi` (overtime ui.md → Verification; DS-G02): the order number first and bold. The window shows in the
 * zone of the work location of the employee (`time_zone` of the row). The minutes are numbers: right aligned, tabular (DS-G03).
 */
export const OvertimeRealizationColumns = (): ColumnDef<OvertimeRealizationRowDTO>[] => [
    {
        id: "order_reference",
        meta: { label: "Nomor Perintah" },
        header: () => plainHeader("Nomor Perintah"),
        cell: ({ row }) => (
            <Link to="/lembur/verifikasi/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.order_reference}
            </Link>
        ),
    },
    { id: "employee_name", meta: { label: "Karyawan" }, header: () => plainHeader("Karyawan"), cell: ({ row }) => text(row.original.employee_name) },
    {
        id: "work_date",
        meta: { label: "Tanggal" },
        header: () => plainHeader("Tanggal"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatDateRange(row.original.work_date, null)}</span>,
    },
    {
        id: "window",
        meta: { label: "Jam Perintah" },
        header: () => plainHeader("Jam Perintah"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums">{formatClockRangeInZone(row.original.window_start, row.original.window_end, row.original.time_zone)}</span>
        ),
    },
    {
        id: "proposed_minutes",
        meta: { label: "Usulan (menit)" },
        header: () => plainHeader("Usulan (menit)"),
        cell: ({ row }) => <span className="block text-right text-sm tabular-nums">{row.original.proposed_minutes}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => (
            <StatusPill className={REALIZATION_STATUS_CLASSES[row.original.status]}>{REALIZATION_STATUS_LABELS[row.original.status]}</StatusPill>
        ),
    },
];
