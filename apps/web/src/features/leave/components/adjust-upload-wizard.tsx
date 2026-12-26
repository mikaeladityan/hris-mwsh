import { useRef, useState } from "react";
import { useForm, type UseFormSetError } from "react-hook-form";
import { useNavigate } from "@tanstack/react-router";
import { zodResolver } from "@hookform/resolvers/zod";
import { csvFileProblem } from "@/components/import/import-messages";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { Stepper } from "@/components/ui/stepper";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import type { LeaveAdjustmentImportPreviewDTO } from "@/lib/contract-types";
import { importReasonDefaults, ImportReasonFormSchema, type ImportReasonFormValues } from "../adjust-form.values";
import { LEAVE_IMPORT_ERROR_MESSAGES, leaveImportErrorText } from "../leave.import.messages";
import { LEAVE_IMPORT_MAX_FILE_BYTES } from "../leave.import.rules";
import { useActionLeaveImportExecute, useFormLeaveAdjustmentPreview } from "../use.leave";
import { PickStep, ReviewStep, SummaryStep } from "./adjust-upload-steps";

type Step = "pick" | "review" | "summary";

const STEPS = ["Pilih Berkas", "Tinjau", "Ringkasan"].map((label) => ({ id: label, label }));
const STEP_INDEX: Record<Step, number> = { pick: 0, review: 1, summary: 2 };
const UPLOAD_FAILED_MESSAGE = "Berkas tidak dapat diunggah. Coba lagi";

/**
 * `/cuti/penyesuaian/unggah`: a wizard in three steps (leave ui.md → Upload wizard; DS-F03, DS-F05). The step is a UI choice
 * of this page; the preview and the run come from the server. `Jalankan Penyesuaian` is on the summary and goes to the status
 * page. The file never goes to the API from the browser: the hook posts it to the app route (ADR 0033 §10).
 */
export function AdjustUploadWizard() {
    usePageTitle("Unggah Penyesuaian");
    const navigate = useNavigate();
    const previewUpload = useFormLeaveAdjustmentPreview();
    const execute = useActionLeaveImportExecute();
    const inputRef = useRef<HTMLInputElement>(null);
    const [step, setStep] = useState<Step>("pick");
    const [file, setFile] = useState<File | null>(null);
    const [fileProblem, setFileProblem] = useState<string | null>(null);
    const [uploadError, setUploadError] = useState<string | null>(null);
    const [executeError, setExecuteError] = useState<string | null>(null);
    const [preview, setPreview] = useState<LeaveAdjustmentImportPreviewDTO | null>(null);
    const [startedImportId, setStartedImportId] = useState<string | null>(null);
    const form = useForm<ImportReasonFormValues>({ resolver: zodResolver(ImportReasonFormSchema), defaultValues: importReasonDefaults() });

    const take = (files: FileList | null) => {
        const list = files ? Array.from(files) : [];
        const first = list[0];
        if (!first) return;
        const problem = list.length > 1 ? "Pilih satu berkas CSV saja." : csvFileProblem(first, LEAVE_IMPORT_MAX_FILE_BYTES);
        setFileProblem(problem);
        setFile(problem ? null : first);
        setUploadError(null);
    };

    const onSubmit = form.handleSubmit(async (values) => {
        if (!file) return;
        setUploadError(null);
        try {
            const reason = ImportReasonFormSchema.parse(values).reason;
            setPreview(await previewUpload.mutateAsync({ file, reason }));
            // A new preview starts a new summary: the error of an earlier execute does not belong to it.
            setExecuteError(null);
            setStartedImportId(null);
            setStep("review");
        } catch (error) {
            // An issue on `reason` shows at the reason field; an issue without a field shows at the file field.
            const setIssue: UseFormSetError<ImportReasonFormValues> = (name, issue) =>
                name === "reason" ? form.setError("reason", issue) : setUploadError(issue.message ?? UPLOAD_FAILED_MESSAGE);
            if (handleApiFormError(error, setIssue, { onUnmappedIssue: setUploadError })) return;
            if (error instanceof ApiClientError && error.status === 422) return form.setError("reason", { type: "server", message: error.message });
            setUploadError(leaveImportErrorText(error) ?? UPLOAD_FAILED_MESSAGE);
        }
    });

    const onExecute = async () => {
        if (!preview) return;
        setExecuteError(null);
        try {
            await execute.mutateAsync(preview.import_id);
        } catch (error) {
            // An expired preview returns to step 1 with its message.
            if (apiErrorCode(error) === "IMPORT_PREVIEW_EXPIRED") {
                setPreview(null);
                setStep("pick");
                setUploadError(LEAVE_IMPORT_ERROR_MESSAGES.IMPORT_PREVIEW_EXPIRED ?? null);
                return;
            }
            setExecuteError(leaveImportErrorText(error) ?? "Penyesuaian belum berjalan. Coba lagi");
            return;
        }
        // The server took the run. A failed move to the status page must not say that the run did not start.
        setStartedImportId(preview.import_id);
        await openStatus(preview.import_id);
    };

    const openStatus = async (importId: string) => {
        try {
            await navigate({ to: "/cuti/penyesuaian/$importId", params: { importId } });
        } catch {
            // The `Buka Status` action below repeats the move only.
        }
    };

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-xl font-bold text-foreground">Unggah Penyesuaian</h1>
            <Stepper steps={STEPS} current={STEP_INDEX[step]} aria-label="Langkah unggah penyesuaian" />
            <Card>
                <CardContent className="flex flex-col gap-4">
                    {step === "pick" && (
                        <Form methods={form} noValidate onSubmit={onSubmit}>
                            <PickStep
                                control={form.control}
                                reasonError={form.formState.errors.reason}
                                file={file}
                                fileMessage={fileProblem ?? uploadError}
                                inputRef={inputRef}
                                onTake={take}
                                pending={previewUpload.isPending}
                                onCancel={() => void navigate({ to: "/cuti/penyesuaian", search: { page: 1 } })}
                            />
                        </Form>
                    )}
                    {step === "review" && preview && <ReviewStep preview={preview} onBack={() => setStep("pick")} onNext={() => setStep("summary")} />}
                    {step === "summary" && preview && (
                        <SummaryStep
                            preview={preview}
                            executeError={executeError}
                            isExecuting={execute.isPending || startedImportId !== null}
                            onBack={() => setStep("review")}
                            onExecute={() => void onExecute()}
                        />
                    )}
                    {startedImportId !== null && (
                        <Alert>
                            <AlertDescription>Penyesuaian sudah diterima server.</AlertDescription>
                            <Button type="button" onClick={() => void openStatus(startedImportId)}>
                                Buka Status
                            </Button>
                        </Alert>
                    )}
                </CardContent>
            </Card>
        </div>
    );
}
