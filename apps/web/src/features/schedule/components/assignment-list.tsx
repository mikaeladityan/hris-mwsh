import { useMemo, useState } from "react";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseScheduleAssignmentDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { AssignmentImportButton } from "../import/components/assignment-import-button";
import { SCHEDULE_LIST_TAKE } from "../schedule.queries";
import { useScheduleAssignmentQuery, useScheduleAssignmentTableState } from "../use.schedule";
import { AssignmentCancelDialog, AssignmentEndDialog } from "./assignment-dialogs";
import { AssignmentListColumns } from "./assignment-list-columns";
import { AssignmentListFilters } from "./assignment-list-filters";
import { AssignmentPanel } from "./assignment-panel";

/**
 * `/schedule/assignments`: list report, paged, 25 rows (schedule/ui.md; DS-F02). Title with the primary action, the filter
 * row, then the table. Search, filters, and page live in the URL (FD04). "Tambah Penetapan" opens the side panel.
 * `Impor CSV` is the secondary entry of the assignment import (`AssignmentImportButton`).
 */
export function AssignmentList() {
    usePageTitle("Penetapan Pola");
    const table = useScheduleAssignmentTableState();
    const { items, total, isLoading, isFetching, isError, refetch } = useScheduleAssignmentQuery(table.queryParams);
    const [panelOpen, setPanelOpen] = useState(false);
    const [endTarget, setEndTarget] = useState<ResponseScheduleAssignmentDTO | null>(null);
    const [cancelTarget, setCancelTarget] = useState<ResponseScheduleAssignmentDTO | null>(null);
    const { pattern_id, target_level, status } = table.queryParams;
    const hasFilter = Boolean(table.search || pattern_id || target_level || status);

    const columns = useMemo(() => AssignmentListColumns({ onEnd: setEndTarget, onCancel: setCancelTarget }), []);

    const addButton = (
        <Can perm={PERMISSIONS.schedule.manage}>
            <Button onClick={() => setPanelOpen(true)}>
                <Plus aria-hidden className="size-4" /> Tambah Penetapan
            </Button>
        </Can>
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Penetapan Pola</h1>
                <div className="flex items-center gap-2">
                    <AssignmentImportButton />
                    {addButton}
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <AssignmentListFilters table={table} />
                    </div>

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="penetapan pola" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : !isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">{hasFilter ? "Tidak ada hasil untuk filter ini." : "Belum ada penetapan."}</p>
                                {!hasFilter && addButton}
                            </div>
                        ) : (
                            <DataTable
                                tableId="schedule-assignment-list"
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

            <AssignmentPanel open={panelOpen} onClose={() => setPanelOpen(false)} />
            <AssignmentEndDialog target={endTarget} onClose={() => setEndTarget(null)} />
            <AssignmentCancelDialog target={cancelTarget} onClose={() => setCancelTarget(null)} />
        </div>
    );
}
