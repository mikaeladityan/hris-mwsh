import { useMemo } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { EXPIRING_PAGE_SIZE } from "@hris/shared/organization/expiring-query.schema";
import { useExpiringContracts, useExpiringTableState } from "../use.organization";
import { ExpiringListColumns } from "./expiring-list-columns";
import { ExpiringListFilters } from "./expiring-list-filters";

/**
 * `/organization/contracts/expiring`: list report, paged, 25 rows (organization/ui.md; DS-F02). The title has no action: the page
 * only reads. The filter row, then the table. The window, the company, and the page live in the URL (FD04). A row opens
 * the employee on the tab Kontrak, where HR adds the next contract.
 */
export function ExpiringList() {
    usePageTitle("Kontrak Segera Habis");
    const table = useExpiringTableState();
    const query = useExpiringContracts(table.queryParams);
    const items = query.data?.items ?? [];
    const total = query.data?.total ?? 0;
    const hasFilter = Boolean(table.queryParams.within_days || table.queryParams.company_id);
    const columns = useMemo(() => ExpiringListColumns(), []);

    return (
        <div className="flex w-full flex-col gap-6">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Kontrak Segera Habis</h1>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <ExpiringListFilters table={table} />
                    </div>

                    <div className="border-t border-border pt-4">
                        {query.isError ? (
                            <TableLoadError object="kontrak" onRetry={() => void query.refetch()} />
                        ) : query.isLoading ? (
                            <TableSkeleton />
                        ) : !query.isFetching && items.length === 0 ? (
                            <p className="py-10 text-center text-sm text-muted-foreground">
                                {hasFilter ? "Tidak ada kontrak yang cocok. Ubah filter." : "Tidak ada kontrak yang segera habis."}
                            </p>
                        ) : (
                            <DataTable
                                tableId="expiring-contracts"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={table.page}
                                pageSize={EXPIRING_PAGE_SIZE}
                                total={total}
                                pageLength={[EXPIRING_PAGE_SIZE]}
                                onPageChange={table.setPage}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                        {query.isFetching && !query.isLoading ? <p className="mt-2 text-xs text-muted-foreground">Memperbarui data…</p> : null}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
