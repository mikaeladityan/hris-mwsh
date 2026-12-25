import { useMemo, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Skeleton } from "@/components/ui/skeleton";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { LeaveGuardDialog, useLeaveGuard } from "@/features/schedule/components/leave-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { ApiClientError } from "@/lib/api-error";
import { formOptionsTimeZone, formOptionsWorkDate } from "../permohonan-form.values";
import { onBehalfFormDefaults, onBehalfFormSchemaFor, toOnBehalfCreateCommand, toOnBehalfPreviewBody, type OnBehalfFormValues } from "../permohonan-on-behalf.values";
import { previewProblem } from "../permohonan-preview.problem";
import { balanceHint } from "../permohonan.format";
import {
    useFormPermohonanCreateOnBehalf,
    usePermohonanCreateOnBehalfSlot,
    usePermohonanEmployeeLookup,
    usePermohonanFormOptions,
    usePermohonanPreviewOnBehalf,
} from "../use.permohonan";
import { PermohonanOnBehalfFields } from "./permohonan-on-behalf-fields";

const SAVE_FAILED_MESSAGE = "Permohonan belum terkirim. Periksa jaringan lalu coba lagi.";
const OWN_ACCOUNT_MESSAGE = "Anda tidak dapat membuat permohonan untuk akun sendiri.";
const EMPLOYEE_MISSING_MESSAGE = "Karyawan tidak ditemukan atau di luar akses Anda. Pilih karyawan lain.";

/**
 * `/permohonan/buat`: object page, create mode, one column (permohonan ui.md → HR on behalf; BR11, AC11). The employee comes
 * first: its form options (types, limits, balance hint) replace those of the HR account. The server counts the days and checks
 * the rules; HR cannot create for the own account (403). No attachment here: the create goes as JSON.
 */
export function PermohonanHrCreate() {
    usePageTitle("Buat untuk Karyawan");
    const navigate = useNavigate();
    const [employeeSearch, setEmployeeSearch] = useState("");
    const lookup = usePermohonanEmployeeLookup({ search: employeeSearch || undefined, take: 20 });
    const write = useFormPermohonanCreateOnBehalf(usePermohonanCreateOnBehalfSlot());
    // The zone depends on the employee and the work date, which live in the form: the resolver reads the schema of the latest zone.
    const schemaRef = useRef(onBehalfFormSchemaFor(null));
    const form = useForm<OnBehalfFormValues>({ resolver: (formValues, context, resolverOptions) => zodResolver(schemaRef.current)(formValues, context, resolverOptions), defaultValues: onBehalfFormDefaults() });
    const values = form.watch();
    const employeeId = values.employee_id.trim();
    const options = usePermohonanFormOptions(employeeId ? { employee_id: employeeId, ...formOptionsWorkDate(values.kind, values.work_date) } : undefined);
    const timeZone = formOptionsTimeZone(options);
    schemaRef.current = useMemo(() => onBehalfFormSchemaFor(timeZone), [timeZone]);
    const previewBody = toOnBehalfPreviewBody(values, timeZone);
    const preview = usePermohonanPreviewOnBehalf(previewBody);
    const problem = preview.isError ? previewProblem(preview.error, values.kind) : null;

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (checked) => toOnBehalfCreateCommand(checked, timeZone),
        onSent: (response) => {
            guard.leaving.current = true;
            return navigate({ to: "/permohonan/$id", params: { id: response.id } });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: OWN_ACCOUNT_MESSAGE,
        unprocessableField: values.kind === "TIME_OFF" ? "start_date" : "work_date",
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: flow.uncertain, saving: flow.isSaving });

    // The types and limits belong to the employee: a new employee clears the fields of the kind and keeps the reason of HR.
    const chooseEmployee = (id: string) => {
        form.reset({ ...onBehalfFormDefaults(), on_behalf_reason: form.getValues("on_behalf_reason") });
        form.setValue("employee_id", id, { shouldDirty: true });
    };

    const cancel = () => {
        if (flow.isSaving) return;
        void navigate({ to: "/permohonan", search: { page: 1 } });
    };
    const hint = preview.data && !problem ? balanceHint(preview.data) : null;
    const generalProblem = problem && problem.field === null ? problem.message : null;
    const optionsMissing = options.error instanceof ApiClientError && options.error.status === 404;

    return (
        <Form methods={form} onSubmit={flow.onSubmit} noValidate>
            <div className="flex w-full flex-col gap-5 pb-4">
                <h1 className="text-xl font-bold tracking-tight">Buat untuk Karyawan</h1>
                <SubmitFlowNotices flow={flow} />
                <fieldset disabled={flow.readOnly} className="contents">
                    <SelectForm
                        control={form.control}
                        name="employee_id"
                        label="Karyawan"
                        placeholder="Pilih karyawan"
                        required
                        canSearching
                        isLoading={lookup.isLoading}
                        options={(lookup.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
                        onSearchChange={setEmployeeSearch}
                        onValueChange={chooseEmployee}
                        error={form.formState.errors.employee_id}
                    />
                    {employeeId === "" ? null : optionsMissing ? (
                        <Alert variant="destructive">
                            <AlertDescription>{EMPLOYEE_MISSING_MESSAGE}</AlertDescription>
                        </Alert>
                    ) : options.isError ? (
                        <TableLoadError object="opsi permohonan" onRetry={() => void options.refetch()} />
                    ) : !options.data ? (
                        <Skeleton className="h-64 w-full" />
                    ) : (
                        <>
                            {generalProblem && (
                                <Alert variant="destructive">
                                    <AlertDescription>{generalProblem}</AlertDescription>
                                </Alert>
                            )}
                            <PermohonanOnBehalfFields
                                control={form.control}
                                errors={form.formState.errors}
                                values={values}
                                types={options.data.types}
                                dayChangeAllowed={options.data.day_change_allowed}
                                attendanceKinds={options.data.attendance_kinds}
                                timeZone={timeZone}
                                setValue={(name, value) => form.setValue(name, value as never, { shouldDirty: true, shouldValidate: form.formState.isSubmitted })}
                                problem={problem}
                                disabled={flow.readOnly}
                            />
                            {hint && (
                                <p role="status" className="text-sm text-muted-foreground">
                                    {hint}
                                </p>
                            )}
                            <TextareaForm
                                control={form.control}
                                name="on_behalf_reason"
                                label="Alasan HR"
                                placeholder="Mengapa HR membuat permohonan ini untuk karyawan (10 sampai 1.000 karakter)"
                                rows={3}
                                maxLength={1000}
                                required
                                error={form.formState.errors.on_behalf_reason}
                            />
                        </>
                    )}
                </fieldset>
            </div>
            <div className="sticky bottom-0 -mx-4 flex justify-end gap-2 border-t border-border bg-background px-4 py-3">
                <Button type="button" variant="outline" onClick={cancel} disabled={flow.isSaving}>
                    Batal
                </Button>
                <Button type="submit" disabled={flow.isSaving || flow.lockedByOther || problem !== null || employeeId === "" || !options.data}>
                    {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Buat Permohonan"}
                </Button>
            </div>
            <LeaveGuardDialog guard={guard} uncertain={flow.uncertain} />
        </Form>
    );
}
