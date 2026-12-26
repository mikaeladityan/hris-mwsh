import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseSettingsWorkflowVersionDetailDTO, ResponseSettingsWorkflowVersionListDTO } from "@/lib/contract-types";
import { cn, formatCalendarDate } from "@/lib/utils";
import { VERSION_STATUS_LABELS, VERSION_STATUS_STYLES } from "@/features/settings/parameter/parameter.labels";

type ResponseSettingsWorkflowVersionDTO = ResponseSettingsWorkflowVersionListDTO["items"][number];
type WorkflowStep = ResponseSettingsWorkflowVersionDetailDTO["steps"][number];

const dateOf = (value: string) => formatCalendarDate(new Date(value));

interface VersionOptions {
    selectedId: string | undefined;
    onSelect: (version: ResponseSettingsWorkflowVersionDTO) => void;
}

/** Versi table (`ui.md` → Detail `/system-settings/workflows/$key`). The first cell chooses the version whose steps show below. */
export function workflowVersionColumns({ selectedId, onSelect }: VersionOptions): ColumnDef<ResponseSettingsWorkflowVersionDTO>[] {
    return [
        {
            id: "company",
            header: "Berlaku Untuk",
            cell: ({ row }) => (
                <Button
                    type="button"
                    variant="link"
                    aria-pressed={row.original.id === selectedId}
                    onClick={() => onSelect(row.original)}
                    className={cn("h-auto p-0 font-bold", row.original.id === selectedId && "underline")}
                >
                    {row.original.company ? row.original.company.name : "Semua perusahaan"}
                </Button>
            ),
        },
        { id: "effective_from", header: "Berlaku Mulai", cell: ({ row }) => <span className="tabular-nums">{dateOf(row.original.effective_from)}</span> },
        {
            id: "effective_to",
            header: "Berlaku Sampai",
            cell: ({ row }) => <span className="tabular-nums">{row.original.effective_to ? dateOf(row.original.effective_to) : "Tanpa batas"}</span>,
        },
        {
            id: "status",
            header: "Status",
            cell: ({ row }) => (
                <div className="flex flex-wrap items-center gap-1.5">
                    <StatusPill className={VERSION_STATUS_STYLES[row.original.status]}>{VERSION_STATUS_LABELS[row.original.status]}</StatusPill>
                    {row.original.pending_change_id && (
                        <Badge variant="secondary" asChild>
                            <Link to="/system-settings/approvals/$changeId" params={{ changeId: row.original.pending_change_id }}>
                                Menunggu persetujuan
                            </Link>
                        </Badge>
                    )}
                </div>
            ),
        },
        { id: "created_by", header: "Diubah Oleh", cell: ({ row }) => <span>{row.original.created_by?.name ?? "—"}</span> },
    ];
}

/** Langkah table of the selected version (BR21). An empty condition reads "Selalu". */
export function workflowStepColumns(): ColumnDef<WorkflowStep>[] {
    return [
        { id: "order", header: "Urutan", cell: ({ row }) => <span className="tabular-nums">{row.original.order}</span> },
        { id: "approver", header: "Penyetuju", cell: ({ row }) => <span className="font-mono text-xs">{row.original.approver_permission ?? "Atasan Langsung"}</span> },
        { id: "condition", header: "Kondisi", cell: ({ row }) => <span>{row.original.condition ?? "Selalu"}</span> },
        { id: "time_limit", header: "Batas Waktu", cell: ({ row }) => <span className="tabular-nums">{row.original.time_limit_hours} jam</span> },
        { id: "escalation", header: "Eskalasi Ke", cell: ({ row }) => <span className="font-mono text-xs">{row.original.escalation_permission}</span> },
    ];
}
