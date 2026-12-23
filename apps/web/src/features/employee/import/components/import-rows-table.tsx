import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { TableLoadError } from "@/components/table-load-error";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseEmployeeImportBatchDTO, ResponseEmployeeImportRowDTO } from "@/lib/contract-types";
import {
    IMPORT_ROW_FILTER_LABELS,
    IMPORT_ROW_STATE_LABELS,
    IMPORT_ROW_STATE_STYLES,
    importIssueText,
    type ImportRowFilter,
} from "../import.labels";
import { EMPLOYEE_IMPORT_TAKE, useImportRows } from "../use.import";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const WARNING_STYLE = "border-warning/25 bg-warning/10 text-warning";

/** Columns of the row table (`employee/ui.md` → step 2): the source line "Baris N" first and bold (DS-G02, BR68), the notes last. */
const COLUMNS: ColumnDef<ResponseEmployeeImportRowDTO>[] = [
    {
        id: "row_number",
        meta: { label: "Baris" },
        header: () => plainHeader("Baris"),
        cell: ({ row }) => <span className="text-sm font-bold text-foreground">{`Baris ${row.original.row_number}`}</span>,
    },
    {
        id: "full_name",
        meta: { label: "Nama" },
        header: () => plainHeader("Nama"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.values.full_name ?? EMPTY}</span>,
    },
    {
        id: "employee_number",
        meta: { label: "Nomor" },
        header: () => plainHeader("Nomor"),
        // No number in the file: the publish makes one (BR42).
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.values.employee_number ?? "Otomatis"}</span>,
    },
    {
        id: "nik",
        meta: { label: "NIK" },
        header: () => plainHeader("NIK"),
        // The API returns the masked value only; no full NIK and no address reach the screen (BR44).
        cell: ({ row }) => <span className="font-mono text-sm text-foreground">{row.original.values.nik_masked ?? EMPTY}</span>,
    },
    {
        id: "company",
        meta: { label: "Perusahaan" },
        header: () => plainHeader("Perusahaan"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.values.company_code ?? EMPTY}</span>,
    },
    {
        id: "state",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => (
            <span className="flex flex-wrap gap-1">
                <StatusPill className={IMPORT_ROW_STATE_STYLES[row.original.state]}>{IMPORT_ROW_STATE_LABELS[row.original.state]}</StatusPill>
                {row.original.has_warning && <StatusPill className={WARNING_STYLE}>Peringatan</StatusPill>}
            </span>
        ),
    },
    {
        id: "issues",
        meta: { label: "Catatan" },
        header: () => plainHeader("Catatan"),
        // One fixed message per issue, with its column; never a cell value (BR28).
        cell: ({ row }) =>
            row.original.issues.length === 0 ? (
                <span className="text-sm text-muted-foreground">{EMPTY}</span>
            ) : (
                <ul className="space-y-0.5 text-sm text-foreground">
                    {row.original.issues.map((issue) => (
                        <li key={`${issue.column}-${issue.code}`}>{importIssueText(issue)}</li>
                    ))}
                </ul>
            ),
    },
];

const TAB_COUNTS = (batch: ResponseEmployeeImportBatchDTO): Record<ImportRowFilter, number> => ({
    all: batch.total_rows,
    error: batch.error_rows,
    warning: batch.warning_rows,
    duplicate: batch.duplicate_rows,
    ready: batch.ready_rows,
});

/** The status tabs and the paged row table of a STAGED batch (`employee/ui.md` → step 2). One tab at a time, 25 rows per page. */
export function ImportRowsTable({ batch }: { batch: ResponseEmployeeImportBatchDTO }) {
    // The tab and the page are screen state: the wizard URL has only `batch` (shared schema of T6).
    const [state, setState] = useState<ImportRowFilter>("all");
    const [page, setPage] = useState(1);
    const params = useMemo(() => ({ state, page, take: EMPLOYEE_IMPORT_TAKE }), [state, page]);
    // While a worker moves the batch the rows must not stay cached (BR40).
    const publishing = batch.status === "APPROVED" || batch.status === "PUBLISHING";
    const { data, isLoading, isError, refetch } = useImportRows(batch.id, params, publishing);
    const counts = TAB_COUNTS(batch);
    const items = data?.items ?? [];

    return (
        <div className="space-y-4">
            <Tabs
                value={state}
                onValueChange={(next) => {
                    setState(next as ImportRowFilter);
                    setPage(1);
                }}
            >
                <TabsList>
                    {(Object.keys(IMPORT_ROW_FILTER_LABELS) as ImportRowFilter[]).map((filter) => (
                        <TabsTrigger key={filter} value={filter}>
                            {IMPORT_ROW_FILTER_LABELS[filter]} {counts[filter]}
                        </TabsTrigger>
                    ))}
                </TabsList>
            </Tabs>
            {isError ? (
                <TableLoadError object="baris impor" onRetry={() => void refetch()} />
            ) : isLoading ? (
                <TableSkeleton />
            ) : items.length === 0 ? (
                <p className="py-8 text-center text-sm text-muted-foreground">Tidak ada baris di tab ini.</p>
            ) : (
                <DataTable
                    tableId="employee-import-rows"
                    columns={COLUMNS}
                    data={items}
                    getRowId={(item) => String(item.row_number)}
                    page={page}
                    pageSize={EMPLOYEE_IMPORT_TAKE}
                    total={data?.total ?? 0}
                    pageLength={[EMPLOYEE_IMPORT_TAKE]}
                    onPageChange={setPage}
                    onPageSizeChange={() => undefined}
                />
            )}
        </div>
    );
}
