import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { useReturnToLastPage } from "@/lib/list-page";
import { TAB_LIST_TAKE, toTabListQuery, type TabListSearch } from "../overtime-tab.search";
import { VERIFY_TABS } from "../overtime.labels";
import { useOvertimeRealizationList } from "../use.overtime";
import { OvertimeListTabs } from "./overtime-list-tabs";
import { OvertimeRealizationColumns } from "./overtime-realization-columns";

const columns = OvertimeRealizationColumns();

interface Props {
    search: TabListSearch;
    onSearch: (next: TabListSearch) => void;
}

/**
 * `/lembur/verifikasi`: list report of the realizations that HR verifies (overtime ui.md → Verification; DS-F02). Paged with take 25;
 * the page and the tab live in the URL. The list has no primary action: HR opens a row to verify it.
 */
export function OvertimeRealizationList({ search, onSearch }: Props) {
    usePageTitle("Verifikasi Lembur");
    const list = useOvertimeRealizationList(toTabListQuery(search));
    const items = list.data?.items ?? [];
    const tab = search.tab ?? "pending";
    // A page behind the last page keeps its pager and moves to the last page, with the same tab (DS-G06).
    useReturnToLastPage({ page: search.page, total: list.data?.total, take: TAB_LIST_TAKE, settled: !list.isFetching, onPage: (page) => onSearch({ ...search, page }) });

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Verifikasi Lembur</h1>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <OvertimeListTabs tabs={VERIFY_TABS} value={tab} onChange={(next) => onSearch({ page: 1, ...(next === "done" ? { tab: "done" } : {}) })} />
                    {list.isError ? (
                        <TableLoadError object="realisasi lembur" onRetry={() => void list.refetch()} />
                    ) : list.isLoading ? (
                        <TableSkeleton />
                    ) : !list.isFetching && list.data?.total === 0 ? (
                        <p className="py-10 text-center text-sm text-muted-foreground">
                            {tab === "pending" ? "Tidak ada lembur yang perlu diverifikasi" : "Belum ada lembur yang selesai diverifikasi"}
                        </p>
                    ) : (
                        <DataTable
                            tableId="overtime-realization-list"
                            columns={columns}
                            data={items}
                            getRowId={(row) => row.id}
                            page={search.page}
                            pageSize={TAB_LIST_TAKE}
                            total={list.data?.total ?? 0}
                            pageLength={[TAB_LIST_TAKE]}
                            onPageChange={(page) => onSearch({ ...search, page })}
                            onPageSizeChange={() => undefined}
                        />
                    )}
                </CardContent>
            </Card>
        </div>
    );
}
