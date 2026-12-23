import { useState } from "react";
import { importExecuteErrorMessage, importUploadErrorMessage } from "@/components/import/import-error-messages";
import { ImportModeChoice } from "@/components/import/import-mode-choice";
import { ImportReviewSummary } from "@/components/import/import-review-summary";
import { ImportWizard } from "@/components/import/import-wizard";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { usePageTitle } from "@/components/providers/page-title";
import type { SettingsImportListDTO, SettingsImportModeDTO } from "@/lib/contract-types";
import { CSV_IMPORT_DEFAULT_MAX_ROWS, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import { formatNumber } from "@/lib/utils";
import {
  ASSIGNMENT_TYPE_NOTICE,
  IMPORT_COLUMN_LABELS,
  IMPORT_ISSUE_MESSAGES,
  IMPORT_LIST_CONFIG,
} from "../import.labels";
import { settingsImportFileUrl } from "../import.rules";
import { useActionSettingsImport, useSettingsImportStatus } from "../use.import";

interface Props {
  list: SettingsImportListDTO;
  /** The run id in the URL search (`import`). A reload with it resumes the polling. */
  importId: string | undefined;
  onImportIdChange: (importId: string | undefined) => void;
  onBack: () => void;
}

/** The Data Master import page (`ui.md` → Import): a config and the slots of the platform `ImportWizard`. */
export function MasterDataImportPage({ list, importId, onImportIdChange, onBack }: Props) {
  const config = IMPORT_LIST_CONFIG[list];
  usePageTitle(`Impor ${config.object}`);
  const [mode, setMode] = useState<SettingsImportModeDTO>("skip");
  const { preview, execute } = useActionSettingsImport(list);
  const status = useSettingsImportStatus(list, importId ?? null);

  const restart = () => {
    preview.reset();
    execute.reset();
    setMode("skip");
    onImportIdChange(undefined);
  };

  const onExecute = () => {
    if (!preview.data) return;
    execute.mutate({ import_id: preview.data.import_id, mode }, { onSuccess: (queued) => onImportIdChange(queued.import_id) });
  };

  const rejected = status.data?.result?.rejected ?? 0;

  return (
    <ImportWizard
      title={`Impor ${config.object}`}
      onBack={onBack}
      template={{ href: settingsImportFileUrl(list), filename: `template-impor-${list}.csv` }}
      rules={{ maxBytes: CSV_IMPORT_MAX_FILE_BYTES, maxRows: CSV_IMPORT_DEFAULT_MAX_ROWS, requiredHeaders: config.requiredHeaders }}
      onFile={(file) => preview.mutate(file)}
      isUploading={preview.isPending}
      uploadError={preview.error ? importUploadErrorMessage(preview.error) : null}
      preview={preview.data}
      messages={IMPORT_ISSUE_MESSAGES}
      columnLabels={IMPORT_COLUMN_LABELS}
      sampleColumnLabels={IMPORT_COLUMN_LABELS}
      onExecute={onExecute}
      isExecuting={execute.isPending}
      executeError={execute.error ? importExecuteErrorMessage(execute.error) : null}
      onRestart={restart}
      importId={importId}
      status={status.data}
      statusError={status.isError}
      onRetryStatus={() => void status.refetch()}
      uploadExtra={config.hint ? <p className="text-sm text-muted-foreground">{config.hint}</p> : null}
      previewSummary={(review) => (
        <>
          <ImportReviewSummary warningRows={review.warning_rows} actions={preview.data?.actions ?? { create: 0, skip: 0 }} mode={mode} />
          <ImportModeChoice value={mode} onChange={setMode} disabled={execute.isPending} />
        </>
      )}
      renderResult={(result) => (
        <>
          {rejected > 0 ? (
            <p className="text-sm text-muted-foreground">Baris ditolak dan tidak diimpor: {formatNumber(rejected)}</p>
          ) : null}
          {list === "assignment-types" && result.created > 0 ? (
            <Alert variant="warning">
              <AlertDescription>{ASSIGNMENT_TYPE_NOTICE}</AlertDescription>
            </Alert>
          ) : null}
        </>
      )}
    />
  );
}
