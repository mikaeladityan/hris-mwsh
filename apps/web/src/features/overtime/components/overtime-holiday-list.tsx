import { useMemo, useState } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { OvertimeHolidayDecisionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { TAB_LIST_TAKE, toTabListQuery, type TabListSearch } from "../overtime-tab.search";
import { HOLIDAY_TABS } from "../overtime.labels";
import { useOvertimeHolidayDecisionSlot, useOvertimeHolidayWork } from "../use.overtime";
import { OvertimeHolidayColumns } from "./overtime-holiday-columns";
import { OvertimeHolidayDialog } from "./overtime-holiday-dialog";
import { OvertimeListTabs } from "./overtime-list-tabs";

interface Props {
    search: TabListSearch;
    onSearch: (next: TabListSearch) => void;
}

/**
 * `/lembur/hari-libur`: list report of the holiday work records (overtime ui.md → Holiday work; DS-F02). Paged with take 25; the page
 * and the tab live in the URL. The dialog reads its record from the list row: `proposal_revision` and `ready` come with every row
 * (the catalog has no detail route). The slot lives here, so a lost answer survives a close of the dialog (FS12).
 */
export function OvertimeHolidayList({ search, onSearch }: Props) {
    usePageTitle("Kerja Hari Libur");
    const { has } = usePermissions();
    const list = useOvertimeHolidayWork(toTabListQuery(search));
    const slot = useOvertimeHolidayDecisionSlot();
    const [selected, setSelected] = useState<{ id: string; decision: OvertimeHolidayDecisionDTO } | null>(null);
    const items = list.data?.items ?? [];
    const tab = search.tab ?? "pending";
    const canDecide = has(PERMISSIONS.overtime.holidayWorkValidate);
    const columns = useMemo(() => OvertimeHolidayColumns({ canDecide, onDecide: (row, decision) => setSelected({ id: row.id, decision }) }), [canDecide]);
    // The dialog follows the row of the list. A row that left the list (decided, or moved to another tab) closes it.
    const row = selected ? items.find((item) => item.id === selected.id) : undefined;

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Kerja Hari Libur</h1>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <OvertimeListTabs tabs={HOLIDAY_TABS} value={tab} onChange={(next) => onSearch({ page: 1, ...(next === "done" ? { tab: "done" } : {}) })} />
                    {list.isError ? (
                        <TableLoadError object="kerja hari libur" onRetry={() => void list.refetch()} />
                    ) : list.isLoading ? (
                        <TableSkeleton />
                    ) : !list.isFetching && items.length === 0 ? (
                        <p className="py-10 text-center text-sm text-muted-foreground">
                            {tab === "pending" ? "Tidak ada kerja hari libur yang perlu divalidasi" : "Belum ada kerja hari libur yang selesai divalidasi"}
                        </p>
                    ) : (
                        <DataTable
                            tableId="overtime-holiday-list"
                            columns={columns}
                            data={items}
                            getRowId={(item) => item.id}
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
            {selected && row && (
                <OvertimeHolidayDialog row={row} decision={selected.decision} slot={slot} reload={() => void list.refetch()} onClose={() => setSelected(null)} />
            )}
        </div>
    );
}
