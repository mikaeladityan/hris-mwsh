import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { ImportWizard } from "@/components/import/import-wizard";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { RequestCalendarEntryImportBaseSchema } from "@hris/shared/calendar/entry-import.schema";
import { ENTRY_IMPORT_TEMPLATE_FILENAME, ENTRY_IMPORT_TEMPLATE_PATH } from "../entry-import.rules";
import { entryResultOf } from "../entry-import.service";
import { ENTRY_IMPORT_ERROR_MESSAGES, ENTRY_IMPORT_MESSAGES, entryImportConfirmText, entryImportErrorText } from "../entry-import-messages";
import { useActionEntryImportExecute, useEntryImportConfig, useEntryImportStatus, useFormEntryImportPreview } from "../use.entry-import";
import { EntryImportGroups } from "./entry-import-preview-step";
import { EntryImportFailedNote, EntryImportRequests } from "./entry-import-result-step";
import { EntryImportReasonField } from "./entry-import-upload-step";

const ROUTE_ID = "/(application)/calendar/changes/import";
const ROUTE_PATH = "/calendar/changes/import";
const KIB = 1024;
const STATUS_ERROR_NOT_FOUND = 404;

// Only the reason is a form field; the file is chosen in the platform upload panel and checked by `csvFileProblem`.
const ReasonSchema = RequestCalendarEntryImportBaseSchema.pick({ reason: true });
type ReasonValues = { reason: string };

/**
 * `/calendar/changes/import`: the wizard, a stand-alone page with four steps (calendar/ui.md; DS-F03, DS-F05). The platform
 * `ImportWizard` draws the steps; this component owns the server state: the config, the preview upload, the execute, and the
 * status poll. The step comes from `deriveImportStep` inside the wizard, never from a state here (FT05). `import_id` in the
 * URL returns a reload to step 3 or 4; the preview is not stored, so a reload during step 2 returns to step 1 (C-AC86).
 */
export function EntryImportWizard() {
    usePageTitle("Impor Hari Kalender");
    const navigate = useNavigate({ from: ROUTE_PATH });
    const { import_id: importId } = useSearch({ from: ROUTE_ID });
    const config = useEntryImportConfig();
    const previewUpload = useFormEntryImportPreview();
    const execute = useActionEntryImportExecute();
    const status = useEntryImportStatus(importId);
    const [notice, setNotice] = useState<string | null>(null);

    const form = useForm<ReasonValues>({ resolver: zodResolver(ReasonSchema), defaultValues: { reason: "" } });

    // An unknown or expired run answers 404: the page returns to step 1 (C-AC86).
    const statusNotFound = status.error instanceof ApiClientError && status.error.status === STATUS_ERROR_NOT_FOUND;
    useEffect(() => {
        if (statusNotFound) void navigate({ search: {}, replace: true });
    }, [statusNotFound, navigate]);

    const preview = previewUpload.data ?? null;

    const onFile = async (file: File) => {
        if (!(await form.trigger("reason"))) return;
        setNotice(null);
        previewUpload.mutate({ file, reason: form.getValues("reason").trim() });
    };

    const onExecute = () => {
        if (!preview) return;
        execute.mutate(preview.import_id, {
            onSuccess: (enqueued) => void navigate({ search: { import_id: enqueued.import_id }, replace: true }),
            onError: (error) => {
                // An expired preview returns to step 1 with its message (C-AC80).
                if (apiErrorCode(error) === "IMPORT_PREVIEW_EXPIRED") {
                    previewUpload.reset();
                    setNotice(ENTRY_IMPORT_ERROR_MESSAGES.IMPORT_PREVIEW_EXPIRED ?? null);
                }
            },
        });
    };

    const onRestart = () => {
        previewUpload.reset();
        execute.reset();
        setNotice(null);
        form.reset({ reason: "" });
        void navigate({ search: {}, replace: true });
    };

    if (config.isPending) return <Skeleton className="h-64 w-full" aria-label="Memuat aturan impor" />;
    if (config.isError || !config.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription>Aturan impor tidak dapat dimuat. Muat ulang halaman.</AlertDescription>
            </Alert>
        );
    }

    const { columns, max_file_kib, max_rows } = config.data;
    const uploadError = notice ?? entryImportErrorText(previewUpload.error);
    const executeError = execute.isError && apiErrorCode(execute.error) !== "IMPORT_PREVIEW_EXPIRED" ? entryImportErrorText(execute.error) : null;

    return (
        <div className="flex w-full flex-col gap-4">
        <ImportWizard
            title="Impor Hari Kalender"
            onBack={() => void navigate({ to: "/calendar/changes", search: { scope: "mine" } })}
            template={{ href: ENTRY_IMPORT_TEMPLATE_PATH, filename: ENTRY_IMPORT_TEMPLATE_FILENAME }}
            rules={{ maxBytes: max_file_kib * KIB, maxRows: max_rows, requiredHeaders: columns.filter((column) => column.required).map((column) => column.name) }}
            onFile={(file) => void onFile(file)}
            isUploading={previewUpload.isPending}
            uploadError={uploadError}
            preview={preview}
            messages={ENTRY_IMPORT_MESSAGES}
            onExecute={onExecute}
            isExecuting={execute.isPending}
            executeError={executeError}
            onRestart={onRestart}
            importId={importId}
            status={status.data}
            statusError={status.isError && !statusNotFound}
            onRetryStatus={() => void status.refetch()}
            uploadExtra={<EntryImportReasonField control={form.control} error={form.formState.errors.reason} />}
            previewSummary={() => (preview ? <EntryImportGroups preview={preview} /> : null)}
            confirmText={entryImportConfirmText}
            renderResult={(result) => {
                const entryResult = entryResultOf(result);
                return entryResult ? <EntryImportRequests result={entryResult} /> : null;
            }}
        />
            {status.data?.state === "failed" ? <EntryImportFailedNote /> : null}
        </div>
    );
}
