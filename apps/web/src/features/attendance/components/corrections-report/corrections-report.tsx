import type { ColumnDef } from "@tanstack/react-table";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { MonthPicker } from "@/components/ui/form/month-picker";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseAttendanceCorrectionReportDTO } from "@/lib/contract-types";
import { CORRECTION_TARGET_LABELS, UNNAMED_ACTOR_LABEL } from "@/features/attendance/attendance.labels";
import { ATTENDANCE_PAGE_SIZE } from "@/features/attendance/attendance.queries";
import { currentMonth, monthLabel } from "@/features/attendance/history.logic";
import { useAttendanceCorrectionReport } from "@/features/attendance/use.attendance";
import { useCorrectionsReportListState } from "@/features/attendance/use.attendance-list-state";

type Row = ResponseAttendanceCorrectionReportDTO["items"][number];

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const toPicker = (month: string) => ({ year: Number(month.slice(0, 4)), month: Number(month.slice(5, 7)) });

const COLUMNS: ColumnDef<Row>[] = [
  {
    id: "actor",
    meta: { label: "Pelaku" },
    header: () => plainHeader("Pelaku"),
    cell: ({ row }) => <span className="text-sm font-bold">{row.original.actor_name?.trim() || UNNAMED_ACTOR_LABEL}</span>,
  },
  { id: "month", meta: { label: "Bulan" }, header: () => plainHeader("Bulan"), cell: ({ row }) => <span className="text-sm">{monthLabel(row.original.month)}</span> },
  { id: "count", meta: { label: "Jumlah" }, header: () => plainHeader("Jumlah"), cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.count}</span> },
  {
    id: "kinds",
    meta: { label: "Jenis" },
    header: () => plainHeader("Jenis"),
    cell: ({ row }) => (
      <span className="text-sm">{row.original.kinds.map((kind) => `${CORRECTION_TARGET_LABELS[kind.target]} (${kind.count})`).join(", ")}</span>
    ),
  },
];

/** `/attendance/reports/corrections`: list report of the corrections for each actor and month (BR44, AC57). Admin only. */
export function CorrectionsReport() {
  usePageTitle("Laporan Koreksi");
  const table = useCorrectionsReportListState();
  const query = useAttendanceCorrectionReport(table.queryParams);
  const items = query.data?.items ?? [];

  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Laporan Koreksi</h1>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/50 p-4">
            <MonthPicker
              className="w-[170px]"
              value={toPicker(table.queryParams.month)}
              max={toPicker(currentMonth(Date.now()))}
              onChange={(value) => table.setMonth(`${value.year}-${String(value.month).padStart(2, "0")}`)}
            />
          </div>
          <div className="border-t border-border pt-4">
            {query.isError ? (
              <TableLoadError object="laporan koreksi" onRetry={() => void query.refetch()} />
            ) : query.isLoading ? (
              <TableSkeleton />
            ) : !query.isFetching && items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">Tidak ada koreksi pada bulan ini.</p>
            ) : (
              <DataTable
                tableId="attendance-corrections-report"
                columns={COLUMNS}
                data={items}
                getRowId={(row) => `${row.actor_account_id}:${row.month}`}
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
