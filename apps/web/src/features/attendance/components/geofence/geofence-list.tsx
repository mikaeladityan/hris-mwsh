import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { SelectFilter } from "@/components/ui/form/select";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseAttendanceGeofenceListDTO } from "@/lib/contract-types";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { ATTENDANCE_PAGE_SIZE } from "@/features/attendance/attendance.queries";
import { formatDateHeading } from "@/features/attendance/today.logic";
import { useAttendanceGeofences } from "@/features/attendance/use.attendance";
import { useGeofencesListState } from "@/features/attendance/use.attendance-list-state";

type AttendanceGeofenceLocationRowDTO = ResponseAttendanceGeofenceListDTO["items"][number];

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";

const COLUMNS: ColumnDef<AttendanceGeofenceLocationRowDTO>[] = [
  {
    id: "location",
    meta: { label: "Lokasi" },
    header: () => plainHeader("Lokasi"),
    cell: ({ row }) => (
      <Link to="/attendance/geofences/$locationId" params={{ locationId: row.original.location_id }} className="text-sm font-bold text-foreground hover:underline">
        {row.original.location_name}
      </Link>
    ),
  },
  { id: "company", meta: { label: "Perusahaan" }, header: () => plainHeader("Perusahaan"), cell: ({ row }) => <span className="text-sm">{row.original.company_name}</span> },
  {
    id: "active_valid_from",
    meta: { label: "Berlaku Sejak" },
    header: () => plainHeader("Versi Aktif"),
    cell: ({ row }) => (
      <span className="text-sm">{row.original.active_valid_from ? formatDateHeading(row.original.active_valid_from) : EMPTY}</span>
    ),
  },
  { id: "zone_count", meta: { label: "Jumlah Titik" }, header: () => plainHeader("Jumlah Titik"), cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.zone_count}</span> },
];

/** `/attendance/geofences`: list report of the locations with the current Versi Titik Absen (attendance ui.md → Titik Absen). */
export function GeofenceList() {
  usePageTitle("Titik Absen");
  const table = useGeofencesListState();
  const query = useAttendanceGeofences(table.queryParams);
  const companies = useLookupCompanies({});
  const items = query.data?.items ?? [];

  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Titik Absen</h1>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/50 p-4">
            <SelectFilter
              aria-label="Perusahaan"
              value={table.queryParams.company_id ?? null}
              onChange={(value) => table.setCompany(String(value))}
              onReset={() => table.setCompany(undefined)}
              options={(companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
              isLoading={companies.isLoading}
              canSearching
              placeholder="Semua Perusahaan"
              className="min-w-[200px]"
            />
          </div>
          <div className="border-t border-border pt-4">
            {query.isError ? (
              <TableLoadError object="titik absen" onRetry={() => void query.refetch()} />
            ) : query.isLoading ? (
              <TableSkeleton />
            ) : !query.isFetching && items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">Belum ada titik absen. Buat versi pertama.</p>
            ) : (
              <DataTable
                tableId="attendance-geofences"
                columns={COLUMNS}
                data={items}
                getRowId={(row) => row.location_id}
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
