import { useState } from "react";
import type { UseFormReturn } from "react-hook-form";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { useEmployeeDetail, useEmployeeList } from "@/features/employee/use.employee";
import { useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { useDebounce } from "@/shared/hooks";
import type { RequestAssignmentCreateFormValues } from "@hris/shared/organization/assignment.schema";
import { useDivisionLookup, usePositionLookup } from "../use.organization";

export type AssignmentFormValues = Omit<RequestAssignmentCreateFormValues, "idempotency_key">;
type Props = { form: UseFormReturn<AssignmentFormValues>; employeeId: string };

const toOptions = (items: { id: string; name: string }[] | undefined): Option[] => (items ?? []).map((item) => ({ value: item.id, label: item.name }));
const flat = <T,>(data: { pages: { items: T[] }[] } | undefined) => data?.pages.flatMap((page) => page.items);

/** The fields of one assignment (organization/ui.md → Page `Tambah Penempatan`). The priority is never a field (BR2). */
export function AssignmentFormFields({ form, employeeId }: Props) {
    const { control, formState } = form;
    const errors = formState.errors;
    // The locations and the managers belong to the company of the employee.
    const companyId = useEmployeeDetail(employeeId).data?.company.id;
    const [managerSearch, setManagerSearch] = useState("");
    const managerTerm = useDebounce(managerSearch.trim(), 300);

    const types = useLookupReferenceItems("assignment_type", {});
    const divisions = useDivisionLookup();
    const positions = usePositionLookup();
    const locations = useLookupLocations({ company_id: companyId });
    const employeeTypes = useLookupReferenceItems("employee_type", {});
    const arrangements = useLookupReferenceItems("work_arrangement", {});
    const managers = useEmployeeList({ page: 1, take: 20, company_id: companyId, search: managerTerm || undefined });

    return (
        <div className="grid gap-4 md:grid-cols-2">
            <SelectForm control={control} name="assignment_type_id" label="Tipe Penempatan" placeholder="Pilih tipe penempatan" options={toOptions(flat(types.data))} isLoading={types.isLoading} required error={errors.assignment_type_id} />
            <DatePickerForm control={control} name="start_date" label="Tanggal Mulai" required error={errors.start_date} />
            <SelectForm control={control} name="division_id" label="Divisi" placeholder="Pilih divisi" options={toOptions(divisions.data?.items)} isLoading={divisions.isLoading} canSearching required error={errors.division_id} />
            <SelectForm control={control} name="position_id" label="Posisi" placeholder="Pilih posisi" options={toOptions(positions.data?.items)} isLoading={positions.isLoading} canSearching required error={errors.position_id} />
            <SelectForm control={control} name="location_id" label="Lokasi" placeholder="Pilih lokasi" options={toOptions(flat(locations.data))} isLoading={locations.isLoading} canSearching required error={errors.location_id} />
            <SelectForm control={control} name="employee_type_id" label="Tipe Karyawan" placeholder="Pilih tipe karyawan" options={toOptions(flat(employeeTypes.data))} isLoading={employeeTypes.isLoading} required error={errors.employee_type_id} />
            <SelectForm control={control} name="work_arrangement_id" label="Mode Kerja" placeholder="Pilih mode kerja" options={toOptions(flat(arrangements.data))} isLoading={arrangements.isLoading} required error={errors.work_arrangement_id} />
            <SelectForm
                control={control}
                name="manager_id"
                label="Atasan"
                placeholder="Pilih atasan (opsional)"
                options={(managers.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.full_name} (${item.employee_number})` }))}
                isLoading={managers.isLoading}
                canSearching
                onSearchChange={setManagerSearch}
                error={errors.manager_id}
            />
            <DatePickerForm control={control} name="end_date" label="Tanggal Akhir" clearable error={errors.end_date} />
        </div>
    );
}
