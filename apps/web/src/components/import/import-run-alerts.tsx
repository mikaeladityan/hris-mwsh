import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ApiClientError } from "@/lib/api-error";
import { ImportLoadFailedAlert } from "./import-load-failed-alert";
import { IMPORT_RATE_LIMIT_MESSAGE } from "./import-messages";

const STATUS_UNCERTAIN_TEXT =
  "Status impor tidak dapat dimuat. Impor mungkin masih berjalan. Coba lagi untuk memeriksa hasilnya.";
// The retry button sits inside the description: the Alert grid has no column for a direct child (DS-C08).
const ALERT_ROW_CLASS = "flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between";

/** True when `error` is an API error with this HTTP status. */
export const isApiStatus = (error: unknown, status: number) => error instanceof ApiClientError && error.status === status;

interface RetryAlertProps {
  variant: "destructive" | "warning";
  text: string;
  onRetry: () => void;
}

/** A section status with its retry action (DS-M01: the status of a section is an Alert). */
export function RetryAlert({ variant, text, onRetry }: RetryAlertProps) {
  return (
    <Alert variant={variant}>
      <AlertDescription className={ALERT_ROW_CLASS}>
        <span>{text}</span>
        <Button type="button" variant="outline" size="sm" className="shrink-0" onClick={onRetry}>
          Coba Lagi
        </Button>
      </AlertDescription>
    </Alert>
  );
}

interface RunErrorProps {
  error: unknown;
  onRetry: () => void;
}

/** The status poll of an import wizard failed. A lost answer is an uncertain outcome (DS-M07): the job may still run. */
export function ImportStatusErrorAlert({ error, onRetry }: RunErrorProps) {
  if (isApiStatus(error, 429)) {
    return <RetryAlert variant="destructive" text={IMPORT_RATE_LIMIT_MESSAGE} onRetry={onRetry} />;
  }
  if (isApiStatus(error, 404)) {
    return (
      <Alert variant="destructive">
        <AlertDescription>Status impor tidak ditemukan atau sudah kedaluwarsa.</AlertDescription>
      </Alert>
    );
  }
  return <RetryAlert variant="warning" text={STATUS_UNCERTAIN_TEXT} onRetry={onRetry} />;
}

/** The preview reload of an import wizard failed. */
export function ImportPreviewErrorAlert({ error, onRetry }: RunErrorProps) {
  if (isApiStatus(error, 404)) {
    return (
      <Alert variant="destructive">
        <AlertDescription>Pratinjau tidak ditemukan. Unggah file lagi.</AlertDescription>
      </Alert>
    );
  }
  if (isApiStatus(error, 429)) {
    return <RetryAlert variant="destructive" text={IMPORT_RATE_LIMIT_MESSAGE} onRetry={onRetry} />;
  }
  return <ImportLoadFailedAlert title="Pratinjau tidak dapat dimuat" onRetry={onRetry} />;
}
