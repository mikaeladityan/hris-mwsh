import { useState, type ReactElement } from "react";
import { useFormContext } from "react-hook-form";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { useDivisionLookup, usePositionLookup } from "@/features/organization/use.organization";
import { useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import type { ScheduleTargetLevelDTO } from "@/lib/contract-types";
import { useDebounce } from "@/shared/hooks";
import type { AssignmentFormValues } from "../assignment-form.values";
import { useScheduleEmployeeLookup } from "../use.schedule";

const toOptions = (items: { id: string; name: string }[] | undefined): Option[] => (items ?? []).map((item) => ({ value: item.id, label: item.name }));
const flat = <T,>(data: { pages: { items: T[] }[] } | undefined) => data?.pages.flatMap((page) => page.items);

interface FieldProps {
    label: string;
    placeholder: string;
    options: Option[];
    isLoading: boolean;
    onSearchChange?: (value: string) => void;
}

/** One select bound to `target_id`. The error comes from the form state, so each level shows the same message. */
function TargetSelect({ label, placeholder, options, isLoading, onSearchChange }: FieldProps) {
    const { control, formState } = useFormContext<AssignmentFormValues>();
    return (
        <SelectForm
            control={control}
            name="target_id"
            label={label}
            placeholder={placeholder}
            options={options}
            isLoading={isLoading}
            canSearching
            onSearchChange={onSearchChange}
            required
            error={formState.errors.target_id}
        />
    );
}

function LocationTarget() {
    const locations = useLookupLocations({});
    return <TargetSelect label="Lokasi" placeholder="Pilih lokasi" options={toOptions(flat(locations.data))} isLoading={locations.isLoading} />;
}

function DivisionTarget() {
    const divisions = useDivisionLookup();
    return <TargetSelect label="Divisi" placeholder="Pilih divisi" options={toOptions(divisions.data?.items)} isLoading={divisions.isLoading} />;
}

function PositionTarget() {
    const positions = usePositionLookup();
    return <TargetSelect label="Posisi" placeholder="Pilih posisi" options={toOptions(positions.data?.items)} isLoading={positions.isLoading} />;
}

function EmployeeTypeTarget() {
    const types = useLookupReferenceItems("employee_type", {});
    return <TargetSelect label="Tipe Karyawan" placeholder="Pilih tipe karyawan" options={toOptions(flat(types.data))} isLoading={types.isLoading} />;
}

/** The employee list is searched on the server: it can hold thousands of rows, and the lookup needs `schedule:manage`. */
function EmployeeTarget() {
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const employees = useScheduleEmployeeLookup({ page: 1, take: 20, search: term || undefined });
    const options = (employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.name} (${item.employee_number})` }));
    return <TargetSelect label="Karyawan" placeholder="Cari karyawan" options={options} isLoading={employees.isLoading} onSearchChange={setSearch} />;
}

const TARGETS: Record<Exclude<ScheduleTargetLevelDTO, "COMPANY">, () => ReactElement> = {
    LOCATION: LocationTarget,
    DIVISION: DivisionTarget,
    POSITION: PositionTarget,
    EMPLOYEE_TYPE: EmployeeTypeTarget,
    EMPLOYEE: EmployeeTarget,
};

/**
 * The target of an assignment, chosen by level (schedule/ui.md → Target options). Level Perusahaan has no target: the row
 * applies to the company of the pattern (BR3). A level mounts only its own lookup, so a closed level sends no request.
 */
export function AssignmentTargetField({ level }: { level: ScheduleTargetLevelDTO }) {
    if (level === "COMPANY") {
        return <p className="text-xs text-muted-foreground">Berlaku untuk seluruh perusahaan pemilik pola. Tidak perlu memilih target.</p>;
    }
    const Target = TARGETS[level];
    return <Target />;
}
