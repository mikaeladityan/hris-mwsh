import { useState } from "react";
import type { UseFormReturn } from "react-hook-form";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { useDivisionLookup, usePositionLookup } from "@/features/organization/use.organization";
import { useLookupCompanies, useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { useDebounce } from "@/shared/hooks";
import type { RequestEmployeeCreateFormValues } from "@hris/shared/employee/employee.schema";
import { EMPLOYEE_GENDER_LABELS } from "../employee.labels";
import { useEmployeeList } from "../use.employee";

export type EmployeeCreateFormValues = Omit<RequestEmployeeCreateFormValues, "idempotency_key">;
type Props = { form: UseFormReturn<EmployeeCreateFormValues>; isRequired: (field: string) => boolean };

const toOptions = (items: { id: string; name: string }[] | undefined): Option[] =>
    (items ?? []).map((item) => ({ value: item.id, label: item.name }));
const GENDER_OPTIONS: Option[] = Object.entries(EMPLOYEE_GENDER_LABELS).map(([value, label]) => ({ value, label }));

const Group = ({ title, children }: { title: string; children: React.ReactNode }) => (
    <section className="space-y-4">
        <h2 className="text-sm font-bold text-foreground">{title}</h2>
        <div className="grid gap-4 md:grid-cols-2">{children}</div>
    </section>
);

/** Group "Data Pribadi" (employee/ui.md). The required marks follow `form-config` (BR9); the API still decides (422). */
export function PersonalGroup({ form, isRequired }: Props) {
    const { control, formState } = form;
    return (
        <Group title="Data Pribadi">
            <InputForm control={control} name="full_name" label="Nama Lengkap" required maxLength={200} error={formState.errors.full_name} />
            <InputForm control={control} name="preferred_name" label="Nama Panggilan" required={isRequired("preferred_name")} maxLength={100} error={formState.errors.preferred_name} />
            <DatePickerForm control={control} name="birth_date" label="Tanggal Lahir" placeholder="Pilih tanggal lahir" required={isRequired("birth_date")} error={formState.errors.birth_date} />
            <SelectForm control={control} name="gender" label="Jenis Kelamin" placeholder="Pilih jenis kelamin" options={GENDER_OPTIONS} required={isRequired("gender")} error={formState.errors.gender} />
            <InputForm control={control} name="phone" label="Telepon" required={isRequired("phone")} maxLength={20} inputMode="tel" error={formState.errors.phone} />
            <InputForm control={control} name="personal_email" label="Email Pribadi" type="email" required={isRequired("personal_email")} maxLength={100} error={formState.errors.personal_email} />
            <DatePickerForm control={control} name="join_date" label="Tanggal Bergabung" placeholder="Pilih tanggal bergabung" required error={formState.errors.join_date} />
        </Group>
    );
}

/** Group "Penempatan": the first primary assignment, written in the same transaction as the employee (BR3). */
export function PlacementGroup({ form }: Props) {
    const { control, formState, watch, setValue } = form;
    const companyId = watch("company_id") || undefined;
    const [managerSearch, setManagerSearch] = useState("");
    const managerTerm = useDebounce(managerSearch.trim(), 300);

    const companies = useLookupCompanies({});
    const divisions = useDivisionLookup();
    const positions = usePositionLookup();
    const locations = useLookupLocations({ company_id: companyId });
    const types = useLookupReferenceItems("employee_type", {});
    const arrangements = useLookupReferenceItems("work_arrangement", {});
    // Holders of `employee:manage` also hold `employee:read` (Q9), so the manager list loads for them.
    const managers = useEmployeeList({ page: 1, take: 20, company_id: companyId, search: managerTerm || undefined });
    const flat = <T,>(data: { pages: { items: T[] }[] } | undefined) => data?.pages.flatMap((page) => page.items);

    return (
        <Group title="Penempatan">
            <SelectForm
                control={control}
                name="company_id"
                label="Perusahaan"
                placeholder="Pilih perusahaan"
                options={toOptions(flat(companies.data))}
                isLoading={companies.isLoading}
                canSearching
                required
                error={formState.errors.company_id}
                onValueChange={() => {
                    // A location and a manager belong to one company.
                    setValue("location_id", "");
                    setValue("manager_id", undefined);
                }}
            />
            <SelectForm control={control} name="division_id" label="Divisi" placeholder="Pilih divisi" options={toOptions(divisions.data?.items)} isLoading={divisions.isLoading} canSearching required error={formState.errors.division_id} />
            <SelectForm control={control} name="position_id" label="Posisi" placeholder="Pilih posisi" options={toOptions(positions.data?.items)} isLoading={positions.isLoading} canSearching required error={formState.errors.position_id} />
            <SelectForm control={control} name="location_id" label="Lokasi" placeholder={companyId ? "Pilih lokasi" : "Pilih perusahaan dahulu"} options={toOptions(flat(locations.data))} isLoading={locations.isLoading} disabled={!companyId} canSearching required error={formState.errors.location_id} />
            <SelectForm control={control} name="employee_type_id" label="Tipe Karyawan" placeholder="Pilih tipe karyawan" options={toOptions(flat(types.data))} isLoading={types.isLoading} required error={formState.errors.employee_type_id} />
            <SelectForm control={control} name="work_arrangement_id" label="Mode Kerja" placeholder="Pilih mode kerja" options={toOptions(flat(arrangements.data))} isLoading={arrangements.isLoading} required error={formState.errors.work_arrangement_id} />
            <SelectForm
                control={control}
                name="manager_id"
                label="Atasan"
                placeholder={companyId ? "Pilih atasan (opsional)" : "Pilih perusahaan dahulu"}
                options={(managers.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.full_name} (${item.employee_number})` }))}
                isLoading={managers.isLoading}
                disabled={!companyId}
                canSearching
                onSearchChange={setManagerSearch}
                error={formState.errors.manager_id}
            />
        </Group>
    );
}

/**
 * Group "Akun Login": the account is created with the default password; the page never shows it. The email is
 * optional (BR43, AC88): an empty value makes an account with a hidden placeholder email and login by employee number.
 */
export function AccountGroup({ form }: Pick<Props, "form">) {
    return (
        <Group title="Akun Login">
            <div className="space-y-1.5">
                <InputForm control={form.control} name="email" label="Email (opsional)" type="email" maxLength={100} error={form.formState.errors.email} />
                <p className="text-xs text-muted-foreground">Kosongkan bila karyawan belum punya email. Karyawan masuk dengan nomor karyawan.</p>
            </div>
        </Group>
    );
}
