import { useMemo, useState } from "react";
import { useAtomValue } from "jotai";
import { Can } from "@/components/auth/can";
import { currentUserAtom, isActAsAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { ActAsStartConfirm } from "@/features/me/act-as/components/act-as-start-confirm";
import { ActAsTargetTable } from "@/features/me/act-as/components/act-as-target-table";
import { ActAsGrantDialog } from "@/features/user/act-as-grant/components/act-as-grant-dialog";
import { PERMISSIONS } from "@/shared/permissions";
import { FilterX, Plus, Search } from "lucide-react";
import { Card, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SelectFilter } from "@/components/ui/form/select";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { TableLoadError } from "@/components/table-load-error";
import { usePageTitle } from "@/components/providers/page-title";
import { useRoleOptions, useUserQuery, useUserTableState } from "../use.user";
import { STATUS_OPTIONS, USER_STATUS } from "../user.schema";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import { UserColumns, type UserRowAction } from "./table/columns";
import { CompanyFilter } from "./filter-bar";
import { CreateUserDialog } from "./dialogs/create";
import { EditProfileDialog } from "./dialogs/edit-profile";
import { ChangeRoleDialog } from "./dialogs/change-role";
import { ChangeStatusDialog } from "./dialogs/change-status";
import { UserAccessLinkIssue, UserAccessLinkVoid } from "./dialogs/access-link";
import { UserUsernameDialog } from "./dialogs/user-username-dialog";
import { HardDeleteDialog } from "./dialogs/hard-delete";
import { SuspendDialog } from "./dialogs/suspend";
import { UnsuspendDialog } from "./dialogs/unsuspend";

type ActiveAction = { user: ResponseUserListItemDTO; action: UserRowAction } | null;

/** Full view with `user:read`; otherwise the target view of act-as (BR13). The API guards decide (UX only). */
export function UserManagementPage() {
    const { has } = usePermissions();
    return has(PERMISSIONS.user.read) ? <UserFullView /> : <UserTargetView />;
}

type StartTarget = { id: string; email: string; name: string } | null;

const toStartTarget = ({ id, email, profile }: ResponseUserListItemDTO): NonNullable<StartTarget> => ({
    id,
    // An account with no email (BR43) shows an empty email in the act-as confirm.
    email: email ?? "",
    name: `${profile.first_name}${profile.last_name ? ` ${profile.last_name}` : ""}`,
});

function UserTargetView() {
    usePageTitle("Manajemen User");

    const table = useUserTableState();
    const [startTarget, setStartTarget] = useState<StartTarget>(null);

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                    Manajemen User
                </h1>
                <p className="text-sm text-muted-foreground">
                    Pilih akun untuk bekerja sebagai akun tersebut (act-as).
                </p>
            </div>
            <Card className="border-border rounded-md shadow-none">
                <CardContent className="p-4 md:p-6 space-y-4">
                    <div className="relative">
                        <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                        <Input
                            aria-label="Cari akun"
                            placeholder="Cari email atau nama..."
                            value={table.search}
                            onChange={(e) => table.setSearch(e.target.value)}
                            className="h-9 text-xs font-medium pl-9 bg-card"
                        />
                    </div>
                    <div className="border-t border-border pt-4">
                        <ActAsTargetTable
                            params={{ search: table.queryParams.search, page: table.page, take: table.take }}
                            onPageChange={table.setPage}
                            onPageSizeChange={table.setPageSize}
                            onStart={setStartTarget}
                        />
                    </div>
                </CardContent>
            </Card>
            {startTarget ? <ActAsStartConfirm target={startTarget} onClose={() => setStartTarget(null)} /> : null}
        </div>
    );
}

function UserFullView() {
    usePageTitle("Manajemen User");

    const table = useUserTableState();
    const { has } = usePermissions();
    const currentUser = useAtomValue(currentUserAtom);
    const isSystem = currentUser?.is_system === true;
    const currentUserId = currentUser?.id;
    // An act-as session never makes or voids a link (AA-BR10).
    const isActAs = useAtomValue(isActAsAtom);
    const { items, total, isLoading, isFetching, isError, refetch } = useUserQuery(table.queryParams);
    const { options: roleOptions, isLoading: rolesLoading } = useRoleOptions();

    const [createOpen, setCreateOpen] = useState(false);
    const [active, setActive] = useState<ActiveAction>(null);
    const closeAction = () => setActive(null);

    const columns = useMemo(
        () => UserColumns({ onAction: (user, action) => setActive({ user, action }), can: has, isSystem, currentUserId, isActAs }),
        [has, isSystem, currentUserId, isActAs],
    );

    const hasActiveFilters =
        Boolean(table.search) || Boolean(table.status) || Boolean(table.roleId) || Boolean(table.withoutCompany);

    const resetFilters = () => {
        table.setSearch("");
        table.setStatus(undefined);
        table.setRole(undefined);
        table.setWithoutCompany(undefined);
    };

    // AC1: an empty list with no filter means no account inside the company scope of the caller (DS-G06).
    const noAccountInScope = !isLoading && !isError && items.length === 0 && !hasActiveFilters;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between">
                <div className="flex flex-col gap-1">
                    <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                        Manajemen User
                    </h1>
                    <p className="text-sm text-muted-foreground">
                        Kelola akun, jabatan, status, dan password user HRIS.
                    </p>
                </div>
                <Can perm={PERMISSIONS.user.create}>
                    <Button onClick={() => setCreateOpen(true)}>
                        <Plus className="size-4" /> Tambah User
                    </Button>
                </Can>
            </div>

            <Card className="border-border rounded-md shadow-none">
                <CardContent className="p-4 md:p-6 space-y-4">
                    <div className="bg-muted/50 p-4 rounded-md border border-border space-y-3">
                        <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto_auto] md:items-center">
                            <div className="relative col-span-2 md:col-span-1">
                                <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                                <Input
                                    placeholder="Cari email atau nama..."
                                    value={table.search}
                                    onChange={(e) => table.setSearch(e.target.value)}
                                    className="h-9 text-xs font-medium pl-9 bg-card"
                                />
                            </div>
                            <SelectFilter
                                value={table.status ?? null}
                                onChange={(v) => table.setStatus(v as (typeof USER_STATUS)[number])}
                                onReset={() => table.setStatus(undefined)}
                                options={STATUS_OPTIONS}
                                placeholder="Semua Status"
                                className="min-w-[140px]"
                            />
                            <SelectFilter
                                value={table.roleId ?? null}
                                onChange={(v) => table.setRole(String(v))}
                                onReset={() => table.setRole(undefined)}
                                options={roleOptions}
                                isLoading={rolesLoading}
                                canSearching
                                placeholder="Semua Jabatan"
                                className="min-w-[140px]"
                            />
                            <CompanyFilter withoutCompany={table.withoutCompany} onChange={table.setWithoutCompany} />
                            {hasActiveFilters && (
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={resetFilters}
                                    className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground"
                                >
                                    <FilterX className="h-4 w-4 mr-2" /> Reset
                                </Button>
                            )}
                        </div>
                    </div>

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="user" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : noAccountInScope ? (
                            <p className="py-10 text-center text-sm text-muted-foreground">
                                Tidak ada user pada perusahaan Anda.
                            </p>
                        ) : (
                            <DataTable
                                tableId="user-management-list"
                                columns={columns}
                                data={items}
                                page={table.page}
                                pageSize={table.take}
                                total={total}
                                onPageChange={table.setPage}
                                onPageSizeChange={table.setPageSize}
                            />
                        )}
                        {isFetching && !isLoading ? (
                            <p className="text-xs text-muted-foreground mt-2">Memperbarui data…</p>
                        ) : null}
                    </div>
                </CardContent>
            </Card>

            <CreateUserDialog open={createOpen} onClose={() => setCreateOpen(false)} />

            {active?.action === "edit" ? (
                <EditProfileDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "role" ? (
                <ChangeRoleDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "status" ? (
                <ChangeStatusDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "link" ? <UserAccessLinkIssue user={active.user} onClose={closeAction} /> : null}
            {active?.action === "link-void" ? <UserAccessLinkVoid user={active.user} onClose={closeAction} /> : null}
            {active?.action === "username" ? (
                <UserUsernameDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "suspend" ? (
                <SuspendDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "unsuspend" ? (
                <UnsuspendDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "act-as" ? (
                <ActAsStartConfirm target={toStartTarget(active.user)} onClose={closeAction} />
            ) : null}
            {active?.action === "act-as-grant" ? (
                <ActAsGrantDialog user={active.user} open onClose={closeAction} />
            ) : null}
            {active?.action === "hard-delete" ? (
                <HardDeleteDialog user={active.user} open onClose={closeAction} />
            ) : null}
        </div>
    );
}
