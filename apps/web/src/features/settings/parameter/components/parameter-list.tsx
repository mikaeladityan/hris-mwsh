import { useCallback, useMemo } from "react";
import type { QuerySettingsParameterSearchDTO } from "@hris/shared/settings/search.schema";
import { toSettingsParameterQuery } from "@hris/shared/settings/search.schema";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DataTable } from "@/components/ui/table/data";
import { ListReportToolbar } from "@/components/ui/table/list-report-toolbar";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { useParameterList } from "../use.parameter";
import { parameterColumns } from "./parameter-columns";

type SensitiveFilter = "all" | "true" | "false";

interface Props {
    search: QuerySettingsParameterSearchDTO;
    onSearchChange: (patch: Partial<QuerySettingsParameterSearchDTO>) => void;
}

const noop = () => undefined;

/** Catalog list (`ui.md` → List `/system-settings/parameters`): list report, infinite, no primary action (BR2). */
export function ParameterList({ search, onSearchChange }: Props) {
    const list = useParameterList(toSettingsParameterQuery(search));
    const columns = useMemo(parameterColumns, []);
    const { rows, total } = feedRows(list.data);

    const commitSearch = useCallback((value: string) => onSearchChange({ search: value || undefined }), [onSearchChange]);
    const commitModule = useCallback((value: string) => onSearchChange({ owner_module: value || undefined }), [onSearchChange]);
    const searchInput = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const moduleInput = useDebouncedUrlInput(search.owner_module ?? "", commitModule);
    const sensitive: SensitiveFilter = search.sensitive === undefined ? "all" : search.sensitive ? "true" : "false";
    const filtered = Boolean(search.search || search.owner_module || search.sensitive !== undefined);

    return (
        <div className="flex w-full flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
                <Input
                    aria-label="Cari kunci atau nama"
                    placeholder="Cari kunci atau nama"
                    maxLength={100}
                    value={searchInput.value}
                    onChange={(event) => searchInput.setValue(event.target.value)}
                    className="h-9 w-full sm:w-64"
                />
                <Input
                    aria-label="Modul"
                    placeholder="Modul"
                    maxLength={50}
                    value={moduleInput.value}
                    onChange={(event) => moduleInput.setValue(event.target.value)}
                    className="h-9 w-full sm:w-40"
                />
                <Select
                    value={sensitive}
                    onValueChange={(value) => onSearchChange({ sensitive: value === "all" ? undefined : value === "true" })}
                >
                    <SelectTrigger aria-label="Sensitif" className="h-9 w-full sm:w-44">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value="all">Semua Sensitif</SelectItem>
                        <SelectItem value="true">Sensitif</SelectItem>
                        <SelectItem value="false">Tidak Sensitif</SelectItem>
                    </SelectContent>
                </Select>
            </div>

            {list.isLoading ? (
                <TableSkeleton />
            ) : list.isError ? (
                <FeedError message="Parameter gagal dimuat." onRetry={() => void list.refetch()} />
            ) : total === 0 ? (
                filtered ? (
                    <FeedEmpty
                        title="Parameter tidak ditemukan"
                        action={
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => onSearchChange({ search: undefined, owner_module: undefined, sensitive: undefined })}
                            >
                                Reset Filter
                            </Button>
                        }
                    />
                ) : (
                    <FeedEmpty title="Belum ada parameter" hint="Parameter ditambahkan oleh modul fitur." />
                )
            ) : (
                <DataTable
                    tableId="settings-parameter-list"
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
                            entityLabel="Parameter"
                            title="Parameter"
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
