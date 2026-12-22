import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { formatCalendarDate } from "@/lib/utils";
import { RequestAssignmentCreateBaseSchema, toRequestAssignmentCreate } from "@hris/shared/organization/assignment.schema";
import { useAssignmentCreateSlot, useAssignments, useFormAssignmentCreate, type AssignmentCreateCommand } from "../use.organization";
import { AssignmentFormFields, type AssignmentFormValues } from "./assignment-form-fields";

// The session command adds one `idempotency_key` per attempt (FS10, FS12), so the form holds none. The end date rule
// of `RequestAssignmentCreateSchema` stays the same here: the refined schema cannot be narrowed in Zod 4.
const AssignmentFormSchema = RequestAssignmentCreateBaseSchema.omit({ idempotency_key: true }).refine(
    (value) => !value.end_date || value.end_date > value.start_date,
    { message: "Tanggal akhir harus setelah tanggal mulai", path: ["end_date"] },
);

const SAVE_FAILED_MESSAGE = "Penempatan belum tersimpan. Coba lagi.";

/** The wire command without the key the form never owns. */
function toCommand(values: ReturnType<typeof AssignmentFormSchema.parse>): AssignmentCreateCommand {
    const { idempotency_key, ...command } = toRequestAssignmentCreate({ ...values, idempotency_key: "" });
    void idempotency_key;
    return command;
}

/**
 * `/employees/$id/assignments/new`: one page, seven required fields (organization/ui.md; DS-F). One attempt slot
 * lives in this component. A lost answer locks the form until "Kirim Ulang" (DS-M07, BR8).
 */
export function AssignmentForm({ employeeId }: { employeeId: string }) {
    usePageTitle("Tambah Penempatan");
    const navigate = useNavigate();
    const slot = useAssignmentCreateSlot();
    const write = useFormAssignmentCreate(slot, employeeId);

    const form = useForm<AssignmentFormValues>({
        resolver: zodResolver(AssignmentFormSchema),
        defaultValues: {
            assignment_type_id: "",
            start_date: "",
            division_id: "",
            position_id: "",
            location_id: "",
            employee_type_id: "",
            work_arrangement_id: "",
        },
    });

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => toCommand(AssignmentFormSchema.parse(values)),
        onSent: () => navigate({ to: "/employees/$id", params: { id: employeeId }, search: { tab: "penempatan" } }),
        failedMessage: SAVE_FAILED_MESSAGE,
        // An overlap with another live row of the same type shows on the start date (BR1).
        conflictField: "start_date",
    });

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/employees/$id" params={{ id: employeeId }} search={{ tab: "penempatan" }} className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Detail Karyawan
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Tambah Penempatan</h1>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-6 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="contents">
                            <AssignmentFormFields form={form} employeeId={employeeId} />
                        </fieldset>
                        <ClosingHint form={form} employeeId={employeeId} />
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button asChild type="button" variant="outline">
                            <Link to="/employees/$id" params={{ id: employeeId }} search={{ tab: "penempatan" }}>
                                Batal
                            </Link>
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

/** BR8: the new row closes the live row of the same type on the new start date. The text shows that effect before Simpan. */
function ClosingHint({ form, employeeId }: { form: ReturnType<typeof useForm<AssignmentFormValues>>; employeeId: string }) {
    const typeId = form.watch("assignment_type_id");
    const start = form.watch("start_date");
    const history = useAssignments(employeeId);
    if (!typeId || !start) return null;

    const previous = (history.data?.items ?? []).find(
        (item) => !item.cancelled && item.assignment_type.id === typeId && item.start_date < start && (item.end_date === null || item.end_date > start),
    );
    if (!previous) return null;
    return (
        <Alert>
            <AlertDescription>
                Penempatan sebelumnya ({previous.division.name} · {previous.position.name}) ditutup pada {formatCalendarDate(new Date(start))}.
            </AlertDescription>
        </Alert>
    );
}
