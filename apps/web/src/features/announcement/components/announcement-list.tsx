import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { PERMISSIONS } from "@/shared/permissions";
import { ANNOUNCEMENT_LIST_TAKE, useAnnouncementQuery, useAnnouncementTableState } from "../use.announcement";
import { AnnouncementListColumns } from "./announcement-list-columns";
import { AnnouncementListFilters } from "./announcement-list-filters";

const CreateLink = () => (
  <Can perm={PERMISSIONS.announcement.manage}>
    <Button asChild>
      <Link to="/announcement/new">
        <Plus aria-hidden className="size-4" /> Buat Pengumuman
      </Link>
    </Button>
  </Can>
);

/**
 * `/announcement`: list report, paged, 25 rows (announcement/ui.md; DS-F02). Title with the primary action, the filter
 * row, then the table. Filters, sort, and page live in the URL (FD04). The API scopes the rows to the company access list
 * (BR24) and the screen shows what it sends (FU06).
 */
export function AnnouncementList() {
  usePageTitle("Pengumuman");
  const table = useAnnouncementTableState();
  const { items, total, isLoading, isFetching, isError, refetch } = useAnnouncementQuery(table.queryParams);
  const { sortBy, sortOrder, status, company_id } = table.queryParams;
  const hasFilter = Boolean(status || company_id);

  const columns = useMemo(
    () =>
      AnnouncementListColumns({
        sortBy,
        sortOrder,
        // First click sorts ascending; a second click on the same column reverses it.
        onSort: (key) => {
          const column = key as NonNullable<typeof sortBy>;
          table.setSort(column, sortBy === key && sortOrder === "asc" ? "desc" : "asc");
        },
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `table.setSort` is the only member of `table` used
    [sortBy, sortOrder, table.setSort],
  );

  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Pengumuman</h1>
        <CreateLink />
      </div>

      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-4 p-4 md:p-6">
          <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
            <AnnouncementListFilters table={table} />
          </div>

          <div className="border-t border-border pt-4">
            {isError ? (
              <TableLoadError object="pengumuman" onRetry={() => void refetch()} />
            ) : isLoading ? (
              <TableSkeleton />
            ) : !isFetching && items.length === 0 ? (
              <div className="flex flex-col items-center gap-3 py-10 text-center">
                <p className="text-sm text-muted-foreground">
                  {hasFilter ? "Tidak ada pengumuman yang cocok. Ubah filter." : "Belum ada pengumuman."}
                </p>
                {!hasFilter && <CreateLink />}
              </div>
            ) : (
              <DataTable
                tableId="announcement-list"
                columns={columns}
                data={items}
                getRowId={(row) => row.id}
                page={table.page}
                pageSize={table.take}
                total={total}
                pageLength={[ANNOUNCEMENT_LIST_TAKE]}
                onPageChange={table.setPage}
                onPageSizeChange={() => undefined}
              />
            )}
            {isFetching && !isLoading ? <p className="mt-2 text-xs text-muted-foreground">Memperbarui data…</p> : null}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
