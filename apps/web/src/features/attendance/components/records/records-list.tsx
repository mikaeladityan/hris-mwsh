import { useMemo } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { apiErrorCode } from "@/lib/api-error";
import { ATTENDANCE_PAGE_SIZE } from "@/features/attendance/attendance.queries";
import { useAttendanceRecords } from "@/features/attendance/use.attendance";
import { useRecordsListState } from "@/features/attendance/use.attendance-list-state";
import { RecordsColumns } from "./records-columns";
import { RecordsFilters } from "./records-filters";

export const FILTER_TOO_BROAD_TEXT = "Terlalu banyak data untuk ditampilkan (lebih dari 2.000 baris). Persempit filter, misalnya pilih karyawan atau divisi.";

/**
 * `/attendance/records`: list report, paged, 25 rows (attendance ui.md; DS-F02). The API scopes the rows to the manager
 * chain and the company access list (AC37), and above 2,000 matches it refuses with `FILTER_TOO_BROAD` (AC39): the page
 * then shows an Alert instead of the table.
 */
export function RecordsList() {
  usePageTitle("Riwayat Absensi");
  const table = useRecordsListState();
  const query = useAttendanceRecords(table.queryParams);
  const { sortBy, sortOrder } = table.queryParams;
  const items = query.data?.items ?? [];
  const tooBroad = query.isError && apiErrorCode(query.error) === "FILTER_TOO_BROAD";

  const columns = useMemo(
    () =>
      RecordsColumns({
        sortBy,
        sortOrder,
        onSort: (key) => {
          const column = key as NonNullable<typeof sortBy>;
          table.setSort(column, sortBy === key && sortOrder === "asc" ? "desc" : "asc");
        },
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `table.setSort` is the only member of `table` used
    [sortBy, sortOrder],
  );

  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Riwayat Absensi</h1>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
            <RecordsFilters table={table} />
          </div>
          <div className="border-t border-border pt-4">
            {tooBroad ? (
              <Alert variant="warning" data-testid="too-broad">
                <AlertDescription>{FILTER_TOO_BROAD_TEXT}</AlertDescription>
              </Alert>
            ) : query.isError ? (
              <TableLoadError object="absensi" onRetry={() => void query.refetch()} />
            ) : query.isLoading ? (
              <TableSkeleton />
            ) : !query.isFetching && items.length === 0 ? (
              <p className="py-10 text-center text-sm text-muted-foreground">Tidak ada absensi untuk filter ini.</p>
            ) : (
              <DataTable
                tableId="attendance-records"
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
    </div>
  );
}
