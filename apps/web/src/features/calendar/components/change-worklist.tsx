import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseCalendarChangeListItemDTO, Schema } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import {
    CHANGE_SCOPE_EMPTY,
    CHANGE_SCOPE_LABELS,
    CHANGE_STATUS_LABELS,
    CHANGE_STATUS_STYLES,
    SYSTEM_MAKER_LABEL,
} from "../calendar.labels";
import { CHANGE_LIST_TAKE, useCalendarChangeList, useCalendarChangeTableState } from "../use.calendar";

type Scope = Schema<"CalendarChangeScope">;
const SCOPES: Scope[] = ["waiting_me", "mine", "decided"];
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;

/** Columns of the worklist (calendar/ui.md): the calendar links to the request. A SYNC request has no maker (C-AC37). */
const COLUMNS: ColumnDef<ResponseCalendarChangeListItemDTO>[] = [
    {
        id: "submitted_at",
        meta: { label: "Diajukan" },
        header: () => plainHeader("Diajukan"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{formatWib(row.original.submitted_at)}</span>,
    },
    {
        id: "calendar",
        meta: { label: "Kalender" },
        header: () => plainHeader("Kalender"),
        cell: ({ row }) => (
            <Link to="/calendar/changes/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.calendar.name}
            </Link>
        ),
    },
    {
        id: "maker",
        meta: { label: "Pengaju" },
        header: () => plainHeader("Pengaju"),
        cell: ({ row }) => (
            <span className="text-sm text-foreground">{row.original.origin === "SYNC" || !row.original.maker ? SYSTEM_MAKER_LABEL : row.original.maker.name}</span>
        ),
    },
    {
        id: "summary",
        meta: { label: "Ringkasan" },
        header: () => plainHeader("Ringkasan"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.item_count} item</span>,
    },
    {
        id: "current_step",
        meta: { label: "Langkah" },
        header: () => plainHeader("Langkah"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.current_step ?? "—"}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={CHANGE_STATUS_STYLES[row.original.status]}>{CHANGE_STATUS_LABELS[row.original.status]}</StatusPill>,
    },
];

/**
 * `/calendar/changes`: worklist, paged, 25 rows (calendar/ui.md → Worklist; DS-F02). Three tabs with counts and no filter row;
 * the tab `scope` and the page live in the URL (FD04). The tab "Menunggu Saya" shows only for an approver. The page has no
 * primary action: a request starts from a calendar.
 */
export function ChangeWorklist() {
    usePageTitle("Perubahan Kalender");
    const table = useCalendarChangeTableState();
    const query = useCalendarChangeList(table.queryParams);
    const items = query.data?.items ?? [];
    const counts = query.data?.counts;
    const scopes = SCOPES.filter((scope) => scope !== "waiting_me" || table.canApprove);

    return (
        <div className="flex w-full flex-col gap-6">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Perubahan Kalender</h1>
            <Tabs value={table.scope} onValueChange={(next) => table.setScope(next as Scope)}>
                <TabsList>
                    {scopes.map((scope) => (
                        <TabsTrigger key={scope} value={scope}>
                            {CHANGE_SCOPE_LABELS[scope]} ({counts?.[scope] ?? 0})
                        </TabsTrigger>
                    ))}
                </TabsList>
                <Card className="mt-4 rounded-md border-border shadow-none">
                    <CardContent className="p-4 md:p-6">
                        <TabsContent value={table.scope}>
                            {query.isError ? (
                                <TableLoadError object="perubahan kalender" onRetry={() => void query.refetch()} />
                            ) : query.isLoading ? (
                                <TableSkeleton />
                            ) : !query.isFetching && items.length === 0 ? (
                                <p className="py-10 text-center text-sm text-muted-foreground">{CHANGE_SCOPE_EMPTY[table.scope]}</p>
                            ) : (
                                <DataTable
                                    tableId="calendar-changes"
                                    columns={COLUMNS}
                                    data={items}
                                    getRowId={(row) => row.id}
                                    page={table.page}
                                    pageSize={table.take}
                                    total={query.data?.total ?? items.length}
                                    pageLength={[CHANGE_LIST_TAKE]}
                                    onPageChange={table.setPage}
                                    onPageSizeChange={() => undefined}
                                />
                            )}
                        </TabsContent>
                    </CardContent>
                </Card>
            </Tabs>
        </div>
    );
}
