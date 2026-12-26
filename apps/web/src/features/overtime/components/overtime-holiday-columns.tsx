import type { ColumnDef } from "@tanstack/react-table";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import type { OvertimeHolidayDecisionDTO, OvertimeHolidayWorkRowDTO } from "@/lib/contract-types";
import { formatHolidayUnits } from "../overtime.format";
import { HOLIDAY_SOURCE_LABELS, HOLIDAY_STATUS_CLASSES, HOLIDAY_STATUS_LABELS } from "../overtime.labels";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const number = (value: number) => <span className="block text-right text-sm tabular-nums">{value}</span>;

export const HOLIDAY_NOT_READY_TEXT = "Menunggu realisasi perintah lain";

interface Options {
    /** `overtime:holiday-work:validate`. A holder of `overtime:read` alone sees no action. */
    canDecide: boolean;
    onDecide: (row: OvertimeHolidayWorkRowDTO, decision: OvertimeHolidayDecisionDTO) => void;
}

/**
 * Columns of `/lembur/hari-libur` (overtime ui.md → Holiday work; DS-G02): the employee first and bold. The credit shows as days;
 * HR cannot edit it. A `PROPOSED` record that is not `ready` shows the wait text, and both buttons stay off (AC30).
 */
export const OvertimeHolidayColumns = ({ canDecide, onDecide }: Options): ColumnDef<OvertimeHolidayWorkRowDTO>[] => [
    {
        id: "employee_name",
        meta: { label: "Karyawan" },
        header: () => plainHeader("Karyawan"),
        cell: ({ row }) => (
            <span className="flex flex-col">
                <span className="text-sm font-bold">{row.original.employee_name}</span>
                <span className="text-xs text-muted-foreground">{row.original.employee_number}</span>
            </span>
        ),
    },
    {
        id: "work_date",
        meta: { label: "Tanggal" },
        header: () => plainHeader("Tanggal"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatDateRange(row.original.work_date, null)}</span>,
    },
    {
        id: "source",
        meta: { label: "Sumber" },
        header: () => plainHeader("Sumber"),
        cell: ({ row }) => <span className="text-sm">{HOLIDAY_SOURCE_LABELS[row.original.source]}</span>,
    },
    { id: "reference_minutes", meta: { label: "Menit Acuan" }, header: () => plainHeader("Menit Acuan"), cell: ({ row }) => number(row.original.reference_minutes) },
    { id: "worked_minutes", meta: { label: "Menit Kerja" }, header: () => plainHeader("Menit Kerja"), cell: ({ row }) => number(row.original.worked_minutes) },
    {
        id: "proposed_units",
        meta: { label: "Kredit" },
        header: () => plainHeader("Kredit"),
        cell: ({ row }) => <span className="block text-right text-sm tabular-nums">{formatHolidayUnits(row.original.proposed_units)}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => (
            <span className="flex flex-col items-start gap-1">
                <StatusPill className={HOLIDAY_STATUS_CLASSES[row.original.status]}>{HOLIDAY_STATUS_LABELS[row.original.status]}</StatusPill>
                {row.original.status === "PROPOSED" && !row.original.ready && <span className="text-xs text-muted-foreground">{HOLIDAY_NOT_READY_TEXT}</span>}
            </span>
        ),
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => {
            if (!canDecide || row.original.status !== "PROPOSED") return null;
            const off = !row.original.ready;
            return (
                <span className="flex gap-2">
                    <Button type="button" size="sm" variant="outline" disabled={off} aria-label={`Setujui kerja hari libur ${row.original.employee_name}`} onClick={() => onDecide(row.original, "APPROVE")}>
                        Setujui
                    </Button>
                    <Button type="button" size="sm" variant="outline" disabled={off} aria-label={`Tolak kerja hari libur ${row.original.employee_name}`} onClick={() => onDecide(row.original, "REFUSE")}>
                        Tolak
                    </Button>
                </span>
            );
        },
    },
];
