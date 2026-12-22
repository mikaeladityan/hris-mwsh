import { useMemo } from "react";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DataTable } from "@/components/ui/table/data";
import { ListReportToolbar } from "@/components/ui/table/list-report-toolbar";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import type { ApprovalTab } from "@/features/settings/settings-access";
import { feedRows } from "@/features/settings/settings-feed";
import { APPROVAL_TABS, approvalTabFilters, resolveApprovalTab, visibleApprovalTabs } from "../approval-tabs";
import { useApprovalCount, useApprovalList } from "../use.approval";
import { approvalColumns } from "./approval-columns";

interface Props {
    /** The `tab` of the URL; the first visible tab when it is empty or not allowed. */
    tab: ApprovalTab | undefined;
    onTabChange: (tab: ApprovalTab) => void;
}

const noop = () => undefined;

/** Worklist `/system-settings/approvals` (`ui.md` → Worklist): status tabs with counts, no filter row (DS-F02). */
export function ApprovalWorklist({ tab, onTabChange }: Props) {
    const { has } = usePermissions();
    const visible = visibleApprovalTabs(has);
    const active = resolveApprovalTab(tab, visible);
    const activeDef = APPROVAL_TABS.find((def) => def.key === active);

    // One count per counted tab. A tab the account may not see does not call the API (BR: tab hidden).
    const mineCount = useApprovalCount(approvalTabFilters("mine"), has(APPROVAL_TABS[0].perm));
    const submittedCount = useApprovalCount(approvalTabFilters("submitted"), has(APPROVAL_TABS[1].perm));
    const pendingCount = useApprovalCount(approvalTabFilters("pending"), has(APPROVAL_TABS[2].perm));
    const counts: Partial<Record<ApprovalTab, number | undefined>> = {
        mine: mineCount.data,
        submitted: submittedCount.data,
        pending: pendingCount.data,
    };

    const list = useApprovalList(approvalTabFilters(active ?? "pending"), active !== null);
    const columns = useMemo(() => approvalColumns(active === "decided"), [active]);
    const { rows, total } = feedRows(list.data);

    if (!active || !activeDef) return null;

    return (
        <div className="flex w-full flex-col gap-3">
            <Tabs value={active} onValueChange={(value) => onTabChange(value as ApprovalTab)}>
                <TabsList>
                    {visible.map((def) => (
                        <TabsTrigger key={def.key} value={def.key}>
                            {def.title}
                            {def.counted && counts[def.key] !== undefined ? <Badge variant="secondary">{counts[def.key]}</Badge> : null}
                        </TabsTrigger>
                    ))}
                </TabsList>
            </Tabs>

            {list.isLoading ? (
                <TableSkeleton />
            ) : list.isError ? (
                <FeedError message="Persetujuan gagal dimuat." onRetry={() => void list.refetch()} />
            ) : total === 0 ? (
                <FeedEmpty title={activeDef.empty} />
            ) : (
                <DataTable
                    tableId={`settings-approval-${active}`}
                    columns={columns}
                    data={rows}
                    page={1}
                    pageSize={Math.max(rows.length, 1)}
                    total={total}
                    onPageChange={noop}
                    onPageSizeChange={noop}
                    showPagination={false}
                    persistState={false}
                    loadMore={{
                        total,
                        hasNextPage: list.hasNextPage,
                        isFetchingNextPage: list.isFetchingNextPage,
                        onLoadMore: () => void list.fetchNextPage(),
                    }}
                    renderToolbar={(columnSettings) => (
                        <ListReportToolbar
                            entityLabel="Perubahan"
                            title={activeDef.title}
                            total={total}
                            selectedCount={0}
                            columnSettings={columnSettings}
                            isFetching={list.isFetching}
                            onClearSelection={noop}
                            onRefresh={() => void list.refetch()}
                        />
                    )}
                />
            )}
        </div>
    );
}
