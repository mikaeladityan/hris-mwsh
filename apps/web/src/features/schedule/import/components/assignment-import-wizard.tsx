import { useEffect, useState } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { ImportWizard } from "@/components/import/import-wizard";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { formatNumber } from "@/lib/utils";
import { ASSIGNMENT_IMPORT_TEMPLATE_FILENAME, ASSIGNMENT_IMPORT_TEMPLATE_PATH } from "../import.rules";
import { assignmentResultOf } from "../import.service";
import {
    ASSIGNMENT_IMPORT_ERROR_MESSAGES,
    ASSIGNMENT_IMPORT_MESSAGES,
    assignmentImportConfirmText,
    assignmentImportErrorText,
} from "../import-messages";
import { useActionAssignmentImportExecute, useAssignmentImportConfig, useAssignmentImportStatus, useFormAssignmentImportPreview } from "../use.import";
import { AssignmentImportResult } from "./assignment-import-result";

const ROUTE_ID = "/(application)/schedule/assignments/import";
const ROUTE_PATH = "/schedule/assignments/import";
const STATUS_ERROR_NOT_FOUND = 404;

/**
 * `/schedule/assignments/import`: the wizard, a stand-alone page with four steps (schedule/ui.md → Impor Penetapan; DS-F03).
 * The platform `ImportWizard` draws the steps; this component owns the server state: the config, the preview upload, the
 * execute, and the status poll. The step comes from `deriveImportStep` inside the wizard, never from a state here (FT05).
 * `import_id` in the URL returns a reload to the loader or the result; the preview is not stored, so a reload during the
 * review returns to step 1.
 */
export function AssignmentImportWizard() {
    usePageTitle("Impor Penetapan Pola");
    const navigate = useNavigate({ from: ROUTE_PATH });
    const { import_id: importId } = useSearch({ from: ROUTE_ID });
    const config = useAssignmentImportConfig();
    const previewUpload = useFormAssignmentImportPreview();
    const execute = useActionAssignmentImportExecute();
    const status = useAssignmentImportStatus(importId);
    const [notice, setNotice] = useState<string | null>(null);

    // An unknown, foreign, or expired run answers 404: the page returns to step 1.
    const statusNotFound = status.error instanceof ApiClientError && status.error.status === STATUS_ERROR_NOT_FOUND;
    useEffect(() => {
        if (statusNotFound) void navigate({ search: {}, replace: true });
    }, [statusNotFound, navigate]);

    const preview = previewUpload.data ?? null;

    const onFile = (file: File) => {
        setNotice(null);
        previewUpload.mutate(file);
    };

    const onExecute = () => {
        if (!preview) return;
        execute.mutate(preview.import_id, {
            onSuccess: (enqueued) => void navigate({ search: { import_id: enqueued.import_id }, replace: true }),
            onError: (error) => {
                // An expired preview returns to step 1 with its message.
                if (apiErrorCode(error) === "IMPORT_PREVIEW_EXPIRED") {
                    previewUpload.reset();
                    setNotice(ASSIGNMENT_IMPORT_ERROR_MESSAGES.IMPORT_PREVIEW_EXPIRED ?? null);
                }
            },
        });
    };

    const onRestart = () => {
        previewUpload.reset();
        execute.reset();
        setNotice(null);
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

    const { columns, max_file_bytes, max_rows } = config.data;
    const uploadError = notice ?? assignmentImportErrorText(previewUpload.error);
    const executeError = execute.isError && apiErrorCode(execute.error) !== "IMPORT_PREVIEW_EXPIRED" ? assignmentImportErrorText(execute.error) : null;

    return (
        <ImportWizard
            title="Impor Penetapan Pola"
            onBack={() => void navigate({ to: "/schedule/assignments" })}
            template={{ href: ASSIGNMENT_IMPORT_TEMPLATE_PATH, filename: ASSIGNMENT_IMPORT_TEMPLATE_FILENAME }}
            rules={{ maxBytes: max_file_bytes, maxRows: max_rows, requiredHeaders: columns.filter((column) => column.required).map((column) => column.name) }}
            onFile={onFile}
            isUploading={previewUpload.isPending}
            uploadError={uploadError}
            preview={preview}
            messages={ASSIGNMENT_IMPORT_MESSAGES}
            onExecute={onExecute}
            isExecuting={execute.isPending}
            executeError={executeError}
            onRestart={onRestart}
            importId={importId}
            status={status.data}
            statusError={status.isError && !statusNotFound}
            onRetryStatus={() => void status.refetch()}
            confirmText={assignmentImportConfirmText}
            previewSummary={(shown) =>
                "close_count" in shown && typeof shown.close_count === "number" && shown.close_count > 0 ? (
                    <Alert>
                        <AlertDescription>
                            {formatNumber(shown.close_count)} penetapan yang masih berlaku akan ditutup pada tanggal mulai baris baru.
                        </AlertDescription>
                    </Alert>
                ) : null
            }
            renderResult={(result) => {
                const assignmentResult = assignmentResultOf(result);
                return assignmentResult ? <AssignmentImportResult result={assignmentResult} /> : null;
            }}
        />
    );
}
