import { FilterX, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { TARGET_LEVEL_LABELS, VERSION_STATUS_LABELS } from "../schedule.labels";
import { useSchedulePatterns, type useScheduleAssignmentTableState } from "../use.schedule";

type Props = { table: ReturnType<typeof useScheduleAssignmentTableState> };

const LEVEL_OPTIONS: Option[] = Object.entries(TARGET_LEVEL_LABELS).map(([value, label]) => ({ value, label }));
const STATUS_OPTIONS: Option[] = Object.entries(VERSION_STATUS_LABELS).map(([value, label]) => ({ value, label }));

/**
 * Filter row of `/schedule/assignments` (DS-F02, DS-G01): search, Pola, Level, Status. A change applies at once and lives
 * in the URL. The pattern options come from the pattern list, which every viewer of this screen may read.
 */
export function AssignmentListFilters({ table }: Props) {
    const patterns = useSchedulePatterns({ page: 1, take: 100 });
    const { pattern_id, target_level, status } = table.queryParams;
    const hasActiveFilters = Boolean(table.search || pattern_id || target_level || status);
    const patternOptions: Option[] = (patterns.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }));

    const reset = () => {
        table.setSearch("");
        table.setPattern(undefined);
        table.setLevel(undefined);
        table.setStatus(undefined);
    };

    return (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto_auto] md:items-center">
            <div className="relative col-span-2 md:col-span-1">
                <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    aria-label="Cari penetapan"
                    placeholder="Cari nama pola"
                    value={table.search}
                    onChange={(event) => table.setSearch(event.target.value)}
                    maxLength={100}
                    className="h-9 bg-card pl-9 text-xs font-medium"
                />
            </div>
            <SelectFilter
                aria-label="Pola"
                value={pattern_id ?? null}
                onChange={(value) => table.setPattern(String(value))}
                onReset={() => table.setPattern(undefined)}
                options={patternOptions}
                isLoading={patterns.isLoading}
                canSearching
                placeholder="Semua Pola"
                className="min-w-[150px]"
            />
            <SelectFilter
                aria-label="Level"
                value={target_level ?? null}
                onChange={(value) => table.setLevel(value as typeof target_level)}
                onReset={() => table.setLevel(undefined)}
                options={LEVEL_OPTIONS}
                placeholder="Semua Level"
                className="min-w-[130px]"
            />
            <SelectFilter
                aria-label="Status"
                value={status ?? null}
                onChange={(value) => table.setStatus(value as typeof status)}
                onReset={() => table.setStatus(undefined)}
                options={STATUS_OPTIONS}
                placeholder="Berlaku dan Akan Berlaku"
                className="min-w-[170px]"
            />
            {hasActiveFilters && (
                <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                </Button>
            )}
        </div>
    );
}
