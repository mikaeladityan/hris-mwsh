import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
import type { ResponseSettingsWorkflowDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";

/** Workflow list columns (`ui.md` → List `/system-settings/workflows`). The process key is the identifier and comes first (DS-G02). */
export function workflowColumns(): ColumnDef<ResponseSettingsWorkflowDTO>[] {
    return [
        {
            id: "key",
            header: "Proses",
            cell: ({ row }) => (
                <Link
                    to="/system-settings/workflows/$key"
                    params={{ key: row.original.key }}
                    className="font-mono text-xs font-bold text-primary hover:underline"
                >
                    {row.original.key}
                </Link>
            ),
        },
        { id: "name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.name}</span> },
        {
            id: "effective_from",
            header: "Versi Berlaku",
            cell: ({ row }) => (
                <span className="tabular-nums text-foreground">
                    {row.original.current_version ? formatCalendarDate(new Date(row.original.current_version.effective_from)) : "—"}
                </span>
            ),
        },
        {
            id: "step_count",
            header: "Jumlah Langkah",
            cell: ({ row }) => <span className="block text-right tabular-nums text-foreground">{row.original.current_version?.step_count ?? "—"}</span>,
        },
        {
            id: "has_pending_change",
            header: "Menunggu Persetujuan",
            cell: ({ row }) => (row.original.has_pending_change ? <Badge variant="secondary">Ya</Badge> : <span className="text-muted-foreground">—</span>),
        },
    ];
}
