import type { ColumnDef } from "@tanstack/react-table";
import type { LeaveLedgerEntryHrDTO } from "@/lib/contract-types";
import { entryDisplayUnits, formatHistoryDate, formatSignedDays } from "../leave.format";
import { BUCKET_LABELS, ENTRY_KIND_LABELS } from "../leave.labels";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string | null) => <span className="text-sm text-foreground">{value ?? "—"}</span>;

/**
 * Columns of the ledger of `/cuti/saldo/$employeeId` (leave ui.md → Balance detail): Tanggal, Jenis, Jumlah, Referensi, Oleh,
 * Alasan. The amount is the signed change of the usable days; a hold shows as a loss (`entryDisplayUnits`).
 */
export const LeaveLedgerColumns = (): ColumnDef<LeaveLedgerEntryHrDTO>[] => [
    {
        id: "occurred_on",
        meta: { label: "Tanggal" },
        header: () => plainHeader("Tanggal"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{formatHistoryDate(row.original.occurred_on)}</span>,
    },
    {
        id: "kind",
        meta: { label: "Jenis" },
        header: () => plainHeader("Jenis"),
        cell: ({ row }) => (
            <span className="text-sm text-foreground">
                {ENTRY_KIND_LABELS[row.original.kind]} <span className="text-muted-foreground">· {BUCKET_LABELS[row.original.bucket]}</span>
            </span>
        ),
    },
    {
        id: "units",
        meta: { label: "Jumlah" },
        header: () => plainHeader("Jumlah"),
        cell: ({ row }) => {
            const units = entryDisplayUnits(row.original);
            return <span className="text-sm font-medium tabular-nums text-foreground">{units === 0 ? "0 hari" : formatSignedDays(units)}</span>;
        },
    },
    { id: "reference", meta: { label: "Referensi" }, header: () => plainHeader("Referensi"), cell: ({ row }) => text(row.original.reference_label) },
    { id: "actor", meta: { label: "Oleh" }, header: () => plainHeader("Oleh"), cell: ({ row }) => text(row.original.actor_name) },
    {
        id: "reason",
        meta: { label: "Alasan" },
        header: () => plainHeader("Alasan"),
        cell: ({ row }) => <span className="block min-w-48 max-w-72 whitespace-normal text-sm text-foreground">{row.original.reason ?? "—"}</span>,
    },
];
