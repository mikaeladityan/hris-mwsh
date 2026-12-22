import { useCallback, useMemo } from "react";
import type { QuerySettingsWorkflowSearchDTO } from "@hris/shared/settings/search.schema";
import { toSettingsWorkflowQuery } from "@hris/shared/settings/search.schema";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DataTable } from "@/components/ui/table/data";
import { ListReportToolbar } from "@/components/ui/table/list-report-toolbar";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { useWorkflowList } from "../use.workflow";
import { workflowColumns } from "./workflow-columns";

interface Props {
    search: QuerySettingsWorkflowSearchDTO;
    onSearchChange: (patch: Partial<QuerySettingsWorkflowSearchDTO>) => void;
}

const noop = () => undefined;

/** Workflow list (`ui.md` → List `/system-settings/workflows`): list report, infinite, no primary action (processes come from seeds). */
export function WorkflowList({ search, onSearchChange }: Props) {
    const list = useWorkflowList(toSettingsWorkflowQuery(search));
    const columns = useMemo(workflowColumns, []);
    const { rows, total } = feedRows(list.data);

    const commitSearch = useCallback((value: string) => onSearchChange({ search: value || undefined }), [onSearchChange]);
    const searchInput = useDebouncedUrlInput(search.search ?? "", commitSearch);

    return (
        <div className="flex w-full flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
                <Input
                    aria-label="Cari proses"
                    placeholder="Cari proses"
                    maxLength={100}
                    value={searchInput.value}
                    onChange={(event) => searchInput.setValue(event.target.value)}
                    className="h-9 w-full sm:w-64"
                />
            </div>

            {list.isLoading ? (
                <TableSkeleton />
            ) : list.isError ? (
                <FeedError message="Workflow gagal dimuat." onRetry={() => void list.refetch()} />
            ) : total === 0 ? (
                search.search ? (
                    <FeedEmpty
                        title="Workflow tidak ditemukan"
                        action={
                            <Button type="button" variant="outline" size="sm" onClick={() => onSearchChange({ search: undefined })}>
                                Reset Filter
                            </Button>
                        }
                    />
                ) : (
                    <FeedEmpty title="Belum ada workflow" hint="Workflow ditambahkan oleh modul fitur." />
                )
            ) : (
                <DataTable
                    tableId="settings-workflow-list"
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
                            entityLabel="Workflow"
                            title="Workflow"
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
