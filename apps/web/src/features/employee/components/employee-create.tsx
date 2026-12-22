import { useState, type FormEvent } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { RequestEmployeeCreateSchema, toRequestEmployeeCreate } from "@hris/shared/employee/employee.schema";
import { useEmployeeFormConfig } from "../use.employee";
import { useEmployeeCreateSlot, useFormEmployeeCreate, type EmployeeCreateCommand } from "../use.employee-form";
import { AccountGroup, PersonalGroup, PlacementGroup, type EmployeeCreateFormValues } from "./employee-create-fields";

// The session command adds one `idempotency_key` per attempt (FS10, FS12), so the form holds none.
const EmployeeCreateFormSchema = RequestEmployeeCreateSchema.omit({ idempotency_key: true });
// Fields the create form always requires; `form-config` adds the Settings list `employee.required_fields` (BR9).
const ALWAYS_REQUIRED = ["full_name", "email", "join_date", "company_id", "division_id", "position_id", "location_id", "employee_type_id", "work_arrangement_id"];

const SAVE_FAILED_MESSAGE = "Karyawan belum tersimpan. Coba lagi.";
const SESSION_CHANGED_MESSAGE = "Sesi berubah sebelum data dikirim. Muat ulang halaman, lalu coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin membuat karyawan dengan data ini.";

/** The wire command without the key the form never owns. */
function toCommand(values: ReturnType<typeof EmployeeCreateFormSchema.parse>): EmployeeCreateCommand {
    const { idempotency_key, ...command } = toRequestEmployeeCreate({ ...values, idempotency_key: "" });
    void idempotency_key;
    return command;
}

/**
 * `/employees/new`: object page, create mode, three groups (employee/ui.md; DS-F03). One attempt slot lives in this
 * component, which stays mounted while the form shows. A lost answer locks the form until "Kirim Ulang" (DS-M07, BR8).
 */
export function EmployeeCreate() {
    usePageTitle("Karyawan Baru");
    const navigate = useNavigate();
    const setErr = useSetAtom(errorAtom);
    const slot = useEmployeeCreateSlot();
    const write = useFormEmployeeCreate(slot);
    const config = useEmployeeFormConfig();
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const uncertain = write.uncertain;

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

    const reportError = (error: unknown) => {
        if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
        if (classifyMutationOutcome(error) === "uncertain") return;
        write.settle();
        if (error instanceof ApiClientError && error.status === 403) return setFormMessage(error.message || FORBIDDEN_MESSAGE);
        const unmapped: string[] = [];
        if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
            if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
            return;
        }
        // An email that another account holds (E-AC17). Another 409 is a key problem, not a field problem.
        if (error instanceof ApiClientError && error.status === 409 && apiErrorCode(error) !== "IDEMPOTENCY_KEY_REUSED") {
            return form.setError("email", { type: "server", message: error.message });
        }
        setErr({ message: error instanceof Error && error.message ? error.message : SAVE_FAILED_MESSAGE });
    };

    const run = async (send: () => Promise<{ sent: boolean; response?: { id: string } }>) => {
        setFormMessage(null);
        try {
            const result = await send();
            // A replay answer (201 with the first result) is a success like any other (E-AC43).
            if (result.sent && result.response) await navigate({ to: "/employees/$id", params: { id: result.response.id } });
        } catch (error) {
            reportError(error);
        }
    };

    const submitForm = form.handleSubmit((values) => run(() => write.submit(toCommand(EmployeeCreateFormSchema.parse(values)))));
    // An uncertain form resends the stored attempt; it never builds a new key (FS12).
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/employees" className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Karyawan
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Karyawan Baru</h1>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={onSubmit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        {uncertain && (
                            <MutationOutcomeNotice
                                title="Status penyimpanan belum pasti"
                                description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali."
                                actionLabel="Periksa Data"
                                onAction={() => void write.periksaData()}
                            />
                        )}
                        {write.lockedByOther && (
                            <MutationOutcomeNotice
                                title="Perubahan lain belum pasti"
                                description="Ada perubahan lain yang status penyimpanannya belum pasti. Selesaikan itu dulu sebelum mengirim ini."
                            />
                        )}
                        {formMessage && (
                            <Alert variant="destructive">
                                <AlertDescription>{formMessage}</AlertDescription>
                            </Alert>
                        )}
                        <fieldset disabled={uncertain || write.lockedByOther} className="contents">
                            <PersonalGroup form={form} isRequired={isRequired} />
                            <PlacementGroup form={form} isRequired={isRequired} />
                            <AccountGroup form={form} />
                        </fieldset>
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button asChild type="button" variant="outline">
                            <Link to="/employees">Batal</Link>
                        </Button>
                        <Button type="submit" disabled={write.isSaving || write.lockedByOther}>
                            {write.isSaving ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Simpan"}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>
        </div>
    );
}
