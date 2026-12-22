import { useMemo, useState } from "react";
import { Link, notFound } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { ChevronLeft } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarAssignmentDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import type { CalendarDetailTab } from "../calendar-detail-search";
import {
    CALENDAR_ACTIVE_LABELS,
    CALENDAR_ACTIVE_STYLES,
    CALENDAR_ASSIGNMENT_STATUS_LABELS,
    CALENDAR_ASSIGNMENT_STATUS_STYLES,
} from "../calendar.labels";
import { useCalendarAssignments, useCalendarDetail } from "../use.calendar";
import { ApprovalFlow } from "./approval-flow";
import { CalendarPanel } from "./calendar-panel";
import { DayTable } from "./day-table";
import { LocationPanel } from "./location-panel";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const date = (value: string) => formatCalendarDate(new Date(value));

type Props = {
    id: string;
    tab: CalendarDetailTab;
    year: number;
    includeCancelled: boolean;
    onTabChange: (tab: CalendarDetailTab) => void;
    onYearChange: (year: number) => void;
    onIncludeCancelledChange: (value: boolean) => void;
};

const Fact = ({ label, value }: { label: string; value: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
    </div>
);

const ASSIGNMENT_COLUMNS: ColumnDef<ResponseCalendarAssignmentDTO>[] = [
    {
        id: "location",
        meta: { label: "Lokasi" },
        header: () => plainHeader("Lokasi"),
        cell: ({ row }) => <span className="text-sm font-bold text-foreground">{row.original.location.name}</span>,
    },
    {
        id: "time_zone",
        meta: { label: "Zona Waktu" },
        header: () => plainHeader("Zona Waktu"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.location.time_zone}</span>,
    },
    {
        id: "period",
        meta: { label: "Periode" },
        header: () => plainHeader("Periode"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums text-foreground">
                {date(row.original.start_date)} – {row.original.end_date ? date(row.original.end_date) : "sekarang"}
            </span>
        ),
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => (
            <StatusPill className={CALENDAR_ASSIGNMENT_STATUS_STYLES[row.original.status]}>{CALENDAR_ASSIGNMENT_STATUS_LABELS[row.original.status]}</StatusPill>
        ),
    },
];

/** The tab "Lokasi": the locations that use the calendar, with the period of each (calendar/ui.md → Detail). */
function LocationTab({ calendarId }: { calendarId: string }) {
    const assignments = useCalendarAssignments(calendarId);
    const items = assignments.data?.items ?? [];
    if (assignments.isError) return <TableLoadError object="lokasi" onRetry={() => void assignments.refetch()} />;
    if (assignments.isLoading) return <TableSkeleton />;
    if (items.length === 0) return <p className="py-10 text-center text-sm text-muted-foreground">Belum ada lokasi yang memakai kalender ini.</p>;
    return (
        <DataTable
            tableId="calendar-assignments"
            columns={ASSIGNMENT_COLUMNS}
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
    );
}

/**
 * `/calendar/$id`: object page, display mode (calendar/ui.md → Detail; DS-F03). Key facts, the approval flow, and the tabs
 * Hari and Lokasi. "Ajukan Perubahan" is the one primary action on both tabs; Ubah and Tautkan Lokasi are secondary (DS-B01).
 */
export function CalendarDetail({ id, tab, year, includeCancelled, onTabChange, onYearChange, onIncludeCancelledChange }: Props) {
    const detail = useCalendarDetail(id);
    const { has } = usePermissions();
    const canManage = has(PERMISSIONS.calendar.manage);
    const [editOpen, setEditOpen] = useState(false);
    const [locationOpen, setLocationOpen] = useState(false);
    const calendar = detail.data;
    usePageTitle(calendar ? calendar.name : "Detail Kalender");
    const changeSearch = useMemo(() => ({ calendar_id: id }), [id]);

    if (detail.isError) {
        // A missing or out-of-scope calendar is the standard not-found page (ADR 0035).
        if (detail.error instanceof ApiClientError && detail.error.status === 404) throw notFound();
        return <TableLoadError object="kalender" onRetry={() => void detail.refetch()} />;
    }
    if (!calendar) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    const statusKey = calendar.active ? "active" : "inactive";
    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <Link to="/calendar" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Kalender
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-3">
                        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{calendar.name}</h1>
                        <StatusPill className={CALENDAR_ACTIVE_STYLES[statusKey]}>{CALENDAR_ACTIVE_LABELS[statusKey]}</StatusPill>
                    </div>
                    <Can perm={PERMISSIONS.calendar.manage}>
                        <div className="flex items-center gap-2">
                            <Button type="button" variant="outline" onClick={() => setEditOpen(true)}>
                                Ubah
                            </Button>
                            <Button asChild>
                                <Link to="/calendar/changes/new" search={changeSearch}>
                                    Ajukan Perubahan
                                </Link>
                            </Button>
                        </div>
                    </Can>
                </div>
                <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <Fact label="Perusahaan" value={calendar.company.name} />
                    <Fact label="Kalender Default" value={calendar.is_default ? "Ya" : "Tidak"} />
                    <Fact label="Ikuti Sumber" value={calendar.follows_source ? "Ya" : "Tidak"} />
                    <Fact label="Sinkron Terakhir" value={calendar.last_sync_at ? formatWib(calendar.last_sync_at) : EMPTY} />
                </dl>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="p-4 md:p-6">
                    <ApprovalFlow flow={calendar.approval_flow} />
                </CardContent>
            </Card>

            <Tabs value={tab} onValueChange={(next) => onTabChange(next as CalendarDetailTab)}>
                <TabsList>
                    <TabsTrigger value="hari">Hari</TabsTrigger>
                    <TabsTrigger value="lokasi">Lokasi</TabsTrigger>
                </TabsList>
                <Card className="mt-4 rounded-md border-border shadow-none">
                    <CardContent className="space-y-4 p-4 md:p-6">
                        <TabsContent value="hari">
                            <DayTable
                                calendarId={id}
                                year={year}
                                includeCancelled={includeCancelled}
                                canManage={canManage}
                                onYearChange={onYearChange}
                                onIncludeCancelledChange={onIncludeCancelledChange}
                            />
                        </TabsContent>
                        <TabsContent value="lokasi" className="space-y-4">
                            <Can perm={PERMISSIONS.calendar.manage}>
                                <div className="flex justify-end">
                                    <Button type="button" variant="outline" onClick={() => setLocationOpen(true)}>
                                        Tautkan Lokasi
                                    </Button>
                                </div>
                            </Can>
                            <LocationTab calendarId={id} />
                        </TabsContent>
                    </CardContent>
                </Card>
            </Tabs>

            {canManage && (
                <>
                    <CalendarPanel open={editOpen} mode="edit" calendar={calendar} onClose={() => setEditOpen(false)} />
                    <LocationPanel open={locationOpen} calendarId={id} companyId={calendar.company.id} onClose={() => setLocationOpen(false)} />
                </>
            )}
        </div>
    );
}
