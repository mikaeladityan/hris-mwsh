import { useMemo, useState } from "react";
import { Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { TableLoadError } from "@/components/table-load-error";
import { usePageTitle } from "@/components/providers/page-title";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { useActivityLogTableState, useActivityLogs } from "../use.activity-log";
import { ActivityLogColumns } from "./table/columns";
import { ActivityLogFilterBar } from "./filter-bar";
import { CleanActivityLogDialog } from "./clean-dialog";

export { buildActivityLogQueryParams } from "../activity-log.utils";

export function ActivityLogPage() {
    usePageTitle("Log Aktivitas");

    const [cleanOpen, setCleanOpen] = useState(false);
    const {
        filters,
        queryParams,
        setFilters,
        setSearch,
        setEmail,
        resetFilters,
        setPage,
        setPageSize,
    } = useActivityLogTableState();

    const { data, isLoading, isError, refetch } = useActivityLogs(queryParams);
    const columns = useMemo(() => ActivityLogColumns(), []);
    const items = data?.items ?? [];
    const total = data?.total ?? 0;
    const totalCapped = data?.total_capped ?? false;
    // AC-L2: an empty list with no filter means no row inside the company scope of the reader (DS-G06).
    const noRowInScope = !isLoading && !isError && items.length === 0 && total === 0 && !Object.values(filters).some(Boolean);

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between">
                <div>
                    <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                        Log Aktivitas
                    </h1>
                    <p className="text-sm text-muted-foreground">
                        Riwayat aktivitas sistem (login, perubahan data, pembersihan).
                    </p>
                </div>
                {/* The clean deletes rows of every company, so it needs the all-key too (AC-L9, DS-O03). */}
                <Can allOf={[PERMISSIONS.activityLog.clean, PERMISSIONS.company.accessAll]}>
                    <Button
                        variant="outline"
                        onClick={() => setCleanOpen(true)}
                        className="border-border h-9 rounded-lg"
                    >
                        <Trash2 className="size-4" /> Bersihkan
                    </Button>
                </Can>
            </div>

            <ActivityLogFilterBar
                filters={filters}
                onChange={setFilters}
                onSearchChange={setSearch}
                onEmailChange={setEmail}
                onReset={resetFilters}
            />

            <Card className="border-border shadow-none">
                <CardContent className="p-4 md:p-6">
                    {isError ? (
                        <TableLoadError object="log aktivitas" onRetry={() => void refetch()} />
                    ) : isLoading ? (
                        <TableSkeleton />
                    ) : noRowInScope ? (
                        <p className="py-10 text-center text-sm text-muted-foreground">Tidak ada log pada perusahaan Anda.</p>
                    ) : (
                        <DataTable
                            tableId="activity-log-list"
                            columns={columns}
                            data={items}
                            page={queryParams?.page ?? 1}
                            pageSize={queryParams?.take ?? 20}
                            total={total}
                            totalCapped={totalCapped}
                            onPageChange={setPage}
                            onPageSizeChange={setPageSize}
                        />
                    )}
                </CardContent>
            </Card>

            <CleanActivityLogDialog open={cleanOpen} onClose={() => setCleanOpen(false)} />
        </div>
    );
}
