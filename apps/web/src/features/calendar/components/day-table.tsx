import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Label } from "@/components/ui/label";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { StatusPill } from "@/components/ui/status-pill";
import { Switch } from "@/components/ui/switch";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseCalendarEntryDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import {
    CALENDAR_EFFECT_LABELS,
    CALENDAR_ENTRY_STATUS_LABELS,
    CALENDAR_ENTRY_STATUS_STYLES,
    CALENDAR_ORIGIN_LABELS,
} from "../calendar.labels";
import { useCalendarEntries } from "../use.calendar";

const EMPTY = "—";
const YEAR_SPAN = 2;
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;

const weekday = (isoDate: string) => new Date(isoDate).toLocaleDateString("id-ID", { timeZone: "UTC", weekday: "long" });
const workTime = (entry: ResponseCalendarEntryDTO) =>
    entry.effect === "HALF" && entry.work_from && entry.work_until ? `${entry.work_from}–${entry.work_until}` : EMPTY;

/** The two request links of a row: the request that created it, and the one that cancelled it (C-AC16, C-AC41). */
function ChangeLinks({ entry }: { entry: ResponseCalendarEntryDTO }) {
    return (
        <div className="flex flex-col gap-0.5">
            <Link to="/calendar/changes/$id" params={{ id: entry.created_by_change_id }} className="text-xs font-bold text-primary hover:underline">
                Lihat Perubahan
            </Link>
            {entry.cancelled_by_change_id && (
                <Link to="/calendar/changes/$id" params={{ id: entry.cancelled_by_change_id }} className="text-xs font-bold text-primary hover:underline">
                    Lihat Pembatalan
                </Link>
            )}
        </div>
    );
}

/**
 * Columns of the day table (calendar/ui.md → Detail). Each row shows the effective value only; the source value stays
 * out of the screen (C-AC41). The row menu is only for a maker and only for a live row.
 */
function dayColumns(calendarId: string, canManage: boolean): ColumnDef<ResponseCalendarEntryDTO>[] {
    const columns: ColumnDef<ResponseCalendarEntryDTO>[] = [
        {
            id: "entry_date",
            meta: { label: "Tanggal" },
            header: () => plainHeader("Tanggal"),
            cell: ({ row }) => <span className="text-sm font-bold tabular-nums text-foreground">{formatCalendarDate(new Date(row.original.entry_date))}</span>,
        },
        {
            id: "weekday",
            meta: { label: "Hari" },
            header: () => plainHeader("Hari"),
            cell: ({ row }) => <span className="text-sm text-foreground">{weekday(row.original.entry_date)}</span>,
        },
        {
            id: "effect",
            meta: { label: "Efek" },
            header: () => plainHeader("Efek"),
            cell: ({ row }) => <span className="text-sm text-foreground">{CALENDAR_EFFECT_LABELS[row.original.effect]}</span>,
        },
        {
            id: "day_type",
            meta: { label: "Jenis" },
            header: () => plainHeader("Jenis"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.day_type.name}</span>,
        },
        {
            id: "name",
            meta: { label: "Nama" },
            header: () => plainHeader("Nama"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.name}</span>,
        },
        {
            id: "work_time",
            meta: { label: "Jam" },
            header: () => plainHeader("Jam"),
            cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{workTime(row.original)}</span>,
        },
        {
            id: "employee_types",
            meta: { label: "Berlaku Untuk" },
            header: () => plainHeader("Berlaku Untuk"),
            cell: ({ row }) => (
                <span className="text-sm text-foreground">
                    {row.original.employee_types.length === 0 ? "Semua" : row.original.employee_types.map((type) => type.name).join(", ")}
                </span>
            ),
        },
        {
            id: "origin",
            meta: { label: "Asal" },
            header: () => plainHeader("Asal"),
            cell: ({ row }) => <span className="text-sm text-foreground">{CALENDAR_ORIGIN_LABELS[row.original.origin]}</span>,
        },
        {
            id: "status",
            meta: { label: "Status" },
            header: () => plainHeader("Status"),
            cell: ({ row }) => (
                <StatusPill className={CALENDAR_ENTRY_STATUS_STYLES[row.original.status]}>{CALENDAR_ENTRY_STATUS_LABELS[row.original.status]}</StatusPill>
            ),
        },
        {
            id: "changes",
            meta: { label: "Perubahan" },
            header: () => plainHeader("Perubahan"),
            cell: ({ row }) => <ChangeLinks entry={row.original} />,
        },
    ];
    if (!canManage) return columns;
    columns.push({
        id: "actions",
        meta: { label: "Aksi" },
        header: "",
        cell: ({ row }) =>
            row.original.status === "LIVE" ? (
                <div className="flex justify-end">
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button size="icon" variant="ghost" aria-label="Aksi">
                                <MoreHorizontal className="size-4" aria-hidden />
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-48">
                            <DropdownMenuItem asChild>
                                <Link to="/calendar/changes/new" search={{ calendar_id: calendarId, entry_id: row.original.id }}>
                                    Ajukan Perubahan
                                </Link>
                            </DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            ) : null,
    });
    return columns;
}

type Props = {
    calendarId: string;
    year: number;
    includeCancelled: boolean;
    canManage: boolean;
    onYearChange: (year: number) => void;
    onIncludeCancelledChange: (value: boolean) => void;
};

/**
 * The tab "Hari": the day table of one year (calendar/ui.md → Detail). The year and the cancelled switch live in the URL
 * (FD04). The table is the whole year, so it has no paging. The year select is an outline control: the primary action is
 * "Ajukan Perubahan" in the page header (DS-B01).
 */
export function DayTable({ calendarId, year, includeCancelled, canManage, onYearChange, onIncludeCancelledChange }: Props) {
    const entries = useCalendarEntries(calendarId, { from: `${year}-01-01`, to: `${year}-12-31`, include_cancelled: includeCancelled });
    const items = entries.data?.items ?? [];
    const columns = useMemo(() => dayColumns(calendarId, canManage), [calendarId, canManage]);
    const yearOptions: Option[] = Array.from({ length: YEAR_SPAN * 2 + 1 }, (_, index) => {
        const value = year - YEAR_SPAN + index;
        return { value: String(value), label: String(value) };
    });

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <SelectFilter
                    aria-label="Tahun"
                    variant="outline"
                    value={String(year)}
                    onChange={(value) => onYearChange(Number(value))}
                    options={yearOptions}
                    className="min-w-[110px]"
                />
                <div className="flex items-center gap-2">
                    <Switch id="calendar-include-cancelled" checked={includeCancelled} onCheckedChange={onIncludeCancelledChange} aria-label="Tampilkan yang dibatalkan" />
                    <Label htmlFor="calendar-include-cancelled" className="text-xs font-medium text-foreground">
                        Tampilkan yang dibatalkan
                    </Label>
                </div>
            </div>
            {entries.isError ? (
                <TableLoadError object="hari kalender" onRetry={() => void entries.refetch()} />
            ) : entries.isLoading ? (
                <TableSkeleton />
            ) : !entries.isFetching && items.length === 0 ? (
                <p className="py-10 text-center text-sm text-muted-foreground">Belum ada hari pada tahun {year}.</p>
            ) : (
                <DataTable
                    tableId="calendar-days"
                    columns={columns}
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
            )}
        </div>
    );
}
