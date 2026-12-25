import { useMemo } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { PermohonanKindDTO, PermohonanStatusDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { KIND_LABELS, STATUS_LABELS } from "../permohonan.labels";
import { QUEUE_TAKE, queueCounts, queuePager, toInboxQuery, visibleQueueTabs, type QueueSearch } from "../permohonan-queue.search";
import { usePermohonanInbox } from "../use.permohonan";
import { PermohonanQueueColumns } from "./permohonan-queue-columns";

const STATUS_OPTIONS: Option[] = Object.entries(STATUS_LABELS).map(([value, label]) => ({ value, label }));
const KIND_OPTIONS: Option[] = (Object.keys(KIND_LABELS) as PermohonanKindDTO[]).map((value) => ({ value, label: KIND_LABELS[value] }));

interface Props {
    search: QueueSearch;
    onSearch: (next: QueueSearch) => void;
}

/**
 * `/permohonan/persetujuan`: worklist (tab `Menunggu Saya`, no filter row) and list report (tab `Tim Saya`) in one screen
 * (permohonan ui.md → Queue; DS-F02). Both counts come from one response. A partial answer shows no count and `Coba lagi`
 * (BR20, AC36). Page numbers stop at the merge window; `Berikutnya` then sends the cursor of the response.
 */
export function PermohonanQueue({ search, onSearch }: Props) {
    usePageTitle("Persetujuan");
    const { has } = usePermissions();
    const canTeam = has(PERMISSIONS.permohonan.approve);
    // A team URL for a caller without the key falls back to the waiting tab: the server refuses it with 403 (BR20).
    const effective: QueueSearch = canTeam ? search : { tab: "waiting", page: 1 };
    const inbox = usePermohonanInbox(toInboxQuery(effective));
    const data = inbox.data;
    const counts = queueCounts(data);
    const columns = useMemo(() => PermohonanQueueColumns(effective.tab), [effective.tab]);
    const hasFilter = Boolean(effective.status ?? effective.kind);
    const tabLabel = (value: "waiting" | "team", label: string) => {
        const count = value === "waiting" ? counts.waiting : counts.team;
        return count === null ? label : `${label} (${count})`;
    };

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Persetujuan</h1>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <Tabs value={effective.tab} onValueChange={(tab) => onSearch({ tab: tab === "team" ? "team" : "waiting", page: 1 })}>
                        <TabsList>
                            {visibleQueueTabs(canTeam).map((tab) => (
                                <TabsTrigger key={tab.value} value={tab.value}>
                                    {tabLabel(tab.value, tab.label)}
                                </TabsTrigger>
                            ))}
                        </TabsList>
                    </Tabs>
                    {effective.tab === "team" && (
                        <div className="flex flex-wrap items-center gap-2">
                            <SelectFilter
                                aria-label="Status"
                                value={effective.status ?? null}
                                onChange={(value) => onSearch({ ...effective, page: 1, cursor: undefined, status: value as PermohonanStatusDTO })}
                                onReset={() => onSearch({ ...effective, page: 1, cursor: undefined, status: undefined })}
                                options={STATUS_OPTIONS}
                                placeholder="Semua Status"
                            />
                            <SelectFilter
                                aria-label="Jenis"
                                value={effective.kind ?? null}
                                onChange={(value) => onSearch({ ...effective, page: 1, cursor: undefined, kind: value as PermohonanKindDTO })}
                                onReset={() => onSearch({ ...effective, page: 1, cursor: undefined, kind: undefined })}
                                options={KIND_OPTIONS}
                                placeholder="Semua Jenis"
                            />
                        </div>
                    )}
                    {data?.partial && (
                        <Alert variant="destructive">
                            <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                                <span>Sebagian tugas belum dapat dimuat.</span>
                                <Button type="button" variant="outline" size="sm" disabled={inbox.isFetching} onClick={() => void inbox.refetch()}>
                                    Coba lagi
                                </Button>
                            </AlertDescription>
                        </Alert>
                    )}
                    <div className="border-t border-border pt-4">
                        {inbox.isError ? (
                            <TableLoadError object="antrean persetujuan" onRetry={() => void inbox.refetch()} />
                        ) : !data ? (
                            <TableSkeleton />
                        ) : data.items.length === 0 && !inbox.isFetching ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">
                                    {hasFilter ? "Tidak ada permohonan untuk filter ini" : "Tidak ada permohonan yang menunggu kamu"}
                                </p>
                                {hasFilter && (
                                    <Button type="button" variant="outline" onClick={() => onSearch({ tab: "team", page: 1 })}>
                                        Reset Filter
                                    </Button>
                                )}
                            </div>
                        ) : (
                            <QueueTable data={data} search={effective} onSearch={onSearch} columns={columns} />
                        )}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}

interface TableProps {
    data: NonNullable<ReturnType<typeof usePermohonanInbox>["data"]>;
    search: QueueSearch;
    onSearch: (next: QueueSearch) => void;
    columns: ReturnType<typeof PermohonanQueueColumns>;
}

function QueueTable({ data, search, onSearch, columns }: TableProps) {
    const pager = queuePager(data, search);
    return (
        <div className="flex flex-col gap-3">
            <DataTable
                tableId={`permohonan-queue-${search.tab}`}
                columns={columns}
                data={data.items}
                getRowId={(row) => `${row.source}:${row.id}`}
                page={search.page}
                pageSize={QUEUE_TAKE}
                total={pager.onCursor ? 0 : pager.total}
                pageLength={[QUEUE_TAKE]}
                onPageChange={(page) => onSearch({ ...search, page })}
                onPageSizeChange={() => undefined}
            />
            {(pager.showNext || pager.onCursor) && (
                <div className="flex items-center justify-end gap-2">
                    {pager.onCursor && (
                        <Button type="button" variant="outline" onClick={() => onSearch({ tab: search.tab, page: 1 })}>
                            Kembali ke Awal
                        </Button>
                    )}
                    {pager.showNext && data.next_cursor && (
                        <Button type="button" variant="outline" onClick={() => onSearch({ ...search, page: 1, cursor: data.next_cursor ?? undefined })}>
                            Berikutnya
                        </Button>
                    )}
                </div>
            )}
        </div>
    );
}
