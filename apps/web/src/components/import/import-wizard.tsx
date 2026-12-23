import type { ReactNode } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ImportPreviewDTO, ImportRunResultDTO, ImportRunStatusDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { CsvUploadPanel, type CsvUploadRules } from "./csv-upload-panel";
import { importConfirmText } from "./import-messages";
import { ImportProgress } from "./import-progress";
import { ImportRowErrors } from "./import-row-errors";
import { deriveImportStep, IMPORT_STEP_NUMBER } from "./import-step";
import { ImportSteps } from "./import-steps";

interface Props {
  // Frame
  title: string;
  onBack: () => void;
  // Upload
  template: { href: string; filename: string };
  rules: CsvUploadRules;
  onFile: (file: File) => void;
  isUploading: boolean;
  uploadError: string | null;
  // Review
  preview: ImportPreviewDTO | null | undefined;
  messages: Readonly<Record<string, string>>;
  columnLabels?: Readonly<Record<string, string>>;
  onExecute: () => void;
  isExecuting: boolean;
  executeError: string | null;
  onRestart: () => void;
  /** A module text for the confirm dialog. The default is `importConfirmText`. */
  confirmText?: (valid: number, invalid: number) => string;
  /** The module refuses to run while the preview has invalid rows (all-or-nothing imports). The default is false. */
  executeBlocked?: boolean;
  // Run
  /** The id that execute returned (202). It keeps the wizard in the Jalankan step before the first status answer. */
  importId: string | null | undefined;
  status: ImportRunStatusDTO | null | undefined;
  statusError: boolean;
  onRetryStatus: () => void;
  // Slots
  uploadExtra?: ReactNode;
  previewSummary?: (preview: ImportPreviewDTO) => ReactNode;
  sampleColumnLabels?: Readonly<Record<string, string>>;
  renderResult?: (result: ImportRunResultDTO) => ReactNode;
}

function Count({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex flex-col gap-0.5 rounded-md border border-border p-3">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-lg font-bold tabular-nums text-foreground">{formatNumber(value)}</dd>
    </div>
  );
}

function SampleTable({ preview, labels }: { preview: ImportPreviewDTO; labels?: Readonly<Record<string, string>> }) {
  if (preview.sample_rows.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-medium text-foreground">Sampel baris valid ({preview.sample_rows.length})</p>
      <div className="overflow-auto rounded-md border border-border">
        <Table>
          <TableHeader>
            <TableRow>
              {preview.headers.map((header) => (
                <TableHead key={header}>{labels?.[header] ?? header}</TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {preview.sample_rows.map((row) => (
              <TableRow key={row.row_number}>
                {preview.headers.map((header) => (
                  <TableCell key={header}>{row.cells[header] ?? ""}</TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

type ReviewProps = Pick<
  Props,
  "messages" | "columnLabels" | "onExecute" | "isExecuting" | "executeError" | "onRestart" | "previewSummary" | "sampleColumnLabels" | "confirmText" | "executeBlocked"
> & {
  preview: ImportPreviewDTO;
};

/** The Pratinjau step (BR21): counts, sample, issues, then a separate and explicit execute behind a confirm dialog. */
function ReviewStep({ preview, messages, columnLabels, onExecute, isExecuting, executeError, onRestart, previewSummary, sampleColumnLabels, confirmText = importConfirmText, executeBlocked = false }: ReviewProps) {
  const noValidRows = preview.valid_rows <= 0 || executeBlocked;
  return (
    <div className="flex flex-col gap-4">
      <h2 className="text-base font-bold text-foreground">Pratinjau</h2>
      <dl role="group" aria-label="Ringkasan pratinjau" className="grid grid-cols-3 gap-3">
        <Count label="Baris" value={preview.total_rows} />
        <Count label="Valid" value={preview.valid_rows} />
        <Count label="Tidak valid" value={preview.error_rows} />
      </dl>
      {preview.error_rows > 0 ? (
        <Alert variant="warning">
          <AlertDescription>{formatNumber(preview.error_rows)} baris punya masalah dan tidak akan diimpor.</AlertDescription>
        </Alert>
      ) : null}
      {previewSummary?.(preview)}
      <SampleTable preview={preview} labels={sampleColumnLabels} />
      <ImportRowErrors issues={preview.issues} total={preview.issues_total} messages={messages} columnLabels={columnLabels} />
      {executeError ? (
        <Alert variant="destructive">
          <AlertDescription>{executeError}</AlertDescription>
        </Alert>
      ) : null}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
        <Button type="button" variant="outline" disabled={isExecuting} onClick={onRestart}>
          Unggah Ulang
        </Button>
        <ConfirmDialog
          trigger={
            <Button type="button" disabled={noValidRows || isExecuting}>
              Jalankan Impor
            </Button>
          }
          title="Jalankan Impor"
          description={confirmText(preview.valid_rows, preview.error_rows)}
          confirmLabel="Impor"
          isPending={isExecuting}
          onConfirm={onExecute}
        />
      </div>
    </div>
  );
}

/**
 * The composed page body of an import (ui.md → ImportWizard): title, "Kembali", the four steps, and one card with the
 * active step. It holds no server state and has no step prop: `deriveImportStep` picks the step from `preview`,
 * `importId`, and `status`, and `onExecute` is reachable only through the confirm button of the review step (BR21, BR23).
 */
export function ImportWizard(props: Props) {
  const { title, onBack, preview, importId, status, isUploading } = props;
  // The wizard never holds the berkas: the upload panel does. `isUploading` only keeps the Unggah step.
  const step = deriveImportStep({ isUploading, preview, importId, status });

  return (
    <div className="flex w-full flex-col gap-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h1 className="text-xl font-bold text-foreground">{title}</h1>
        {step === "done" ? null : (
          <Button type="button" variant="outline" onClick={onBack}>
            Kembali
          </Button>
        )}
      </div>
      <ImportSteps current={IMPORT_STEP_NUMBER[step]} />
      <Card>
        <CardContent className="flex flex-col gap-4">
          {(step === "idle" || step === "uploading") && (
            <CsvUploadPanel
              rules={props.rules}
              templateHref={props.template.href}
              templateFilename={props.template.filename}
              onFile={props.onFile}
              pending={isUploading}
              error={props.uploadError}
              uploadExtra={props.uploadExtra}
            />
          )}
          {step === "previewing" && preview ? (
            <ReviewStep
              preview={preview}
              messages={props.messages}
              columnLabels={props.columnLabels}
              onExecute={props.onExecute}
              isExecuting={props.isExecuting}
              executeError={props.executeError}
              onRestart={props.onRestart}
              previewSummary={props.previewSummary}
              sampleColumnLabels={props.sampleColumnLabels}
              confirmText={props.confirmText}
              executeBlocked={props.executeBlocked}
            />
          ) : null}
          {(step === "executing" || step === "done") && (
            <>
              <h2 className="text-base font-bold text-foreground">{step === "done" ? "Hasil" : "Jalankan"}</h2>
              <ImportProgress
                status={status}
                isError={props.statusError}
                onRetryStatus={props.onRetryStatus}
                renderResult={props.renderResult}
                messages={props.messages}
                columnLabels={props.columnLabels}
              />
            </>
          )}
          {step === "done" ? (
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
              <Button type="button" variant="outline" onClick={onBack}>
                Kembali
              </Button>
              <Button type="button" onClick={props.onRestart}>
                Impor Berkas Baru
              </Button>
            </div>
          ) : null}
        </CardContent>
      </Card>
    </div>
  );
}
