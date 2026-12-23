import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { StatusPill } from "@/components/ui/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import type { ScheduleVersionDTO } from "@/lib/contract-types";
import { cn, formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { VERSION_STATUS_LABELS, VERSION_STATUS_STYLES } from "../schedule.labels";
import { useActionScheduleVersion } from "../use.schedule-form";

const EMPTY = "—";
const REASON_MAX = 500;
const date = (value: string | null) => (value === null ? EMPTY : formatCalendarDate(new Date(`${value}T00:00:00Z`)));
const head = (label: string) => (
    <TableHead key={label} className="text-[9px] font-black uppercase">
        {label}
    </TableHead>
);

interface Props {
    patternId: string;
    versions: readonly ScheduleVersionDTO[];
    selectedId: string | undefined;
    onSelect: (id: string) => void;
}

/**
 * The versions of a pattern, newest first (schedule/ui.md → Detail pola). A row selects its days or shifts. A version that has
 * begun shows no edit and no cancel action (BR2, AC33): only UPCOMING rows have a menu.
 */
export function PatternVersionTable({ patternId, versions, selectedId, onSelect }: Props) {
    const { cancel } = useActionScheduleVersion(patternId);
    const [target, setTarget] = useState<ScheduleVersionDTO | null>(null);
    const [reason, setReason] = useState("");

    const close = () => {
        setTarget(null);
        setReason("");
    };

    return (
        <>
            <Table>
                <TableHeader>
                    <TableRow>{["No", "Mulai", "Sampai", "Status", "Aksi"].map(head)}</TableRow>
                </TableHeader>
                <TableBody>
                    {versions.map((version) => (
                        <TableRow key={version.id} data-testid={`version-row-${version.version_no}`} data-selected={version.id === selectedId}>
                            <TableCell>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    aria-pressed={version.id === selectedId}
                                    aria-label={`Lihat versi ${version.version_no}`}
                                    className={cn("font-bold", version.id === selectedId && "text-primary")}
                                    onClick={() => onSelect(version.id)}
                                >
                                    {version.version_no}
                                </Button>
                            </TableCell>
                            <TableCell className="tabular-nums">{date(version.valid_from)}</TableCell>
                            <TableCell className="tabular-nums">{date(version.valid_until)}</TableCell>
                            <TableCell>
                                <StatusPill className={VERSION_STATUS_STYLES[version.status]}>{VERSION_STATUS_LABELS[version.status]}</StatusPill>
                            </TableCell>
                            <TableCell>
                                {version.status === "UPCOMING" && (
                                    <Can perm={PERMISSIONS.schedule.manage}>
                                        <DropdownMenu>
                                            <DropdownMenuTrigger asChild>
                                                <Button type="button" variant="ghost" size="icon" aria-label={`Aksi versi ${version.version_no}`}>
                                                    <MoreHorizontal aria-hidden className="size-4" />
                                                </Button>
                                            </DropdownMenuTrigger>
                                            <DropdownMenuContent align="end">
                                                <DropdownMenuItem asChild>
                                                    <Link to="/schedule/patterns/$id/versions/$versionId/edit" params={{ id: patternId, versionId: version.id }}>
                                                        Ubah Versi
                                                    </Link>
                                                </DropdownMenuItem>
                                                <DropdownMenuItem onSelect={() => setTarget(version)}>Batalkan Versi</DropdownMenuItem>
                                            </DropdownMenuContent>
                                        </DropdownMenu>
                                    </Can>
                                )}
                            </TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>

            <ConfirmDialog
                open={target !== null}
                onOpenChange={(open) => {
                    if (!open) close();
                }}
                title="Batalkan Versi"
                description={target ? `Versi ${target.version_no} tidak akan berlaku. Versi sebelumnya berlaku lagi tanpa batas akhir.` : ""}
                confirmLabel="Batalkan Versi"
                variant="destructive"
                isPending={cancel.isPending}
                confirmDisabled={reason.trim() === ""}
                onConfirm={async () => {
                    if (target) await cancel.mutateAsync({ versionId: target.id, reason: reason.trim() });
                }}
            >
                <div className="space-y-1.5">
                    <label htmlFor="version-cancel-reason" className="block text-xs font-bold text-muted-foreground">
                        Alasan
                    </label>
                    <Textarea id="version-cancel-reason" value={reason} maxLength={REASON_MAX} onChange={(event) => setReason(event.target.value)} />
                </div>
            </ConfirmDialog>
        </>
    );
}
