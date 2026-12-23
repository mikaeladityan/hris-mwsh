import { FilterX } from "lucide-react";
import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DateRangePickerFilter } from "@/components/ui/form/date-picker";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { AttendanceAnomalyRowDTO } from "@/lib/contract-types";
import { useDivisionLookup } from "@/features/organization/use.organization";
import { ANOMALY_KIND_LABELS } from "@/features/attendance/attendance.labels";
import { ATTENDANCE_PAGE_SIZE } from "@/features/attendance/attendance.queries";
import { instantToLocal } from "@/features/attendance/local-time";
import { DEFAULT_ZONE, formatClockWithZone, formatDateHeading } from "@/features/attendance/today.logic";
import { useAttendanceAnomalies } from "@/features/attendance/use.attendance";
import { useAnomaliesListState } from "@/features/attendance/use.attendance-list-state";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";

const KIND_OPTIONS: Option[] = Object.entries(ANOMALY_KIND_LABELS).map(([value, label]) => ({ value, label }));

/** Columns of the worklist (attendance ui.md → Antrean Anomali): the employee number first and bold (DS-G02). */
const COLUMNS: ColumnDef<AttendanceAnomalyRowDTO>[] = [
  {
    id: "employee_number",
    meta: { label: "No. Karyawan" },
    header: () => plainHeader("No. Karyawan"),
    cell: ({ row }) => (
      <Link to="/attendance/records/$id" params={{ id: row.original.record_id }} className="text-sm font-bold text-foreground hover:underline">
        {row.original.employee_number}
      </Link>
    ),
  },
  { id: "employee_name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm">{row.original.employee_name}</span> },
  {
    id: "work_date",
    meta: { label: "Tanggal" },
    header: () => plainHeader("Tanggal"),
    cell: ({ row }) => <span className="text-sm">{formatDateHeading(row.original.work_date)}</span>,
  },
  {
    id: "kind",
    meta: { label: "Anomali" },
    header: () => plainHeader("Anomali"),
    cell: ({ row }) => <Badge variant="secondary">{ANOMALY_KIND_LABELS[row.original.kind]}</Badge>,
  },
  {
    id: "minutes",
    meta: { label: "Menit" },
    header: () => plainHeader("Menit"),
    cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.minutes ?? EMPTY}</span>,
  },
  {
    id: "refused_attempts",
    meta: { label: "Percobaan Ditolak" },
    header: () => plainHeader("Percobaan Ditolak"),
    cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.refused_attempts}</span>,
  },
  {
    id: "since",
    meta: { label: "Sejak" },
    header: () => plainHeader("Sejak"),
    cell: ({ row }) => (
      <span className="text-sm tabular-nums">
        {formatDateHeading(instantToLocal(row.original.since, row.original.time_zone ?? DEFAULT_ZONE)?.date ?? row.original.work_date)}{" "}
        {formatClockWithZone(row.original.since, row.original.time_zone)}
      </span>
    ),
  },
];

/**
 * `/attendance/anomalies`: worklist, paged, 25 rows (attendance ui.md → Antrean Anomali). It lists what needs a look, with the
 * employee, the date, the kind, and the count of refused attempts (BR20, BR41, AC52). Nothing here is a penalty (AC24).
 */
export function AnomaliesList() {
  usePageTitle("Antrean Anomali");
  const table = useAnomaliesListState();
  const query = useAttendanceAnomalies(table.queryParams);
  const divisions = useDivisionLookup({});
  const { kind, division_id, from, until } = table.queryParams;
  const items = query.data?.items ?? [];

  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Antrean Anomali</h1>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/50 p-4">
            <SelectFilter
              aria-label="Jenis"
              value={kind ?? null}
              onChange={(value) => table.setKind(value as NonNullable<typeof kind>)}
              onReset={() => table.setKind(undefined)}
              options={KIND_OPTIONS}
              placeholder="Semua Jenis"
              className="min-w-[190px]"
            />
            <SelectFilter
              aria-label="Divisi"
              value={division_id ?? null}
              onChange={(value) => table.setDivision(String(value))}
              onReset={() => table.setDivision(undefined)}
              options={(divisions.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }))}
              isLoading={divisions.isLoading}
              canSearching
              placeholder="Semua Divisi"
              className="min-w-[160px]"
            />
            <DateRangePickerFilter from={from} to={until} onChange={(range) => table.setRange(range.from, range.to)} className="w-[260px]" />
            <Button variant="ghost" size="sm" onClick={table.reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
              <FilterX aria-hidden className="mr-2 size-4" /> Reset
            </Button>
          </div>
          <div className="border-t border-border pt-4">
            {query.isError ? (
              <TableLoadError object="anomali absensi" onRetry={() => void query.refetch()} />
            ) : query.isLoading ? (
              <TableSkeleton />
            ) : !query.isFetching && items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">Tidak ada anomali.</p>
            ) : (
              <DataTable
                tableId="attendance-anomalies"
                columns={COLUMNS}
                data={items}
                getRowId={(row) => row.id}
                page={table.page}
                pageSize={table.take}
                total={query.data?.total ?? 0}
                pageLength={[ATTENDANCE_PAGE_SIZE]}
                onPageChange={table.setPage}
                onPageSizeChange={() => undefined}
              />
            )}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
