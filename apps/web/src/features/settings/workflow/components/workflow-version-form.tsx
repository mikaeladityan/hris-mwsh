import { useMemo, useRef, useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useBlocker, useNavigate } from "@tanstack/react-router";
import { format } from "date-fns";
import { useSetAtom } from "jotai";
import { ChevronLeft } from "lucide-react";
import { useForm, type Control } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import type { ResponseSettingsChangeDTO, ResponseSettingsWorkflowDetailDTO } from "@/lib/contract-types";
import { useDebounce } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { FeedError } from "@/features/settings/components/feed-state";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { reportSettingsWriteError } from "@/features/settings/components/write-error";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { useFormWorkflowVersion, useWorkflowDetail, useWorkflowVersionSlot, type WorkflowVersionSlot } from "../use.workflow";
import {
    ALL_COMPANIES,
    emptyStep,
    fromWorkflowVersionRequest,
    toWorkflowVersionRequest,
    WorkflowVersionFormSchema,
    type WorkflowVersionFormValues,
} from "../workflow-form.schema";
import { WorkflowStepFields } from "./workflow-step-fields";

const SCOPE_FORBIDDEN_MESSAGE = "Versi untuk semua perusahaan hanya untuk akun dengan akses semua perusahaan. Pilih satu perusahaan.";

/** Workflow version page, create mode. It waits for the process (approvers, conditions, earliest date) before it mounts the form. */
export function WorkflowVersionForm({ workflowKey }: { workflowKey: string }) {
    const detail = useWorkflowDetail(workflowKey);
    // The attempt lives here: this component stays mounted while the terminal reads below hide the form (FS12).
    const slot = useWorkflowVersionSlot();

    if (detail.isLoading) return <Skeleton className="h-96 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Workflow gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    return <FormBody workflowKey={workflowKey} detail={detail.data} slot={slot} />;
}

function FormBody({ workflowKey, detail, slot }: { workflowKey: string; detail: ResponseSettingsWorkflowDetailDTO; slot: WorkflowVersionSlot }) {
    const navigate = useNavigate();
    const qc = useQueryClient();
    const setToast = useSetAtom(errorAtom);
    const { has } = usePermissions();
    const write = useFormWorkflowVersion(slot);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmClose, setConfirmClose] = useState(false);
    const leaving = useRef(false);

    // An attempt in the slot (the form mounts again after a terminal read) shows its values again.
    const restored = write.attempt?.payload.body;
    const form = useForm<WorkflowVersionFormValues>({
        resolver: zodResolver(WorkflowVersionFormSchema),
        defaultValues: restored
            ? fromWorkflowVersionRequest(restored)
            : { company: "", effective_from: detail.earliest_effective_from, reason: "", steps: [emptyStep()] },
    });
    const { errors, isDirty } = form.formState;

    // DS-O05: ask before in-app navigation or a tab close drops changed data. While the outcome is uncertain (DS-M07)
    // or the send runs, a leave is blocked too, and the question is the uncertain-outcome one, never "Buang".
    const uncertain = write.uncertain;
    const blocker = useBlocker({
        shouldBlockFn: () => (isDirty || uncertain || write.isSaving) && !leaving.current,
        enableBeforeUnload: isDirty || uncertain,
        withResolver: true,
    });
    const leaveBlocked = blocker.status === "blocked";

    const backToDetail = () => {
        leaving.current = true;
        void navigate({ to: "/system-settings/workflows/$key", params: { key: workflowKey } });
    };

    // One close flow for "Batal" and the route blocker: while uncertain, closing asks the question and keeps the attempt.
    const requestClose = () => {
        if (write.isSaving) return;
        if (uncertain) setConfirmClose(true);
        else backToDetail();
    };
    const closeAnyway = () => {
        if (leaveBlocked) {
            leaving.current = true;
            blocker.proceed?.();
        } else backToDetail();
    };

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setToast({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        reportSettingsWriteError(error, {
            setFieldError: form.setError,
            setToast,
            fallback: "Versi gagal diajukan. Coba lagi.",
            onFormMessage: setFormMessage,
            forbidden: { field: "company", message: SCOPE_FORBIDDEN_MESSAGE },
            onConflict: () => invalidateKeys(qc, [SETTINGS_KEYS.workflow]),
        });
    };

    const run = async (send: () => Promise<CommandOutcomeResult<ResponseSettingsChangeDTO>>) => {
        setFormMessage(null);
        try {
            const outcome = await send();
            if (!outcome.sent) return;
            leaving.current = true;
            void navigate({ to: "/system-settings/approvals/$changeId", params: { changeId: outcome.response.id } });
        } catch (error) {
            reportError(error);
        }
    };

    const submit = (values: WorkflowVersionFormValues) =>
        run(() => write.submit({ key: workflowKey, body: toWorkflowVersionRequest(WorkflowVersionFormSchema.parse(values)) }));
    const submitForm = form.handleSubmit(submit);
    // An uncertain form resends the stored attempt: the fields are read-only and the stored values stay as they are.
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    const pending = write.isSaving || form.formState.isSubmitting;
    const blocked = pending || write.lockedByOther;
    const submitLabel = pending ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Ajukan";
    const earliest = detail.earliest_effective_from;

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-2">
                <Link to="/system-settings/workflows/$key" params={{ key: workflowKey }} className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    {workflowKey}
                </Link>
                <h2 className="text-xl font-bold tracking-tight text-foreground">{`Versi Baru — ${workflowKey}`}</h2>
            </header>

            <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-5">
                {uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                {write.lockedByOther && <LockedByOtherNotice />}
                {formMessage && (
                    <Alert variant="destructive">
                        <AlertDescription>{formMessage}</AlertDescription>
                    </Alert>
                )}
                <fieldset disabled={uncertain || write.lockedByOther} className="flex flex-col gap-5">
                    <section aria-labelledby="workflow-period-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                        <h3 id="workflow-period-heading" className="text-sm font-semibold text-foreground">Cakupan dan Periode</h3>
                        <div className="grid gap-4 sm:grid-cols-2">
                            <CompanyField control={form.control} error={errors.company} canAll={has(PERMISSIONS.company.accessAll)} />
                            <DatePickerForm
                                name="effective_from"
                                control={form.control}
                                label="Berlaku Mulai"
                                required
                                error={errors.effective_from}
                                isDateDisabled={(date) => format(date, "yyyy-MM-dd") < earliest}
                            />
                        </div>
                        <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={errors.reason} />
                    </section>
                    <section aria-labelledby="workflow-steps-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                        <h3 id="workflow-steps-heading" className="text-sm font-semibold text-foreground">Langkah</h3>
                        <WorkflowStepFields
                            control={form.control}
                            errors={errors}
                            approverPermissions={detail.approver_permissions}
                            conditions={detail.conditions}
                            allowsAtasan={detail.allows_atasan === true}
                            onKindChange={(index, kind) => {
                                // A row that becomes `Atasan Langsung` drops its key, and the old key error with it.
                                if (kind === "ATASAN") form.setValue(`steps.${index}.approver_permission`, "");
                                form.clearErrors(`steps.${index}.approver_permission`);
                            }}
                        />
                    </section>
                </fieldset>
                <div className="flex justify-end gap-2">
                    <Button type="button" variant="outline" onClick={requestClose} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={blocked}>
                        {submitLabel}
                    </Button>
                </div>
            </Form>

            <ConfirmDialog
                open={leaveBlocked && !uncertain}
                onOpenChange={(open) => {
                    if (!open && !leaving.current && leaveBlocked) blocker.reset?.();
                }}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={() => {
                    leaving.current = true;
                    blocker.proceed?.();
                }}
            />
            <CloseUncertainDialog
                open={confirmClose || (leaveBlocked && uncertain)}
                onOpenChange={(open) => {
                    if (open) return;
                    setConfirmClose(false);
                    if (!leaving.current && leaveBlocked) blocker.reset?.();
                }}
                onClose={closeAnyway}
            />
        </div>
    );
}

/** "Berlaku Untuk": "Semua perusahaan" only with `company:access:all` (BR27), then the companies in scope (server search). */
function CompanyField({
    control,
    error,
    canAll,
}: {
    control: Control<WorkflowVersionFormValues>;
    error: { message?: string } | undefined;
    canAll: boolean;
}) {
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const companies = useLookupCompanies(term ? { search: term } : {});
    const options = useMemo(() => {
        const loaded = (companies.data?.pages ?? []).flatMap((page) => page.items.map((item) => ({ value: item.id, label: `${item.code} · ${item.name}` })));
        return canAll ? [{ value: ALL_COMPANIES, label: "Semua perusahaan" }, ...loaded] : loaded;
    }, [companies.data, canAll]);

    return (
        <SelectForm
            name="company"
            control={control}
            label="Berlaku Untuk"
            required
            canSearching
            placeholder="Pilih perusahaan"
            options={options}
            isLoading={companies.isLoading}
            error={error}
            onSearchChange={setSearch}
        />
    );
}
