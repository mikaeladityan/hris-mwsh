import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { Ellipsis, Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { usePermissions } from "@/features/auth/use.permissions";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { PERMISSIONS } from "@/shared/permissions";
import { selectionFingerprint } from "../account-link-run";
import { EMPLOYEE_LIST_TAKE, useEmployeeQuery, useEmployeeTableState } from "../use.employee";
import { useAccountLinkSelection } from "../use.employee-account-link-selection";
import { AccountLinkSelectionBar } from "./account-link-selection-bar";
import { EmployeeListColumns } from "./employee-list-columns";
import { EmployeeListFilters } from "./employee-list-filters";

const AddEmployeeLink = () => (
    <Can perm={PERMISSIONS.employee.manage}>
        <Button asChild>
            <Link to="/employee/new">
                <Plus aria-hidden className="size-4" /> Tambah Karyawan
            </Link>
        </Button>
    </Can>
);

/** The menu "Lainnya" (employee/ui.md): the entry to the import. Each item shows only for the holder of its key; no item hides the menu. */
function MoreMenu() {
    const { has, hasAny } = usePermissions();
    const canImport = has(PERMISSIONS.employee.import);
    const canSeeBatches = hasAny([PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove]);
    if (!canImport && !canSeeBatches) return null;
    return (
        <Popover>
            <PopoverTrigger asChild>
                <Button variant="outline" aria-label="Lainnya">
                    <Ellipsis aria-hidden className="size-4" /> Lainnya
                </Button>
            </PopoverTrigger>
            <PopoverContent align="end" aria-label="Aksi Lainnya" className="grid w-52 gap-1 p-2">
                {canImport && (
                    <Button asChild variant="ghost" size="sm" className="justify-start">
                        <Link to="/employee/import">Impor Karyawan</Link>
                    </Button>
                )}
                {canSeeBatches && (
                    <Button asChild variant="ghost" size="sm" className="justify-start">
                        <Link to="/employee/import/batches">Riwayat Impor</Link>
                    </Button>
                )}
            </PopoverContent>
        </Popover>
    );
}

/**
 * `/employee`: list report, paged, 25 rows (employee/ui.md; DS-F02). Title with the primary action, the filter row,
 * then the table. Search, filters, sort, and page live in the URL (FD04). The API scopes the rows to the company access list.
 */
export function EmployeeList() {
    usePageTitle("Daftar Karyawan");
    const table = useEmployeeTableState();
    const { items, total, isLoading, isFetching, isError, refetch } = useEmployeeQuery(table.queryParams);
    const { has } = usePermissions();
    const canManage = has(PERMISSIONS.employee.manage);
    const selection = useAccountLinkSelection(selectionFingerprint(table.queryParams));
    const { sortBy, sortOrder, company_id, status, division_id, location_id, account_state } = table.queryParams;
    const hasFilter = Boolean(table.search || company_id || status || division_id || location_id || account_state);
    const onlyAccountState = Boolean(account_state) && !(table.search || company_id || status || division_id || location_id);

    const columns = useMemo(
        () =>
            EmployeeListColumns({
                sortBy,
                sortOrder,
                // First click sorts ascending; a second click on the same column reverses it.
                onSort: (key) => {
                    const column = key as NonNullable<typeof sortBy>;
                    table.setSort(column, sortBy === key && sortOrder === "asc" ? "desc" : "asc");
                },
            }),
        // eslint-disable-next-line react-hooks/exhaustive-deps -- `table.setSort` is the only member of `table` used
        [sortBy, sortOrder, table.setSort],
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Daftar Karyawan</h1>
                <div className="flex items-center gap-2">
                    <MoreMenu />
                    <AddEmployeeLink />
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <EmployeeListFilters table={table} />
                    </div>

                    {canManage && <AccountLinkSelectionBar table={table} selection={selection} />}

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="karyawan" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : !isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">
                                    {onlyAccountState
                                        ? "Tidak ada karyawan dengan status akun ini."
                                        : hasFilter
                                          ? "Tidak ada karyawan yang cocok. Ubah pencarian atau filter."
                                          : "Belum ada karyawan."}
                                </p>
                                {!hasFilter && <AddEmployeeLink />}
                            </div>
                        ) : (
                            <DataTable
                                tableId="employee-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={table.page}
                                pageSize={table.take}
                                total={total}
                                pageLength={[EMPLOYEE_LIST_TAKE]}
                                onPageChange={table.setPage}
                                onPageSizeChange={() => undefined}
                                enableMultiSelect={canManage}
                                rowSelection={canManage ? selection.rowSelection : undefined}
                                onRowSelectionChange={canManage ? selection.onRowSelectionChange : undefined}
                                selectedCount={canManage ? selection.count : undefined}
                            />
                        )}
                        {isFetching && !isLoading ? <p className="mt-2 text-xs text-muted-foreground">Memperbarui data…</p> : null}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
