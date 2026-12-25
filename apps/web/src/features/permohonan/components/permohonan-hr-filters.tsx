import { useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DateRangePickerFilter } from "@/components/ui/form/date-picker";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { usePermissions } from "@/features/auth/use.permissions";
import type { PermohonanKindDTO, PermohonanStatusDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { KIND_LABELS, STATUS_LABELS } from "../permohonan.labels";
import { countHrFilters, type HrListSearch } from "../permohonan-hr.search";
import { usePermohonanEmployeeLookup } from "../use.permohonan";
import { PermohonanLookupError } from "./permohonan-lookup-error";

const STATUS_OPTIONS: Option[] = Object.entries(STATUS_LABELS).map(([value, label]) => ({ value, label }));
const KIND_OPTIONS: Option[] = (Object.keys(KIND_LABELS) as PermohonanKindDTO[]).map((value) => ({ value, label: KIND_LABELS[value] }));

interface Props {
    search: HrListSearch;
    onSearch: (next: HrListSearch) => void;
}

/**
 * The filter dialog of `/permohonan` (permohonan ui.md → HR list; DS-G01): Status, Jenis, Karyawan (server search), and Periode.
 * The URL holds ids and dates, never a name (FS11). A filter change resets the page (FD04).
 */
export function PermohonanHrFilters({ search, onSearch }: Props) {
    const [open, setOpen] = useState(false);
    const { has } = usePermissions();
    const canPickEmployee = has(PERMISSIONS.permohonan.createOnbehalf);
    const [employeeSearch, setEmployeeSearch] = useState("");
    const employees = usePermohonanEmployeeLookup({ search: employeeSearch || undefined, take: 20 });
    const active = countHrFilters(search);
    const apply = (patch: Partial<HrListSearch>) => onSearch({ ...search, ...patch, page: 1 });

    return (
        <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="outline" className="h-9" onClick={() => setOpen(true)}>
                <SlidersHorizontal aria-hidden className="size-4" /> Filter{active > 0 ? ` (${active})` : ""}
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Filter Permohonan</DialogTitle>
                        <DialogDescription>Pilih status, jenis, karyawan, atau periode.</DialogDescription>
                    </DialogHeader>
                    <div className="flex flex-col gap-3">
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
                        {/* The lookup needs `permohonan:create:onbehalf`: a reader of the list without it gets no picker (FS01, tofe-r2-r2-s7-F1). */}
                        {canPickEmployee && (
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
                                    onSearchChange={setEmployeeSearch}
                                    searchMaxLength={50}
                                    placeholder="Semua Karyawan"
                                />
                            </>
                        )}
                        {/* A shared URL can carry `employee_id` for a reader without the picker. The filter then shows and can go (FD04, tofe-r3-r3-s0-F1). */}
                        {!canPickEmployee && search.employee_id && (
                            <div className="flex items-center justify-between gap-1 rounded-md border border-border px-2 py-1 text-xs">
                                <span>Filter karyawan aktif</span>
                                <Button type="button" variant="ghost" size="sm" className="h-6 px-2" onClick={() => apply({ employee_id: undefined })}>
                                    Hapus filter karyawan
                                </Button>
                            </div>
                        )}
                        <DateRangePickerFilter from={search.from} to={search.to} onChange={(range) => apply({ from: range.from, to: range.to })} placeholder="Periode" />
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={active === 0} onClick={() => onSearch({ page: 1 })}>
                            Reset Filter
                        </Button>
                        <Button type="button" onClick={() => setOpen(false)}>
                            Selesai
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    );
}
