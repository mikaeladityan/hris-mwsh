import { useState } from "react";
import { importExecuteErrorMessage, importUploadErrorMessage } from "@/components/import/import-error-messages";
import { ImportModeChoice } from "@/components/import/import-mode-choice";
import { ImportReviewSummary } from "@/components/import/import-review-summary";
import { ImportWizard } from "@/components/import/import-wizard";
import { usePageTitle } from "@/components/providers/page-title";
import type { OrganizationImportModeDTO } from "@/lib/contract-types";
import { CSV_IMPORT_DEFAULT_MAX_ROWS, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import { formatNumber } from "@/lib/utils";
import {
  CONTRACT_TYPE_COLUMN_LABELS,
  CONTRACT_TYPE_IMPORT_HEADERS,
  CONTRACT_TYPE_ISSUE_MESSAGES,
} from "../import.labels";
import { CONTRACT_TYPE_IMPORT_FILE_ROUTE } from "../import.rules";
import { useActionContractTypeImport, useContractTypeImportStatus } from "../use.import";

interface Props {
  /** The run id in the URL search (`import`). A reload with it resumes the polling. */
  importId: string | undefined;
  onImportIdChange: (importId: string | undefined) => void;
  onBack: () => void;
}

const TITLE = "Impor Jenis Kontrak";

/** The contract type import page (`ui.md` → Import (Jenis Kontrak)): a config and the slots of the platform `ImportWizard`. */
export function ContractTypeImportPage({ importId, onImportIdChange, onBack }: Props) {
  usePageTitle(TITLE);
  const [mode, setMode] = useState<OrganizationImportModeDTO>("skip");
  const { preview, execute } = useActionContractTypeImport();
  const status = useContractTypeImportStatus(importId ?? null);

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
      title={TITLE}
      onBack={onBack}
      template={{ href: CONTRACT_TYPE_IMPORT_FILE_ROUTE, filename: "template-impor-jenis-kontrak.csv" }}
      rules={{ maxBytes: CSV_IMPORT_MAX_FILE_BYTES, maxRows: CSV_IMPORT_DEFAULT_MAX_ROWS, requiredHeaders: CONTRACT_TYPE_IMPORT_HEADERS }}
      onFile={(file) => preview.mutate(file)}
      isUploading={preview.isPending}
      uploadError={preview.error ? importUploadErrorMessage(preview.error) : null}
      preview={preview.data}
      messages={CONTRACT_TYPE_ISSUE_MESSAGES}
      columnLabels={CONTRACT_TYPE_COLUMN_LABELS}
      sampleColumnLabels={CONTRACT_TYPE_COLUMN_LABELS}
      onExecute={onExecute}
      isExecuting={execute.isPending}
      executeError={execute.error ? importExecuteErrorMessage(execute.error) : null}
      onRestart={restart}
      importId={importId}
      status={status.data}
      statusError={status.isError}
      onRetryStatus={() => void status.refetch()}
      previewSummary={(review) => (
        <>
          <ImportReviewSummary warningRows={review.warning_rows} actions={preview.data?.actions ?? { create: 0, skip: 0 }} mode={mode} />
          <ImportModeChoice value={mode} onChange={setMode} disabled={execute.isPending} />
        </>
      )}
      renderResult={() =>
        rejected > 0 ? <p className="text-sm text-muted-foreground">Baris ditolak dan tidak diimpor: {formatNumber(rejected)}</p> : null
      }
    />
  );
}
