import { useEffect, useMemo, useState } from "react";
import { useSetAtom } from "jotai";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { ResendNotice } from "@/components/ui/resend-notice";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import type { OvertimeHolidayDecisionDTO } from "@/lib/contract-types";
import { useReturnToLastPage } from "@/lib/list-page";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { TAB_LIST_TAKE, toTabListQuery, type TabListSearch } from "../overtime-tab.search";
import { HOLIDAY_TABS } from "../overtime.labels";
import { useFormOvertimeHolidayDecision, useOvertimeHolidayDecisionSlot, useOvertimeHolidayWork, type OvertimeHolidayDecisionSlot } from "../use.overtime";

const RESEND_FAILED_MESSAGE = "Keputusan belum terkirim. Coba lagi.";
import { OvertimeHolidayColumns } from "./overtime-holiday-columns";
import { OvertimeHolidayDialog } from "./overtime-holiday-dialog";
import { OvertimeListTabs } from "./overtime-list-tabs";

interface Props {
    search: TabListSearch;
    onSearch: (next: TabListSearch) => void;
}

function HolidayResend({ slot, id }: { slot: OvertimeHolidayDecisionSlot; id: string }) {
    const write = useFormOvertimeHolidayDecision(slot, id);
    const setErr = useSetAtom(errorAtom);
    const resend = async () => {
        try {
            await write.resend();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // A lost answer again keeps the attempt and the notice.
            if (classifyMutationOutcome(error) === "uncertain") return;
            write.settle();
            setErr({ message: error instanceof Error && error.message ? error.message : RESEND_FAILED_MESSAGE });
        }
    };
    return <ResendNotice text="Hasil keputusan kerja hari libur belum pasti" isSending={write.isSaving} onResend={() => void resend()} />;
}

/** The `Kirim Ulang` of a lost answer, on the page: the row may have left the tab after the decision was saved (FS12, DS-M07). */
function HolidayResendNotice({ slot }: { slot: OvertimeHolidayDecisionSlot }) {
    const held = slot.attempt;
    if (!held || held.phase !== "uncertain") return null;
    return <HolidayResend slot={slot} id={held.target.id} />;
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
    // The dialog follows the row of the list. It opens only for a user who may decide and for a `PROPOSED` row: a row that
    // another HR user decided, or a revoked key, closes it. The recovery of a lost answer does not need the dialog (below).
    const row = selected && canDecide ? items.find((item) => item.id === selected.id && item.status === "PROPOSED") : undefined;
    useEffect(() => {
        if (selected && !row && !list.isFetching) setSelected(null);
    }, [selected, row, list.isFetching]);
    // A page behind the last page keeps its pager and moves to the last page, with the same tab (DS-G06).
    useReturnToLastPage({
        page: search.page,
        total: list.data?.total,
        take: TAB_LIST_TAKE,
        settled: !list.isFetching,
        onPage: (page) => onSearch({ ...search, page }),
    });

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Kerja Hari Libur</h1>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <HolidayResendNotice slot={slot} />
                    <OvertimeListTabs tabs={HOLIDAY_TABS} value={tab} onChange={(next) => onSearch({ page: 1, ...(next === "done" ? { tab: "done" } : {}) })} />
                    {list.isError ? (
                        <TableLoadError object="kerja hari libur" onRetry={() => void list.refetch()} />
                    ) : list.isLoading ? (
                        <TableSkeleton />
                    ) : !list.isFetching && list.data?.total === 0 ? (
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
