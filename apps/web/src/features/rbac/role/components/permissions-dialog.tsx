import { useCallback, useEffect, useMemo, useState } from "react";
import { useAtomValue } from "jotai";
import { AlertTriangle, Copy, Loader2, Search, ShieldCheck, X } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Button } from "@/components/ui/button";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";
import { getPermissionScopes, searchPermissionScopes } from "@/features/rbac/permission/permission-scopes";
import { buildPermissionMeta, canDelegatePermission } from "../permission-selection";
import { usePermissionEditor } from "../use.permission-editor";
import { CopyRolePicker } from "./copy-role-picker";
import { PermissionChangeSummary } from "./permission-change-summary";
import { PermissionNavigation } from "./permission-navigation";
import { PermissionScopePanel } from "./permission-scope-panel";

/** Permission editor for a non-system Role. System Roles show "Akses penuh (otomatis)" in the sheet instead. */
export function PermissionsDialog({ open, onOpenChange, role, openCopyPicker = false }: {
    open: boolean;
    onOpenChange: (v: boolean) => void;
    role: ResponseRoleDTO | null;
    /** Open the "Salin dari Jabatan…" picker as soon as the editor is ready. */
    openCopyPicker?: boolean;
}) {
    const currentUser = useAtomValue(currentUserAtom);
    // #111 BR5: a key the actor does not hold is shown as blocked; the backend delegation rule decides on save.
    const { has, perms, isSuperAdmin } = usePermissions();
    const actorCanDelegate = useCallback((key: string) => canDelegatePermission(key, { has, perms, isSuperAdmin }), [has, perms, isSuperAdmin]);
    const editor = usePermissionEditor({ open, role, onSaved: () => onOpenChange(false), delegable: actorCanDelegate });
    const [copyOpen, setCopyOpen] = useState(false);
    const scopes = useMemo(() => getPermissionScopes(editor.catalog), [editor.catalog]);
    const shownKeys = useMemo(() => editor.catalog.map((item) => item.key), [editor.catalog]);
    const shownSelectedCount = editor.selected.size;
    const matchingScopes = useMemo(() => searchPermissionScopes(scopes, editor.search), [editor.search, scopes]);
    const visibleScopes = editor.activeScope === "all" ? matchingScopes : matchingScopes.filter((scope) => scope.id === editor.activeScope);
    const detail = editor.detail ?? role;
    const isOwnRole = !!role && currentUser?.role === role.slug;
    const manageKey = PERMISSIONS.system.roleManage;
    const isRemovingOwnManage = isOwnRole && detail?.position.is_system === false && detail.permissions.includes(manageKey) && !editor.selected.has(manageKey);
    // The key list is the API list (static and catalog keys); the actor must be able to delegate the key too (BR29, AC52).
    const meta = useMemo(() => buildPermissionMeta(editor.catalog), [editor.catalog]);
    const catalogKeys = useMemo(() => new Set(editor.catalog.map((item) => item.key)), [editor.catalog]);
    const delegable = (key: string) => catalogKeys.has(key) && actorCanDelegate(key);
    const descriptions = useMemo(() => new Map(editor.catalog.map((item) => [item.key, item.description])), [editor.catalog]);
    const describe = (key: string) => descriptions.get(key) ?? key;

    useEffect(() => {
        if (!open) {
            setCopyOpen(false);
            return;
        }
        if (openCopyPicker && editor.isInitialized) setCopyOpen(true);
    }, [editor.isInitialized, open, openCopyPicker]);

    return (
        <>
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="flex h-[90dvh] min-w-0 flex-col gap-0 overflow-hidden p-0 sm:max-w-5xl">
                <DialogHeader className="shrink-0 border-b border-border p-4 pr-12 text-left sm:p-5 sm:pr-12">
                    <div className="flex items-start gap-3">
                        <div className="shrink-0 rounded-md bg-primary/10 p-2.5"><ShieldCheck className="size-5 text-primary" /></div>
                        <div className="min-w-0 space-y-1">
                            <DialogTitle className="text-base font-bold text-foreground">Hak Akses — {role?.name}</DialogTitle>
                            <DialogDescription className="text-xs">Pilih modul, lalu centang izin yang dibutuhkan jabatan ini. Perubahan diterapkan setelah disimpan.</DialogDescription>
                        </div>
                    </div>
                </DialogHeader>

                <div className="min-h-0 flex-1 overflow-y-auto p-4 sm:flex sm:flex-col sm:overflow-hidden sm:p-5">
                    {isOwnRole && (
                        <div className="mb-3 flex shrink-0 items-start gap-2 rounded-md border border-warning/25 bg-warning/10 p-3 text-xs text-warning">
                            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                            <span>Anda sedang mengubah jabatan sendiri. Mencabut izin <strong>Kelola jabatan</strong> akan menghilangkan akses Anda setelah token diperbarui atau Anda login kembali.</span>
                        </div>
                    )}
                    {editor.copiedFrom && (
                        <div role="status" className="mb-3 flex shrink-0 items-start gap-2 rounded-md border border-info/25 bg-info/10 p-3 text-xs text-foreground">
                            <Copy className="mt-0.5 size-4 shrink-0 text-info" aria-hidden />
                            <span>Pilihan izin diganti dengan hak akses <strong>{editor.copiedFrom.name}</strong>. Periksa ringkasan perubahan di bawah, lalu simpan. Tekan Batal untuk membuang salinan.</span>
                        </div>
                    )}

                    <div className="mb-4 flex shrink-0 flex-col gap-3 sm:flex-row sm:items-center">
                        <InputGroup className="h-9 min-w-0 flex-1 bg-card">
                            <InputGroupAddon><Search className="size-4 text-muted-foreground" /></InputGroupAddon>
                            <InputGroupInput aria-label="Cari permission" value={editor.search} onChange={(event) => editor.setSearch(event.target.value)} placeholder="Cari modul atau izin akses..." className="h-9 text-xs" />
                            {editor.search && <InputGroupAddon align="inline-end"><Button type="button" variant="ghost" size="icon" className="size-7" aria-label="Hapus pencarian izin" onClick={() => editor.setSearch("")}><X className="size-3.5" /></Button></InputGroupAddon>}
                        </InputGroup>
                        <div className="flex shrink-0 flex-wrap items-center justify-between gap-2">
                            <span className="rounded-md bg-muted px-2 py-1.5 text-xs text-muted-foreground"><strong className="tabular-nums text-foreground">{shownSelectedCount}</strong> / {shownKeys.length} izin dipilih</span>
                            <CopyRolePicker
                                currentRoleId={role?.id ?? ""}
                                open={copyOpen}
                                onOpenChange={setCopyOpen}
                                onPick={(sourceId) => void editor.copyFrom(sourceId)}
                                disabled={!editor.isInitialized || editor.isError || editor.isCopying}
                                isCopying={editor.isCopying}
                            />
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Button type="button" variant="outline" size="sm" className="h-9 text-xs" disabled={editor.isLoading || editor.isError || shownKeys.length === 0} onClick={() => editor.toggleScope(shownKeys)}>
                                        {shownSelectedCount === shownKeys.length ? "Kosongkan semua" : "Pilih semua"}
                                    </Button>
                                </TooltipTrigger>
                                <TooltipContent side="top">Berlaku untuk seluruh katalog, termasuk izin di luar hasil pencarian</TooltipContent>
                            </Tooltip>
                        </div>
                    </div>

                    {editor.isError ? (
                        <div className="flex flex-1 flex-col items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
                            <AlertTriangle className="size-6 text-destructive" />
                            <p className="font-semibold text-foreground">Hak akses belum bisa dimuat</p>
                            <p className="text-xs">Coba muat ulang katalog dan data jabatan.</p>
                            <Button type="button" variant="outline" size="sm" onClick={editor.retry}>Coba lagi</Button>
                        </div>
                    ) : editor.isLoading ? (
                        <div role="status" className="flex flex-1 items-center justify-center gap-2 py-12 text-sm text-muted-foreground"><Loader2 className="size-4 animate-spin" />Memuat hak akses...</div>
                    ) : (
                        <div className="flex min-h-0 flex-1 flex-col gap-4 sm:flex-row sm:overflow-hidden">
                            <PermissionNavigation scopes={matchingScopes} selected={editor.selected} activeScope={editor.activeScope} onScopeChange={editor.setActiveScope} />
                            <div className="min-h-0 min-w-0 flex-1 sm:overflow-y-auto sm:pr-1">
                                <div className="flex min-w-0 flex-col gap-4">
                                    {visibleScopes.length === 0 && <PermissionScopePanel scopes={[]} selected={editor.selected} onToggle={editor.toggleKey} onToggleScope={editor.toggleScope} onScopeLevel={editor.setScopeLevel} delegable={delegable} meta={meta} />}
                                    {visibleScopes.map((scope) => {
                                        return (
                                            <PermissionScopePanel
                                                key={scope.id}
                                                scopes={[scope]}
                                                selected={editor.selected}
                                                onToggle={editor.toggleKey}
                                                onToggleScope={editor.toggleScope}
                                                onScopeLevel={editor.setScopeLevel}
                                                delegable={delegable}
                                                meta={meta}
                                            />
                                        );
                                    })}
                                </div>
                            </div>
                        </div>
                    )}
                </div>

                <div className="shrink-0 border-t border-border bg-muted/30 p-4 sm:px-5">
                    {editor.autoAdded.length > 0 && (
                        <p role="status" className="mb-3 rounded-md border border-info/25 bg-info/10 px-3 py-2 text-xs text-foreground">
                            Ditambahkan otomatis: {editor.autoAdded.map(describe).join(", ")}
                        </p>
                    )}
                    {editor.undelegableAdded.length > 0 && (
                        <p role="alert" className="mb-3 rounded-md border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-foreground">
                            Tidak bisa disimpan. Hapus hak akses yang tidak bisa didelegasikan: {editor.undelegableAdded.map(describe).join(", ")}
                        </p>
                    )}
                    <PermissionChangeSummary added={editor.diff.added} removed={editor.diff.removed} />

                    <DialogFooter className="mt-3 gap-2 sm:gap-2">
                        <Button variant="outline" size="sm" onClick={() => onOpenChange(false)}>Batal</Button>
                        {isRemovingOwnManage ? (
                            <ConfirmDialog
                                title="Konfirmasi Kehilangan Akses"
                                description="Anda akan kehilangan akses ke halaman ini setelah token diperbarui atau login kembali. Tetap simpan perubahan hak akses?"
                                confirmLabel="Tetap Simpan"
                                isPending={editor.updatePermissions.isPending}
                                onConfirm={editor.save}
                                trigger={<Button size="sm" className="bg-success font-bold text-success-foreground hover:bg-success/90" disabled={!editor.canSave}>{editor.updatePermissions.isPending ? "Menyimpan..." : "Simpan Hak Akses"}</Button>}
                            />
                        ) : (
                            <Button size="sm" className="bg-success font-bold text-success-foreground hover:bg-success/90" onClick={editor.save} disabled={!editor.canSave}>
                                {editor.updatePermissions.isPending ? "Menyimpan..." : "Simpan Hak Akses"}
                            </Button>
                        )}
                    </DialogFooter>
                </div>
            </DialogContent>
        </Dialog>
            <Dialog open={editor.pendingClear !== null} onOpenChange={(next) => { if (!next) editor.cancelClear(); }}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Hapus izin yang dibutuhkan</DialogTitle>
                        <DialogDescription>
                            {editor.pendingClear ? `${describe(editor.pendingClear.key)} dibutuhkan oleh izin berikut. Semuanya ikut dihapus.` : ""}
                        </DialogDescription>
                    </DialogHeader>
                    <ul className="flex flex-col gap-1 text-xs text-foreground">
                        {editor.pendingClear?.dependents.map((key) => <li key={key}>{describe(key)}</li>)}
                    </ul>
                    <DialogFooter className="gap-2 sm:gap-2">
                        <Button variant="outline" size="sm" onClick={editor.cancelClear}>Batal</Button>
                        <Button variant="destructive" size="sm" onClick={editor.confirmClear}>Hapus semuanya</Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
}
