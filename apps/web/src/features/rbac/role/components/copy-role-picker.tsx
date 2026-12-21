import { useMemo, useState } from "react";
import { Copy, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useDebounce } from "@/shared/hooks";
import { useDivisionTree } from "@/features/rbac/division/use.division";
import { collectActiveDivisionIds, filterCopyRoleOptions } from "../copy-role";
import { useRoles } from "../use.role";

/** "Salin dari Jabatan…": lists non-system Roles from active Divisions only while open. */
export function CopyRolePicker({ currentRoleId, open, onOpenChange, onPick, disabled, isCopying }: {
    currentRoleId: string;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    onPick: (roleId: string) => void;
    disabled: boolean;
    isCopying: boolean;
}) {
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const tree = useDivisionTree();
    const activeIds = useMemo(() => collectActiveDivisionIds(tree.tree), [tree.tree]);
    const roles = useRoles({ search: term || undefined, page: 1, take: 20 }, open);
    const options = useMemo(
        () => filterCopyRoleOptions(roles.data?.items ?? [], currentRoleId, activeIds),
        [roles.data?.items, currentRoleId, activeIds],
    );

    const change = (next: boolean) => {
        onOpenChange(next);
        if (!next) setSearch("");
    };

    const isLoading = roles.isLoading || tree.isLoading;
    const isError = roles.isError || tree.isError;

    return (
        <Popover open={open} onOpenChange={change}>
            <PopoverTrigger asChild>
                <Button type="button" variant="outline" size="sm" className="h-9 text-xs" disabled={disabled}>
                    {isCopying ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Copy className="size-4" aria-hidden />}
                    Salin dari Jabatan…
                </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-80 p-0">
                <Command shouldFilter={false}>
                    <CommandInput placeholder="Cari jabatan sumber..." value={search} onValueChange={setSearch} maxLength={100} />
                    <CommandList>
                        {isLoading ? (
                            <div role="status" className="flex items-center gap-2 p-3 text-xs text-muted-foreground">
                                <Loader2 className="size-3.5 animate-spin" aria-hidden />
                                Memuat jabatan...
                            </div>
                        ) : isError ? (
                            <p className="p-3 text-xs text-destructive">Daftar jabatan gagal dimuat.</p>
                        ) : (
                            <CommandEmpty>Jabatan tidak ditemukan.</CommandEmpty>
                        )}
                        {options.length > 0 && (
                            <CommandGroup heading="Salin hak akses dari">
                                {options.map((role) => (
                                    <CommandItem key={role.id} value={role.id} onSelect={() => { change(false); onPick(role.id); }}>
                                        <span className="min-w-0 flex-1 truncate text-xs font-bold text-foreground">{role.name}</span>
                                        <span className="shrink-0 text-[10px] tabular-nums text-muted-foreground">{role.permissions.length} izin</span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        )}
                    </CommandList>
                </Command>
            </PopoverContent>
        </Popover>
    );
}
