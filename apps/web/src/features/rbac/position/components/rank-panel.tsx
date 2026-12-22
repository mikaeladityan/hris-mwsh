import { useMemo, useState } from "react";
import {
    closestCenter,
    DndContext,
    KeyboardSensor,
    PointerSensor,
    useSensor,
    useSensors,
    type Announcements,
    type DragEndEvent,
    type UniqueIdentifier,
} from "@dnd-kit/core";
import { SortableContext, sortableKeyboardCoordinates, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { AlertTriangle, Plus, RotateCcw, Save } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { RequestPositionSchema } from "@hris/shared/rbac/position/position.schema";
import { requireCompanyAll, type RbacAccess } from "@/features/rbac/rbac-access";
import { apiErrorCode, POSITION_ORDER_STALE } from "@/features/rbac/rbac-error";
import { isOrderChanged, moveRank, orderByIds, orderPayload } from "../rank-order";
import { useActionPositionOrder, useFormPosition, usePositions } from "../use.position";
import { RankItem } from "./rank-item";

const KEYBOARD_HELP = "Tekan Spasi untuk mengangkat posisi. Pakai panah atas atau bawah untuk memindah. Tekan Spasi lagi untuk melepas, atau Escape untuk batal.";

export function RankPanel({ access }: { access: RbacAccess }) {
    const { positions, isLoading, isError, refetch } = usePositions();
    const { create } = useFormPosition();
    const { saveOrder } = useActionPositionOrder();
    const [draftIds, setDraftIds] = useState<string[] | null>(null);
    const [name, setName] = useState("");
    const [nameError, setNameError] = useState<string | null>(null);

    const items = useMemo(() => orderByIds(positions, draftIds), [positions, draftIds]);
    const dirty = isOrderChanged(positions, items);
    const sensors = useSensors(
        useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
        useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
    );

    const announcements = useMemo<Announcements>(() => {
        const nameOf = (id: UniqueIdentifier) => items.find((item) => item.id === String(id))?.name ?? "";
        const rankOf = (id: UniqueIdentifier) => items.findIndex((item) => item.id === String(id)) + 1;
        return {
            onDragStart: ({ active }) => `Posisi ${nameOf(active.id)} diangkat dari rank ${rankOf(active.id)}.`,
            onDragOver: ({ active, over }) => (over ? `Posisi ${nameOf(active.id)} berada di rank ${rankOf(over.id)}.` : `Posisi ${nameOf(active.id)} di luar daftar.`),
            onDragEnd: ({ active, over }) => (over ? `Posisi ${nameOf(active.id)} dilepas di rank ${rankOf(over.id)}.` : `Posisi ${nameOf(active.id)} dilepas.`),
            onDragCancel: ({ active }) => `Pemindahan posisi ${nameOf(active.id)} dibatalkan.`,
        };
    }, [items]);

    const onDragEnd = ({ active, over }: DragEndEvent) => {
        if (!over) return;
        setDraftIds(moveRank(items.map((item) => item.id), String(active.id), String(over.id)));
    };

    const submitCreate = () => {
        const parsed = RequestPositionSchema.safeParse({ name });
        if (!parsed.success) {
            setNameError(parsed.error.issues[0]?.message ?? "Nama posisi tidak valid");
            return;
        }
        setNameError(null);
        create.mutate(parsed.data, { onSuccess: () => setName("") });
    };

    // A stale order (409) closes the confirmation and drops the draft; the hook already
    // shows the toast and reloads the list. Other errors keep the confirmation open.
    const confirmSave = async () => {
        try {
            await saveOrder.mutateAsync(orderPayload(items));
            setDraftIds(null);
        } catch (error) {
            if (apiErrorCode(error) === POSITION_ORDER_STALE) {
                setDraftIds(null);
                return;
            }
            throw error;
        }
    };

    return (
        <Card className="rounded-md border-border shadow-none">
            <CardContent className="flex flex-col gap-4 p-4 md:p-6">
                <div className="flex flex-col gap-3 rounded-md border border-border bg-muted/50 p-4 md:flex-row md:items-start md:justify-between">
                    <div className="min-w-0 space-y-1">
                        <p className="text-sm font-bold text-foreground">Urutan rank posisi</p>
                        <p className="text-xs text-muted-foreground">
                            Rank 1 adalah posisi tertinggi. Seret baris dengan pegangan, atau fokus ke pegangan lalu pakai keyboard.
                        </p>
                    </div>
                    <Can anyOf={[PERMISSIONS.system.positionManage, PERMISSIONS.system.roleManage]} allOf={[PERMISSIONS.company.accessAll]}>
                        <div className="flex w-full flex-col gap-1 md:w-80">
                            <div className="flex gap-2">
                                <InputGroup className="h-9 flex-1 bg-card">
                                    <InputGroupInput
                                        aria-label="Nama posisi baru"
                                        aria-invalid={nameError !== null}
                                        value={name}
                                        maxLength={100}
                                        placeholder="Nama posisi baru"
                                        className="h-9 text-xs"
                                        onChange={(event) => setName(event.target.value)}
                                        onKeyDown={(event) => {
                                             if (event.key !== "Enter") return;
                                             event.preventDefault();
                                             submitCreate();
                                        }}
                                    />
                                </InputGroup>
                                <Button type="button" size="sm" className="h-9" disabled={create.isPending} onClick={submitCreate}>
                                    <Plus className="size-4" aria-hidden />
                                    Tambah
                                </Button>
                            </div>
                            {nameError && <p className="text-[11px] text-destructive">{nameError}</p>}
                        </div>
                    </Can>
                </div>

                {isError ? (
                    <div className="flex flex-col items-center gap-2 rounded-md border border-dashed border-border py-10 text-center text-sm text-muted-foreground">
                        <AlertTriangle className="size-6 text-destructive" aria-hidden />
                        <p className="font-semibold text-foreground">Daftar posisi belum bisa dimuat</p>
                        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>Coba lagi</Button>
                    </div>
                ) : isLoading ? (
                    <div role="status" aria-label="Memuat posisi" className="flex flex-col gap-2">
                        {[0, 1, 2, 3].map((row) => <Skeleton key={row} className="h-14 w-full rounded-md" />)}
                    </div>
                ) : items.length === 0 ? (
                    <p className="rounded-md border border-dashed border-border py-10 text-center text-sm text-muted-foreground">
                        Belum ada posisi. Tambahkan posisi pertama di atas.
                    </p>
                ) : (
                    <DndContext
                        sensors={sensors}
                        collisionDetection={closestCenter}
                        onDragEnd={onDragEnd}
                        accessibility={{ announcements, screenReaderInstructions: { draggable: KEYBOARD_HELP } }}
                    >
                        <SortableContext items={items.map((item) => item.id)} strategy={verticalListSortingStrategy}>
                            <ol aria-label="Daftar posisi menurut rank" className="flex flex-col gap-2">
                                {items.map((position, index) => (
                                    <RankItem key={position.id} position={position} rank={index + 1} canReorder={access.canManagePosition} />
                                ))}
                            </ol>
                        </SortableContext>
                    </DndContext>
                )}

                {dirty && (
                    <p className="flex items-center gap-1.5 text-xs font-medium text-warning">
                        <AlertTriangle className="size-3.5" aria-hidden />
                        Urutan berubah dan belum disimpan.
                    </p>
                )}

                <Can allOf={requireCompanyAll(PERMISSIONS.system.positionManage)}>
                    <div className="flex flex-wrap justify-end gap-2">
                        <Button type="button" variant="outline" size="sm" disabled={!dirty || saveOrder.isPending} onClick={() => setDraftIds(null)}>
                            <RotateCcw className="size-4" aria-hidden />
                            Batalkan
                        </Button>
                        <ConfirmDialog
                            title="Simpan urutan rank"
                            description="Urutan rank memengaruhi wewenang approval."
                            confirmLabel="Simpan urutan"
                            isPending={saveOrder.isPending}
                            onConfirm={confirmSave}
                            trigger={
                                <Button type="button" variant="success" size="sm" disabled={!dirty || saveOrder.isPending}>
                                    <Save className="size-4" aria-hidden />
                                    Simpan urutan
                                </Button>
                            }
                        />
                    </div>
                </Can>
            </CardContent>
        </Card>
    );
}
