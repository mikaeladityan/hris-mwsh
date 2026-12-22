import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestEmployeeUpdateBaseSchema,
    RequestEmployeeUpdateSchema,
    toRequestEmployeeUpdate,
    type RequestEmployeeUpdateFormValues,
} from "@hris/shared/employee/employee.schema";
import { EMPLOYEE_GENDER_LABELS } from "../employee.labels";
import { useFormEmployee } from "../use.employee-form";

// The form holds the fields of the PATCH body; the defaults fill all of them.
type Values = RequestEmployeeUpdateFormValues;
type Field = keyof Values;

const GENDER_OPTIONS: Option[] = Object.entries(EMPLOYEE_GENDER_LABELS).map(([value, label]) => ({ value, label }));

const toDefaults = (employee: ResponseEmployeeDTO): Values => ({
    full_name: employee.full_name,
    preferred_name: employee.preferred_name ?? "",
    birth_date: employee.birth_date ?? "",
    gender: employee.gender ?? undefined,
    phone: employee.phone ?? "",
    personal_email: employee.personal_email ?? "",
});

type Props = { employee: ResponseEmployeeDTO; open: boolean; onClose: () => void };

/** Side panel "Ubah Data Karyawan": the personal fields only (BR21). Open it only for a holder of `employee:manage`. */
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
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<Values>({ resolver: zodResolver(RequestEmployeeUpdateBaseSchema), defaultValues: toDefaults(employee) });
    const { control, formState } = form;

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
                <DatePickerForm control={control} name="birth_date" label="Tanggal Lahir" placeholder="Pilih tanggal lahir" error={formState.errors.birth_date} />
                <SelectForm control={control} name="gender" label="Jenis Kelamin" placeholder="Pilih jenis kelamin" options={GENDER_OPTIONS} error={formState.errors.gender} />
                <InputForm control={control} name="phone" label="Telepon" maxLength={20} inputMode="tel" error={formState.errors.phone} />
                <InputForm control={control} name="personal_email" label="Email Pribadi" type="email" maxLength={100} error={formState.errors.personal_email} />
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
