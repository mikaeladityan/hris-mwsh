import { useState } from "react";
import { MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseRbacAccountDTO, ResponseRoleDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCompanyAccessSlot, useRbacAccounts } from "@/features/rbac/account/use.account";
import { AccountAssignPicker, accountName } from "./account-assign-picker";
import { CompanyAccessDialog } from "./company-access-dialog";

// QueryRbacAccountSchema caps take at 100.
const MAX_ROWS = 100;

/** The badge text of an account row (ui.md → Company access dialog). */
function companyAccessLabel({ all, count }: NonNullable<ResponseRbacAccountDTO["company_access"]>): string {
    if (all) return "Semua perusahaan";
    return count > 0 ? `${count} perusahaan` : "Belum ada perusahaan";
}

/** Render inside `<Can perm={PERMISSIONS.system.accountAssign}>`. */
export function RoleAccountSection({ role }: { role: ResponseRoleDTO }) {
    // Without the all-key the list holds only accounts inside the company scope (AC-R2): an empty list names that cause.
    const canSeeAll = usePermissions().has(PERMISSIONS.company.accessAll);
    const [accessAccount, setAccessAccount] = useState<{ id: string; name: string } | null>(null);
    // The attempt lives here: the dialog unmounts when it closes, this section stays mounted (FS12).
    const accessSlot = useCompanyAccessSlot();
    const accounts = useRbacAccounts({ role_id: role.id, page: 1, take: MAX_ROWS }, true);
    const items = accounts.data?.items ?? [];
    const total = accounts.data?.total ?? role.account_count;
    const headingId = `role-accounts-${role.id}`;

    return (
        <section aria-labelledby={headingId} className="flex flex-col gap-2">
            <div className="flex items-center justify-between gap-2">
                <h3 id={headingId} className="text-[10px] font-extrabold uppercase text-muted-foreground">
                    Akun <span className="tabular-nums">({total})</span>
                </h3>
                <AccountAssignPicker role={role} />
            </div>
            {accounts.isLoading ? (
                <div role="status" aria-label="Memuat akun" className="flex flex-col gap-1.5">
                    <Skeleton className="h-10 w-full" />
                    <Skeleton className="h-10 w-full" />
                </div>
            ) : accounts.isError ? (
                <div className="flex items-center gap-2 text-xs text-destructive">
                    Daftar akun gagal dimuat.
                    <Button type="button" variant="link" size="sm" className="h-auto p-0 text-xs" onClick={() => void accounts.refetch()}>Coba lagi</Button>
                </div>
            ) : items.length === 0 ? (
                <p className="text-xs text-muted-foreground">
                    {canSeeAll ? "Belum ada akun di jabatan ini." : "Belum ada akun pada perusahaan Anda."}
                </p>
            ) : (
                <ul className="flex flex-col divide-y divide-border rounded-md border border-border">
                    {items.map((account) => (
                        <li key={account.id} className="flex min-w-0 items-center justify-between gap-2 px-3 py-2">
                            <div className="flex min-w-0 flex-col">
                                <span className="truncate text-sm font-bold text-foreground">{accountName(account)}</span>
                                <span className="truncate text-[11px] text-muted-foreground">{account.email}</span>
                            </div>
                            <div className="flex shrink-0 items-center gap-2">
                                {account.company_access && (
                                    <Badge variant="outline" className="text-[10px]">
                                        {companyAccessLabel(account.company_access)}
                                    </Badge>
                                )}
                                <Can perm={PERMISSIONS.system.accountAssign}>
                                    <DropdownMenu>
                                        <DropdownMenuTrigger asChild>
                                            <Button type="button" size="icon" variant="ghost" aria-label="Aksi">
                                                <MoreHorizontal className="size-4" aria-hidden />
                                            </Button>
                                        </DropdownMenuTrigger>
                                        <DropdownMenuContent align="end" className="w-48">
                                            <DropdownMenuItem onSelect={() => setAccessAccount({ id: account.id, name: accountName(account) })}>
                                                Akses Perusahaan
                                            </DropdownMenuItem>
                                        </DropdownMenuContent>
                                    </DropdownMenu>
                                </Can>
                            </div>
                        </li>
                    ))}
                </ul>
            )}
            {items.length > 0 && total > items.length && (
                <p className="text-[11px] tabular-nums text-muted-foreground">Menampilkan {items.length} dari {total} akun.</p>
            )}
            {accessAccount && <CompanyAccessDialog account={accessAccount} open slot={accessSlot} onClose={() => setAccessAccount(null)} />}
        </section>
    );
}
