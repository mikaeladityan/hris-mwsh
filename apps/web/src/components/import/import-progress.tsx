import type { ReactNode } from "react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import type { ImportRunResultDTO, ImportRunStatusDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { importFailedText } from "./import-messages";
import { ImportRowErrors } from "./import-row-errors";

interface Props {
  /** The latest status of the run, or none before the first answer. */
  status: ImportRunStatusDTO | null | undefined;
  /** The status query failed. A lost answer is an uncertain outcome (DS-M07): the job may still run. */
  isError: boolean;
  onRetryStatus: () => void;
  /** Module extras under the counters of a completed run. */
  renderResult?: (result: ImportRunResultDTO) => ReactNode;
  /** Issue code to text, for the issues of the result. */
  messages?: Readonly<Record<string, string>>;
  columnLabels?: Readonly<Record<string, string>>;
}

const COUNTERS: ReadonlyArray<{ key: "created" | "updated" | "skipped" | "failed"; label: string }> = [
  { key: "created", label: "Dibuat" },
  { key: "updated", label: "Diubah" },
  { key: "skipped", label: "Dilewati" },
  { key: "failed", label: "Gagal" },
];

function StatusErrorAlert({ onRetry }: { onRetry: () => void }) {
  return (
    <Alert variant="warning">
      <AlertDescription className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
        <span>Status impor tidak dapat dimuat. Impor mungkin masih berjalan.</span>
        <Button type="button" variant="outline" size="sm" className="shrink-0" onClick={onRetry}>
          Periksa Status
        </Button>
      </AlertDescription>
    </Alert>
  );
}

function RunningBody({ status }: { status: ImportRunStatusDTO }) {
  const queued = status.state === "queued";
  const processed = Math.floor((status.progress * status.total_rows) / 100);
  return (
    <div className="flex flex-col gap-2">
      <div aria-live="polite" className="flex flex-col gap-1">
        <p className="text-sm font-medium text-foreground">{queued ? "Impor menunggu giliran." : "Impor sedang berjalan."}</p>
        {queued ? null : (
          <p className="text-sm text-muted-foreground">
            Diproses {formatNumber(processed)} dari {formatNumber(status.total_rows)} baris.
          </p>
        )}
      </div>
      <div className="flex items-center gap-3">
        <Progress value={status.progress} aria-label="Progres impor" />
        <span className="w-12 shrink-0 text-right text-sm tabular-nums text-foreground">{status.progress}%</span>
      </div>
    </div>
  );
}

function CompletedBody({ status, renderResult, messages, columnLabels }: Pick<Props, "renderResult" | "messages" | "columnLabels"> & { status: ImportRunStatusDTO }) {
  const result = status.result;
  return (
    <div className="flex flex-col gap-4">
      <p aria-live="polite" className="text-sm font-medium text-foreground">
        Impor selesai.
      </p>
      {result ? (
        <>
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {COUNTERS.map(({ key, label }) => (
              <div key={key} className="flex flex-col gap-0.5 rounded-md border border-border p-3">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="text-lg font-bold tabular-nums text-foreground">{formatNumber(result[key])}</dd>
              </div>
            ))}
          </dl>
          <ImportRowErrors issues={result.issues} total={result.issues_total} messages={messages ?? {}} columnLabels={columnLabels} />
          {renderResult?.(result)}
        </>
      ) : null}
    </div>
  );
}

function FailedBody({ status }: { status: ImportRunStatusDTO }) {
  return (
    <Alert variant="destructive">
      <AlertTitle>Impor tidak dapat diselesaikan.</AlertTitle>
      <AlertDescription>
        <p>{importFailedText(status.failed_code)}</p>
        <p>Sebagian baris mungkin sudah tersimpan.</p>
      </AlertDescription>
    </Alert>
  );
}

/** The Jalankan and Hasil steps: the loader with progress while the job runs, then the counters or the failure (BR12, BR19). */
export function ImportProgress({ status, isError, onRetryStatus, renderResult, messages, columnLabels }: Props) {
  let body: ReactNode;
  if (!status) {
    body = (
      <div className="flex flex-col gap-2">
        <p aria-live="polite" className="text-sm font-medium text-foreground">
          Menunggu status impor…
        </p>
        <div role="progressbar" aria-label="Progres impor" className="h-2 w-full animate-pulse rounded-full bg-primary/40" />
      </div>
    );
  } else if (status.state === "completed") {
    body = <CompletedBody status={status} renderResult={renderResult} messages={messages} columnLabels={columnLabels} />;
  } else if (status.state === "failed") {
    body = <FailedBody status={status} />;
  } else {
    body = <RunningBody status={status} />;
  }

  return (
    <div className="flex flex-col gap-4">
      {isError ? <StatusErrorAlert onRetry={onRetryStatus} /> : null}
      {body}
    </div>
  );
}
