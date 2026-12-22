import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseSettingsChangeDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { CHANGE_ACTION_LABELS, formatScope } from "@/features/settings/parameter/parameter.labels";
import { CHANGE_STATUS_LABELS, CHANGE_STATUS_STYLES, TARGET_TYPE_LABELS } from "../approval.labels";

/** Worklist columns (`ui.md` → Worklist). The key is the identifier and comes first (DS-G02). The tab Selesai adds the status. */
export function approvalColumns(showStatus: boolean): ColumnDef<ResponseSettingsChangeDTO>[] {
    const columns: ColumnDef<ResponseSettingsChangeDTO>[] = [
        {
            id: "target_key",
            header: "Perubahan",
            cell: ({ row }) => (
                <div className="flex flex-col">
                    <Link
                        to="/system-settings/approvals/$changeId"
                        params={{ changeId: row.original.id }}
                        className="font-mono text-xs font-bold text-primary hover:underline"
                    >
                        {row.original.target_key}
                    </Link>
                    <span className="text-xs text-muted-foreground">{`${CHANGE_ACTION_LABELS[row.original.action]} · ${row.original.target_name}`}</span>
                </div>
            ),
        },
        { id: "target_type", header: "Jenis", cell: ({ row }) => <span className="text-foreground">{TARGET_TYPE_LABELS[row.original.target_type]}</span> },
        { id: "scope", header: "Cakupan", cell: ({ row }) => <span className="text-foreground">{formatScope(row.original.scope)}</span> },
        {
            id: "effective_from",
            header: "Berlaku Mulai",
            cell: ({ row }) => <span className="tabular-nums text-foreground">{formatCalendarDate(new Date(row.original.effective_from))}</span>,
        },
        { id: "maker", header: "Pengaju", cell: ({ row }) => <span className="text-foreground">{row.original.maker.name}</span> },
        {
            id: "step",
            header: "Langkah",
            cell: ({ row }) => <span className="tabular-nums text-foreground">{`${row.original.current_step} dari ${row.original.step_count}`}</span>,
        },
        {
            id: "step_due_at",
            header: "Batas Waktu",
            cell: ({ row }) => (
                <span className="tabular-nums text-foreground">{row.original.step_due_at ? formatWib(row.original.step_due_at) : "—"}</span>
            ),
        },
    ];
    if (showStatus) {
        columns.push({
            id: "status",
            header: "Status",
            cell: ({ row }) => (
                <StatusPill className={CHANGE_STATUS_STYLES[row.original.status]}>{CHANGE_STATUS_LABELS[row.original.status]}</StatusPill>
            ),
        });
    }
    return columns;
}
