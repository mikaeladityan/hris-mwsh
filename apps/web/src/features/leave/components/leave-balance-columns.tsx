import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { LeaveBalanceRowDTO } from "@/lib/contract-types";
import { formatDays, formatHistoryDate } from "../leave.format";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const days = (units: number) => <span className="text-sm tabular-nums text-foreground">{formatDays(units)}</span>;

/**
 * Columns of `/cuti/saldo` (leave ui.md → Balance list, DS-G02): the employee number first and bold. The balance heads are
 * not net of held days, so `Ditahan` has its own column. Half-day units show as days (BR2).
 */
export const LeaveBalanceColumns = (): ColumnDef<LeaveBalanceRowDTO>[] => [
    {
        id: "employee_number",
        meta: { label: "Nomor Karyawan" },
        header: () => plainHeader("Nomor Karyawan"),
        cell: ({ row }) => (
            <Link to="/cuti/saldo/$employeeId" params={{ employeeId: row.original.employee_id }} search={{ page: 1 }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.employee_number}
            </Link>
        ),
    },
    { id: "employee_name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm">{row.original.employee_name}</span> },
    { id: "annual_units", meta: { label: "Cuti Tahunan" }, header: () => plainHeader("Cuti Tahunan"), cell: ({ row }) => days(row.original.annual_units) },
    { id: "comp_units", meta: { label: "Cuti Pengganti" }, header: () => plainHeader("Cuti Pengganti"), cell: ({ row }) => days(row.original.comp_units) },
    { id: "held_units", meta: { label: "Ditahan" }, header: () => plainHeader("Ditahan"), cell: ({ row }) => days(row.original.held_units) },
    {
        id: "next_expiry_on",
        meta: { label: "Hangus Terdekat" },
        header: () => plainHeader("Hangus Terdekat"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums text-foreground">{row.original.next_expiry_on ? formatHistoryDate(row.original.next_expiry_on) : "—"}</span>
        ),
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button type="button" variant="ghost" size="icon" aria-label={`Aksi saldo ${row.original.employee_name}`}>
                        <MoreHorizontal aria-hidden className="size-4" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                    <DropdownMenuItem asChild>
                        <Link to="/cuti/saldo/$employeeId" params={{ employeeId: row.original.employee_id }} search={{ page: 1 }}>
                            Lihat Rincian
                        </Link>
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        ),
    },
];
