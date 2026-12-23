import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { DatePickerField } from "@/components/ui/form/date-picker";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseScheduleRosterListItemDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { defaultRosterStatus, toRosterListQuery, type RosterListSearch, type RosterListStatus } from "../roster-list.search";
import { ROSTER_STATUS_LABELS } from "../schedule.labels";
import { SCHEDULE_LIST_TAKE } from "../schedule.queries";
import { useScheduleRosters } from "../use.schedule";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const dateText = (date: string) => formatCalendarDate(new Date(`${date}T00:00:00Z`));
const KIND_LABELS: Record<ResponseScheduleRosterListItemDTO["revision_kind"], string> = { NORMAL: "Revisi", CORRECTION: "Koreksi" };

const columns: ColumnDef<ResponseScheduleRosterListItemDTO>[] = [
    {
        id: "location",
        meta: { label: "Lokasi" },
        header: () => plainHeader("Lokasi"),
        cell: ({ row }) => (
            <Link to="/schedule/rosters/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.location.name}
            </Link>
        ),
    },
    {
        id: "period",
        meta: { label: "Periode" },
        header: () => plainHeader("Periode"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{`${dateText(row.original.period_start)} – ${dateText(row.original.period_end)}`}</span>,
    },
    {
        id: "revision",
        meta: { label: "Revisi" },
        header: () => plainHeader("Revisi"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.revision_no}</span>,
    },
    {
        id: "kind",
        meta: { label: "Jenis" },
        header: () => plainHeader("Jenis"),
        cell: ({ row }) => <span className="text-sm">{KIND_LABELS[row.original.revision_kind]}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className="border-border bg-muted text-foreground">{ROSTER_STATUS_LABELS[row.original.status]}</StatusPill>,
    },
    {
        id: "employees",
        meta: { label: "Karyawan" },
        header: () => plainHeader("Karyawan"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.employee_count}</span>,
    },
];

const STATUS_CHOICES = [
    { value: "SUBMITTED", label: "Menunggu Persetujuan" },
    { value: "APPROVED", label: "Siap Dikunci" },
    { value: "ALL", label: "Semua" },
] as const;

interface Props {
    search: RosterListSearch;
    onSearch: (next: RosterListSearch) => void;
}

/**
 * `/schedule/rosters`: list report (ui.md → Daftar Jadwal Mingguan). It opens on "Menunggu Persetujuan" for an approver and on "Siap Dikunci"
 * for the lock key (BR55). No `Buat` button: the grid creates the Konsep (BR54). Filters and page live in the URL (FD04).
 */
export function RosterList({ search, onSearch }: Props) {
    usePageTitle("Jadwal Mingguan");
    const { has } = usePermissions();
    const fallback = defaultRosterStatus({ approve: has(PERMISSIONS.schedule.rosterApprove), lock: has(PERMISSIONS.schedule.rosterLock) });
    const query = useMemo(() => toRosterListQuery(search, SCHEDULE_LIST_TAKE, fallback), [search, fallback]);
    const roster = useScheduleRosters(query);
    const items = roster.data?.items ?? [];
    const active: RosterListStatus = search.status ?? fallback ?? "ALL";
    const hasFilter = Boolean(query.status || search.location_id || search.period_from || search.period_to);

    return (
        <div className="flex w-full flex-col gap-6">
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Jadwal Mingguan</h1>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="flex flex-wrap items-end gap-3 rounded-md border border-border bg-muted/50 p-4">
                        <ToggleGroup
                            type="single"
                            variant="outline"
                            size="sm"
                            aria-label="Status"
                            value={active}
                            onValueChange={(next) => next && onSearch({ ...search, page: 1, status: next as RosterListStatus })}
                        >
                            {STATUS_CHOICES.map((choice) => (
                                <ToggleGroupItem key={choice.value} value={choice.value} className="flex-none px-3">
                                    {choice.label}
                                </ToggleGroupItem>
                            ))}
                        </ToggleGroup>
                        <DatePickerField aria-label="Periode dari" clearable onClear={() => onSearch({ ...search, page: 1, period_from: undefined })} value={search.period_from ?? ""} onChange={(value) => onSearch({ ...search, page: 1, period_from: value || undefined })} />
                        <DatePickerField aria-label="Periode sampai" clearable onClear={() => onSearch({ ...search, page: 1, period_to: undefined })} value={search.period_to ?? ""} onChange={(value) => onSearch({ ...search, page: 1, period_to: value || undefined })} />
                    </div>
                    <div className="border-t border-border pt-4">
                        {roster.isError ? (
                            <TableLoadError object="jadwal mingguan" onRetry={() => void roster.refetch()} />
                        ) : roster.isLoading ? (
                            <TableSkeleton />
                        ) : !roster.isFetching && items.length === 0 ? (
                            <p className="py-10 text-center text-sm text-muted-foreground">
                                {hasFilter ? "Tidak ada jadwal untuk filter ini." : "Belum ada jadwal mingguan. Buka jadwal minggu depan dari grid untuk membuat Konsep."}
                            </p>
                        ) : (
                            <DataTable
                                tableId="schedule-roster-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={search.page}
                                pageSize={SCHEDULE_LIST_TAKE}
                                total={roster.data?.total ?? 0}
                                pageLength={[SCHEDULE_LIST_TAKE]}
                                onPageChange={(page) => onSearch({ ...search, page })}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
