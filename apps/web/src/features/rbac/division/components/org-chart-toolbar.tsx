import { Link } from "@tanstack/react-router";
import { ChevronDown, ChevronsDownUp, ChevronsUpDown, Plus, Search, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { usePermissions } from "@/features/auth/use.permissions";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { requireCompanyAll } from "@/features/rbac/rbac-access";

const IMPORT_ITEMS = [
    { key: PERMISSIONS.system.divisionManage, target: "divisions", label: "Impor Divisi" },
    { key: PERMISSIONS.system.positionManage, target: "positions", label: "Impor Posisi" },
] as const;

/**
 * The secondary action "Impor CSV" (`rbac/ui.md` → Import, BR12, AC17). It needs `company:access:all`, and each item needs
 * its own manage key, so the menu holds only the lists the actor may import. UX only; the API decides.
 */
function ImportMenu() {
    const { has } = usePermissions();
    const items = IMPORT_ITEMS.filter((item) => has(item.key));
    if (!has(PERMISSIONS.company.accessAll) || items.length === 0) return null;
    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button type="button" variant="outline" size="sm" className="h-9 text-xs">
                    Impor CSV
                    <ChevronDown className="size-4" aria-hidden />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {items.map((item) => (
                    <DropdownMenuItem key={item.target} asChild>
                        <Link to="/settings/import/$target" params={{ target: item.target }}>
                            {item.label}
                        </Link>
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

export function OrgChartToolbar({ search, onSearchChange, canSearchAccounts, allCollapsed, collapseDisabled, onToggleCollapseAll, onCreateRoot }: {
    search: string;
    onSearchChange: (value: string) => void;
    canSearchAccounts: boolean;
    allCollapsed: boolean;
    collapseDisabled: boolean;
    onToggleCollapseAll: () => void;
    onCreateRoot: () => void;
}) {
    return (
        <div className="flex flex-col gap-3 rounded-md border border-border bg-muted/50 p-3 md:flex-row md:items-center md:justify-between">
            <InputGroup className="h-9 w-full bg-card md:w-80">
                <InputGroupAddon><Search className="size-4 text-muted-foreground" aria-hidden /></InputGroupAddon>
                <InputGroupInput
                    aria-label={canSearchAccounts ? "Cari divisi, jabatan, atau akun" : "Cari divisi atau jabatan"}
                    placeholder={canSearchAccounts ? "Cari divisi, jabatan, atau akun..." : "Cari divisi atau jabatan..."}
                    value={search}
                    maxLength={100}
                    className="h-9 text-xs"
                    onChange={(event) => onSearchChange(event.target.value)}
                />
                {search && (
                    <InputGroupAddon align="inline-end">
                        <Button type="button" variant="ghost" size="icon" className="size-7" aria-label="Hapus pencarian" onClick={() => onSearchChange("")}>
                            <X className="size-3.5" aria-hidden />
                        </Button>
                    </InputGroupAddon>
                )}
            </InputGroup>
            <div className="flex flex-wrap items-center gap-2">
                <Button type="button" variant="outline" size="sm" className="h-9 text-xs" disabled={collapseDisabled} onClick={onToggleCollapseAll}>
                    {allCollapsed ? <ChevronsUpDown className="size-4" aria-hidden /> : <ChevronsDownUp className="size-4" aria-hidden />}
                    {allCollapsed ? "Buka semua" : "Lipat semua"}
                </Button>
                <ImportMenu />
                <Can allOf={requireCompanyAll(PERMISSIONS.system.divisionManage)}>
                    <Button type="button" size="sm" className="h-9 text-xs" onClick={onCreateRoot}>
                        <Plus className="size-4" aria-hidden />
                        Divisi puncak
                    </Button>
                </Can>
            </div>
        </div>
    );
}
