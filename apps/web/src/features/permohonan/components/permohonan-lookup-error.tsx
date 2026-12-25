import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

interface Props {
    onRetry: () => void;
}

/**
 * The first lookup of employees failed. An empty option list would read as "no employee found", so the picker shows this
 * message with a retry instead (DS-M01, FU04). A later page of a search that failed keeps the options it has.
 */
export function PermohonanLookupError({ onRetry }: Props) {
    return (
        <Alert variant="destructive">
            <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                <span>Daftar karyawan tidak dapat dimuat.</span>
                <Button type="button" variant="outline" size="sm" onClick={onRetry}>
                    Coba Lagi
                </Button>
            </AlertDescription>
        </Alert>
    );
}
