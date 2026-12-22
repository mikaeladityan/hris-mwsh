import { useRef } from "react";
import { FilterX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useDebouncedUrlInput } from "@/shared/hooks";
import type { useExpiringTableState } from "../use.organization";

type Props = { table: ReturnType<typeof useExpiringTableState> };

const MIN_DAYS = 1;
const MAX_DAYS = 365;

/**
 * Filter row of `/organization/contracts/expiring` (DS-F02, DS-G01): the window in days and Perusahaan. The company applies at once.
 * The window applies after the typing stops; an empty box means the Settings window, and a value outside 1 to 365
 * is not sent (the same bounds as the URL schema). Both live in the URL (FD04).
 */
export function ExpiringListFilters({ table }: Props) {
    const companies = useLookupCompanies({});
    const { within_days, company_id } = table.queryParams;
    const hasActiveFilters = Boolean(within_days || company_id);

    // The commit callback is stable: the table state returns new functions on each render.
    const latest = useRef(table);
    latest.current = table;
    const commitDays = useRef((value: string) => {
        if (value.trim() === "") return void latest.current.setWithinDays(undefined);
        const days = Number(value);
        if (Number.isInteger(days) && days >= MIN_DAYS && days <= MAX_DAYS) void latest.current.setWithinDays(days);
    }).current;
    const days = useDebouncedUrlInput(within_days === undefined ? "" : String(within_days), commitDays);

    const reset = () => {
        days.setValue("");
        table.setWithinDays(undefined);
        table.setCompany(undefined);
    };

    return (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-[auto_auto_auto] md:items-center md:justify-start">
            <Input
                aria-label="Habis dalam (hari)"
                placeholder="Habis dalam (hari)"
                type="number"
                inputMode="numeric"
                min={MIN_DAYS}
                max={MAX_DAYS}
                value={days.value}
                onChange={(event) => days.setValue(event.target.value)}
                className="h-9 min-w-[160px] bg-card text-xs font-medium"
            />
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
            {hasActiveFilters && (
                <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                </Button>
            )}
        </div>
    );
}
