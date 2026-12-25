import { useState } from "react";
import { Button } from "@/components/ui/button";
import { DateRangePickerFilter } from "@/components/ui/form/date-picker";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { usePermissions } from "@/features/auth/use.permissions";
import type { PermohonanKindDTO, PermohonanStatusDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { KIND_LABELS, STATUS_LABELS } from "../permohonan.labels";
import type { QueueSearch } from "../permohonan-queue.search";
import { usePermohonanEmployeeLookup } from "../use.permohonan";
import { PermohonanLookupError } from "./permohonan-lookup-error";

const STATUS_OPTIONS: Option[] = Object.entries(STATUS_LABELS).map(([value, label]) => ({ value, label }));
const KIND_OPTIONS: Option[] = (Object.keys(KIND_LABELS) as PermohonanKindDTO[]).map((value) => ({ value, label: KIND_LABELS[value] }));

interface Props {
    search: QueueSearch;
    onSearch: (next: QueueSearch) => void;
}

/** The employee picker reads the lookup of the HR create (`permohonan:create:onbehalf`); the hook runs only where the caller holds the key. */
function EmployeeFilter({ search, apply }: { search: QueueSearch; apply: (patch: Partial<QueueSearch>) => void }) {
    const [text, setText] = useState("");
    const employees = usePermohonanEmployeeLookup({ search: text || undefined, take: 20 });
    return (
        <>
            {employees.isError && !employees.data && <PermohonanLookupError onRetry={() => void employees.refetch()} />}
            <SelectFilter
                aria-label="Karyawan"
                value={search.employee_id ?? null}
                onChange={(value) => apply({ employee_id: String(value) })}
                onReset={() => apply({ employee_id: undefined })}
                options={(employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
                isLoading={employees.isLoading}
                canSearching
                serverSearch
                onSearchChange={setText}
                searchMaxLength={50}
                placeholder="Semua Karyawan"
            />
        </>
    );
}

/**
 * The filter row of the tab `Tim Saya` (permohonan ui.md → Queue; DS-G01): Status, Jenis, Karyawan, and Periode. The URL holds
 * ids and dates, never a name (FS11). A filter change returns to the first page and drops the cursor (FD04, BR20).
 */
export function PermohonanQueueFilters({ search, onSearch }: Props) {
    const { has } = usePermissions();
    const canPickEmployee = has(PERMISSIONS.permohonan.createOnbehalf);
    const apply =(patch: Partial<QueueSearch>) => onSearch({ ...search, ...patch, page: 1, cursor: undefined });
    return (
        <div className="flex flex-wrap items-center gap-2">
            <SelectFilter
                aria-label="Status"
                value={search.status ?? null}
                onChange={(value) => apply({ status: value as PermohonanStatusDTO })}
                onReset={() => apply({ status: undefined })}
                options={STATUS_OPTIONS}
                placeholder="Semua Status"
            />
            <SelectFilter
                aria-label="Jenis"
                value={search.kind ?? null}
                onChange={(value) => apply({ kind: value as PermohonanKindDTO })}
                onReset={() => apply({ kind: undefined })}
                options={KIND_OPTIONS}
                placeholder="Semua Jenis"
            />
            {canPickEmployee && <EmployeeFilter search={search} apply={apply} />}
            {/* A shared URL can carry `employee_id` for an approver without the picker. The filter then shows and can go (FD04, tofe-r2-r2-s8-F1). */}
            {!canPickEmployee && search.employee_id && (
                <div className="flex items-center gap-1 rounded-md border border-border px-2 py-1 text-xs">
                    <span>Filter karyawan aktif</span>
                    <Button type="button" variant="ghost" size="sm" className="h-6 px-2" onClick={() => apply({ employee_id: undefined })}>
                        Hapus filter karyawan
                    </Button>
                </div>
            )}
            <DateRangePickerFilter from={search.from} to={search.to} onChange={(range) => apply({ from: range.from, to: range.to })} placeholder="Periode" />
        </div>
    );
}
