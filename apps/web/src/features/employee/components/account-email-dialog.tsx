import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestEmployeeAccountEmailSchema,
    toRequestEmployeeAccountEmail,
    type RequestEmployeeAccountEmailFormValues,
} from "@hris/shared/employee/employee.schema";
import { useFormEmployeeAccountEmail } from "../use.employee-account-email";

type Props = { employee: ResponseEmployeeDTO; open: boolean; onClose: () => void };

const TAKEN_MESSAGE = "Email sudah dipakai.";
const INVALID_MESSAGE = "Email tidak valid.";

/** Dialog "Isi Email" for a placeholder account (employee/ui.md; BR56, AC119, AC120). Open it only for `employee:manage`. */
export function AccountEmailDialog({ employee, open, onClose }: Props) {
    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">{open && <AccountEmailBody employee={employee} onClose={onClose} />}</DialogContent>
        </Dialog>
    );
}

function AccountEmailBody({ employee, onClose }: Omit<Props, "open">) {
    const { setEmail } = useFormEmployeeAccountEmail(employee.id);
    const form = useForm<RequestEmployeeAccountEmailFormValues>({
        resolver: zodResolver(RequestEmployeeAccountEmailSchema),
        defaultValues: { email: "" },
    });
    const { control, formState } = form;

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await setEmail.mutateAsync(toRequestEmployeeAccountEmail(RequestEmployeeAccountEmailSchema.parse(values)));
            onClose();
        } catch (error) {
            // 409: the email is taken or the account is no longer a placeholder (AC120). 422: a bad shape or the reserved domain.
            if (error instanceof ApiClientError && error.status === 409) {
                form.setError("email", { type: "server", message: TAKEN_MESSAGE });
            } else if (error instanceof ApiClientError && error.status === 422) {
                form.setError("email", { type: "server", message: INVALID_MESSAGE });
            } else {
                handleApiFormError(error, form.setError);
            }
        }
    });

    return (
        <Form methods={form} onSubmit={onSubmit} noValidate>
            <DialogHeader>
                <DialogTitle>Isi Email</DialogTitle>
                <DialogDescription>
                    {employee.employee_number} · {employee.full_name}. Karyawan harus masuk ulang setelah email disimpan.
                </DialogDescription>
            </DialogHeader>
            <div className="py-4">
                <InputForm control={control} name="email" label="Email" type="email" required maxLength={100} error={formState.errors.email} />
            </div>
            <DialogFooter>
                <Button type="button" variant="outline" onClick={onClose} disabled={setEmail.isPending}>
                    Batal
                </Button>
                <Button type="submit" disabled={setEmail.isPending}>
                    {setEmail.isPending ? "Menyimpan..." : "Simpan"}
                </Button>
            </DialogFooter>
        </Form>
    );
}
