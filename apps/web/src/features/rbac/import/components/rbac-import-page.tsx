import { importExecuteErrorMessage, importUploadErrorMessage } from "@/components/import/import-error-messages";
import { ImportReviewSummary } from "@/components/import/import-review-summary";
import { ImportWizard } from "@/components/import/import-wizard";
import { usePageTitle } from "@/components/providers/page-title";
import { CSV_IMPORT_DEFAULT_MAX_ROWS, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import { formatNumber } from "@/lib/utils";
import {
  RBAC_IMPORT_COLUMN_LABELS,
  RBAC_IMPORT_CONFIG,
  RBAC_IMPORT_ISSUE_MESSAGES,
  RBAC_IMPORT_SKIP_LINE,
} from "../import.labels";
import { rbacImportFileUrl, type RbacImportTarget } from "../import.rules";
import { useActionRbacImport, useRbacImportStatus } from "../use.import";

interface Props {
  target: RbacImportTarget;
  /** The run id in the URL search (`import`). A reload with it resumes the polling. */
  importId: string | undefined;
  onImportIdChange: (importId: string | undefined) => void;
  onBack: () => void;
}

/** The division and position import page (`ui.md` → Import): a config and the slots of the platform `ImportWizard`. No mode: the import only creates. */
export function RbacImportPage({ target, importId, onImportIdChange, onBack }: Props) {
  const config = RBAC_IMPORT_CONFIG[target];
  const title = `Impor ${config.object}`;
  usePageTitle(title);
  const { preview, execute } = useActionRbacImport(target);
  const status = useRbacImportStatus(target, importId ?? null);

  const restart = () => {
    preview.reset();
    execute.reset();
    onImportIdChange(undefined);
  };

  const onExecute = () => {
    if (!preview.data) return;
    execute.mutate({ import_id: preview.data.import_id }, { onSuccess: (queued) => onImportIdChange(queued.import_id) });
  };

  const rejected = status.data?.result?.rejected ?? 0;

  return (
    <ImportWizard
      title={title}
      onBack={onBack}
      template={{ href: rbacImportFileUrl(target), filename: config.templateFilename }}
      rules={{ maxBytes: CSV_IMPORT_MAX_FILE_BYTES, maxRows: CSV_IMPORT_DEFAULT_MAX_ROWS, requiredHeaders: config.requiredHeaders }}
      onFile={(file) => preview.mutate(file)}
      isUploading={preview.isPending}
      uploadError={preview.error ? importUploadErrorMessage(preview.error) : null}
      preview={preview.data}
      messages={RBAC_IMPORT_ISSUE_MESSAGES}
      columnLabels={RBAC_IMPORT_COLUMN_LABELS}
      sampleColumnLabels={RBAC_IMPORT_COLUMN_LABELS}
      onExecute={onExecute}
      isExecuting={execute.isPending}
      executeError={execute.error ? importExecuteErrorMessage(execute.error) : null}
      onRestart={restart}
      importId={importId}
      status={status.data}
      statusError={status.isError}
      onRetryStatus={() => void status.refetch()}
      uploadExtra={<p className="text-sm text-muted-foreground">{config.hint}</p>}
      previewSummary={(review) => (
        <>
          <ImportReviewSummary warningRows={review.warning_rows} actions={preview.data?.actions ?? { create: 0, skip: 0 }} mode="skip" />
          <p className="text-sm text-muted-foreground">{RBAC_IMPORT_SKIP_LINE}</p>
        </>
      )}
      renderResult={() =>
        rejected > 0 ? <p className="text-sm text-muted-foreground">Baris ditolak dan tidak diimpor: {formatNumber(rejected)}</p> : null
      }
    />
  );
}
