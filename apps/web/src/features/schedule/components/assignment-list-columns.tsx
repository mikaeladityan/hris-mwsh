import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseScheduleAssignmentDTO } from "@/lib/contract-types";
import { cn, formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { TARGET_LEVEL_LABELS, VERSION_STATUS_LABELS, VERSION_STATUS_STYLES } from "../schedule.labels";

interface Props {
    onEnd: (row: ResponseScheduleAssignmentDTO) => void;
    onCancel: (row: ResponseScheduleAssignmentDTO) => void;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const date = (value: string | null) => (value === null ? "Tanpa batas" : formatCalendarDate(new Date(`${value}T00:00:00Z`)));

/**
 * Columns of `/schedule/assignments` (schedule/ui.md): the pattern name first and bold (DS-G02), the status after the dates
 * (DS-G03). The row menu follows AC56: a live or upcoming row can end; only an upcoming row can be cancelled.
 */
export const AssignmentListColumns = ({ onEnd, onCancel }: Props): ColumnDef<ResponseScheduleAssignmentDTO>[] => [
    {
        id: "pattern",
        meta: { label: "Pola" },
        header: () => plainHeader("Pola"),
        cell: ({ row }) => (
            <Link to="/schedule/patterns/$id" params={{ id: row.original.pattern.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.pattern.name}
            </Link>
        ),
    },
    {
        id: "target_level",
        meta: { label: "Level" },
        header: () => plainHeader("Level"),
        cell: ({ row }) => <span className="text-sm text-foreground">{TARGET_LEVEL_LABELS[row.original.target_level]}</span>,
    },
    {
        id: "target",
        meta: { label: "Target" },
        header: () => plainHeader("Target"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.target.name}</span>,
    },
    {
        id: "valid_from",
        meta: { label: "Mulai" },
        header: () => plainHeader("Mulai"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{date(row.original.valid_from)}</span>,
    },
    {
        id: "valid_until",
        meta: { label: "Sampai" },
        header: () => plainHeader("Sampai"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{date(row.original.valid_until)}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={cn(VERSION_STATUS_STYLES[row.original.status])}>{VERSION_STATUS_LABELS[row.original.status]}</StatusPill>,
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => {
            const { status } = row.original;
            const canEnd = status === "ACTIVE" || status === "UPCOMING";
            const canCancel = status === "UPCOMING";
            if (!canEnd && !canCancel) return null;
            return (
                <Can perm={PERMISSIONS.schedule.manage}>
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button type="button" variant="ghost" size="icon" aria-label={`Aksi penetapan ${row.original.pattern.name}`}>
                                <MoreHorizontal aria-hidden className="size-4" />
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                            {canEnd && <DropdownMenuItem onSelect={() => onEnd(row.original)}>Akhiri</DropdownMenuItem>}
                            {canEnd && canCancel && <DropdownMenuSeparator />}
                            {canCancel && (
                                <DropdownMenuItem className="text-destructive" onSelect={() => onCancel(row.original)}>
                                    Batalkan
                                </DropdownMenuItem>
                            )}
                        </DropdownMenuContent>
                    </DropdownMenu>
                </Can>
            );
        },
    },
];
