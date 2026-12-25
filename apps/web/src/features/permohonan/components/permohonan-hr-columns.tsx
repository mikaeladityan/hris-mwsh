import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { PermohonanRequestRowDTO } from "@/lib/contract-types";
import { formatDateRange, formatUnits } from "../permohonan.format";
import { KIND_LABELS } from "../permohonan.labels";
import { PermohonanStatusBadge } from "./permohonan-status-badge";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm">{value}</span>;

/**
 * Columns of `/permohonan` (permohonan ui.md → HR list; DS-G02): the number first and bold. A row without a type shows the
 * kind name; a row without days or a current step shows a dash.
 */
export const PermohonanHrColumns = (): ColumnDef<PermohonanRequestRowDTO>[] => [
    {
        id: "reference",
        meta: { label: "Nomor Permohonan" },
        header: () => plainHeader("Nomor Permohonan"),
        cell: ({ row }) => (
            <Link to="/permohonan/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.reference}
            </Link>
        ),
    },
    { id: "employee_name", meta: { label: "Karyawan" }, header: () => plainHeader("Karyawan"), cell: ({ row }) => text(row.original.employee_name) },
    { id: "kind", meta: { label: "Jenis" }, header: () => plainHeader("Jenis"), cell: ({ row }) => text(row.original.type_name ?? KIND_LABELS[row.original.kind]) },
    {
        id: "dates",
        meta: { label: "Tanggal" },
        header: () => plainHeader("Tanggal"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatDateRange(row.original.start_date, row.original.end_date)}</span>,
    },
    {
        id: "units",
        meta: { label: "Hari" },
        header: () => plainHeader("Hari"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.units === null ? "-" : formatUnits(row.original.units)}</span>,
    },
    { id: "status", meta: { label: "Status" }, header: () => plainHeader("Status"), cell: ({ row }) => <PermohonanStatusBadge status={row.original.status} /> },
    {
        id: "current_step",
        meta: { label: "Langkah Saat Ini" },
        header: () => plainHeader("Langkah Saat Ini"),
        cell: ({ row }) => text(row.original.current_step?.approver_name ?? "-"),
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button type="button" variant="ghost" size="icon" aria-label={`Aksi permohonan ${row.original.reference}`}>
                        <MoreHorizontal aria-hidden className="size-4" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                    <DropdownMenuItem asChild>
                        <Link to="/permohonan/$id" params={{ id: row.original.id }}>
                            Lihat Detail
                        </Link>
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        ),
    },
];
