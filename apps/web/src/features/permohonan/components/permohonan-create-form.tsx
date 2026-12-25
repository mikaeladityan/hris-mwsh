import { useMemo } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { Skeleton } from "@/components/ui/skeleton";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { LeaveGuardDialog, useLeaveGuard } from "@/features/schedule/components/leave-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import {
    PermohonanFormSchema,
    permohonanFormDefaults,
    toPermohonanCreateCommand,
    toPermohonanPreviewBody,
    toPermohonanResubmitValues,
    type PermohonanFormValues,
} from "../permohonan-form.values";
import { previewProblem } from "../permohonan-preview.problem";
import { balanceHint } from "../permohonan.format";
import { FILE_REQUIRED_MESSAGE } from "../permohonan.labels";
import { useFormPermohonanCreate, useMyPermohonanFormOptions, useMyPermohonanPreview, usePermohonanCreateSlot } from "../use.permohonan";
import { PermohonanAttachmentField } from "./permohonan-attachment-field";
import { PermohonanFormFields } from "./permohonan-form-fields";

const SAVE_FAILED_MESSAGE = "Permohonan belum terkirim. Periksa jaringan lalu coba lagi.";

interface Props {
    /** The rejected request of a resubmit (`?ulang=<id>`): the form starts from its values and sends `previous_request_id` (BR9). */
    previousRequest: ResponsePermohonanRequestDTO | null;
}

/**
 * `/me/permohonan/baru`: object page, create mode, one column (ui.md → Create). One attempt slot lives here; a lost answer
 * locks the form until `Kirim Ulang` (DS-M07). The count of days and the file rule come from the preview of the server.
 */
export function PermohonanCreateForm({ previousRequest }: Props) {
    usePageTitle("Buat Permohonan");
    const navigate = useNavigate();
    const options = useMyPermohonanFormOptions();
    const write = useFormPermohonanCreate(usePermohonanCreateSlot());
    const initial = useMemo(() => (previousRequest ? toPermohonanResubmitValues(previousRequest) : null) ?? permohonanFormDefaults(), [previousRequest]);
    const form = useForm<PermohonanFormValues>({ resolver: zodResolver(PermohonanFormSchema), defaultValues: initial });

    const values = form.watch();
    // The files are not part of the preview. Its key changes with the text fields only.
    const previewBody = useMemo(() => toPermohonanPreviewBody(values), [JSON.stringify({ ...values, files: [] })]);
    const preview = useMyPermohonanPreview(previewBody);
    const problem = preview.isError ? previewProblem(preview.error, values.kind) : null;
    const attachmentRequired = preview.data?.attachment_required === true;
    const attachmentShown = attachmentRequired || preview.data?.attachment_allowed === true;

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (checked) => toPermohonanCreateCommand({ ...checked, files: attachmentShown ? checked.files : [] }, previousRequest?.id),
        onSent: (response) => {
            guard.leaving.current = true;
            return navigate({ to: "/me/permohonan/$id", params: { id: response.id } });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        unprocessableField: values.kind === "DAY_CHANGE" ? "work_date" : "start_date",
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: flow.uncertain, saving: flow.isSaving });

    if (options.isError) return <TableLoadError object="permohonan" onRetry={() => void options.refetch()} />;
    if (!options.data) return <Skeleton className="h-96 w-full" />;

    const cancel = () => {
        if (flow.isSaving) return;
        void navigate({ to: "/me/permohonan" });
    };
    const submit = (event: React.FormEvent) => {
        // BR13: the form blocks `Ajukan` without a file when the preview says it is required.
        if (attachmentRequired && values.files.length === 0 && !flow.uncertain) {
            event.preventDefault();
            form.setError("files", { type: "required", message: FILE_REQUIRED_MESSAGE });
            return;
        }
        return flow.onSubmit(event);
    };
    const hint = preview.data && !problem ? balanceHint(preview.data) : null;
    const generalProblem = problem && problem.field === null ? problem.message : null;
    const filesError = form.formState.errors.files?.message;

    return (
        <Form methods={form} onSubmit={submit} noValidate>
            <div className="flex w-full flex-col gap-5 pb-4">
                <SubmitFlowNotices flow={flow} />
                {generalProblem && (
                    <Alert variant="destructive">
                        <AlertDescription>{generalProblem}</AlertDescription>
                    </Alert>
                )}
                <fieldset disabled={flow.readOnly} className="contents">
                    <PermohonanFormFields
                        control={form.control}
                        errors={form.formState.errors}
                        values={values}
                        types={options.data.types}
                        dayChangeAllowed={options.data.day_change_allowed}
                        setValue={(name, value) => form.setValue(name, value as never, { shouldDirty: true, shouldValidate: form.formState.isSubmitted })}
                        problem={problem}
                        disabled={flow.readOnly}
                    />
                    {hint && (
                        <p role="status" className="text-sm text-muted-foreground">
                            {hint}
                        </p>
                    )}
                    {attachmentShown && (
                        <PermohonanAttachmentField
                            files={values.files}
                            required={attachmentRequired}
                            error={filesError}
                            disabled={flow.readOnly}
                            onChange={(files) => {
                                form.clearErrors("files");
                                form.setValue("files", files, { shouldDirty: true });
                            }}
                        />
                    )}
                </fieldset>
            </div>
            <div className="sticky bottom-0 -mx-4 flex justify-end gap-2 border-t border-border bg-background px-4 py-3">
                <Button type="button" variant="outline" onClick={cancel} disabled={flow.isSaving}>
                    Batal
                </Button>
                <Button type="submit" variant="success" disabled={flow.isSaving || flow.lockedByOther || problem !== null}>
                    {flow.isSaving ? "Mengajukan..." : flow.uncertain ? "Kirim Ulang" : "Ajukan"}
                </Button>
            </div>
            <LeaveGuardDialog guard={guard} uncertain={flow.uncertain} />
        </Form>
    );
}
