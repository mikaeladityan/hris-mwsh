import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { AttendanceGeofenceExceptionRowDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { EXCEPTION_STATUS_LABELS } from "@/features/attendance/attendance.labels";
import { ATTENDANCE_PAGE_SIZE } from "@/features/attendance/attendance.queries";
import { formatDateHeading } from "@/features/attendance/today.logic";
import { useAttendanceEmployeeLookup, useAttendanceGeofenceExceptions } from "@/features/attendance/use.attendance";
import { useExceptionCancelSlot } from "@/features/attendance/use.attendance-commands";
import { useExceptionsListState } from "@/features/attendance/use.attendance-list-state";
import { ExceptionCancelDialog } from "./exception-cancel-dialog";
import { ExceptionPanel } from "./exception-panel";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const STATUS_OPTIONS: Option[] = Object.entries(EXCEPTION_STATUS_LABELS).map(([value, label]) => ({ value, label }));

const columnsFor = (onCancel: (id: string) => void): ColumnDef<AttendanceGeofenceExceptionRowDTO>[] => [
  {
    id: "employee",
    meta: { label: "Karyawan" },
    header: () => plainHeader("Karyawan"),
    cell: ({ row }) => (
      <span className="text-sm">
        <span className="font-bold">{row.original.employee_number}</span> · {row.original.employee_name}
      </span>
    ),
  },
  { id: "valid_from", meta: { label: "Dari" }, header: () => plainHeader("Dari"), cell: ({ row }) => <span className="text-sm">{formatDateHeading(row.original.valid_from)}</span> },
  {
    id: "valid_until",
    meta: { label: "Sampai" },
    header: () => plainHeader("Sampai"),
    cell: ({ row }) => <span className="text-sm">{formatDateHeading(row.original.valid_until)}</span>,
  },
  // The reason is plain text: React escapes it (AC69).
  { id: "reason", meta: { label: "Alasan" }, header: () => plainHeader("Alasan"), cell: ({ row }) => <span className="block max-w-[280px] whitespace-pre-wrap break-words text-sm">{row.original.reason}</span> },
  { id: "actor", meta: { label: "Dibuat Oleh" }, header: () => plainHeader("Dibuat Oleh"), cell: ({ row }) => <span className="text-sm">{row.original.created_by_name ?? "—"}</span> },
  {
    id: "status",
    meta: { label: "Status" },
    header: () => plainHeader("Status"),
    cell: ({ row }) => <Badge variant="secondary">{EXCEPTION_STATUS_LABELS[row.original.status]}</Badge>,
  },
  {
    id: "actions",
    meta: { label: "Aksi" },
    header: () => plainHeader("Aksi"),
    cell: ({ row }) =>
      row.original.status === "UPCOMING" || row.original.status === "ACTIVE" ? (
        <Can perm={PERMISSIONS.attendance.geofenceManage}>
          <Button type="button" variant="outline" size="sm" onClick={() => onCancel(row.original.id)}>
            Batalkan
          </Button>
        </Can>
      ) : null,
  },
];

/** `/attendance/geofence-exceptions`: list report with a side panel (attendance ui.md → Pengecualian Titik Absen). */
export function ExceptionsList() {
  usePageTitle("Pengecualian Titik Absen");
  const table = useExceptionsListState();
  const query = useAttendanceGeofenceExceptions(table.queryParams);
  const [employeeSearch, setEmployeeSearch] = useState("");
  const employees = useAttendanceEmployeeLookup({ search: employeeSearch || undefined, take: 20 });
  const [panelOpen, setPanelOpen] = useState(false);
  const [cancelId, setCancelId] = useState<string | null>(null);
  // The attempt slot stays here, in the list that stays mounted: a lost answer survives a close of the dialog (FS12).
  const cancelSlot = useExceptionCancelSlot();
  const columns = useMemo(() => columnsFor(setCancelId), []);
  const items = query.data?.items ?? [];

  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Pengecualian Titik Absen</h1>
        <Can perm={PERMISSIONS.attendance.geofenceManage}>
          <Button type="button" onClick={() => setPanelOpen(true)}>
            <Plus aria-hidden className="mr-1 size-4" /> Tambah Pengecualian
          </Button>
        </Can>
      </div>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/50 p-4">
            <SelectFilter
              aria-label="Karyawan"
              value={table.queryParams.employee_id ?? null}
              onChange={(value) => table.setEmployee(String(value))}
              onReset={() => table.setEmployee(undefined)}
              options={(employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
              isLoading={employees.isLoading}
              canSearching
              serverSearch
              onSearchChange={setEmployeeSearch}
              searchMaxLength={50}
              placeholder="Semua Karyawan"
              className="min-w-[220px]"
            />
            <SelectFilter
              aria-label="Status"
              value={table.queryParams.status}
              onChange={(value) => table.setStatus(value as NonNullable<typeof table.queryParams.status>)}
              onReset={() => table.setStatus(undefined)}
              options={STATUS_OPTIONS}
              placeholder="Aktif"
              className="min-w-[150px]"
            />
          </div>
          <div className="border-t border-border pt-4">
            {query.isError ? (
              <TableLoadError object="pengecualian" onRetry={() => void query.refetch()} />
            ) : query.isLoading ? (
              <TableSkeleton />
            ) : !query.isFetching && items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">Tidak ada pengecualian untuk filter ini.</p>
            ) : (
              <DataTable
                tableId="attendance-geofence-exceptions"
                columns={columns}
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
      <ExceptionPanel open={panelOpen} onClose={() => setPanelOpen(false)} />
      <ExceptionCancelDialog exceptionId={cancelId} slot={cancelSlot} onClose={() => setCancelId(null)} />
    </div>
  );
}
