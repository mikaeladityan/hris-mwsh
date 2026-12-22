import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { StatusPill } from "@/components/ui/status-pill";
import { SortableHeader } from "@/components/ui/table/sortable";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { formatNumber, formatWib } from "@/lib/utils";
import { IMPORT_STATUS_LABELS, IMPORT_STATUS_STYLES, importReference } from "../import.labels";

interface Props {
    sortBy?: string;
    sortOrder?: "asc" | "desc";
    onSort: (key: string) => void;
}

const plainHeader = (label: string, align?: "right") => (
    <span className={`text-[9px] font-black uppercase ${align === "right" ? "block text-right" : ""}`}>{label}</span>
);

/** Columns of `/employee/import/batches` (employee/ui.md): the reference first and bold (DS-G02), numbers right, status last (DS-G03). */
export const ImportBatchColumns = ({ sortBy, sortOrder, onSort }: Props): ColumnDef<ResponseEmployeeImportBatchDTO>[] => {
    const sortable = (label: string, sortKey: string) => () => (
        <SortableHeader label={label} sortKey={sortKey} activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />
    );
    return [
        {
            id: "reference",
            meta: { label: "Referensi" },
            header: () => plainHeader("Referensi"),
            cell: ({ row }) => (
                <Link to="/employee/import/batches/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                    {importReference(row.original.id)}
                </Link>
            ),
        },
        {
            id: "created_at",
            meta: { label: "Diunggah" },
            header: sortable("Diunggah", "created_at"),
            cell: ({ row }) => <span className="text-sm text-foreground">{formatWib(row.original.created_at)}</span>,
        },
        {
            id: "uploader_name",
            meta: { label: "Pengunggah" },
            header: () => plainHeader("Pengunggah"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.uploader_name}</span>,
        },
        {
            id: "total_rows",
            meta: { label: "Baris" },
            header: sortable("Baris", "total_rows"),
            cell: ({ row }) => <span className="block text-right text-sm text-foreground">{formatNumber(row.original.total_rows)}</span>,
        },
        {
            id: "created_count",
            meta: { label: "Dibuat" },
            header: () => plainHeader("Dibuat", "right"),
            cell: ({ row }) => <span className="block text-right text-sm text-foreground">{formatNumber(row.original.created_count)}</span>,
        },
        {
            id: "status",
            meta: { label: "Status" },
            header: sortable("Status", "status"),
            cell: ({ row }) => (
                <StatusPill className={IMPORT_STATUS_STYLES[row.original.status]}>{IMPORT_STATUS_LABELS[row.original.status]}</StatusPill>
            ),
        },
    ];
};
