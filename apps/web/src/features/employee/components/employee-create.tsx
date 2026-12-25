import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { RequestEmployeeCreateSchema, toRequestEmployeeCreate } from "@hris/shared/employee/employee.schema";
import { ACCOUNT_CREATED_STATE } from "../employee.nav-state";
import { useEmployeeFormConfig } from "../use.employee";
import { useEmployeeCreateSlot, useFormEmployeeCreate, type EmployeeCreateCommand } from "../use.employee-form";
import { AccountGroup, PersonalGroup, PlacementGroup, type EmployeeCreateFormValues } from "./employee-create-fields";

// The session command adds one `idempotency_key` per attempt (FS10, FS12), so the form holds none.
const EmployeeCreateFormSchema = RequestEmployeeCreateSchema.omit({ idempotency_key: true });
// Fields the create form always requires; `form-config` adds the Settings list `employee.required_fields` (BR9).
const ALWAYS_REQUIRED = ["full_name", "join_date", "company_id", "division_id", "position_id", "location_id", "employee_type_id", "work_arrangement_id"];

const SAVE_FAILED_MESSAGE = "Karyawan belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin membuat karyawan dengan data ini.";

/** The wire command without the key the form never owns. */
function toCommand(values: ReturnType<typeof EmployeeCreateFormSchema.parse>): EmployeeCreateCommand {
    const { idempotency_key, ...command } = toRequestEmployeeCreate({ ...values, idempotency_key: "" });
    void idempotency_key;
    return command;
}

/**
 * `/employee/new`: object page, create mode, three groups (employee/ui.md; DS-F03). One attempt slot lives in this
 * component, which stays mounted while the form shows. A lost answer locks the form until "Kirim Ulang" (DS-M07, BR8).
 */
export function EmployeeCreate() {
    usePageTitle("Karyawan Baru");
    const navigate = useNavigate();
    const slot = useEmployeeCreateSlot();
    const write = useFormEmployeeCreate(slot);
    const config = useEmployeeFormConfig();

    const form = useForm<EmployeeCreateFormValues>({
        resolver: zodResolver(EmployeeCreateFormSchema),
        defaultValues: {
            full_name: "",
            preferred_name: "",
            birth_date: "",
            phone: "",
            personal_email: "",
            email: "",
            company_id: "",
            division_id: "",
            position_id: "",
            location_id: "",
            employee_type_id: "",
            work_arrangement_id: "",
            join_date: "",
        },
    });

    const required = new Set([...ALWAYS_REQUIRED, ...(config.data?.required_fields ?? [])]);
    const isRequired = (field: string) => required.has(field);

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => toCommand(EmployeeCreateFormSchema.parse(values)),
        // A replay answer (201 with the first result) is a success like any other (E-AC43).
        // The state makes the detail show the notice "Akun belum bisa dipakai masuk" once (EA-AC1).
        onSent: (response) => navigate({ to: "/employee/$id", params: { id: response.id }, state: (previous) => ({ ...previous, ...ACCOUNT_CREATED_STATE }) }),
        failedMessage: SAVE_FAILED_MESSAGE,
        // An email that another account holds (E-AC17).
        conflictField: "email",
        forbiddenMessage: FORBIDDEN_MESSAGE,
    });

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/employee" className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Karyawan
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Karyawan Baru</h1>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="contents">
                            <PersonalGroup form={form} isRequired={isRequired} />
                            <PlacementGroup form={form} isRequired={isRequired} />
                            <AccountGroup form={form} />
                        </fieldset>
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button asChild type="button" variant="outline">
                            <Link to="/employee">Batal</Link>
                        </Button>
                        <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
                            {flow.submitLabel}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>
        </div>
    );
}
