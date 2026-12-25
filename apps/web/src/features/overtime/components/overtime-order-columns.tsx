import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { OvertimeOrderRowDTO } from "@/lib/contract-types";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import { formatClockRangeInZone } from "../overtime.format";
import { DAY_TYPE_LABELS } from "../overtime.labels";
import { OvertimeStatusBadge } from "./overtime-status-badge";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm">{value}</span>;

/**
 * Columns of `/lembur/perintah` (overtime ui.md → Order list; DS-G02): the order number first and bold. The window shows in
 * the zone of the work location of the employee (`time_zone` of the row).
 */
export const OvertimeOrderColumns = (): ColumnDef<OvertimeOrderRowDTO>[] => [
    {
        id: "reference",
        meta: { label: "Nomor Perintah" },
        header: () => plainHeader("Nomor Perintah"),
        cell: ({ row }) => (
            <Link to="/lembur/perintah/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.reference}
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
        meta: { label: "Jam" },
        header: () => plainHeader("Jam"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums">{formatClockRangeInZone(row.original.window_start, row.original.window_end, row.original.time_zone)}</span>
        ),
    },
    { id: "day_type", meta: { label: "Jenis Hari" }, header: () => plainHeader("Jenis Hari"), cell: ({ row }) => text(DAY_TYPE_LABELS[row.original.day_type]) },
    { id: "status", meta: { label: "Status" }, header: () => plainHeader("Status"), cell: ({ row }) => <OvertimeStatusBadge status={row.original.status} /> },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button type="button" variant="ghost" size="icon" aria-label={`Aksi perintah ${row.original.reference}`}>
                        <MoreHorizontal aria-hidden className="size-4" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                    <DropdownMenuItem asChild>
                        <Link to="/lembur/perintah/$id" params={{ id: row.original.id }}>
                            Lihat
                        </Link>
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        ),
    },
];
