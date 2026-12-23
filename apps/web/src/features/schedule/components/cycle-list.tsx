import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseScheduleCycleListItemDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { toCycleListQuery, type CycleListSearch } from "../cycle-list.search";
import { SCHEDULE_LIST_TAKE } from "../schedule.queries";
import { useScheduleCycles } from "../use.schedule";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const ACTIVE_STYLES = { true: "border-success/25 bg-success/10 text-success", false: "border-border bg-muted text-muted-foreground" } as const;

const columns: ColumnDef<ResponseScheduleCycleListItemDTO>[] = [
    {
        id: "name",
        meta: { label: "Nama" },
        header: () => plainHeader("Nama"),
        cell: ({ row }) => (
            <Link to="/schedule/cycles/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.name}
            </Link>
        ),
    },
    { id: "location", meta: { label: "Lokasi" }, header: () => plainHeader("Lokasi"), cell: ({ row }) => <span className="text-sm">{row.original.location.name}</span> },
    { id: "weeks", meta: { label: "Jumlah Minggu" }, header: () => plainHeader("Jumlah Minggu"), cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.weeks}</span> },
    {
        id: "anchor",
        meta: { label: "Tanggal Mulai" },
        header: () => plainHeader("Tanggal Mulai"),
        cell: ({ row }) => <span className="text-sm tabular-nums">{formatCalendarDate(new Date(`${row.original.anchor_date}T00:00:00Z`))}</span>,
    },
    { id: "members", meta: { label: "Anggota" }, header: () => plainHeader("Anggota"), cell: ({ row }) => <span className="text-sm tabular-nums">{row.original.member_count}</span> },
    {
        id: "active",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={ACTIVE_STYLES[`${row.original.active}`]}>{row.original.active ? "Aktif" : "Nonaktif"}</StatusPill>,
    },
];

interface Props {
    search: CycleListSearch;
    onSearch: (next: CycleListSearch) => void;
}

/** `/schedule/cycles`: list report of the Siklus (ui.md → Siklus). The primary action is `Tambah Siklus`; filters and page live in the URL. */
export function CycleList({ search, onSearch }: Props) {
    usePageTitle("Siklus");
    const cycles = useScheduleCycles(toCycleListQuery(search, SCHEDULE_LIST_TAKE));
    const items = cycles.data?.items ?? [];
    const hasFilter = Boolean(search.search || search.location_id || search.status);
    const add = (
        <Can perm={PERMISSIONS.schedule.rosterManage}>
            <Button asChild>
                <Link to="/schedule/cycles/new">
                    <Plus aria-hidden className="size-4" /> Tambah Siklus
                </Link>
            </Button>
        </Can>
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Siklus</h1>
                {add}
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="flex flex-wrap items-center gap-3 rounded-md border border-border bg-muted/50 p-4">
                        <Input
                            aria-label="Cari nama"
                            placeholder="Cari nama"
                            className="h-9 w-56"
                            value={search.search ?? ""}
                            onChange={(event) => onSearch({ ...search, page: 1, search: event.target.value || undefined })}
                        />
                        <ToggleGroup
                            type="single"
                            variant="outline"
                            size="sm"
                            aria-label="Status"
                            value={search.status ?? "semua"}
                            onValueChange={(next) => next && onSearch({ ...search, page: 1, status: next === "semua" ? undefined : (next as "aktif" | "nonaktif") })}
                        >
                            <ToggleGroupItem value="semua" className="flex-none px-3">
                                Semua
                            </ToggleGroupItem>
                            <ToggleGroupItem value="aktif" className="flex-none px-3">
                                Aktif
                            </ToggleGroupItem>
                            <ToggleGroupItem value="nonaktif" className="flex-none px-3">
                                Nonaktif
                            </ToggleGroupItem>
                        </ToggleGroup>
                    </div>
                    <div className="border-t border-border pt-4">
                        {cycles.isError ? (
                            <TableLoadError object="siklus" onRetry={() => void cycles.refetch()} />
                        ) : cycles.isLoading ? (
                            <TableSkeleton />
                        ) : !cycles.isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">{hasFilter ? "Tidak ada siklus untuk filter ini." : "Belum ada siklus."}</p>
                                {!hasFilter && add}
                            </div>
                        ) : (
                            <DataTable
                                tableId="schedule-cycle-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={search.page}
                                pageSize={SCHEDULE_LIST_TAKE}
                                total={cycles.data?.total ?? 0}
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
