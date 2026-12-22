import { useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponseCalendarSourceRunDTO, ResponseCalendarSourceStatusDTO, Schema } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import type { CalendarSourceTab } from "../calendar-source-search";
import {
    CALENDAR_SOURCE_DAY_KIND_LABELS,
    SOURCE_DISABLED_ALERT,
    SOURCE_FAILED_ALERT,
    SOURCE_KIND_LABELS,
    SOURCE_NOT_CONFIGURED_ALERT,
    SOURCE_RUN_ERRORS,
    SOURCE_RUN_STATUS_LABELS,
    SOURCE_RUN_STATUS_STYLES,
    SOURCE_SYNC_DISABLED_REASON,
    SOURCE_TRIGGER_LABELS,
} from "../calendar.labels";
import { useActionSourceRun, useCalendarSourceTableState, useSourceDays, useSourceRuns, useSourceStatus } from "../use.calendar";
import { CsvPanel } from "./csv-panel";

const EMPTY = "—";
const YEAR_SPAN = 2;
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
type SourceDay = Schema<"ResponseCalendarSourceDay">;

const Fact = ({ label, value }: { label: string; value: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
    </div>
);

const numberCell = (value: number) => <span className="text-sm tabular-nums text-foreground">{value}</span>;

const RUN_COLUMNS: ColumnDef<ResponseCalendarSourceRunDTO>[] = [
    {
        id: "started_at",
        meta: { label: "Mulai" },
        header: () => plainHeader("Mulai"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{formatWib(row.original.started_at)}</span>,
    },
    {
        id: "kind",
        meta: { label: "Jenis" },
        header: () => plainHeader("Jenis"),
        cell: ({ row }) => <span className="text-sm text-foreground">{SOURCE_KIND_LABELS[row.original.kind]}</span>,
    },
    {
        id: "trigger",
        meta: { label: "Pemicu" },
        header: () => plainHeader("Pemicu"),
        cell: ({ row }) => <span className="text-sm text-foreground">{SOURCE_TRIGGER_LABELS[row.original.trigger]}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={SOURCE_RUN_STATUS_STYLES[row.original.status]}>{SOURCE_RUN_STATUS_LABELS[row.original.status]}</StatusPill>,
    },
    { id: "rows_fetched", meta: { label: "Hari" }, header: () => plainHeader("Hari"), cell: ({ row }) => numberCell(row.original.rows_fetched) },
    { id: "requests_created", meta: { label: "Permintaan" }, header: () => plainHeader("Permintaan"), cell: ({ row }) => numberCell(row.original.requests_created) },
    {
        id: "skipped",
        meta: { label: "Dilewati" },
        header: () => plainHeader("Dilewati"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums text-foreground">
                {row.original.skipped_overrides} diubah manual · {row.original.skipped_past} sudah lewat
            </span>
        ),
    },
    {
        id: "error_code",
        meta: { label: "Galat" },
        header: () => plainHeader("Galat"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.error_code ?? EMPTY}</span>,
    },
];

const DAY_COLUMNS: ColumnDef<SourceDay>[] = [
    {
        id: "source_date",
        meta: { label: "Tanggal" },
        header: () => plainHeader("Tanggal"),
        cell: ({ row }) => <span className="text-sm font-bold tabular-nums text-foreground">{formatCalendarDate(new Date(row.original.source_date))}</span>,
    },
    {
        id: "day_kind",
        meta: { label: "Jenis" },
        header: () => plainHeader("Jenis"),
        cell: ({ row }) => <span className="text-sm text-foreground">{CALENDAR_SOURCE_DAY_KIND_LABELS[row.original.day_kind]}</span>,
    },
    { id: "name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm text-foreground">{row.original.name}</span> },
    {
        id: "run_finished_at",
        meta: { label: "Sinkron" },
        header: () => plainHeader("Sinkron"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{formatWib(row.original.run_finished_at)}</span>,
    },
];

/** A failure counts only while no later success replaced it (C-AC52). */
const hasOpenFailure = (status: ResponseCalendarSourceStatusDTO): boolean =>
    status.last_failure !== null && (status.last_success_at === null || status.last_failure.at > status.last_success_at);

function RunTab() {
    const runs = useSourceRuns();
    const items = runs.data?.items ?? [];
    const newest = items[0];
    const running = newest !== undefined && (newest.status === "QUEUED" || newest.status === "RUNNING");
    if (runs.isError) return <TableLoadError object="sinkronisasi" onRetry={() => void runs.refetch()} />;
    if (runs.isLoading) return <TableSkeleton />;
    if (items.length === 0) return <p className="py-10 text-center text-sm text-muted-foreground">Belum ada sinkronisasi.</p>;
    return (
        <div className="space-y-3">
            <p aria-live="polite" className="min-h-4 text-xs text-muted-foreground">
                {running ? "Sinkronisasi sedang berjalan. Tabel diperbarui otomatis." : ""}
            </p>
            <DataTable
                tableId="calendar-source-runs"
                columns={RUN_COLUMNS}
                data={items}
                getRowId={(row) => row.id}
                page={1}
                pageSize={Math.max(items.length, 1)}
                total={items.length}
                onPageChange={() => undefined}
                onPageSizeChange={() => undefined}
                showPagination={false}
                persistState={false}
                virtualize={false}
            />
        </div>
    );
}

function DaysTab({ year, onYearChange }: { year: number; onYearChange: (year: number) => void }) {
    const days = useSourceDays(year);
    const items = days.data?.items ?? [];
    const yearOptions: Option[] = Array.from({ length: YEAR_SPAN * 2 + 1 }, (_, index) => {
        const value = year - YEAR_SPAN + index;
        return { value: String(value), label: String(value) };
    });
    return (
        <div className="space-y-4">
            <SelectFilter aria-label="Tahun" variant="outline" value={String(year)} onChange={(value) => onYearChange(Number(value))} options={yearOptions} className="min-w-[110px]" />
            {days.isError ? (
                <TableLoadError object="data sumber" onRetry={() => void days.refetch()} />
            ) : days.isLoading ? (
                <TableSkeleton />
            ) : items.length === 0 ? (
                <p className="py-10 text-center text-sm text-muted-foreground">Belum ada data sumber untuk tahun {year}.</p>
            ) : (
                <DataTable
                    tableId="calendar-source-days"
                    columns={DAY_COLUMNS}
                    data={items}
                    getRowId={(row) => row.source_date}
                    page={1}
                    pageSize={Math.max(items.length, 1)}
                    total={items.length}
                    onPageChange={() => undefined}
                    onPageSizeChange={() => undefined}
                    showPagination={false}
                    persistState={false}
                    virtualize={false}
                />
            )}
        </div>
    );
}

/**
 * `/calendar/source`: object page, display mode (calendar/ui.md → Source page; DS-F03). Key facts, the alerts, and the tabs
 * Status and Data Sumber. "Sinkronkan" is the one primary action; the CSV upload is in the menu "Lainnya" (DS-B01).
 */
export function SourcePage() {
    usePageTitle("Sumber Hari Libur");
    const state = useCalendarSourceTableState();
    const status = useSourceStatus();
    const { start } = useActionSourceRun();
    const [csvOpen, setCsvOpen] = useState(false);
    const [syncMessage, setSyncMessage] = useState<string | null>(null);

    if (status.isError) return <TableLoadError object="status sumber" onRetry={() => void status.refetch()} />;
    const data = status.data;
    const canSync = data !== undefined && data.enabled && data.configured;

    const onSync = async () => {
        setSyncMessage(null);
        try {
            await start.mutateAsync();
        } catch (error) {
            if (error instanceof ApiClientError && error.status === 409) setSyncMessage(SOURCE_RUN_ERRORS[apiErrorCode(error) ?? ""] ?? error.message);
        }
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Sumber Hari Libur</h1>
                    <Can perm={PERMISSIONS.calendar.manage}>
                        <div className="flex items-center gap-2">
                            <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                    <Button type="button" variant="outline" size="sm" aria-label="Lainnya">
                                        Lainnya <MoreHorizontal aria-hidden className="ml-1 size-4" />
                                    </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end" className="w-52">
                                    <DropdownMenuItem onSelect={() => setCsvOpen(true)}>Unggah CSV SKB</DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                            <Button type="button" disabled={!canSync || start.isPending} onClick={() => void onSync()}>
                                {start.isPending ? "Memulai..." : "Sinkronkan"}
                            </Button>
                        </div>
                    </Can>
                </div>
                {data !== undefined && !canSync && (
                    <Can perm={PERMISSIONS.calendar.manage}>
                        <p className="text-xs text-muted-foreground">{SOURCE_SYNC_DISABLED_REASON}</p>
                    </Can>
                )}
            </div>

            {syncMessage && (
                <Alert variant="warning">
                    <AlertDescription>{syncMessage}</AlertDescription>
                </Alert>
            )}
            {data && !data.enabled && (
                <Alert variant="warning">
                    <AlertDescription>{SOURCE_DISABLED_ALERT}</AlertDescription>
                </Alert>
            )}
            {data && data.enabled && !data.configured && (
                <Alert variant="warning">
                    <AlertDescription>{SOURCE_NOT_CONFIGURED_ALERT}</AlertDescription>
                </Alert>
            )}
            {data && hasOpenFailure(data) && (
                <Alert variant="warning">
                    <AlertDescription>{SOURCE_FAILED_ALERT}</AlertDescription>
                </Alert>
            )}

            {data ? (
                <section aria-label="Ringkasan Sumber">
                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <Fact label="Sinkronisasi" value={!data.enabled ? "Mati" : data.configured ? "Aktif" : "Belum diatur"} />
                        <Fact label="Alamat Sumber" value={data.source_host ?? EMPTY} />
                        <Fact label="Sinkron Terakhir Berhasil" value={data.last_success_at ? formatWib(data.last_success_at) : EMPTY} />
                        <Fact label="Gagal Terakhir" value={data.last_failure ? `${formatWib(data.last_failure.at)} · ${data.last_failure.error_code}` : EMPTY} />
                        <Fact label="Jadwal Berikutnya" value={data.next_run_at ? formatWib(data.next_run_at) : EMPTY} />
                    </dl>
                </section>
            ) : (
                <Skeleton className="h-16 w-full" aria-busy="true" />
            )}

            <Tabs value={state.tab} onValueChange={(next) => void state.setTab(next as CalendarSourceTab)}>
                <TabsList>
                    <TabsTrigger value="status">Status</TabsTrigger>
                    <TabsTrigger value="data">Data Sumber</TabsTrigger>
                </TabsList>
                <Card className="mt-4 rounded-md border-border shadow-none">
                    <CardContent className="space-y-4 p-4 md:p-6">
                        <TabsContent value="status">
                            <RunTab />
                        </TabsContent>
                        <TabsContent value="data">
                            <DaysTab year={state.year} onYearChange={(next) => void state.setYear(next)} />
                        </TabsContent>
                    </CardContent>
                </Card>
            </Tabs>

            <Can perm={PERMISSIONS.calendar.manage}>
                <CsvPanel open={csvOpen} onClose={() => setCsvOpen(false)} />
            </Can>
        </div>
    );
}
