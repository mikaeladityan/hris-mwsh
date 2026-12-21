import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

interface Props {
  /** Names the data that did not load, for example "Pratinjau tidak dapat dimuat" (DS-W05). */
  title: string;
  onRetry: () => void;
}

/** A load failure of the import page with its retry action (DS-M01: status of a section is an Alert). */
export function ImportLoadFailedAlert({ title, onRetry }: Props) {
  return (
    <Alert variant="destructive">
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
        <span>Periksa koneksi, lalu coba lagi.</span>
        <Button type="button" variant="outline" size="sm" onClick={onRetry} className="shrink-0">
          Coba Lagi
        </Button>
      </AlertDescription>
    </Alert>
  );
}
