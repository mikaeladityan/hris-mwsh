import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { toSettingsVersionQuery, type QuerySettingsParameterDetailSearchDTO } from "@hris/shared/settings/search.schema";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseSettingsParameterDetailDTO, ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { canChangeVersion, type ScopeLevel } from "../parameter-value";
import { SCOPE_LEVEL_LABELS, VERSION_STATUS_LABELS } from "../parameter.labels";
import { useParameterVersions, type CancelVersionSlot } from "../use.parameter";
import { CancelVersionDialog } from "./cancel-version-dialog";
import { ScopeTargetFilter } from "./scope-target-filter";
import { versionColumns } from "./version-columns";

type Search = QuerySettingsParameterDetailSearchDTO;
const ALL = "all";
const noop = () => undefined;

interface Props {
    detail: ResponseSettingsParameterDetailDTO;
    search: Search;
    onSearchChange: (patch: Partial<Search>) => void;
    /** The cancel attempt of the page: it stays while this tab or the dialog hides (FS12). */
    cancelSlot: CancelVersionSlot;
}

/** Tab "Versi": filters, the version table, and the cancel dialog. */
export function VersionTable({ detail, search, onSearchChange, cancelSlot }: Props) {
    const { has } = usePermissions();
    const canManage = has(PERMISSIONS.settings.manage);
    const canAll = has(PERMISSIONS.company.accessAll);
    const versions = useParameterVersions(detail.key, toSettingsVersionQuery(search));
    const [cancelling, setCancelling] = useState<ResponseSettingsVersionDTO | null>(null);
    const { rows, total } = feedRows(versions.data);
    const filtered = Boolean(search.scope_level || search.scope_id || search.status);

    const columns = useMemo(
        () =>
            versionColumns({
                paramKey: detail.key,
                unit: detail.unit,
                canChange: (version) => canChangeVersion(version, canManage, canAll),
                onCancel: setCancelling,
            }),
        [detail.key, detail.unit, canManage, canAll],
    );
    const levelsWithTarget: ScopeLevel[] = detail.scope_levels.filter((level) => level !== "global" && level !== "employee");

    return (
        <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
                <Select
                    value={search.scope_level ?? ALL}
                    onValueChange={(value) => onSearchChange({ scope_level: value === ALL ? undefined : (value as Search["scope_level"]), scope_id: undefined })}
                >
                    <SelectTrigger aria-label="Level" className="h-9 w-44">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={ALL}>Semua Level</SelectItem>
                        {detail.scope_levels.filter((level) => level !== "employee").map((level) => (
                            <SelectItem key={level} value={level}>
                                {SCOPE_LEVEL_LABELS[level]}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                {search.scope_level && levelsWithTarget.includes(search.scope_level) && (
                    <ScopeTargetFilter level={search.scope_level} value={search.scope_id} onChange={(scope_id) => onSearchChange({ scope_id })} />
                )}
                <Select value={search.status ?? ALL} onValueChange={(value) => onSearchChange({ status: value === ALL ? undefined : (value as Search["status"]) })}>
                    <SelectTrigger aria-label="Status" className="h-9 w-40">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={ALL}>Semua Status</SelectItem>
                        {(Object.keys(VERSION_STATUS_LABELS) as (keyof typeof VERSION_STATUS_LABELS)[]).map((status) => (
                            <SelectItem key={status} value={status}>
                                {VERSION_STATUS_LABELS[status]}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
            </div>

            {versions.isLoading ? (
                <TableSkeleton />
            ) : versions.isError ? (
                <FeedError message="Versi gagal dimuat." onRetry={() => void versions.refetch()} />
            ) : total === 0 ? (
                filtered ? (
                    <FeedEmpty
                        title="Versi tidak ditemukan"
                        action={
                            <Button type="button" variant="outline" size="sm" onClick={() => onSearchChange({ scope_level: undefined, scope_id: undefined, status: undefined })}>
                                Reset Filter
                            </Button>
                        }
                    />
                ) : (
                    <FeedEmpty
                        title="Belum ada versi"
                        hint="Tambahkan versi pertama untuk parameter ini."
                        action={
                            canManage ? (
                                <Button asChild size="sm">
                                    <Link to="/system-settings/parameters/$key/versions/new" params={{ key: detail.key }}>
                                        + Tambah Versi
                                    </Link>
                                </Button>
                            ) : undefined
                        }
                    />
                )
            ) : (
                <DataTable
                    tableId="settings-parameter-versions"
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
                        hasNextPage: versions.hasNextPage,
                        isFetchingNextPage: versions.isFetchingNextPage,
                        onLoadMore: () => void versions.fetchNextPage(),
                    }}
                />
            )}

            {cancelling && (
                <CancelVersionDialog
                    paramKey={detail.key}
                    version={cancelling}
                    sensitive={detail.sensitive}
                    open
                    slot={cancelSlot}
                    onOpenChange={(open) => !open && setCancelling(null)}
                />
            )}
        </div>
    );
}
