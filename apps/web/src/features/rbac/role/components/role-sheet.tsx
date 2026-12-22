import { useState } from "react";
import { AlertTriangle, Copy, KeyRound, ShieldCheck, Trash2 } from "lucide-react";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { requireCompanyAll } from "@/features/rbac/rbac-access";
import { divisionPath, type DivisionNode } from "@/features/rbac/division/division-tree";
import { useActionRole, useRole } from "../use.role";
import { PermissionsDialog } from "./permissions-dialog";
import { PermissionSummary } from "./permission-summary";
import { RoleAccountSection } from "./role-account-section";

const LABEL = "text-[10px] font-extrabold uppercase text-muted-foreground";

export function RoleSheet({ tree, roleId, onClose }: {
    tree: readonly DivisionNode[];
    roleId: string | null;
    onClose: () => void;
}) {
    return (
        <Sheet open={roleId !== null} onOpenChange={(open) => { if (!open) onClose(); }}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {roleId && <RoleSheetBody key={roleId} roleId={roleId} tree={tree} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

function RoleSheetBody({ roleId, tree, onClose }: { roleId: string; tree: readonly DivisionNode[]; onClose: () => void }) {
    const { role, isLoading, isError, refetch } = useRole(roleId);
    const { remove } = useActionRole();
    const [editor, setEditor] = useState<{ open: boolean; copy: boolean }>({ open: false, copy: false });

    if (isLoading) {
        return (
            <div role="status" className="flex flex-col gap-3 p-4">
                <SheetHeader className="p-0">
                    <SheetTitle className="text-base font-bold text-foreground">Memuat jabatan…</SheetTitle>
                    <SheetDescription className="sr-only">Data jabatan sedang dimuat.</SheetDescription>
                </SheetHeader>
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-24 w-full" />
                <Skeleton className="h-32 w-full" />
            </div>
        );
    }
    if (isError || !role) {
        return (
            <div className="flex flex-col gap-3 p-4">
                <SheetHeader className="p-0">
                    <SheetTitle className="text-base font-bold text-foreground">Jabatan tidak bisa dimuat</SheetTitle>
                    <SheetDescription className="text-xs">Jabatan mungkin sudah dihapus, atau koneksi terputus.</SheetDescription>
                </SheetHeader>
                <Button type="button" variant="outline" size="sm" className="w-fit" onClick={() => void refetch()}>Coba lagi</Button>
            </div>
        );
    }

    const path = divisionPath(tree, role.division.id);
    const isSystem = role.position.is_system;
    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{role.name}</SheetTitle>
                <SheetDescription className="text-xs">{(path.length > 0 ? path : [role.division.name]).join(" / ")}</SheetDescription>
            </SheetHeader>
            <div className="flex flex-col gap-5 p-4">
                <dl className="grid grid-cols-2 gap-3 text-xs">
                    <div><dt className={LABEL}>Posisi</dt><dd className="font-bold text-foreground">{role.position.name}</dd></div>
                    <div><dt className={LABEL}>Rank</dt><dd className="font-mono font-bold tabular-nums text-foreground">{role.position.rank ?? "—"}</dd></div>
                    <div><dt className={LABEL}>Akun</dt><dd className="font-mono font-bold tabular-nums text-foreground">{role.account_count}</dd></div>
                    <div><dt className={LABEL}>Lintas divisi</dt><dd className="font-bold text-foreground">{role.position.is_cross_division ? "Ya" : "Tidak"}</dd></div>
                </dl>

                <section aria-labelledby={`role-access-${role.id}`} className="flex flex-col gap-2">
                    <h3 id={`role-access-${role.id}`} className={LABEL}>Hak akses</h3>
                    {isSystem ? (
                        <div className="flex flex-col gap-1.5">
                            <span className="inline-flex w-fit items-center gap-1 rounded-full border border-warning/25 bg-warning/10 px-2 py-0.5 text-[9px] font-black uppercase tracking-widest text-warning">
                                <ShieldCheck className="size-3" aria-hidden />
                                Akses penuh (otomatis)
                            </span>
                            <p className="text-xs text-muted-foreground">Jabatan sistem memakai semua izin secara otomatis. Daftar izin tidak dipakai.</p>
                        </div>
                    ) : (
                        <>
                            <PermissionSummary permissions={role.permissions} />
                            <Can allOf={requireCompanyAll(PERMISSIONS.system.roleManage)}>
                                <div className="flex flex-wrap gap-2">
                                    <Button type="button" size="sm" onClick={() => setEditor({ open: true, copy: false })}>
                                        <KeyRound className="size-4" aria-hidden />
                                        Atur hak akses
                                    </Button>
                                    <Button type="button" variant="outline" size="sm" onClick={() => setEditor({ open: true, copy: true })}>
                                        <Copy className="size-4" aria-hidden />
                                        Salin dari Jabatan…
                                    </Button>
                                </div>
                            </Can>
                        </>
                    )}
                </section>

                <Can
                    perm={PERMISSIONS.system.accountAssign}
                    fallback={
                        <p className="text-xs text-muted-foreground">
                            <span className="font-bold tabular-nums text-foreground">{role.account_count}</span> akun memegang jabatan ini.
                        </p>
                    }
                >
                    <RoleAccountSection role={role} />
                </Can>

                {!isSystem && (
                    <Can allOf={requireCompanyAll(PERMISSIONS.system.roleManage)}>
                        <section className="flex flex-col gap-2 border-t border-border pt-4">
                            <ConfirmDialog
                                title="Hapus Jabatan"
                                description={`Hapus jabatan "${role.name}"? Tindakan ini tidak bisa dibatalkan.`}
                                confirmLabel="Hapus"
                                variant="destructive"
                                onConfirm={async () => { await remove.mutateAsync(role.id); onClose(); }}
                                trigger={
                                    <Button type="button" variant="outline" size="sm" className="w-fit border-destructive/25 text-destructive hover:bg-destructive/10" disabled={role.account_count > 0}>
                                        <Trash2 className="size-4" aria-hidden />
                                        Hapus jabatan
                                    </Button>
                                }
                            />
                            {role.account_count > 0 && (
                                <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                                    <AlertTriangle className="size-3.5 text-warning" aria-hidden />
                                    Pindahkan semua akun ke jabatan lain sebelum menghapus.
                                </p>
                            )}
                        </section>
                    </Can>
                )}
            </div>
            {!isSystem && (
                <PermissionsDialog
                    open={editor.open}
                    onOpenChange={(open) => setEditor((current) => ({ ...current, open }))}
                    role={role}
                    openCopyPicker={editor.copy}
                />
            )}
        </>
    );
}
