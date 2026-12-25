import { FilterX, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { useLookupCompanies, useLookupLocations } from "@/features/settings/lookup/use.lookup";
import { useDivisionLookup } from "@/features/organization/use.organization";
import type { ResponseEmployeeListItemDTO } from "@/lib/contract-types";
import { ACCOUNT_STATE_FILTER_LABELS, EMPLOYEE_STATUS_LABELS } from "../employee.labels";
import type { useEmployeeTableState } from "../use.employee";

type Props = { table: ReturnType<typeof useEmployeeTableState> };

const STATUS_OPTIONS: Option[] = Object.entries(EMPLOYEE_STATUS_LABELS).map(([value, label]) => ({ value, label }));
const ACCOUNT_STATE_OPTIONS: Option[] = Object.entries(ACCOUNT_STATE_FILTER_LABELS).map(([value, label]) => ({ value, label }));
const toOptions =(items: { id: string; name: string }[] | undefined): Option[] =>
    (items ?? []).map((item) => ({ value: item.id, label: item.name }));

/**
 * Filter row of `/employee` (DS-F02, DS-G01): search, Perusahaan, Status, Divisi, Lokasi. A change applies at once and
 * lives in the URL. Options come from the lookups, which need no permission key (`employee/ui.md`).
 * A lookup shows its first page; the search box of a select filters that page.
 */
export function EmployeeListFilters({ table }: Props) {
    const companies = useLookupCompanies({});
    const locations = useLookupLocations({});
    const divisions = useDivisionLookup();
    const { company_id, status, division_id, location_id, account_state } = table.queryParams;
    const hasActiveFilters = Boolean(table.search || company_id || status || division_id || location_id || account_state);

    const reset = () => {
        table.setSearch("");
        table.setCompany(undefined);
        table.setStatus(undefined);
        table.setDivision(undefined);
        table.setLocation(undefined);
        table.setAccountState(undefined);
    };

    return (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto_auto_auto_auto] md:items-center">
            <div className="relative col-span-2 md:col-span-1">
                <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    aria-label="Cari karyawan"
                    placeholder="Cari nama atau nomor"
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
                options={toOptions(companies.data?.pages.flatMap((page) => page.items))}
                isLoading={companies.isLoading}
                canSearching
                placeholder="Semua Perusahaan"
                className="min-w-[150px]"
            />
            <SelectFilter
                aria-label="Status"
                value={status ?? null}
                onChange={(value) => table.setStatus(value as ResponseEmployeeListItemDTO["status"])}
                onReset={() => table.setStatus(undefined)}
                options={STATUS_OPTIONS}
                placeholder="Semua Status"
                className="min-w-[140px]"
            />
            <SelectFilter
                aria-label="Status Akun"
                value={account_state ?? null}
                onChange={(value) => table.setAccountState(value as NonNullable<typeof account_state>)}
                onReset={() => table.setAccountState(undefined)}
                options={ACCOUNT_STATE_OPTIONS}
                placeholder="Semua Status Akun"
                className="min-w-[170px]"
            />
            <SelectFilter
                aria-label="Divisi"
                value={division_id ?? null}
                onChange={(value) => table.setDivision(String(value))}
                onReset={() => table.setDivision(undefined)}
                options={toOptions(divisions.data?.items)}
                isLoading={divisions.isLoading}
                canSearching
                placeholder="Semua Divisi"
                className="min-w-[140px]"
            />
            <SelectFilter
                aria-label="Lokasi"
                value={location_id ?? null}
                onChange={(value) => table.setLocation(String(value))}
                onReset={() => table.setLocation(undefined)}
                options={toOptions(locations.data?.pages.flatMap((page) => page.items))}
                isLoading={locations.isLoading}
                canSearching
                placeholder="Semua Lokasi"
                className="min-w-[140px]"
            />
            {hasActiveFilters && (
                <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                </Button>
            )}
        </div>
    );
}
