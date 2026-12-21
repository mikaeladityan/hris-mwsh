import { useMemo } from "react";
import { Skeleton } from "@/components/ui/skeleton";
import { getPermissionScopes } from "@/features/rbac/permission/permission-scopes";
import { usePermissionCatalog } from "@/features/rbac/permission/use.permission";

export function PermissionSummary({ permissions }: { permissions: readonly string[] }) {
    const { all, isLoading } = usePermissionCatalog();
    const scopes = useMemo(() => {
        const held = new Set(permissions);
        return getPermissionScopes(all)
            .map((scope) => ({
                id: scope.id,
                label: scope.label,
                held: scope.items.filter((item) => held.has(item.key)).length,
                total: scope.items.length,
            }))
            .filter((scope) => scope.held > 0);
    }, [all, permissions]);

    if (permissions.length === 0) {
        return <p className="text-xs text-muted-foreground">Belum ada izin. Akun di jabatan ini belum bisa membuka modul apa pun.</p>;
    }
    return (
        <div className="flex flex-col gap-2">
            <p className="text-sm font-bold text-foreground"><span className="tabular-nums">{permissions.length}</span> izin aktif</p>
            {isLoading ? (
                <Skeleton className="h-6 w-full" />
            ) : (
                <ul aria-label="Ringkasan izin per modul" className="flex flex-wrap gap-1.5">
                    {scopes.map((scope) => (
                        <li key={scope.id} className="rounded-full border border-border bg-muted px-2 py-0.5 text-[10px] font-medium text-foreground">
                            {scope.label} <span className="tabular-nums text-muted-foreground">{scope.held}/{scope.total}</span>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
