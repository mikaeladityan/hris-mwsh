import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { PERMISSIONS } from "@/shared/permissions";
import { SCHEDULE_LIST_TAKE } from "../schedule.queries";
import { useSchedulePatternQuery, useSchedulePatternTableState } from "../use.schedule";
import { useActionSchedulePattern } from "../use.schedule-form";
import { PatternListColumns } from "./pattern-list-columns";
import { PatternListFilters } from "./pattern-list-filters";

const AddPatternLink = () => (
    <Can perm={PERMISSIONS.schedule.manage}>
        <Button asChild>
            <Link to="/schedule/patterns/new">
                <Plus aria-hidden className="size-4" /> Tambah Pola
            </Link>
        </Button>
    </Can>
);

/**
 * `/schedule/patterns`: list report, paged, 25 rows (schedule/ui.md; DS-F02). Title with the primary action, the filter
 * row, then the table. Search, filters, sort, and page live in the URL (FD04).
 */
export function PatternList() {
    usePageTitle("Pola Kerja");
    const table = useSchedulePatternTableState();
    const { items, total, isLoading, isFetching, isError, refetch } = useSchedulePatternQuery(table.queryParams);
    const { setActive } = useActionSchedulePattern();
    const { sortBy, sortOrder, pattern_type, company_id, active } = table.queryParams;
    const hasFilter = Boolean(table.search || pattern_type || company_id || active !== undefined);
    const pendingId = setActive.isPending ? setActive.variables?.id : undefined;

    const columns = useMemo(
        () =>
            PatternListColumns({
                sortBy,
                sortOrder,
                // First click sorts ascending; a second click on the same column reverses it.
                onSort: (key) => {
                    const column = key as NonNullable<typeof sortBy>;
                    table.setSort(column, sortBy === key && sortOrder === "asc" ? "desc" : "asc");
                },
                onToggleActive: (row) => setActive.mutate({ id: row.id, active: !row.active }),
                pendingId,
            }),
        // eslint-disable-next-line react-hooks/exhaustive-deps -- `table.setSort` and `setActive.mutate` are the only members used
        [sortBy, sortOrder, table.setSort, setActive.mutate, pendingId],
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Pola Kerja</h1>
                <AddPatternLink />
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <PatternListFilters table={table} />
                    </div>

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="pola kerja" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : !isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">
                                    {hasFilter ? "Tidak ada pola kerja yang cocok. Ubah pencarian atau filter." : "Belum ada pola kerja."}
                                </p>
                                {!hasFilter && <AddPatternLink />}
                            </div>
                        ) : (
                            <DataTable
                                tableId="schedule-pattern-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={table.page}
                                pageSize={table.take}
                                total={total}
                                pageLength={[SCHEDULE_LIST_TAKE]}
                                onPageChange={table.setPage}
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
