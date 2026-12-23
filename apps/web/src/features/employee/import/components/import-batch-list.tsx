import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryEmployeeImportBatchDTO } from "@hris/shared/employee/employee-import-query.schema";
import { EMPLOYEE_IMPORT_TAKE, useImportBatchList } from "../use.import";
import { ImportBatchColumns } from "./import-batch-columns";
import { ImportBatchFilters } from "./import-batch-filters";

type Props = {
    /** The validated URL search of the route: filters, page, and sort live in the URL (FD04). */
    search: QueryEmployeeImportBatchDTO;
    onSearchChange: (patch: Partial<QueryEmployeeImportBatchDTO>) => void;
};

/**
 * `/employee/import/batches`: list report, paged, 25 rows (employee/ui.md → Import batches; DS-F02). Title with the
 * link to the wizard, the filter row, then the table. A holder of either import key reads the batches in the company scope.
 */
export function ImportBatchList({ search, onSearchChange }: Props) {
    usePageTitle("Riwayat Impor");
    const { has } = usePermissions();
    const canImport = has(PERMISSIONS.employee.import);

    const params = useMemo<QueryEmployeeImportBatchDTO>(
        () => ({ ...search, page: search.page ?? 1, take: search.take ?? EMPLOYEE_IMPORT_TAKE }),
        [search],
    );
    const { data, isLoading, isFetching, isError, refetch } = useImportBatchList(params);
    const items = data?.items ?? [];
    const { sortBy, sortOrder } = params;
    const hasFilter = Boolean(params.status || params.uploader);

    const columns = useMemo(
        () =>
            ImportBatchColumns({
                sortBy,
                sortOrder,
                // First click sorts ascending; a second click on the same column reverses it.
                onSort: (key) => {
                    const column = key as NonNullable<typeof sortBy>;
                    onSearchChange({ sortBy: column, sortOrder: sortBy === key && sortOrder === "asc" ? "desc" : "asc", page: 1 });
                },
            }),
        // eslint-disable-next-line react-hooks/exhaustive-deps -- `onSearchChange` changes with the route, not with the data
        [sortBy, sortOrder],
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Riwayat Impor</h1>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <ImportBatchFilters search={params} onSearchChange={onSearchChange} />
                    </div>

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="batch impor" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : !isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">
                                    {hasFilter ? "Tidak ada batch yang cocok dengan filter." : "Belum ada impor."}
                                </p>
                                {!hasFilter && canImport && (
                                    <Button asChild>
                                        <Link to="/employee/import">Impor Karyawan</Link>
                                    </Button>
                                )}
                            </div>
                        ) : (
                            <DataTable
                                tableId="employee-import-batches"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={params.page ?? 1}
                                pageSize={params.take ?? EMPLOYEE_IMPORT_TAKE}
                                total={data?.total ?? 0}
                                pageLength={[EMPLOYEE_IMPORT_TAKE]}
                                onPageChange={(page) => onSearchChange({ page })}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                        {isFetching && !isLoading ? <p className="mt-2 text-xs text-muted-foreground">Memperbarui data…</p> : null}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
