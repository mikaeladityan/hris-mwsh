import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import { PERMISSIONS } from "@/shared/permissions";
import {
    RequestEmployeeUpdateBaseSchema,
    RequestEmployeeUpdateSchema,
    toRequestEmployeeUpdate,
    type RequestEmployeeUpdateFormValues,
} from "@hris/shared/employee/employee.schema";
import {
    EMPLOYEE_BLOOD_TYPE_LABELS,
    EMPLOYEE_GENDER_LABELS,
    EMPLOYEE_MARITAL_STATUS_LABELS,
    EMPLOYEE_RELIGION_LABELS,
} from "../employee.labels";
import { useFormEmployee } from "../use.employee-form";
import { useActionEmployeeSensitive } from "../use.employee-sensitive";

// The form holds the fields of the PATCH body; the defaults fill all of them.
type Values = RequestEmployeeUpdateFormValues;
type Field = keyof Values;

const toOptions = (labels: Record<string, string>): Option[] => Object.entries(labels).map(([value, label]) => ({ value, label }));
const GENDER_OPTIONS = toOptions(EMPLOYEE_GENDER_LABELS);
const RELIGION_OPTIONS = toOptions(EMPLOYEE_RELIGION_LABELS);
const MARITAL_OPTIONS = toOptions(EMPLOYEE_MARITAL_STATUS_LABELS);
const BLOOD_OPTIONS = toOptions(EMPLOYEE_BLOOD_TYPE_LABELS);

const toDefaults = (employee: ResponseEmployeeDTO): Values => ({
    full_name: employee.full_name,
    preferred_name: employee.preferred_name ?? "",
    birth_date: employee.birth_date ?? "",
    gender: employee.gender ?? undefined,
    phone: employee.phone ?? "",
    personal_email: employee.personal_email ?? "",
    birth_place: employee.birth_place ?? "",
    religion: employee.religion ?? "",
    marital_status: employee.marital_status ?? "",
    blood_type: employee.blood_type ?? "",
    grade: employee.grade ?? "",
    employee_class: employee.employee_class ?? "",
    job_level: employee.job_level ?? "",
});

type Props = { employee: ResponseEmployeeDTO; open: boolean; onClose: () => void };

/**
 * Side panel "Ubah Data Karyawan": the personal fields (BR21, BR49). NIK and the two addresses show only for a holder
 * of `employee:manage` and `employee:sensitive:read`; they load through the reveal first (BR44). Open it only for a
 * holder of `employee:manage`.
 */
export function EmployeeEditPanel({ employee, open, onClose }: Props) {
    return (
        <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {open && <EditPanelBody key={employee.updated_at} employee={employee} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

function EditPanelBody({ employee, onClose }: Omit<Props, "open">) {
    const { update } = useFormEmployee(employee.id);
    const { has } = usePermissions();
    const canEditSensitive = has(PERMISSIONS.employee.manage) && has(PERMISSIONS.employee.sensitiveRead);
    const { values: revealed, reveal } = useActionEmployeeSensitive(employee.id);
    const [sensitiveLoaded, setSensitiveLoaded] = useState(false);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<Values>({ resolver: zodResolver(RequestEmployeeUpdateBaseSchema), defaultValues: toDefaults(employee) });
    const { control, formState } = form;

    // The person sees what the person overwrites (BR44): load the sensitive values once, before the fields unlock.
    const { mutate: revealNow } = reveal;
    useEffect(() => {
        if (canEditSensitive) revealNow();
    }, [canEditSensitive, revealNow]);
    useEffect(() => {
        if (!revealed) return;
        // The loaded values are the defaults, so only an edit makes the field dirty.
        form.reset({ ...toDefaults(employee), nik: revealed.nik ?? "", address_id_card: revealed.address_id_card ?? "", address_residential: revealed.address_residential ?? "" });
        setSensitiveLoaded(true);
        // `form` and `employee` stay stable while the panel is open (the panel remounts on a new `updated_at`).
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [revealed]);

    // PATCH carries the changed fields only (BR21). A cleared value goes as an empty string; the converter maps it to null.
    const onSubmit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        const changed = Object.fromEntries((Object.keys(formState.dirtyFields) as Field[]).map((field) => [field, values[field] ?? ""]));
        try {
            await update.mutateAsync(toRequestEmployeeUpdate(RequestEmployeeUpdateSchema.parse(changed)));
            onClose();
        } catch (error) {
            const unmapped: string[] = [];
            if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
                if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
            }
            // Any other failure already shows its toast (useFormEmployee).
        }
    });

    return (
        <Form methods={form} onSubmit={onSubmit} noValidate className="flex h-full flex-col">
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Ubah Data Karyawan</SheetTitle>
                <SheetDescription className="text-xs">{employee.employee_number} · {employee.full_name}</SheetDescription>
            </SheetHeader>
            <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                {formMessage && (
                    <Alert variant="destructive">
                        <AlertDescription>{formMessage}</AlertDescription>
                    </Alert>
                )}
                <InputForm control={control} name="full_name" label="Nama Lengkap" required maxLength={200} error={formState.errors.full_name} />
                <InputForm control={control} name="preferred_name" label="Nama Panggilan" maxLength={100} error={formState.errors.preferred_name} />
                <InputForm control={control} name="birth_place" label="Tempat Lahir" maxLength={100} error={formState.errors.birth_place} />
                <DatePickerForm control={control} name="birth_date" label="Tanggal Lahir" placeholder="Pilih tanggal lahir" error={formState.errors.birth_date} />
                <SelectForm control={control} name="gender" label="Jenis Kelamin" placeholder="Pilih jenis kelamin" options={GENDER_OPTIONS} error={formState.errors.gender} />
                <SelectForm control={control} name="religion" label="Agama" placeholder="Pilih agama" options={RELIGION_OPTIONS} error={formState.errors.religion} />
                <SelectForm control={control} name="marital_status" label="Status Pernikahan" placeholder="Pilih status pernikahan" options={MARITAL_OPTIONS} error={formState.errors.marital_status} />
                <SelectForm control={control} name="blood_type" label="Golongan Darah" placeholder="Pilih golongan darah" options={BLOOD_OPTIONS} error={formState.errors.blood_type} />
                <InputForm control={control} name="grade" label="Grade" maxLength={50} error={formState.errors.grade} />
                <InputForm control={control} name="employee_class" label="Kelas" maxLength={50} error={formState.errors.employee_class} />
                <InputForm control={control} name="job_level" label="Level Jabatan" maxLength={50} error={formState.errors.job_level} />
                <InputForm control={control} name="phone" label="Telepon" maxLength={20} inputMode="tel" error={formState.errors.phone} />
                <InputForm control={control} name="personal_email" label="Email Pribadi" type="email" maxLength={100} error={formState.errors.personal_email} />
                {canEditSensitive && (
                    <>
                        <InputForm control={control} name="nik" label="NIK" maxLength={16} inputMode="numeric" disabled={!sensitiveLoaded} error={formState.errors.nik} />
                        <TextareaForm control={control} name="address_id_card" label="Alamat KTP" maxLength={500} disabled={!sensitiveLoaded} error={formState.errors.address_id_card} />
                        <TextareaForm control={control} name="address_residential" label="Alamat Domisili" maxLength={500} disabled={!sensitiveLoaded} error={formState.errors.address_residential} />
                    </>
                )}
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                <Button type="button" variant="outline" onClick={onClose} disabled={update.isPending}>
                    Batal
                </Button>
                <Button type="submit" disabled={!formState.isDirty || update.isPending}>
                    {update.isPending ? "Menyimpan..." : "Simpan"}
                </Button>
            </SheetFooter>
        </Form>
    );
}
