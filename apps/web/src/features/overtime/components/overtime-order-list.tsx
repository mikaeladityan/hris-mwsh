import { useState } from "react";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { PERMISSIONS } from "@/shared/permissions";
import { ORDER_LIST_TAKE, countOrderFilters, toOrderListQuery, type OrderListSearch } from "../overtime-orders.search";
import { useOvertimeOrderCreateSlot, useOvertimeOrderList } from "../use.overtime";
import { OvertimeCreatePanel } from "./overtime-create-panel";
import { OvertimeOrderColumns } from "./overtime-order-columns";
import { OvertimeOrderFilters } from "./overtime-order-filters";

const columns = OvertimeOrderColumns();

interface Props {
    search: OrderListSearch;
    onSearch: (next: OrderListSearch) => void;
}

/**
 * `/lembur/perintah`: list report of the orders in the scope of the caller (overtime ui.md → Order list; DS-F02). Paged with
 * take 25; the search, the filters, and the page live in the URL. The primary action `Buat Perintah` needs
 * `overtime:order:create`. The create slot lives here, so a lost answer survives a close of the panel (FS12).
 */
export function OvertimeOrderList({ search, onSearch }: Props) {
    usePageTitle("Perintah Lembur");
    const list = useOvertimeOrderList(toOrderListQuery(search));
    const createSlot = useOvertimeOrderCreateSlot();
    const [creating, setCreating] = useState(false);
    const items = list.data?.items ?? [];
    // The search is a filter for the empty state too: a list with a search that is empty is not "Belum ada perintah".
    const narrowed = countOrderFilters(search) > 0 || Boolean(search.search);

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Perintah Lembur</h1>
                <Can perm={PERMISSIONS.overtime.orderCreate}>
                    <Button type="button" onClick={() => setCreating(true)}>
                        <Plus aria-hidden className="size-4" /> Buat Perintah
                    </Button>
                </Can>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <OvertimeOrderFilters search={search} onSearch={onSearch} />
                    <div className="border-t border-border pt-4">
                        {list.isError ? (
                            <TableLoadError object="perintah lembur" onRetry={() => void list.refetch()} />
                        ) : list.isLoading ? (
                            <TableSkeleton />
                        ) : !list.isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">{narrowed ? "Tidak ada perintah untuk filter ini" : "Belum ada perintah lembur"}</p>
                                {narrowed && (
                                    <Button type="button" variant="outline" onClick={() => onSearch({ page: 1 })}>
                                        Reset Filter
                                    </Button>
                                )}
                            </div>
                        ) : (
                            <DataTable
                                tableId="overtime-order-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={search.page}
                                pageSize={ORDER_LIST_TAKE}
                                total={list.data?.total ?? 0}
                                pageLength={[ORDER_LIST_TAKE]}
                                onPageChange={(page) => onSearch({ ...search, page })}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                    </div>
                </CardContent>
            </Card>
            <OvertimeCreatePanel slot={createSlot} open={creating} onClose={() => setCreating(false)} />
        </div>
    );
}
