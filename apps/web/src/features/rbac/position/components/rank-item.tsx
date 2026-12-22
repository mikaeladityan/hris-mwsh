import { useState } from "react";
import { useSortable } from "@dnd-kit/sortable";
import { GripVertical, Pencil, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { requireCompanyAll } from "@/features/rbac/rbac-access";
import { cn } from "@/lib/utils";
import type { ResponsePositionDTO } from "@/lib/contract-types";
import { useActionPosition, useFormPosition } from "../use.position";
import { PositionRenameDialog } from "./position-rename-dialog";

export function RankItem({ position, rank, canReorder }: {
    position: ResponsePositionDTO;
    rank: number;
    canReorder: boolean;
}) {
    const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({
        id: position.id,
        disabled: !canReorder,
    });
    const { update } = useFormPosition();
    const { remove } = useActionPosition();
    const [renameOpen, setRenameOpen] = useState(false);
    const switchId = `position-cross-${position.id}`;
    const inUse = position.role_count > 0;
    const style = {
        transform: transform ? `translate3d(${Math.round(transform.x)}px, ${Math.round(transform.y)}px, 0)` : undefined,
        transition,
    };

    return (
        <li
            ref={setNodeRef}
            style={style}
            className={cn(
                "relative flex flex-wrap items-center gap-3 rounded-md border bg-card p-3",
                isDragging ? "border-primary shadow-elevated" : "border-border",
            )}
        >
            {canReorder && (
                <Button
                    ref={setActivatorNodeRef}
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="cursor-grab touch-none active:cursor-grabbing"
                    aria-label={`Ubah urutan ${position.name}`}
                    {...attributes}
                    {...listeners}
                >
                    <GripVertical className="size-4" aria-hidden />
                </Button>
            )}
            <span className="w-8 text-center font-mono text-sm font-bold tabular-nums text-foreground">
                <span className="sr-only">Rank </span>{rank}
            </span>
            <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-bold text-foreground">{position.name}</p>
                <p className="text-[11px] text-muted-foreground tabular-nums">{position.role_count} jabatan memakai posisi ini</p>
            </div>
            {position.is_cross_division && (
                <span className="rounded-full border border-info/25 bg-info/10 px-2 py-0.5 text-[9px] font-black uppercase tracking-widest text-info">
                    Lintas divisi
                </span>
            )}
            <Can allOf={requireCompanyAll(PERMISSIONS.system.positionManage)}>
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-8 border-info/25 text-xs text-info hover:bg-info/10"
                    aria-label={`Ubah nama posisi ${position.name}`}
                    onClick={() => setRenameOpen(true)}
                >
                    <Pencil className="size-3.5" aria-hidden />
                    Ubah nama
                </Button>
                <PositionRenameDialog position={position} open={renameOpen} onOpenChange={setRenameOpen} />
                <div className="flex items-center gap-2">
                    <Switch
                        id={switchId}
                        checked={position.is_cross_division}
                        disabled={update.isPending}
                        onCheckedChange={(checked) => update.mutate({ id: position.id, body: { is_cross_division: checked } })}
                    />
                    <Label htmlFor={switchId} className="text-xs text-muted-foreground">Lintas divisi</Label>
                </div>
                {inUse ? (
                    <Tooltip>
                        <TooltipTrigger asChild>
                            <span tabIndex={0} className="rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                                <Button type="button" variant="outline" size="icon" disabled aria-label={`Hapus posisi ${position.name} tidak tersedia`}>
                                    <Trash2 className="size-4" aria-hidden />
                                </Button>
                            </span>
                        </TooltipTrigger>
                        <TooltipContent side="top">Posisi masih dipakai jabatan</TooltipContent>
                    </Tooltip>
                ) : (
                    <ConfirmDialog
                        title="Hapus Posisi"
                        description={`Hapus posisi "${position.name}"? Posisi yang sudah dihapus tidak bisa dikembalikan.`}
                        confirmLabel="Hapus"
                        variant="destructive"
                        onConfirm={async () => { await remove.mutateAsync(position.id); }}
                        trigger={
                            <Button
                                type="button"
                                variant="outline"
                                size="icon"
                                aria-label={`Hapus posisi ${position.name}`}
                                className="border-destructive/25 text-destructive hover:bg-destructive/10"
                            >
                                <Trash2 className="size-4" aria-hidden />
                            </Button>
                        }
                    />
                )}
            </Can>
        </li>
    );
}
