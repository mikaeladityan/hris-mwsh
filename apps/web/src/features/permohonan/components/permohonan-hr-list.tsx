import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { useReturnToLastPage } from "@/lib/list-page";
import { PERMISSIONS } from "@/shared/permissions";
import { HR_LIST_TAKE, countHrFilters, toHrListQuery, type HrListSearch } from "../permohonan-hr.search";
import { usePermohonanList } from "../use.permohonan";
import { PermohonanHrColumns } from "./permohonan-hr-columns";
import { PermohonanHrFilters } from "./permohonan-hr-filters";

const columns = PermohonanHrColumns();

interface Props {
    search: HrListSearch;
    onSearch: (next: HrListSearch) => void;
}

/**
 * `/permohonan`: list report of every request in the company access list (permohonan ui.md → HR list; DS-F02). Paged with
 * take 25; filters and page live in the URL. The primary action `Buat untuk Karyawan` needs `permohonan:create:onbehalf`.
 */
export function PermohonanHrList({ search, onSearch }: Props) {
    usePageTitle("Daftar Permohonan");
    const list = usePermohonanList(toHrListQuery(search));
    const items = list.data?.items ?? [];
    const hasFilter = countHrFilters(search) > 0;
    const take = search.take ?? HR_LIST_TAKE;
    // A page behind the last page keeps its pager and moves to the last page, with the same filters (DS-G06).
    useReturnToLastPage({ page: search.page, total: list.data?.total, take, settled: !list.isFetching, onPage: (page) => onSearch({ ...search, page }) });

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Daftar Permohonan</h1>
                <Can perm={PERMISSIONS.permohonan.createOnbehalf}>
                    <Button asChild>
                        <Link to="/permohonan/buat">
                            <Plus aria-hidden className="size-4" /> Buat untuk Karyawan
                        </Link>
                    </Button>
                </Can>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <PermohonanHrFilters search={search} onSearch={onSearch} />
                    <div className="border-t border-border pt-4">
                        {list.isError ? (
                            <TableLoadError object="permohonan" onRetry={() => void list.refetch()} />
                        ) : list.isLoading ? (
                            <TableSkeleton />
                        ) : !list.isFetching && list.data?.total === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">{hasFilter ? "Tidak ada permohonan untuk filter ini" : "Belum ada permohonan"}</p>
                                {hasFilter && (
                                    <Button type="button" variant="outline" onClick={() => onSearch({ page: 1 })}>
                                        Reset Filter
                                    </Button>
                                )}
                            </div>
                        ) : (
                            <DataTable
                                tableId="permohonan-hr-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={search.page}
                                pageSize={take}
                                total={list.data?.total ?? 0}
                                pageLength={[take]}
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
