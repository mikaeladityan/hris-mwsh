import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { useSetAtom } from "jotai";
import { FilterX, MoreHorizontal, Plus, Search } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponseCalendarListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { CALENDAR_ACTIVE_LABELS, CALENDAR_ACTIVE_STYLES, CALENDAR_IN_USE_MESSAGE } from "../calendar.labels";
import { CALENDAR_LIST_TAKE, useCalendarList, useCalendarTableState, useFormCalendar } from "../use.calendar";
import { CalendarPanel } from "./calendar-panel";
import { EntryImportMenu } from "./entry-import-menu";

const STATUS_OPTIONS: Option[] = [
    { value: "true", label: "Aktif" },
    { value: "false", label: "Nonaktif" },
];
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const YES = "Ya";
const NO = "—";

interface RowActions {
    onEdit: (row: ResponseCalendarListItemDTO) => void;
    onToggle: (row: ResponseCalendarListItemDTO) => void;
}

/** Columns of `/calendar` (calendar/ui.md): the name first and bold (DS-G02), the status last (DS-G03), the row menu only for `calendar:manage`. */
function calendarColumns(canManage: boolean, actions: RowActions): ColumnDef<ResponseCalendarListItemDTO>[] {
    const columns: ColumnDef<ResponseCalendarListItemDTO>[] = [
        {
            id: "name",
            meta: { label: "Nama" },
            header: () => plainHeader("Nama"),
            cell: ({ row }) => (
                <Link to="/calendar/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                    {row.original.name}
                </Link>
            ),
        },
        {
            id: "company",
            meta: { label: "Perusahaan" },
            header: () => plainHeader("Perusahaan"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.company.name}</span>,
        },
        {
            id: "is_default",
            meta: { label: "Default" },
            header: () => plainHeader("Default"),
            cell: ({ row }) =>
                row.original.is_default ? (
                    <StatusPill className="border-primary/25 bg-primary/10 text-primary">Default</StatusPill>
                ) : (
                    <span className="text-sm text-muted-foreground">{NO}</span>
                ),
        },
        {
            id: "follows_source",
            meta: { label: "Ikuti Sumber" },
            header: () => plainHeader("Ikuti Sumber"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.follows_source ? YES : NO}</span>,
        },
        {
            id: "location_count",
            meta: { label: "Lokasi" },
            header: () => plainHeader("Lokasi"),
            cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.location_count}</span>,
        },
        {
            id: "active",
            meta: { label: "Status" },
            header: () => plainHeader("Status"),
            cell: ({ row }) => {
                const key = row.original.active ? "active" : "inactive";
                return <StatusPill className={CALENDAR_ACTIVE_STYLES[key]}>{CALENDAR_ACTIVE_LABELS[key]}</StatusPill>;
            },
        },
    ];
    if (!canManage) return columns;
    // Row menu (DS-G04): the main action first.
    columns.push({
        id: "actions",
        meta: { label: "Aksi" },
        header: "",
        cell: ({ row }) => (
            <div className="flex justify-end">
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button size="icon" variant="ghost" aria-label="Aksi">
                            <MoreHorizontal className="size-4" aria-hidden />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-48">
                        <DropdownMenuItem onSelect={() => actions.onEdit(row.original)}>Ubah</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => actions.onToggle(row.original)}>
                            {row.original.active ? "Nonaktifkan" : "Aktifkan"}
                        </DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
        ),
    });
    return columns;
}

const AddCalendarButton = ({ onClick }: { onClick: () => void }) => (
    <Can perm={PERMISSIONS.calendar.manage}>
        <Button type="button" onClick={onClick}>
            <Plus aria-hidden className="size-4" /> Tambah Kalender
        </Button>
    </Can>
);

type PanelState = { mode: "create" } | { mode: "edit"; calendar: ResponseCalendarListItemDTO } | null;

/**
 * `/calendar`: list report, paged, 20 rows (calendar/ui.md; DS-F02). Title with the primary action, the filter row, then
 * the table. Search, filters, and page live in the URL (FD04). The API scopes the rows to the company access list.
 */
export function CalendarList() {
    usePageTitle("Kalender");
    const table = useCalendarTableState();
    const { items, total, isLoading, isFetching, isError, refetch } = useCalendarList(table.queryParams);
    const { update } = useFormCalendar();
    const companies = useLookupCompanies({});
    const setToast = useSetAtom(errorAtom);
    const { has } = usePermissions();
    const canManage = has(PERMISSIONS.calendar.manage);
    const [panel, setPanel] = useState<PanelState>(null);
    const { company_id, active } = table.queryParams;
    const hasFilter = Boolean(table.search || company_id || active !== undefined);

    const toggle = async (row: ResponseCalendarListItemDTO) => {
        try {
            await update.mutateAsync({ id: row.id, body: { active: !row.active } });
        } catch (error) {
            // 409 CALENDAR_IN_USE: the calendar is default or linked, so it stays active (C-AC2).
            if (error instanceof ApiClientError && apiErrorCode(error) === "CALENDAR_IN_USE") setToast({ message: CALENDAR_IN_USE_MESSAGE });
            else setToast({ message: error instanceof Error && error.message ? error.message : "Data gagal disimpan. Coba lagi." });
        }
    };

    const columns = useMemo(
        () => calendarColumns(canManage, { onEdit: (calendar) => setPanel({ mode: "edit", calendar }), onToggle: (row) => void toggle(row) }),
        // eslint-disable-next-line react-hooks/exhaustive-deps -- `toggle` closes over `update.mutateAsync` only
        [canManage, update.mutateAsync],
    );

    const reset = () => {
        table.setSearch("");
        table.setCompany(undefined);
        table.setActive(undefined);
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Kalender</h1>
                <div className="flex items-center gap-2">
                    <EntryImportMenu />
                    <AddCalendarButton onClick={() => setPanel({ mode: "create" })} />
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                        <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto] md:items-center">
                            <div className="relative col-span-2 md:col-span-1">
                                <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                                <Input
                                    aria-label="Cari kalender"
                                    placeholder="Cari nama kalender"
                                    value={table.search}
                                    onChange={(event) => table.setSearch(event.target.value)}
                                    maxLength={100}
                                    className="h-9 bg-card pl-9 text-xs font-medium"
                                />
                            </div>
                            <SelectFilter
                                aria-label="Perusahaan"
                                value={company_id ?? null}
                                onChange={(value) => table.setCompany(String(value))}
                                onReset={() => table.setCompany(undefined)}
                                options={(companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
                                isLoading={companies.isLoading}
                                canSearching
                                placeholder="Semua Perusahaan"
                                className="min-w-[150px]"
                            />
                            <SelectFilter
                                aria-label="Status"
                                value={active === undefined ? null : String(active)}
                                onChange={(value) => table.setActive(String(value) === "true")}
                                onReset={() => table.setActive(undefined)}
                                options={STATUS_OPTIONS}
                                placeholder="Semua Status"
                                className="min-w-[140px]"
                            />
                            {hasFilter && (
                                <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                                </Button>
                            )}
                        </div>
                    </div>

                    <div className="border-t border-border pt-4">
                        {isError ? (
                            <TableLoadError object="kalender" onRetry={() => void refetch()} />
                        ) : isLoading ? (
                            <TableSkeleton />
                        ) : !isFetching && items.length === 0 ? (
                            <div className="flex flex-col items-center gap-3 py-10 text-center">
                                <p className="text-sm text-muted-foreground">
                                    {hasFilter ? "Tidak ada kalender yang cocok. Ubah pencarian atau filter." : "Belum ada kalender."}
                                </p>
                                {!hasFilter && <AddCalendarButton onClick={() => setPanel({ mode: "create" })} />}
                            </div>
                        ) : (
                            <DataTable
                                tableId="calendar-list"
                                columns={columns}
                                data={items}
                                getRowId={(row) => row.id}
                                page={table.page}
                                pageSize={table.take}
                                total={total}
                                pageLength={[CALENDAR_LIST_TAKE]}
                                onPageChange={table.setPage}
                                onPageSizeChange={() => undefined}
                            />
                        )}
                        {isFetching && !isLoading ? <p className="mt-2 text-xs text-muted-foreground">Memperbarui data…</p> : null}
                    </div>
                </CardContent>
            </Card>

            <CalendarPanel
                open={panel !== null}
                mode={panel?.mode ?? "create"}
                calendar={panel?.mode === "edit" ? panel.calendar : undefined}
                onClose={() => setPanel(null)}
            />
        </div>
    );
}
