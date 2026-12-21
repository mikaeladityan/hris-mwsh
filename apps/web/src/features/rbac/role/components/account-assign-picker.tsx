import { useState } from "react";
import { Loader2, UserPlus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useDebounce } from "@/shared/hooks";
import type { ResponseRbacAccountDTO } from "@hris/shared/rbac/account/account.schema";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";
import { useActionRbacAccount, useRbacAccounts } from "@/features/rbac/account/use.account";

export const accountName = (account: Pick<ResponseRbacAccountDTO, "first_name" | "last_name">): string =>
    [account.first_name, account.last_name].filter(Boolean).join(" ");

/** "Assign Account": search accounts (GET /rbac/accounts?search=), then PATCH /rbac/accounts/:id/role. */
export function AccountAssignPicker({ role }: { role: ResponseRoleDTO }) {
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const accounts = useRbacAccounts({ search: term || undefined, page: 1, take: 20 }, open);
    const { assignRole } = useActionRbacAccount();
    const options = (accounts.data?.items ?? []).filter((account) => account.role.id !== role.id);

    const close = () => {
        setOpen(false);
        setSearch("");
    };
    // Success closes the picker. 403/409 keep it open; the hook shows the toast.
    const assign = (accountId: string) => {
        assignRole.mutate({ id: accountId, body: { role_id: role.id } }, { onSuccess: close });
    };

    return (
        <Popover open={open} onOpenChange={(next) => (next ? setOpen(true) : close())}>
            <PopoverTrigger asChild>
                <Button type="button" variant="outline" size="sm" className="h-8 text-xs" disabled={assignRole.isPending}>
                    {assignRole.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <UserPlus className="size-4" aria-hidden />}
                    Assign Account
                </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-80 p-0">
                <Command shouldFilter={false}>
                    <CommandInput placeholder="Cari email atau nama akun..." value={search} onValueChange={setSearch} maxLength={100} />
                    <CommandList>
                        {accounts.isLoading ? (
                            <div role="status" className="flex items-center gap-2 p-3 text-xs text-muted-foreground">
                                <Loader2 className="size-3.5 animate-spin" aria-hidden />
                                Memuat akun...
                            </div>
                        ) : accounts.isError ? (
                            <p className="p-3 text-xs text-destructive">Daftar akun gagal dimuat.</p>
                        ) : (
                            <CommandEmpty>Akun tidak ditemukan.</CommandEmpty>
                        )}
                        {options.length > 0 && (
                            <CommandGroup heading={`Pindahkan ke ${role.name}`}>
                                {options.map((account) => (
                                    <CommandItem key={account.id} value={account.id} disabled={assignRole.isPending} onSelect={() => assign(account.id)}>
                                        <div className="flex min-w-0 flex-col">
                                            <span className="truncate text-xs font-bold text-foreground">{accountName(account)}</span>
                                            <span className="truncate text-[10px] text-muted-foreground">{account.email} · {account.role.name}</span>
                                        </div>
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
