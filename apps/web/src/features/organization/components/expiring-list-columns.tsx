import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import type { ResponseExpiringContractDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;

/** `days_left` is zero on the last day, which the contract still covers (BR17): "Hari ini". */
export const daysLeftLabel = (days: number) => (days === 0 ? "Hari ini" : `${days} hari`);

/**
 * Columns of `/organization/contracts/expiring` (organization/ui.md): the employee number first and bold, as the link that opens
 * the employee on the tab Kontrak (DS-G02); the days left last (DS-G03).
 */
export const ExpiringListColumns = (): ColumnDef<ResponseExpiringContractDTO>[] => [
    {
        id: "employee_number",
        meta: { label: "Nomor Karyawan" },
        header: () => plainHeader("Nomor Karyawan"),
        cell: ({ row }) => (
            <Link to="/employee/$id" params={{ id: row.original.employee_id }} search={{ tab: "kontrak" }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.employee_number}
            </Link>
        ),
    },
    { id: "full_name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => text(row.original.full_name) },
    { id: "contract_type", meta: { label: "Jenis Kontrak" }, header: () => plainHeader("Jenis Kontrak"), cell: ({ row }) => text(row.original.contract_type.name) },
    { id: "last_day", meta: { label: "Hari Terakhir" }, header: () => plainHeader("Hari Terakhir"), cell: ({ row }) => text(formatCalendarDate(new Date(row.original.last_day))) },
    { id: "days_left", meta: { label: "Sisa Hari" }, header: () => plainHeader("Sisa Hari"), cell: ({ row }) => <span className="text-sm font-bold text-foreground">{daysLeftLabel(row.original.days_left)}</span> },
];
