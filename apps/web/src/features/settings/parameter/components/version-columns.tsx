import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import { MoreHorizontal } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { formatParameterValue } from "../parameter-value";
import { SCOPE_LEVEL_LABELS, VERSION_STATUS_LABELS, VERSION_STATUS_STYLES } from "../parameter.labels";

interface Options {
    paramKey: string;
    unit: string | null;
    canChange: (version: ResponseSettingsVersionDTO) => boolean;
    onCancel: (version: ResponseSettingsVersionDTO) => void;
}

const dateOf = (value: string) => formatCalendarDate(new Date(value));

/** Versi table (`ui.md` → Detail). The row menu shows only for a version that may change (BR11). */
export function versionColumns({ paramKey, unit, canChange, onCancel }: Options): ColumnDef<ResponseSettingsVersionDTO>[] {
    return [
        {
            id: "scope",
            header: "Cakupan",
            cell: ({ row }) => {
                const { scope } = row.original;
                return (
                    <div className="flex flex-col">
                        <span className="font-bold text-foreground">{scope.level === "global" ? "Global" : scope.name}</span>
                        <span className="text-xs text-muted-foreground">
                            {scope.level === "global" ? "Semua perusahaan" : [SCOPE_LEVEL_LABELS[scope.level], scope.company_name].filter(Boolean).join(" · ")}
                        </span>
                    </div>
                );
            },
        },
        { id: "value", header: "Nilai", cell: ({ row }) => <span className="tabular-nums text-foreground">{formatParameterValue(row.original.value, unit)}</span> },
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
        {
            id: "actions",
            meta: { label: "Aksi" },
            header: "",
            cell: ({ row }) =>
                canChange(row.original) ? (
                    <div className="flex justify-end">
                        <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                                <Button size="icon" variant="ghost" aria-label="Aksi">
                                    <MoreHorizontal className="size-4" aria-hidden />
                                </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" className="w-48">
                                <DropdownMenuItem asChild>
                                    <Link
                                        to="/system-settings/parameters/$key/versions/$versionId/edit"
                                        params={{ key: paramKey, versionId: row.original.id }}
                                    >
                                        Koreksi
                                    </Link>
                                </DropdownMenuItem>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem variant="destructive" onSelect={() => onCancel(row.original)}>
                                    Batalkan Versi
                                </DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>
                ) : null,
        },
    ];
}
