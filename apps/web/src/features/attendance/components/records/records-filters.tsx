import { useState } from "react";
import { FilterX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { MonthPicker } from "@/components/ui/form/month-picker";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { useDivisionLookup } from "@/features/organization/use.organization";
import { useLookupLocations } from "@/features/settings/lookup/use.lookup";
import { WORK_MODE_LABELS } from "@/features/attendance/attendance.labels";
import { currentMonth } from "@/features/attendance/history.logic";
import { useAttendanceEmployeeLookup } from "@/features/attendance/use.attendance";
import type { useRecordsListState } from "@/features/attendance/use.attendance-list-state";

type Props = { table: ReturnType<typeof useRecordsListState> };

const WORK_MODE_OPTIONS: Option[] = Object.entries(WORK_MODE_LABELS).map(([value, label]) => ({ value, label }));

/** The month as the picker holds it. */
const toPicker = (month: string) => ({ year: Number(month.slice(0, 4)), month: Number(month.slice(5, 7)) });

/** The ids of the pickers go in the URL, never a name (FS11). The employee picker shows only the employees in scope (AC37). */
export function RecordsFilters({ table }: Props) {
  const [employeeSearch, setEmployeeSearch] = useState("");
  const { month, employee_id, division_id, work_mode, location_id } = table.queryParams;
  const employees = useAttendanceEmployeeLookup({ search: employeeSearch || undefined, take: 20 });
  const divisions = useDivisionLookup({});
  const locations = useLookupLocations({});
  const max = toPicker(currentMonth(Date.now()));
  const hasActiveFilters = Boolean(employee_id || division_id || work_mode || location_id);

  return (
    <div className="flex flex-wrap items-center gap-2">
      <MonthPicker
        className="w-[170px]"
        value={toPicker(month)}
        max={max}
        onChange={(value) => table.setMonth(`${value.year}-${String(value.month).padStart(2, "0")}`)}
      />
      <SelectFilter
        aria-label="Karyawan"
        value={employee_id ?? null}
        onChange={(value) => table.setEmployee(String(value))}
        onReset={() => table.setEmployee(undefined)}
        options={(employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
        isLoading={employees.isLoading}
        canSearching
        serverSearch
        onSearchChange={setEmployeeSearch}
        searchMaxLength={50}
        placeholder="Semua Karyawan"
        className="min-w-[200px]"
      />
      <SelectFilter
        aria-label="Divisi"
        value={division_id ?? null}
        onChange={(value) => table.setDivision(String(value))}
        onReset={() => table.setDivision(undefined)}
        options={(divisions.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }))}
        isLoading={divisions.isLoading}
        canSearching
        placeholder="Semua Divisi"
        className="min-w-[160px]"
      />
      <SelectFilter
        aria-label="Mode Kerja"
        value={work_mode ?? null}
        onChange={(value) => table.setWorkMode(value as "WFO" | "WFA")}
        onReset={() => table.setWorkMode(undefined)}
        options={WORK_MODE_OPTIONS}
        placeholder="Semua Mode"
        className="min-w-[130px]"
      />
      <SelectFilter
        aria-label="Lokasi"
        value={location_id ?? null}
        onChange={(value) => table.setLocation(String(value))}
        onReset={() => table.setLocation(undefined)}
        options={(locations.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
        isLoading={locations.isLoading}
        canSearching
        placeholder="Semua Lokasi"
        className="min-w-[160px]"
      />
      {hasActiveFilters && (
        <Button variant="ghost" size="sm" onClick={table.reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
          <FilterX aria-hidden className="mr-2 size-4" /> Reset
        </Button>
      )}
    </div>
  );
}
