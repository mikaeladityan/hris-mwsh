import { useCallback, useState } from "react";
import { Search, SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { useDivisionLookup } from "@/features/organization/use.organization";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useDebouncedUrlInput } from "@/shared/hooks";
import type { BalanceListSearch } from "../leave-list.search";

type Status = NonNullable<BalanceListSearch["status"]>;

const STATUS_OPTIONS: Option[] = [
    { value: "ACTIVE", label: "Aktif" },
    { value: "INACTIVE", label: "Nonaktif" },
];

interface Props {
    search: BalanceListSearch;
    onSearch: (next: BalanceListSearch) => void;
}

/** The filters that the dialog holds. A filter change resets the page (FD04). */
export const countBalanceFilters = (search: BalanceListSearch): number =>
    [search.company_id, search.division_id, search.status].filter(Boolean).length;

/**
 * Toolbar of `/cuti/saldo` (leave ui.md → Balance list; DS-G01): the employee search (debounced into the URL) and a filter
 * dialog for Perusahaan, Divisi, and Status Karyawan. The lookups need no permission key.
 */
export function LeaveBalanceFilters({ search, onSearch }: Props) {
    const [open, setOpen] = useState(false);
    const commit = useCallback((value: string) => onSearch({ ...search, page: 1, search: value.trim() === "" ? undefined : value }), [onSearch, search]);
    const input = useDebouncedUrlInput(search.search ?? "", commit);
    const companies = useLookupCompanies({});
    const divisions = useDivisionLookup({});
    const active = countBalanceFilters(search);

    const companyOptions: Option[] = (companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }));
    const divisionOptions: Option[] = (divisions.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }));
    const apply = (patch: Partial<BalanceListSearch>) => onSearch({ ...search, ...patch, page: 1 });

    return (
        <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-56 flex-1 sm:max-w-xs">
                <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    aria-label="Cari Karyawan"
                    placeholder="Cari nomor atau nama"
                    value={input.value}
                    onChange={(event) => input.setValue(event.target.value)}
                    maxLength={100}
                    className="h-9 bg-card pl-9 text-xs font-medium"
                />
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
