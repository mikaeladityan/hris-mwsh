import { useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { EMPLOYEE_STATUS_LABELS } from "@/features/employee/employee.labels";
import { useDivisionLookup } from "@/features/organization/use.organization";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useDebouncedUrlInput } from "@/shared/hooks";
import type { BalanceListSearch } from "../leave-list.search";
import { useLeaveEmployeeLookup } from "../use.leave";

/** The picker rows per answer; the contract allows 50. */
const LOOKUP_TAKE = 20;

type Status = NonNullable<BalanceListSearch["status"]>;

const STATUS_OPTIONS: Option[] = (["ACTIVE", "INACTIVE"] as const).map((value) => ({ value, label: EMPLOYEE_STATUS_LABELS[value] }));

interface Props {
    search: BalanceListSearch;
    onSearch: (next: BalanceListSearch) => void;
}

/** The filters that the dialog holds. A filter change resets the page (FD04). */
export const countBalanceFilters = (search: BalanceListSearch): number =>
    [search.company_id, search.division_id, search.status].filter(Boolean).length;

/**
 * Toolbar of `/cuti/saldo` (leave ui.md → Balance list; DS-G01): the employee lookup (server search over
 * `/leave/lookups/employees`; the URL holds the chosen employee number) and a filter dialog for Perusahaan, Divisi, and
 * Status Karyawan. The company and division lookups need no permission key.
 */
export function LeaveBalanceFilters({ search, onSearch }: Props) {
    const [open, setOpen] = useState(false);
    // The employee picker keeps its search text here; the URL holds the chosen employee number only (FS11).
    const [employeeText, setEmployeeText] = useState("");
    const lookupText = useDebouncedUrlInput("", setEmployeeText);
    const employees = useLeaveEmployeeLookup({ ...(employeeText.trim().length > 0 ? { search: employeeText.trim() } : {}), take: LOOKUP_TAKE });
    // The company list pages by 20: a server search reaches a company on any page (FU06).
    const [companyText, setCompanyText] = useState("");
    const companies = useLookupCompanies(companyText.trim() === "" ? {} : { search: companyText.trim() });
    const divisions = useDivisionLookup({});
    const active = countBalanceFilters(search);

    const employeeOptions: Option[] = (employees.data?.items ?? []).map((item) => ({ value: item.employee_number, label: `${item.employee_number} · ${item.name}` }));
    const companyOptions: Option[] = (companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }));
    const divisionOptions: Option[] = (divisions.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }));
    const apply = (patch: Partial<BalanceListSearch>) => onSearch({ ...search, ...patch, page: 1 });

    return (
        <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-56 flex-1 sm:max-w-xs">
                <SelectFilter
                    aria-label="Cari Karyawan"
                    value={search.search ?? null}
                    onChange={(value) => onSearch({ ...search, page: 1, search: String(value) })}
                    onReset={() => onSearch({ ...search, page: 1, search: undefined })}
                    options={employeeOptions}
                    isLoading={employees.isLoading}
                    canSearching
                    serverSearch
                    onSearchChange={lookupText.setValue}
                    searchMaxLength={50}
                    selectedLabel={search.search}
                    placeholder="Cari nomor atau nama"
                />
                {/* A failed first lookup is not "no employee found": the picker shows the cause and a retry (DS-M01, FU04). */}
                {employees.isError && !employees.data && (
                    <Alert variant="destructive" className="mt-2">
                        <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                            <span>Daftar karyawan tidak dapat dimuat.</span>
                            <Button type="button" variant="outline" size="sm" onClick={() => void employees.refetch()}>
                                Coba Lagi
                            </Button>
                        </AlertDescription>
                    </Alert>
                )}
            </div>
            <Button type="button" variant="outline" className="h-9" onClick={() => setOpen(true)}>
                <SlidersHorizontal aria-hidden className="size-4" /> Filter{active > 0 ? ` (${active})` : ""}
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Filter Saldo Cuti</DialogTitle>
                        <DialogDescription>Pilih perusahaan, divisi, atau status karyawan.</DialogDescription>
                    </DialogHeader>
                    <div className="flex flex-col gap-3">
                        <SelectFilter
                            aria-label="Perusahaan"
                            value={search.company_id ?? null}
                            onChange={(value) => apply({ company_id: String(value) })}
                            onReset={() => apply({ company_id: undefined })}
                            options={companyOptions}
                            isLoading={companies.isLoading}
                            canSearching
                            serverSearch
                            onSearchChange={setCompanyText}
                            searchMaxLength={50}
                            placeholder="Semua Perusahaan"
                        />
                        <SelectFilter
                            aria-label="Divisi"
                            value={search.division_id ?? null}
                            onChange={(value) => apply({ division_id: String(value) })}
                            onReset={() => apply({ division_id: undefined })}
                            options={divisionOptions}
                            isLoading={divisions.isLoading}
                            canSearching
                            placeholder="Semua Divisi"
                        />
                        <SelectFilter
                            aria-label="Status Karyawan"
                            value={search.status ?? null}
                            onChange={(value) => apply({ status: value as Status })}
                            onReset={() => apply({ status: undefined })}
                            options={STATUS_OPTIONS}
                            placeholder="Semua Status"
                        />
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={active === 0} onClick={() => onSearch({ page: 1, ...(search.search ? { search: search.search } : {}) })}>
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
