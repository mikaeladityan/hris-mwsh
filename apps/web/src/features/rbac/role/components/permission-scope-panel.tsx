import { Fragment } from "react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import type { PermissionScope } from "@/features/rbac/permission/permission-scopes";
import { Search } from "lucide-react";
import { cn } from "@/lib/utils";
import { STATIC_PERMISSION_META, scopeLevelOf, type PermissionMeta, type ScopeLevel } from "../permission-selection";
import { PermissionLevelControl } from "./permission-level-control";

export function PermissionScopePanel({
    scopes,
    selected,
    onToggle,
    onToggleScope,
    onScopeLevel,
    delegable,
    meta = STATIC_PERMISSION_META,
}: {
    scopes: readonly PermissionScope[];
    selected: ReadonlySet<string>;
    onToggle: (key: string) => void;
    onToggleScope: (keys: readonly string[]) => void;
    /** #111 BR2: apply an access level to the keys of one scope. */
    onScopeLevel: (keys: readonly string[], level: ScopeLevel) => void;
    /** #111 BR5: false for a key the actor cannot grant; the backend refuses it on save. */
    delegable: (key: string) => boolean;
    /** Level and retired state of each key, from the API items. */
    meta?: PermissionMeta;
}) {
    return (
        <div className="flex min-w-0 flex-col gap-4">
            {scopes.length === 0 && <div role="status" className="flex flex-col items-center gap-2 rounded-md border border-dashed border-border px-4 py-12 text-center">
                <Search className="size-6 text-muted-foreground" />
                <p className="text-sm font-bold text-foreground">Tidak ada izin yang cocok</p>
                <p className="text-xs text-muted-foreground">Ubah pencarian atau pilih Semua modul untuk melihat bagian lainnya.</p>
            </div>}
            {scopes.map((scope) => {
                const keys = scope.items.map((item) => item.key);
                const allOn = keys.length > 0 && keys.every((key) => selected.has(key));
                const someOn = keys.some((key) => selected.has(key));
                return (
                    <section key={scope.id} aria-label={scope.label} className="min-w-0 overflow-hidden rounded-md border border-border">
                        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 p-3">
                            <div className="min-w-0">
                                <h3 className="text-sm font-bold text-foreground">{scope.label}</h3>
                                <p className="text-[10px] text-muted-foreground">{scope.breadcrumb.join(" / ")}</p>
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                                <PermissionLevelControl scopeLabel={scope.label} level={scopeLevelOf(selected, keys, meta)} disabled={keys.length === 0} onChange={(level) => onScopeLevel(keys, level)} />
                                <span className="text-[10px] tabular-nums text-muted-foreground">{keys.filter((key) => selected.has(key)).length} / {keys.length} dipilih</span>
                                <Button type="button" variant="outline" size="sm" className="h-8 bg-card text-xs" aria-pressed={allOn} disabled={keys.length === 0} onClick={() => onToggleScope(keys)}>
                                    {allOn ? "Batalkan pilihan" : someOn ? "Pilih sisanya" : "Pilih semua"}
                                </Button>
                            </div>
                        </div>
                        {scope.description && <p className="border-b border-border bg-info/5 px-3 py-2 text-xs text-muted-foreground">{scope.description}</p>}
                        <div className="grid grid-cols-1 gap-2 p-3 lg:grid-cols-2">
                            {scope.items.map((item) => {
                                const id = `permission-scope-${item.key.replaceAll(":", "-")}`;
                                const retired = meta.retired(item.key);
                                // A retired key can be unticked, never ticked (BR29).
                                const locked = retired && !selected.has(item.key);
                                return (
                                    <Fragment key={item.key}>
                                        <div className={cn("flex min-w-0 items-start gap-3 rounded-md border p-3 transition-colors", selected.has(item.key) ? "border-primary/25 bg-primary/5" : "border-border bg-card hover:bg-muted/40")}>
                                            <Checkbox id={id} className="mt-0.5 shrink-0" checked={selected.has(item.key)} disabled={locked} onCheckedChange={() => onToggle(item.key)} />
                                            {/* Label shadcn defaults to flex-row; stack name, write note, and key vertically. */}
                                            <Label htmlFor={id} className="min-w-0 flex-1 cursor-pointer flex-col items-start gap-1 leading-relaxed">
                                                <span className="text-xs font-semibold text-foreground">{item.description}</span>
                                                {scope.writeDescription && item.key.endsWith(":write") && <span className="text-xs font-normal text-muted-foreground">{scope.writeDescription}</span>}
                                                <span className="break-all text-[10px] font-normal text-muted-foreground">{item.key}</span>
                                                {retired && <span className="rounded-full border border-warning/25 bg-warning/10 px-2 py-0.5 text-[9px] font-black uppercase tracking-widest text-warning">Tidak dipakai lagi</span>}
                                                {selected.has(item.key) && !delegable(item.key) && <span className="text-[10px] font-semibold text-destructive">Tidak bisa didelegasikan</span>}
                                            </Label>
                                        </div>
                                    </Fragment>
                                );
                            })}
                        </div>
                    </section>
                );
            })}
        </div>
    );
}
