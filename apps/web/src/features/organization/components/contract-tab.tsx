import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseContractDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { useContracts } from "../use.organization";
import { ContractCancelDialog } from "./contract-cancel-dialog";
import { ContractPanel } from "./contract-panel";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;
const calendarDate = (value: string | null) => (value ? formatCalendarDate(new Date(value)) : EMPTY);

const CATEGORY_LABELS: Record<ResponseContractDTO["category"], string> = { PERMANENT: "Tetap", FIXED_TERM: "Berbatas waktu", OTHER: "Lainnya" };
const STATUS_STYLES = {
    live: "border-success/25 bg-success/10 text-success",
    ended: "border-border bg-muted text-muted-foreground",
    cancelled: "border-destructive/25 bg-destructive/10 text-destructive",
} as const;
const STATUS_LABELS = { live: "Berlaku", ended: "Ditutup", cancelled: "Dibatalkan" } as const;

/** The label uses the data of the API only; the browser clock is not the business date (same rule as the Penempatan tab). */
const statusOf = (row: ResponseContractDTO): keyof typeof STATUS_LABELS => (row.cancelled ? "cancelled" : row.last_day !== null ? "ended" : "live");

const columns = (onCancel: (row: ResponseContractDTO) => void): ColumnDef<ResponseContractDTO>[] => [
    { id: "contract_number", meta: { label: "Nomor Kontrak" }, header: () => plainHeader("Nomor Kontrak"), cell: ({ row }) => <span className="text-sm font-bold text-foreground">{row.original.contract_number}</span> },
    { id: "type", meta: { label: "Jenis" }, header: () => plainHeader("Jenis"), cell: ({ row }) => text(row.original.contract_type.name) },
    { id: "category", meta: { label: "Kategori" }, header: () => plainHeader("Kategori"), cell: ({ row }) => text(CATEGORY_LABELS[row.original.category]) },
    { id: "start_date", meta: { label: "Mulai" }, header: () => plainHeader("Mulai"), cell: ({ row }) => text(calendarDate(row.original.start_date)) },
    { id: "last_day", meta: { label: "Hari Terakhir" }, header: () => plainHeader("Hari Terakhir"), cell: ({ row }) => text(calendarDate(row.original.last_day)) },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => {
            const status = statusOf(row.original);
            return (
                <div className="flex flex-col items-start gap-1">
                    <StatusPill className={STATUS_STYLES[status]}>{STATUS_LABELS[status]}</StatusPill>
                    {row.original.cancelled && <span className="text-[11px] text-muted-foreground">{row.original.cancelled.reason}</span>}
                </div>
            );
        },
    },
    {
        // A row has no edit action: a change adds a new row, and the service closes the previous one (BR20).
        id: "actions",
        meta: { label: "Aksi" },
        header: () => plainHeader("Aksi"),
        cell: ({ row }) =>
            row.original.cancelled ? null : (
                <Can perm={PERMISSIONS.employee.manage}>
                    <Button type="button" variant="outline" size="sm" aria-label={`Batalkan kontrak ${row.original.contract_number}`} onClick={() => onCancel(row.original)}>
                        Batalkan
                    </Button>
                </Can>
            ),
    },
];

/** Tab "Kontrak" of the employee page: the contract history, the add panel, and the cancel dialog. */
export function ContractTab({ employeeId }: { employeeId: string }) {
    const contracts = useContracts(employeeId);
    const [panelOpen, setPanelOpen] = useState(false);
    const [cancelTarget, setCancelTarget] = useState<ResponseContractDTO | null>(null);
    const tableColumns = useMemo(() => columns(setCancelTarget), []);
    const items = contracts.data?.items ?? [];

    return (
        <div className="flex flex-col gap-4">
            <Can perm={PERMISSIONS.employee.manage}>
                <div className="flex justify-end">
                    <Button type="button" onClick={() => setPanelOpen(true)}>
                        <Plus aria-hidden className="size-4" /> Tambah Kontrak
                    </Button>
                </div>
            </Can>

            {contracts.isError ? (
                <TableLoadError object="kontrak" onRetry={() => void contracts.refetch()} />
            ) : contracts.isLoading ? (
                <TableSkeleton />
            ) : items.length === 0 ? (
                <p className="py-10 text-center text-sm text-muted-foreground">Belum ada kontrak.</p>
            ) : (
                <DataTable
                    tableId="employee-contracts"
                    columns={tableColumns}
                    data={items}
                    getRowId={(row) => row.id}
                    page={1}
                    pageSize={items.length}
                    total={items.length}
                    showPagination={false}
                    onPageChange={() => undefined}
                    onPageSizeChange={() => undefined}
                />
            )}

            {/* Always mounted: the panel holds the attempt slot, so a lost answer survives a closed panel (FS12). */}
            <Can perm={PERMISSIONS.employee.manage}>
                <ContractPanel employeeId={employeeId} open={panelOpen} onClose={() => setPanelOpen(false)} />
            </Can>
            {cancelTarget && <ContractCancelDialog contract={cancelTarget} open onClose={() => setCancelTarget(null)} />}
        </div>
    );
}
