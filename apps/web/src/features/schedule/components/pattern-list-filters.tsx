import { FilterX, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { PATTERN_ACTIVE_LABELS, PATTERN_TYPE_LABELS } from "../schedule.labels";
import type { useSchedulePatternTableState } from "../use.schedule";

type Props = { table: ReturnType<typeof useSchedulePatternTableState> };

const TYPE_OPTIONS: Option[] = Object.entries(PATTERN_TYPE_LABELS).map(([value, label]) => ({ value, label }));
const STATUS_OPTIONS: Option[] = Object.entries(PATTERN_ACTIVE_LABELS).map(([value, label]) => ({ value, label }));
const toOptions = (items: { id: string; name: string }[] | undefined): Option[] => (items ?? []).map((item) => ({ value: item.id, label: item.name }));

/**
 * Filter row of `/schedule/patterns` (DS-F02, DS-G01): search, Tipe, Perusahaan, Status. A change applies at once and
 * lives in the URL. The company options come from the lookup, which needs no permission key.
 */
export function PatternListFilters({ table }: Props) {
    const companies = useLookupCompanies({});
    const { pattern_type, company_id, active } = table.queryParams;
    const hasActiveFilters = Boolean(table.search || pattern_type || company_id || active !== undefined);

    const reset = () => {
        table.setSearch("");
        table.setType(undefined);
        table.setCompany(undefined);
        table.setActive(undefined);
    };

    return (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto_auto] md:items-center">
            <div className="relative col-span-2 md:col-span-1">
                <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    aria-label="Cari pola"
                    placeholder="Cari nama"
                    value={table.search}
                    onChange={(event) => table.setSearch(event.target.value)}
                    maxLength={100}
                    className="h-9 bg-card pl-9 text-xs font-medium"
                />
            </div>
            <SelectFilter
                aria-label="Tipe"
                value={pattern_type ?? null}
                onChange={(value) => table.setType(value as typeof pattern_type)}
                onReset={() => table.setType(undefined)}
                options={TYPE_OPTIONS}
                placeholder="Semua Tipe"
                className="min-w-[130px]"
            />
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
                value={active === undefined ? null : `${active}`}
                onChange={(value) => table.setActive(value === "true")}
                onReset={() => table.setActive(undefined)}
                options={STATUS_OPTIONS}
                placeholder="Semua Status"
                className="min-w-[130px]"
            />
            {hasActiveFilters && (
                <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                </Button>
            )}
        </div>
    );
}
