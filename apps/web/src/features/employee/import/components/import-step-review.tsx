import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { useActionImportBatch } from "../use.import-form";
import { ImportCounts } from "./import-counts";
import { ImportNewPositions } from "./import-new-positions";
import { ImportRowsTable } from "./import-rows-table";

type Props = {
    batch: ResponseEmployeeImportBatchDTO;
    /** Lanjut: go to step 3. A client step only. */
    onNext: () => void;
    /** After the cancel of the STAGED batch: back to step 1. */
    onRestart: () => void;
};

/** Step 2 Periksa of the import wizard (`employee/ui.md` → step 2): counts, new positions, status tabs, and the row table. */
export function ImportStepReview({ batch, onNext, onRestart }: Props) {
    const { cancel } = useActionImportBatch(batch.id);
    const hasErrors = batch.error_rows > 0;

    return (
        <div className="flex flex-col gap-6">
            <h2 className="text-lg font-semibold">Periksa Data</h2>
            <ImportCounts batch={batch} />
            {hasErrors && (
                <Alert variant="destructive">
                    <AlertDescription>Ada {batch.error_rows} baris error. Perbaiki file lalu unggah ulang.</AlertDescription>
                </Alert>
            )}
            <ImportNewPositions batch={batch} />
            <ImportRowsTable batch={batch} />
            <div className="flex items-center justify-between gap-2">
                {/* Cancels the STAGED batch, then the wizard returns to step 1 (AC58). */}
                <Button type="button" variant="outline" disabled={cancel.isPending} onClick={() => cancel.mutate(undefined, { onSuccess: onRestart })}>
                    Unggah Ulang
                </Button>
                {!hasErrors && (
                    <Button type="button" onClick={onNext}>
                        Lanjut
                    </Button>
                )}
            </div>
        </div>
    );
}
