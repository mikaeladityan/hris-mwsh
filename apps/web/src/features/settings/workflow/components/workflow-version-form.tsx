import { useMemo, useRef, useState } from "react";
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
import type { ResponseSettingsWorkflowDetailDTO } from "@/lib/contract-types";
import { useDebounce } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom, notificationAtom } from "@/shared/store";
import { FeedError } from "@/features/settings/components/feed-state";
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { reportSettingsWriteError } from "@/features/settings/components/write-error";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { useFormWorkflowVersion, useWorkflowDetail } from "../use.workflow";
import {
    ALL_COMPANIES,
    emptyStep,
    toWorkflowVersionRequest,
    WorkflowVersionFormSchema,
    type WorkflowVersionFormValues,
} from "../workflow-form.schema";
import { WorkflowStepFields } from "./workflow-step-fields";

const SCOPE_FORBIDDEN_MESSAGE = "Versi untuk semua perusahaan hanya untuk akun dengan akses semua perusahaan. Pilih satu perusahaan.";

/** Workflow version page, create mode. It waits for the process (approvers, conditions, earliest date) before it mounts the form. */
export function WorkflowVersionForm({ workflowKey }: { workflowKey: string }) {
    const detail = useWorkflowDetail(workflowKey);

    if (detail.isLoading) return <Skeleton className="h-96 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Workflow gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    return <FormBody workflowKey={workflowKey} detail={detail.data} />;
}

function FormBody({ workflowKey, detail }: { workflowKey: string; detail: ResponseSettingsWorkflowDetailDTO }) {
    const navigate = useNavigate();
    const qc = useQueryClient();
    const setToast = useSetAtom(errorAtom);
    const setNotice = useSetAtom(notificationAtom);
    const { has } = usePermissions();
    const { create } = useFormWorkflowVersion();
    const write = useUncertainWrite<WorkflowVersionFormValues>();
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmClose, setConfirmClose] = useState(false);
    const leaving = useRef(false);

    const form = useForm<WorkflowVersionFormValues>({
        resolver: zodResolver(WorkflowVersionFormSchema),
        defaultValues: { company: "", effective_from: detail.earliest_effective_from, reason: "", steps: [emptyStep()] },
    });
    const { errors, isDirty } = form.formState;

    // DS-O05: ask before in-app navigation or a tab close drops changed data.
    const blocker = useBlocker({
        shouldBlockFn: () => isDirty && !leaving.current,
        enableBeforeUnload: isDirty,
        withResolver: true,
    });

    const backToDetail = () => {
        leaving.current = true;
        void navigate({ to: "/system-settings/workflows/$key", params: { key: workflowKey } });
    };

    const send = (values: WorkflowVersionFormValues) => {
        const parsed = WorkflowVersionFormSchema.parse(values);
        return create.mutateAsync({ key: workflowKey, body: toWorkflowVersionRequest(parsed) });
    };

    const submit = async (values: WorkflowVersionFormValues) => {
        setFormMessage(null);
        try {
            const outcome = await write.attempt(values, send);
            if (outcome.uncertain) return;
            leaving.current = true;
            void navigate({ to: "/system-settings/approvals/$changeId", params: { changeId: outcome.result.id } });
        } catch (error) {
            reportSettingsWriteError(error, {
                setFieldError: form.setError,
                setToast,
                fallback: "Versi gagal diajukan. Coba lagi.",
                onFormMessage: setFormMessage,
                forbidden: { field: "company", message: SCOPE_FORBIDDEN_MESSAGE },
                onConflict: () => invalidateKeys(qc, [SETTINGS_KEYS.workflow]),
            });
        }
    };

    const checkData = () => {
        invalidateKeys(qc, [SETTINGS_KEYS.workflow, SETTINGS_KEYS.approval]);
        setNotice({ title: "Periksa Data", message: "Data terbaru dimuat. Cek daftar versi sebelum Kirim Ulang." });
    };

    const pending = create.isPending || form.formState.isSubmitting;
    const submitLabel = pending ? "Menyimpan..." : write.isUncertain ? "Kirim Ulang" : "Ajukan";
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

            <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex flex-col gap-5">
                {write.isUncertain && <UncertainOutcomeNotice onCheck={checkData} />}
                {formMessage && (
                    <Alert variant="destructive">
                        <AlertDescription>{formMessage}</AlertDescription>
                    </Alert>
                )}
                <fieldset disabled={write.isUncertain} className="flex flex-col gap-5">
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
                        />
                    </section>
                </fieldset>
                <div className="flex justify-end gap-2">
                    <Button type="button" variant="outline" onClick={write.isUncertain ? () => setConfirmClose(true) : backToDetail} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={pending}>
                        {submitLabel}
                    </Button>
                </div>
            </Form>

            <ConfirmDialog
                open={blocker.status === "blocked"}
                onOpenChange={(open) => {
                    if (!open && !leaving.current && blocker.status === "blocked") blocker.reset?.();
                }}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={() => {
                    leaving.current = true;
                    blocker.proceed?.();
                }}
            />
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={backToDetail} />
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
