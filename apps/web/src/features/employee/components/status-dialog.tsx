import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestEmployeeStatusChangeSchema,
    toRequestEmployeeStatusChange,
    type RequestEmployeeStatusChangeFormValues,
} from "@hris/shared/employee/employee.schema";
import { EMPLOYEE_STATUS_LABELS, EMPLOYEE_STATUS_NEXT } from "../employee.labels";
import { useActionEmployee } from "../use.employee-form";

type Props = { employee: ResponseEmployeeDTO; open: boolean; onClose: () => void };

// Where the account changes with the state (BR12). The confirmation text says so before the user sends (DS-M).
const ACCOUNT_NOTICE: Partial<Record<ResponseEmployeeDTO["status"], string>> = {
    SUSPENDED: "Akun login karyawan akan dinonaktifkan dan sesi dicabut.",
    OFFBOARDING: "Akun login karyawan akan dinonaktifkan dan sesi dicabut.",
    INACTIVE: "Akun login karyawan akan dinonaktifkan dan sesi dicabut.",
    CANCELLED: "Akun login karyawan akan dihapus.",
};

/** Dialog "Ubah Status Karyawan": a next state, a reason from `status_change_reason`, an optional note. */
export function StatusDialog({ employee, open, onClose }: Props) {
    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">{open && <StatusDialogBody employee={employee} onClose={onClose} />}</DialogContent>
        </Dialog>
    );
}

function StatusDialogBody({ employee, onClose }: Omit<Props, "open">) {
    const { changeStatus } = useActionEmployee(employee.id);
    const reasons = useLookupReferenceItems("status_change_reason", {});
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<RequestEmployeeStatusChangeFormValues>({
        resolver: zodResolver(RequestEmployeeStatusChangeSchema),
        defaultValues: { note: "" },
    });
    const { control, formState, watch } = form;
    const target = watch("to_status");

    const stateOptions: Option[] = (EMPLOYEE_STATUS_NEXT[employee.status] ?? []).map((status) => ({ value: status, label: EMPLOYEE_STATUS_LABELS[status] }));
    // A deactivated reason cannot be chosen (BR6).
    const reasonOptions: Option[] = (reasons.data?.pages.flatMap((page) => page.items) ?? [])
        .filter((item) => item.active)
        .map((item) => ({ value: item.id, label: item.name }));
    const notice = target ? ACCOUNT_NOTICE[target] : undefined;

    const onSubmit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        try {
            await changeStatus.mutateAsync(toRequestEmployeeStatusChange(RequestEmployeeStatusChangeSchema.parse(values)));
            onClose();
        } catch (error) {
            const unmapped: string[] = [];
            if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) }) && unmapped.length > 0) {
                setFormMessage(unmapped.join(" "));
            }
            // A 403 or a 409 (another change won the race) already shows its toast (useActionEmployee).
        }
    });

    return (
        <>
            <DialogHeader>
                <DialogTitle>Ubah Status Karyawan</DialogTitle>
                <DialogDescription>
                    {employee.employee_number} · {employee.full_name}. Status saat ini: <strong>{EMPLOYEE_STATUS_LABELS[employee.status]}</strong>.
                </DialogDescription>
            </DialogHeader>
            <Form methods={form} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
                {formMessage && (
                    <Alert variant="destructive">
                        <AlertDescription>{formMessage}</AlertDescription>
                    </Alert>
                )}
                <SelectForm control={control} name="to_status" label="Status Baru" placeholder="Pilih status baru" options={stateOptions} required error={formState.errors.to_status} />
                {notice && (
                    <Alert variant="warning">
                        <AlertDescription>{notice}</AlertDescription>
                    </Alert>
                )}
                <SelectForm
                    control={control}
                    name="reason_id"
                    label="Alasan"
                    placeholder="Pilih alasan"
                    options={reasonOptions}
                    isLoading={reasons.isLoading}
                    canSearching
                    required
                    error={formState.errors.reason_id}
                />
                <TextareaForm control={control} name="note" label="Catatan" maxLength={500} error={formState.errors.note} />
                <DialogFooter>
                    <Button type="button" variant="outline" onClick={onClose} disabled={changeStatus.isPending}>
                        Batal
                    </Button>
                    <Button type="submit" variant={target === "CANCELLED" ? "destructive" : "default"} disabled={changeStatus.isPending}>
                        {changeStatus.isPending ? "Menyimpan..." : "Ubah Status"}
                    </Button>
                </DialogFooter>
            </Form>
        </>
    );
}
