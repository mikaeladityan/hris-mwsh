import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import type { PermohonanInboxItemDTO, PermohonanInboxTabDTO } from "@/lib/contract-types";
import { formatDateRange, formatInstant } from "../permohonan.format";
import { INBOX_KIND_LABELS, INBOX_LEVEL_LABELS, STATUS_LABELS } from "../permohonan.labels";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm">{value}</span>;
const NUMBER_CLASS = "text-sm font-bold text-foreground hover:underline";

/** A request opens its decision page; an overtime order item opens the overtime decision page (T91). */
function Reference({ item }: { item: PermohonanInboxItemDTO }) {
    if (item.kind === "OVERTIME_ORDER") {
        // The overtime decision route comes with T91. A plain anchor keeps this file free of a route that does not exist yet.
        return (
            <a href={`/permohonan/persetujuan/lembur/${item.id}`} className={NUMBER_CLASS}>
                {item.reference}
            </a>
        );
    }
    return (
        <Link to="/permohonan/persetujuan/$id" params={{ id: item.id }} className={NUMBER_CLASS}>
            {item.reference}
        </Link>
    );
}

/**
 * Columns of the queue (permohonan ui.md → Queue; DS-G02): the number first and bold. The tab `Tim Saya` adds `Status` and
 * `Hubungan`; the other tab adds the time limit of the current step (`due_at`).
 */
export const PermohonanQueueColumns = (tab: PermohonanInboxTabDTO): ColumnDef<PermohonanInboxItemDTO>[] => {
    const base: ColumnDef<PermohonanInboxItemDTO>[] = [
        { id: "reference", meta: { label: "Nomor" }, header: () => plainHeader("Nomor"), cell: ({ row }) => <Reference item={row.original} /> },
        { id: "employee_name", meta: { label: "Karyawan" }, header: () => plainHeader("Karyawan"), cell: ({ row }) => text(row.original.employee_name) },
        { id: "kind", meta: { label: "Jenis" }, header: () => plainHeader("Jenis"), cell: ({ row }) => text(row.original.type_name ?? INBOX_KIND_LABELS[row.original.kind]) },
        {
            id: "dates",
            meta: { label: "Tanggal" },
            header: () => plainHeader("Tanggal"),
            cell: ({ row }) => <span className="text-sm tabular-nums">{formatDateRange(row.original.start_date, row.original.end_date)}</span>,
        },
        {
            id: "submitted_at",
            meta: { label: "Diajukan" },
            header: () => plainHeader("Diajukan"),
            cell: ({ row }) => <span className="text-sm tabular-nums">{formatInstant(row.original.submitted_at)}</span>,
        },
    ];
    if (tab === "team") {
        return [
            ...base,
            { id: "status", meta: { label: "Status" }, header: () => plainHeader("Status"), cell: ({ row }) => text(row.original.status ? STATUS_LABELS[row.original.status] : "-") },
            { id: "level", meta: { label: "Hubungan" }, header: () => plainHeader("Hubungan"), cell: ({ row }) => text(row.original.level ? INBOX_LEVEL_LABELS[row.original.level] : "-") },
        ];
    }
    return [
        ...base,
        {
            id: "due_at",
            meta: { label: "Batas Waktu" },
            header: () => plainHeader("Batas Waktu"),
            cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.due_at ? formatInstant(row.original.due_at) : "-"}</span>,
        },
    ];
};
