import { useState } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter } from "@/components/ui/form/select";
import { useDebounce } from "@/shared/hooks";
import { ANNOUNCEMENT_EMPLOYEE_IDS_MAX } from "@hris/shared/announcement/announcement.schema";
import { useEmployeeLookup } from "../use.announcement";

export interface PickedEmployee {
  id: string;
  employee_number: string;
  full_name: string;
}

interface Props {
  /** The chosen employee ids: the value of the form field `employee_ids`. */
  value: string[];
  onChange: (ids: string[]) => void;
  /** Employees already known (the stored audience of an edit): their names show before any search. */
  initial?: readonly PickedEmployee[];
  error?: { message?: string };
  disabled?: boolean;
}

const LOOKUP_TAKE = 10;
const labelOf = (employee: PickedEmployee) => `${employee.full_name} (${employee.employee_number})`;

/**
 * The picker of the mode "Karyawan tertentu" (announcement/ui.md, AC46). It searches in the company scope through
 * `GET /employee-lookup`, keeps the chosen names in a map for the chips, and holds only ids in the form.
 */
export function EmployeePicker({ value, onChange, initial = [], error, disabled }: Props) {
  const [search, setSearch] = useState("");
  const term = useDebounce(search.trim(), 300);
  const [known, setKnown] = useState<Record<string, PickedEmployee>>(() => Object.fromEntries(initial.map((e) => [e.id, e])));
  const lookup = useEmployeeLookup(term ? { search: term, take: LOOKUP_TAKE } : null);

  const options = (lookup.data?.items ?? [])
    .filter((item) => !value.includes(item.id))
    .map((item) => ({ value: item.id, label: labelOf(item), description: item.company.name }));

  const add = (id: string) => {
    const found = lookup.data?.items.find((item) => item.id === id);
    if (!found || value.includes(id) || value.length >= ANNOUNCEMENT_EMPLOYEE_IDS_MAX) return;
    setKnown((prev) => ({ ...prev, [id]: found }));
    onChange([...value, id]);
  };

  return (
    <div className="w-full space-y-2">
      <label className="block text-[10px] font-extrabold uppercase text-muted-foreground">
        Karyawan<span className="ml-1 text-destructive">*</span>
      </label>
      <SelectFilter
        aria-label="Cari karyawan"
        value={null}
        onChange={(next) => add(String(next))}
        options={options}
        isLoading={lookup.isFetching}
        canSearching
        serverSearch
        onSearchChange={setSearch}
        searchMaxLength={100}
        disabled={disabled}
        placeholder="Cari nama atau nomor karyawan"
        emptyText={term ? "Karyawan tidak ditemukan" : "Ketik untuk mencari"}
        className="w-full"
      />
      {value.length > 0 ? (
        <ul className="flex flex-wrap gap-2" aria-label="Karyawan terpilih">
          {value.map((id) => {
            const employee = known[id];
            const label = employee ? labelOf(employee) : id;
            return (
              <li key={id} className="inline-flex items-center gap-1 rounded-md border border-border bg-muted px-2 py-1 text-xs">
                <span>{label}</span>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-5"
                  disabled={disabled}
                  aria-label={`Hapus ${label}`}
                  onClick={() => onChange(value.filter((item) => item !== id))}
                >
                  <X aria-hidden className="size-3" />
                </Button>
              </li>
            );
          })}
        </ul>
      ) : null}
      <p className="text-xs text-muted-foreground tabular-nums">{`${value.length} dari maksimal ${ANNOUNCEMENT_EMPLOYEE_IDS_MAX.toLocaleString("id-ID")} karyawan`}</p>
      {error?.message && (
        <p role="alert" className="text-xs text-destructive">
          {error.message}
        </p>
      )}
    </div>
  );
}
