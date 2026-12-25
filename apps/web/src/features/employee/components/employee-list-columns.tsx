import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { AccountStateBadge } from "@/components/account-link";
import { StatusPill } from "@/components/ui/status-pill";
import { SortableHeader } from "@/components/ui/table/sortable";
import type { ResponseEmployeeListItemDTO } from "@/lib/contract-types";
import { EMPLOYEE_STATUS_LABELS, EMPLOYEE_STATUS_STYLES } from "../employee.labels";

interface Props {
    sortBy?: string;
    sortOrder?: "asc" | "desc";
    onSort: (key: string) => void;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";

/** Columns of `/employee` (employee/ui.md): the number first and bold (DS-G02), the status last (DS-G03). */
export const EmployeeListColumns = ({ sortBy, sortOrder, onSort }: Props): ColumnDef<ResponseEmployeeListItemDTO>[] => {
    const sortable = (label: string, sortKey: string) => () => (
        <SortableHeader label={label} sortKey={sortKey} activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />
    );
    return [
        {
            id: "employee_number",
            meta: { label: "Nomor" },
            header: sortable("Nomor", "employee_number"),
            cell: ({ row }) => (
                <Link to="/employee/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                    {row.original.employee_number}
                </Link>
            ),
        },
        {
            id: "full_name",
            meta: { label: "Nama" },
            header: sortable("Nama", "full_name"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.full_name}</span>,
        },
        {
            id: "company",
            meta: { label: "Perusahaan" },
            header: () => plainHeader("Perusahaan"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.company.name}</span>,
        },
        {
            id: "division",
            meta: { label: "Divisi" },
            header: () => plainHeader("Divisi"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.division?.name ?? EMPTY}</span>,
        },
        {
            id: "position",
            meta: { label: "Posisi" },
            header: () => plainHeader("Posisi"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.position?.name ?? EMPTY}</span>,
        },
        {
            id: "location",
            meta: { label: "Lokasi" },
            header: () => plainHeader("Lokasi"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.location?.name ?? EMPTY}</span>,
        },
        {
            id: "status",
            meta: { label: "Status" },
            header: sortable("Status", "status"),
            cell: ({ row }) => (
                <StatusPill className={EMPLOYEE_STATUS_STYLES[row.original.status]}>{EMPLOYEE_STATUS_LABELS[row.original.status]}</StatusPill>
            ),
        },
        {
            id: "account_state",
            meta: { label: "Status Akun" },
            header: () => plainHeader("Status Akun"),
            cell: ({ row }) =>
                row.original.account_state ? <AccountStateBadge state={row.original.account_state} /> : <span className="text-sm text-muted-foreground">{EMPTY}</span>,
        },
    ];
};
