import type { ReactElement } from "react";
import { useFormContext } from "react-hook-form";
import { MultiSelectForm, type Option } from "@/components/ui/form/multi.select";
import { useDivisionLookup, usePositionLookup } from "@/features/organization/use.organization";
import { useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import type { ScheduleTargetLevelDTO } from "@/lib/contract-types";
import { useScheduleEmployeeLookup } from "../use.schedule";
import type { WorkHoursValues } from "../work-hours.values";

const toOptions = (items: { id: string; name: string }[] | undefined): Option[] => (items ?? []).map((item) => ({ value: item.id, label: item.name }));
const flat = <T,>(data: { pages: { items: T[] }[] } | undefined) => data?.pages.flatMap((page) => page.items);

interface FieldProps {
    group: number;
    label: string;
    placeholder: string;
    options: Option[];
    isLoading: boolean;
}

/** One multi-select bound to `target_ids` of a group. The error comes from the form state, so each level shows the same message. */
function TargetSelect({ group, label, placeholder, options, isLoading }: FieldProps) {
    const { control, formState } = useFormContext<WorkHoursValues>();
    return (
        <MultiSelectForm
            control={control}
            name={`groups.${group}.target_ids`}
            label={label}
            placeholder={placeholder}
            options={options}
            isLoading={isLoading}
            canSearching
            required
            error={formState.errors.groups?.[group]?.target_ids}
        />
    );
}

type Props = { group: number };

function LocationTargets({ group }: Props) {
    const locations = useLookupLocations({});
    return <TargetSelect group={group} label="Lokasi" placeholder="Pilih lokasi" options={toOptions(flat(locations.data))} isLoading={locations.isLoading} />;
}

function DivisionTargets({ group }: Props) {
    const divisions = useDivisionLookup();
    return <TargetSelect group={group} label="Divisi" placeholder="Pilih divisi" options={toOptions(divisions.data?.items)} isLoading={divisions.isLoading} />;
}

function PositionTargets({ group }: Props) {
    const positions = usePositionLookup();
    return <TargetSelect group={group} label="Posisi" placeholder="Pilih posisi" options={toOptions(positions.data?.items)} isLoading={positions.isLoading} />;
}

function EmployeeTypeTargets({ group }: Props) {
    const types = useLookupReferenceItems("employee_type", {});
    return <TargetSelect group={group} label="Tipe Karyawan" placeholder="Pilih tipe karyawan" options={toOptions(flat(types.data))} isLoading={types.isLoading} />;
}

/** The first 50 employees of the lookup (`schedule:manage`). A larger set uses the level Divisi, Posisi, or Lokasi. */
function EmployeeTargets({ group }: Props) {
    const employees = useScheduleEmployeeLookup({ page: 1, take: 50 });
    const options = (employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.name} (${item.employee_number})` }));
    return <TargetSelect group={group} label="Karyawan" placeholder="Cari karyawan" options={options} isLoading={employees.isLoading} />;
}

const TARGETS: Record<Exclude<ScheduleTargetLevelDTO, "COMPANY">, (props: Props) => ReactElement> = {
    LOCATION: LocationTargets,
    DIVISION: DivisionTargets,
    POSITION: PositionTargets,
    EMPLOYEE_TYPE: EmployeeTypeTargets,
    EMPLOYEE: EmployeeTargets,
};

/**
 * The targets of one group, chosen by level (ui.md → Berlaku untuk). Level Perusahaan has no target. A level mounts only
 * its own lookup, so a closed level sends no request.
 */
export function WorkHoursTargetField({ group, level }: { group: number; level: ScheduleTargetLevelDTO }) {
    if (level === "COMPANY") {
        return <p className="text-xs text-muted-foreground">Berlaku untuk seluruh perusahaan. Tidak perlu memilih target.</p>;
    }
    const Targets = TARGETS[level];
    return <Targets group={group} />;
}
