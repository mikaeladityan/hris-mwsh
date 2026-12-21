import type { PermissionScope } from "@/features/rbac/permission/permission-scopes";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function PermissionNavigation({
    scopes,
    selected,
    activeScope,
    onScopeChange,
}: {
    scopes: readonly PermissionScope[];
    selected: ReadonlySet<string>;
    activeScope: string;
    onScopeChange: (scope: string) => void;
}) {
    return (
        <nav aria-label="Scope permission" className="flex shrink-0 gap-1 overflow-x-auto rounded-md border border-border bg-muted/30 p-2 sm:min-h-0 sm:w-56 sm:flex-col sm:overflow-y-auto">
            <Button type="button" variant="ghost" aria-pressed={activeScope === "all"} className={cn("h-auto shrink-0 justify-start px-3 py-2.5 text-xs", activeScope === "all" ? "bg-primary/10 font-bold text-primary" : "text-muted-foreground")} onClick={() => onScopeChange("all")}>Semua modul</Button>
            {scopes.map((scope) => (
                <Button key={scope.id} type="button" variant="ghost" aria-pressed={activeScope === scope.id} className={cn("h-auto shrink-0 justify-between gap-2 px-3 py-2.5 text-left text-xs sm:whitespace-normal", activeScope === scope.id ? "bg-primary/10 font-bold text-primary" : "text-muted-foreground")} onClick={() => onScopeChange(scope.id)}>
                    <span>{scope.label}</span>
                    <span className="shrink-0 rounded bg-card px-1.5 py-0.5 text-[10px] tabular-nums">{scope.items.filter((item) => selected.has(item.key)).length}/{scope.items.length}</span>
                </Button>
            ))}
        </nav>
    );
}
