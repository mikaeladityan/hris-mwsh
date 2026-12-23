import { useEffect, useState } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { ImportWizard } from "@/components/import/import-wizard";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { formatNumber } from "@/lib/utils";
import { SOURCE_IMPORT_TEMPLATE_FILENAME, SOURCE_IMPORT_TEMPLATE_PATH } from "../entry-import.rules";
import { sourceResultOf } from "../source-import.service";
import {
    SOURCE_IMPORT_ERROR_MESSAGES,
    SOURCE_IMPORT_MESSAGES,
    sourceImportConfirmText,
    sourceImportErrorText,
} from "../source-import-messages";
import { useActionSourceImportExecute, useFormSourceImportPreview, useSourceImportConfig, useSourceImportStatus } from "../use.source-import";
import { SourceImportFailedNote, SourceImportResult, SourceImportYears } from "./source-import-preview-step";

const ROUTE_ID = "/(application)/calendar/source/import";
const ROUTE_PATH = "/calendar/source/import";
const KIB = 1024;
const NOT_FOUND = 404;

/**
 * `/calendar/source/import`: the same wizard as the entry import, for the source CSV (calendar/ui.md → Page
 * `/calendar/source/import`; DS-F03, DS-F05). It has no reason field and runs only a file without error rows (BR54): the platform
 * `ImportWizard` disables "Jalankan Impor" through `executeBlocked`. The step comes from `deriveImportStep`, never from a state.
 */
export function SourceImportPage() {
    usePageTitle("Unggah CSV SKB");
    const navigate = useNavigate({ from: ROUTE_PATH });
    const { import_id: importId } = useSearch({ from: ROUTE_ID });
    const config = useSourceImportConfig();
    const previewUpload = useFormSourceImportPreview();
    const execute = useActionSourceImportExecute();
    const status = useSourceImportStatus(importId);
    const [notice, setNotice] = useState<string | null>(null);

    // An unknown or expired run answers 404: the page returns to step 1 (C-AC90).
    const statusNotFound = status.error instanceof ApiClientError && status.error.status === NOT_FOUND;
    useEffect(() => {
        if (statusNotFound) void navigate({ search: {}, replace: true });
    }, [statusNotFound, navigate]);

    const preview = previewUpload.data ?? null;

    const onExecute = () => {
        if (!preview) return;
        execute.mutate(preview.import_id, {
            onSuccess: (enqueued) => void navigate({ search: { import_id: enqueued.import_id }, replace: true }),
            onError: (error) => {
                // An expired preview returns to step 1 with its message.
                if (apiErrorCode(error) === "IMPORT_PREVIEW_EXPIRED") {
                    previewUpload.reset();
                    setNotice(SOURCE_IMPORT_ERROR_MESSAGES.IMPORT_PREVIEW_EXPIRED ?? null);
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

    const { columns, max_file_kib, max_rows, max_days_per_year } = config.data;
    const uploadError = notice ?? sourceImportErrorText(previewUpload.error);
    const executeError = execute.isError && apiErrorCode(execute.error) !== "IMPORT_PREVIEW_EXPIRED" ? sourceImportErrorText(execute.error) : null;

    return (
        <div className="flex w-full flex-col gap-4">
            <ImportWizard
                title="Unggah CSV SKB"
                onBack={() => void navigate({ to: "/calendar/source" })}
                template={{ href: SOURCE_IMPORT_TEMPLATE_PATH, filename: SOURCE_IMPORT_TEMPLATE_FILENAME }}
                rules={{ maxBytes: max_file_kib * KIB, maxRows: max_rows, requiredHeaders: columns.filter((column) => column.required).map((column) => column.name) }}
                onFile={(file) => previewUpload.mutate(file)}
                isUploading={previewUpload.isPending}
                uploadError={uploadError}
                uploadExtra={<p className="text-sm text-muted-foreground">Maksimal {formatNumber(max_days_per_year)} hari per tahun.</p>}
                preview={preview}
                messages={SOURCE_IMPORT_MESSAGES}
                onExecute={onExecute}
                isExecuting={execute.isPending}
                executeError={executeError}
                onRestart={onRestart}
                executeBlocked={(preview?.error_rows ?? 0) > 0}
                confirmText={(valid, invalid) => sourceImportConfirmText(preview?.day_count ?? valid, preview?.years.length ?? 0, invalid)}
                previewSummary={() => (preview ? <SourceImportYears preview={preview} /> : null)}
                importId={importId}
                status={status.data}
                statusError={status.isError && !statusNotFound}
                onRetryStatus={() => void status.refetch()}
                renderResult={(result) => {
                    const sourceResult = sourceResultOf(result);
                    return sourceResult ? <SourceImportResult result={sourceResult} /> : null;
                }}
            />
            {status.data?.state === "failed" ? <SourceImportFailedNote /> : null}
        </div>
    );
}
