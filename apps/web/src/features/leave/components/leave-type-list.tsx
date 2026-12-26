import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import { useReturnToLastPage } from "@/lib/list-page";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_ADMIN_TAKE, toTypeListQuery, type TypeListSearch } from "../leave-list.search";
import { DEDUCTS_LABELS, DOCUMENT_RULE_LABELS } from "../leave.labels";
import { useLeaveTypeList, useLeaveTypeToggleSlot } from "../use.leave";
import { LeaveTypeResendNotice, LeaveTypeToggle, LeaveTypeToggleSlotContext } from "./leave-type-toggle";

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const ACTIVE_STYLES = {
    true: "border-success/25 bg-success/10 text-success",
    false: "border-border bg-muted text-muted-foreground",
} as const;
const STATUS_OPTIONS: Option[] = [
    { value: "true", label: "Aktif" },
    { value: "false", label: "Nonaktif" },
];
/** Writing a type needs the key and the all-company access: a type is global (leave ui.md → Permission matrix). */
const WRITE_PERMS = [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll];

const columns: ColumnDef<LeaveTypeDTO>[] = [
    {
        id: "code",
        meta: { label: "Kode" },
        header: () => plainHeader("Kode"),
        cell: ({ row }) => (
            <Link to="/master-data/jenis-cuti/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                {row.original.code}
            </Link>
        ),
    },
    { id: "name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm">{row.original.name}</span> },
    {
        id: "deducts",
        meta: { label: "Mengurangi Saldo" },
        header: () => plainHeader("Mengurangi Saldo"),
        cell: ({ row }) => <span className="text-sm">{DEDUCTS_LABELS[row.original.deducts]}</span>,
    },
    {
        id: "paid",
        meta: { label: "Berbayar" },
        header: () => plainHeader("Berbayar"),
        cell: ({ row }) => <span className="text-sm">{row.original.paid ? "Ya" : "Tidak"}</span>,
    },
    {
        id: "document_rule",
        meta: { label: "Dokumen" },
        header: () => plainHeader("Dokumen"),
        cell: ({ row }) => <span className="text-sm">{DOCUMENT_RULE_LABELS[row.original.document_rule]}</span>,
    },
    {
        id: "active",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={ACTIVE_STYLES[`${row.original.active}`]}>{row.original.active ? "Aktif" : "Nonaktif"}</StatusPill>,
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) => (
            <Can allOf={WRITE_PERMS}>
                <LeaveTypeToggle type={row.original} />
            </Can>
        ),
    },
];

interface Props {
    search: TypeListSearch;
    onSearch: (next: TypeListSearch) => void;
}

/**
 * `/master-data/jenis-cuti`: list report of the leave types (leave ui.md → Leave types; DS-F02). Paged with take 25. The list
 * is readable with `master-data:manage`; `Tambah Jenis` and the row actions also need all-company access (a type is global).
 */
export function LeaveTypeList({ search, onSearch }: Props) {
    usePageTitle("Jenis Cuti/Izin");
    const types = useLeaveTypeList(toTypeListQuery(search));
    const items = types.data?.items ?? [];
    // One slot for every row: a lost answer stays reachable when a filter or page change removes its row (FS12, DS-M07).
    const toggleSlot = useLeaveTypeToggleSlot();
    // A page behind the last page keeps its pager and moves to the last page, with the same filter (DS-F02).
    useReturnToLastPage({
        page: search.page,
        total: types.data?.total,
        take: LEAVE_ADMIN_TAKE,
        settled: !types.isFetching,
        onPage: (page) => onSearch({ ...search, page }),
    });

    return (
        <LeaveTypeToggleSlotContext.Provider value={toggleSlot}>
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Jenis Cuti/Izin</h1>
                <Can allOf={WRITE_PERMS}>
                    <Button asChild>
                        <Link to="/master-data/jenis-cuti/baru">
                            <Plus aria-hidden className="size-4" /> Tambah Jenis
                        </Link>
                    </Button>
                </Can>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <LeaveTypeResendNotice slot={toggleSlot} />
                    <div className="flex flex-wrap items-center gap-2">
                        <SelectFilter
                            aria-label="Status"
                            value={search.active === undefined ? null : String(search.active)}
                            onChange={(value) => onSearch({ page: 1, active: value === "true" })}
                            onReset={() => onSearch({ page: 1 })}
                            options={STATUS_OPTIONS}
                            placeholder="Semua Status"
                        />
                    </div>
                    <div className="border-t border-border pt-4">
                        {types.isError ? (
                            <TableLoadError object="jenis cuti" onRetry={() => void types.refetch()} />
                        ) : types.isLoading ? (
                            <TableSkeleton />
                        ) : !types.isFetching && types.data?.total === 0 ? (
                            <p className="py-10 text-center text-sm text-muted-foreground">Belum ada jenis cuti</p>
                        ) : (
                            <DataTable
                                tableId="leave-types"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={search.page}
                                pageSize={LEAVE_ADMIN_TAKE}
                                total={types.data?.total ?? 0}
                                pageLength={[LEAVE_ADMIN_TAKE]}
                                onPageChange={(page) => onSearch({ ...search, page })}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                    </div>
                </CardContent>
            </Card>
        </div>
        </LeaveTypeToggleSlotContext.Provider>
    );
}
