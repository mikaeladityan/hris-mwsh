import { FilterX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { ALL_COMPANIES_LABEL, ANNOUNCEMENT_LIST_STATUSES, ANNOUNCEMENT_STATUS_LABELS } from "../announcement.labels";
import type { useAnnouncementTableState } from "../use.announcement";

type Props = { table: ReturnType<typeof useAnnouncementTableState> };
type ListStatus = (typeof ANNOUNCEMENT_LIST_STATUSES)[number];

const STATUS_OPTIONS: Option[] = ANNOUNCEMENT_LIST_STATUSES.map((value) => ({ value, label: ANNOUNCEMENT_STATUS_LABELS[value] }));

/**
 * Filter row of `/announcement` (DS-F02, DS-G01): Status and Perusahaan. A change applies at once and lives in the URL.
 * The company options come from the lookup, which needs no permission key.
 */
export function AnnouncementListFilters({ table }: Props) {
  const companies = useLookupCompanies({});
  const { status, company_id } = table.queryParams;
  const hasActiveFilters = Boolean(status || company_id);

  const reset = () => {
    table.setStatus(undefined);
    table.setCompany(undefined);
  };

  return (
    <div className="flex flex-wrap items-center gap-2">
      <SelectFilter
        aria-label="Status"
        value={status ?? null}
        onChange={(value) => table.setStatus(value as ListStatus)}
        onReset={() => table.setStatus(undefined)}
        options={STATUS_OPTIONS}
        placeholder="Semua Status"
        className="min-w-[160px]"
      />
      <SelectFilter
        aria-label="Perusahaan"
        value={company_id ?? null}
        onChange={(value) => table.setCompany(String(value))}
        onReset={() => table.setCompany(undefined)}
        options={(companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
        isLoading={companies.isLoading}
        canSearching
        placeholder={ALL_COMPANIES_LABEL}
        className="min-w-[180px]"
      />
      {hasActiveFilters && (
        <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
          <FilterX aria-hidden className="mr-2 size-4" /> Reset
        </Button>
      )}
    </div>
  );
}
