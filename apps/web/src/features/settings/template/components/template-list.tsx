import { useCallback, useMemo } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import type { QuerySettingsTemplateSearchDTO } from "@hris/shared/settings/search.schema";
import { toSettingsTemplateQuery } from "@hris/shared/settings/search.schema";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DataTable } from "@/components/ui/table/data";
import { ListReportToolbar } from "@/components/ui/table/list-report-toolbar";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseSettingsTemplateDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { useTemplateList } from "../use.template";
import { TEMPLATE_KIND_LABELS } from "../template.labels";

const ALL = "all";
const noop = () => undefined;

interface Props {
    search: QuerySettingsTemplateSearchDTO;
    onSearchChange: (patch: Partial<QuerySettingsTemplateSearchDTO>) => void;
}

/** Template list columns. The template key is the identifier and comes first (DS-G02). */
function templateColumns(): ColumnDef<ResponseSettingsTemplateDTO>[] {
    return [
        {
            id: "key",
            header: "Kunci",
            cell: ({ row }) => (
                <Link to="/system-settings/templates/$key" params={{ key: row.original.key }} className="font-mono text-xs font-bold text-primary hover:underline">
                    {row.original.key}
                </Link>
            ),
        },
        { id: "name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.name}</span> },
        { id: "kind", header: "Jenis", cell: ({ row }) => <span className="text-foreground">{TEMPLATE_KIND_LABELS[row.original.kind]}</span> },
        {
            id: "effective_from",
            header: "Versi Berlaku",
            cell: ({ row }) => (
                <span className="tabular-nums text-foreground">
                    {row.original.current_version ? formatCalendarDate(new Date(row.original.current_version.effective_from)) : "—"}
                </span>
            ),
        },
        {
            id: "has_pending_change",
            header: "Menunggu Persetujuan",
            cell: ({ row }) => (row.original.has_pending_change ? <Badge variant="secondary">Ya</Badge> : <span className="text-muted-foreground">—</span>),
        },
    ];
}

/** Template list (`ui.md` → List `/system-settings/templates`): list report, infinite, no primary action (template keys come from seeds). */
export function TemplateList({ search, onSearchChange }: Props) {
    const list = useTemplateList(toSettingsTemplateQuery(search));
    const columns = useMemo(templateColumns, []);
    const { rows, total } = feedRows(list.data);

    const commitSearch = useCallback((value: string) => onSearchChange({ search: value || undefined }), [onSearchChange]);
    const searchInput = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const filtered = Boolean(search.search || search.kind);

    return (
        <div className="flex w-full flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
                <Input
                    aria-label="Cari template"
                    placeholder="Cari template"
                    maxLength={100}
                    value={searchInput.value}
                    onChange={(event) => searchInput.setValue(event.target.value)}
                    className="h-9 w-full sm:w-64"
                />
                <Select value={search.kind ?? ALL} onValueChange={(value) => onSearchChange({ kind: value === ALL ? undefined : "notification" })}>
                    <SelectTrigger aria-label="Jenis" className="h-9 w-full sm:w-40">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={ALL}>Semua Jenis</SelectItem>
                        <SelectItem value="notification">{TEMPLATE_KIND_LABELS.notification}</SelectItem>
                    </SelectContent>
                </Select>
            </div>

            {list.isLoading ? (
                <TableSkeleton />
            ) : list.isError ? (
                <FeedError message="Template gagal dimuat." onRetry={() => void list.refetch()} />
            ) : total === 0 ? (
                filtered ? (
                    <FeedEmpty
                        title="Template tidak ditemukan"
                        action={
                            <Button type="button" variant="outline" size="sm" onClick={() => onSearchChange({ search: undefined, kind: undefined })}>
                                Reset Filter
                            </Button>
                        }
                    />
                ) : (
                    <FeedEmpty title="Belum ada template" hint="Template ditambahkan oleh modul fitur." />
                )
            ) : (
                <DataTable
                    tableId="settings-template-list"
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
                            entityLabel="Template"
                            title="Template"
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
