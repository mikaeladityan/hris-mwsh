import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, EyeOff, FolderPlus, Save, Trash2 } from "lucide-react";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectFilter } from "@/components/ui/form/select";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { requireCompanyAll } from "@/features/rbac/rbac-access";
import { RequestDivisionSchema } from "@hris/shared/rbac/division/division.schema";
import { PositionPicker } from "@/features/rbac/position/components/position-picker";
import { useFormRole } from "@/features/rbac/role/use.role";
import { divisionPath, findDivision, sortRoles, validParentOptions, type DivisionNode } from "../division-tree";
import { useActionDivision, useFormDivision } from "../use.division";
import { DivisionCreateDialog } from "./division-create-dialog";
import { RoleList } from "./org-chart-node";

const SYSTEM_DIVISION_SLUG = "system";
const NO_MATCH: ReadonlySet<string> = new Set();
const LABEL = "text-[10px] font-extrabold uppercase text-muted-foreground";

export function DivisionSheet({ tree, divisionId, onClose, onSelectRole }: {
    tree: readonly DivisionNode[];
    divisionId: string | null;
    onClose: () => void;
    onSelectRole: (roleId: string) => void;
}) {
    const node = divisionId ? findDivision(tree, divisionId) : undefined;
    return (
        <Sheet open={node !== undefined} onOpenChange={(open) => { if (!open) onClose(); }}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {node && <DivisionSheetBody key={node.id} node={node} tree={tree} onClose={onClose} onSelectRole={onSelectRole} />}
            </SheetContent>
        </Sheet>
    );
}

function DivisionSheetBody({ node, tree, onClose, onSelectRole }: {
    node: DivisionNode;
    tree: readonly DivisionNode[];
    onClose: () => void;
    onSelectRole: (roleId: string) => void;
}) {
    const { update } = useFormDivision();
    const { hide, hardDelete } = useActionDivision();
    const { create: createRole } = useFormRole();
    const [name, setName] = useState(node.name);
    const [parentId, setParentId] = useState<string | null>(node.parent_id);
    const [formError, setFormError] = useState<string | null>(null);
    const [subOpen, setSubOpen] = useState(false);

    // A refetched tree (after save) resets the form to the stored values.
    useEffect(() => {
        setName(node.name);
        setParentId(node.parent_id);
    }, [node.name, node.parent_id]);

    const path = useMemo(() => divisionPath(tree, node.id), [tree, node.id]);
    const parentOptions = useMemo(() => validParentOptions(tree, node.id), [tree, node.id]);
    const roles = useMemo(() => sortRoles(node.roles), [node.roles]);
    const usedPositionIds = useMemo(() => new Set(node.roles.map((role) => role.position.id)), [node.roles]);

    const isSystem = node.slug === SYSTEM_DIVISION_SLUG;
    const hasAccounts = node.roles.some((role) => role.account_count > 0);
    const canHide = !isSystem && node.children.length === 0 && !hasAccounts;
    const canDelete = !isSystem && node.children.length === 0 && node.roles.length === 0;
    const nameChanged = name.trim() !== node.name;
    const parentChanged = parentId !== node.parent_id;
    const parentLabel = parentOptions.find((option) => option.value === node.parent_id)?.label ?? "Tanpa induk (divisi puncak)";

    const save = () => {
        const parsed = RequestDivisionSchema.partial().safeParse({
            ...(nameChanged ? { name } : {}),
            ...(parentChanged ? { parent_id: parentId } : {}),
        });
        if (!parsed.success) {
            setFormError(parsed.error.issues[0]?.message ?? "Data divisi tidak valid");
            return;
        }
        setFormError(null);
        update.mutate({ id: node.id, body: parsed.data });
    };

    const addRole = async (positionId: string) => {
        try {
            const role = await createRole.mutateAsync({ division_id: node.id, position_id: positionId });
            onSelectRole(role.id);
        } catch {
            // useFormRole shows the API error (duplicate pair, hidden Division) as a toast.
        }
    };

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{node.name}</SheetTitle>
                <SheetDescription className="text-xs">{path.join(" / ")}</SheetDescription>
            </SheetHeader>
            <div className="flex flex-col gap-5 p-4">
                <section aria-labelledby={`division-profile-${node.id}`} className="flex flex-col gap-3">
                    <h3 id={`division-profile-${node.id}`} className={LABEL}>Profil divisi</h3>
                    <Can
                        allOf={requireCompanyAll(PERMISSIONS.system.divisionManage)}
                        fallback={
                            <dl className="grid gap-2 text-xs">
                                <div><dt className={LABEL}>Nama</dt><dd className="font-bold text-foreground">{node.name}</dd></div>
                                <div><dt className={LABEL}>Induk</dt><dd className="text-foreground">{parentLabel}</dd></div>
                            </dl>
                        }
                    >
                        <div className="flex flex-col gap-1.5">
                            <Label htmlFor={`division-name-${node.id}`} className={LABEL}>Nama divisi</Label>
                            <Input
                                id={`division-name-${node.id}`}
                                value={name}
                                maxLength={100}
                                aria-invalid={formError !== null}
                                className="h-9 text-sm"
                                onChange={(event) => setName(event.target.value)}
                            />
                        </div>
                        <div className="flex flex-col gap-1.5">
                            <Label htmlFor={`division-parent-${node.id}`} className={LABEL}>Induk</Label>
                            <SelectFilter
                                id={`division-parent-${node.id}`}
                                aria-label="Induk divisi"
                                value={parentId}
                                options={parentOptions}
                                placeholder="Tanpa induk (divisi puncak)"
                                canSearching
                                disabled={isSystem}
                                onChange={(value) => setParentId(String(value))}
                                onReset={() => setParentId(null)}
                            />
                            <p className="text-[11px] text-muted-foreground">
                                {isSystem ? "Divisi System tidak bisa dipindah." : "Divisi ini dan sub-divisinya tidak muncul sebagai pilihan induk."}
                            </p>
                        </div>
                        {formError && <p className="text-[11px] text-destructive">{formError}</p>}
                        <Button type="button" variant="success" size="sm" className="w-fit" disabled={(!nameChanged && !parentChanged) || update.isPending} onClick={save}>
                            <Save className="size-4" aria-hidden />
                            {update.isPending ? "Menyimpan..." : "Simpan perubahan"}
                        </Button>
                    </Can>
                </section>

                <section aria-labelledby={`division-roles-${node.id}`} className="flex flex-col gap-2">
                    <div className="flex items-center justify-between">
                        <h3 id={`division-roles-${node.id}`} className={LABEL}>Jabatan</h3>
                        <span className="text-[10px] tabular-nums text-muted-foreground">{node.roles.length} jabatan</span>
                    </div>
                    <div className="rounded-md border border-border p-1">
                        <RoleList roles={roles} selectedId={null} matchedRoleIds={NO_MATCH} onSelectRole={onSelectRole} />
                    </div>
                    <Can allOf={requireCompanyAll(PERMISSIONS.system.roleManage)}>
                        <PositionPicker excludeIds={usedPositionIds} disabled={createRole.isPending} onPick={addRole} />
                        <p className="text-[11px] text-muted-foreground">Pilih posisi yang sudah ada, atau ketik nama baru untuk membuat posisi.</p>
                    </Can>
                </section>

                <Can allOf={requireCompanyAll(PERMISSIONS.system.divisionManage)}>
                    <section aria-labelledby={`division-actions-${node.id}`} className="flex flex-col gap-2 border-t border-border pt-4">
                        <h3 id={`division-actions-${node.id}`} className={LABEL}>Aksi</h3>
                        <div className="flex flex-wrap gap-2">
                            <Button type="button" variant="outline" size="sm" onClick={() => setSubOpen(true)}>
                                <FolderPlus className="size-4" aria-hidden />
                                Tambah sub-divisi
                            </Button>
                            {!isSystem && (
                                <>
                                    <ConfirmDialog
                                        title="Sembunyikan Divisi"
                                        description={`Sembunyikan divisi "${node.name}"? Divisi hilang dari bagan dan dari pilihan jabatan.`}
                                        confirmLabel="Sembunyikan"
                                        onConfirm={async () => { await hide.mutateAsync(node.id); onClose(); }}
                                        trigger={
                                            <Button type="button" variant="outline" size="sm" disabled={!canHide}>
                                                <EyeOff className="size-4" aria-hidden />
                                                Sembunyikan
                                            </Button>
                                        }
                                    />
                                    <ConfirmDialog
                                        title="Hapus Divisi"
                                        description={`Hapus permanen divisi "${node.name}"? Tindakan ini tidak bisa dibatalkan.`}
                                        confirmLabel="Hapus permanen"
                                        variant="destructive"
                                        onConfirm={async () => { await hardDelete.mutateAsync(node.id); onClose(); }}
                                        trigger={
                                            <Button type="button" variant="outline" size="sm" className="border-destructive/25 text-destructive hover:bg-destructive/10" disabled={!canDelete}>
                                                <Trash2 className="size-4" aria-hidden />
                                                Hapus permanen
                                            </Button>
                                        }
                                    />
                                </>
                            )}
                        </div>
                        {!isSystem && (!canHide || !canDelete) && (
                            <p className="flex items-start gap-1.5 text-[11px] text-muted-foreground">
                                <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden />
                                <span>
                                    {!canHide && "Sembunyikan butuh divisi tanpa sub-divisi dan tanpa akun di jabatannya. "}
                                    {!canDelete && "Hapus permanen butuh divisi tanpa sub-divisi dan tanpa jabatan."}
                                </span>
                            </p>
                        )}
                    </section>
                    <DivisionCreateDialog open={subOpen} onOpenChange={setSubOpen} parent={{ id: node.id, name: node.name }} />
                </Can>
            </div>
        </>
    );
}
