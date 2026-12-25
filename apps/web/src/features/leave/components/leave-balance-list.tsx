import { Link } from "@tanstack/react-router";
import { Upload } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { useReturnToLastPage } from "@/lib/list-page";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_ADMIN_TAKE, toBalanceListQuery, type BalanceListSearch } from "../leave-list.search";
import { useLeaveBalanceList } from "../use.leave";
import { countBalanceFilters, LeaveBalanceFilters } from "./leave-balance-filters";
import { LeaveBalanceColumns } from "./leave-balance-columns";

const columns = LeaveBalanceColumns();

interface Props {
    search: BalanceListSearch;
    onSearch: (next: BalanceListSearch) => void;
}

/**
 * `/cuti/saldo`: list report of the balances of all employees in the company access list (leave ui.md → Balance list; DS-F02).
 * Paged with take 25; filters and page live in the URL. The primary action `Unggah Penyesuaian` needs `leave:balance:adjust`.
 */
export function LeaveBalanceList({ search, onSearch }: Props) {
    usePageTitle("Saldo Cuti");
    const balances = useLeaveBalanceList(toBalanceListQuery(search));
    const items = balances.data?.items ?? [];
    // A page behind the last page keeps its pager and moves to the last page, with the same filters (DS-G06).
    useReturnToLastPage({
        page: search.page,
        total: balances.data?.total,
        take: LEAVE_ADMIN_TAKE,
        settled: !balances.isFetching,
        onPage: (page) => onSearch({ ...search, page }),
    });
    const hasFilter = Boolean(search.search) || countBalanceFilters(search) > 0;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Saldo Cuti</h1>
                <Can perm={PERMISSIONS.leave.balanceAdjust}>
                    <Button asChild>
                        <Link to="/cuti/penyesuaian/unggah">
                            <Upload aria-hidden className="size-4" /> Unggah Penyesuaian
                        </Link>
                    </Button>
                </Can>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <LeaveBalanceFilters search={search} onSearch={onSearch} />
                    <div className="border-t border-border pt-4">
                        {balances.isError ? (
                            <TableLoadError object="saldo cuti" onRetry={() => void balances.refetch()} />
                        ) : balances.isLoading ? (
                            <TableSkeleton />
                        ) : !balances.isFetching && balances.data?.total === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">{hasFilter ? "Tidak ada karyawan untuk filter ini" : "Belum ada saldo cuti."}</p>
                                {hasFilter && (
                                    <Button type="button" variant="outline" onClick={() => onSearch({ page: 1 })}>
                                        Reset Filter
                                    </Button>
                                )}
                            </div>
                        ) : (
                            <DataTable
                                tableId="leave-balance-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.employee_id}
                                page={search.page}
                                pageSize={LEAVE_ADMIN_TAKE}
                                total={balances.data?.total ?? 0}
                                pageLength={[LEAVE_ADMIN_TAKE]}
                                onPageChange={(page) => onSearch({ ...search, page })}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
