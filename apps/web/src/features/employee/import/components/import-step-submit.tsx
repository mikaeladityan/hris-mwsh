import { useState } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { useActionImportBatch } from "../use.import-form";

type Props = {
    batch: ResponseEmployeeImportBatchDTO;
    /** Kembali: back to step 2. */
    onBack: () => void;
    /** After the submit succeeded: the route opens the batch page. */
    onSubmitted: (batchId: string) => void;
};

/** The one reason that blocks Ajukan, or `null` (`employee/ui.md` → step 3; AC64). */
function blockReason(batch: ResponseEmployeeImportBatchDTO): string | null {
    if (batch.error_rows > 0) return `Ada ${batch.error_rows} baris error. Perbaiki file lalu unggah ulang.`;
    if (batch.ready_rows === 0) return "Tidak ada baris baru untuk dibuat.";
    return null;
}

/** Step 3 Ajukan: the read-only summary and the one submit of the wizard (`employee/ui.md` → step 3). */
export function ImportStepSubmit({ batch, onBack, onSubmitted }: Props) {
    const { submit } = useActionImportBatch(batch.id);
    const [acknowledged, setAcknowledged] = useState(false);

    const newJabatan = batch.new_jabatan_count ?? 0;
    const newPositions = batch.new_position_count ?? 0;
    // One check for all warnings and the new Jabatan (design batch 1, question 3).
    const needsAcknowledge = batch.warning_rows > 0 || newJabatan > 0;
    const reason = blockReason(batch);
    const canSubmit = reason === null && (!needsAcknowledge || acknowledged) && !submit.isPending;

    const lines: string[] = [
        `Karyawan baru ${formatNumber(batch.ready_rows)}`,
        `Dilewati (duplikat) ${formatNumber(batch.duplicate_rows)}`,
        `Perusahaan: ${batch.companies.map((company) => company.code).join(", ")}`,
        ...(newPositions > 0 || newJabatan > 0 ? [`Posisi baru ${newPositions}, Jabatan baru ${newJabatan} (tanpa hak akses)`] : []),
        `Karyawan nonaktif (resign) ${formatNumber(batch.resign_count)}`,
        `Nomor dari file ${formatNumber(batch.file_number_count)}, nomor otomatis ${formatNumber(batch.auto_number_count)}`,
    ];
    const acknowledgeText = `Saya sudah memeriksa ${batch.warning_rows} peringatan${newJabatan > 0 ? ` dan ${newJabatan} jabatan baru` : ""}`;

    return (
        <div className="flex flex-col gap-6">
            <h2 className="text-lg font-semibold">Ringkasan</h2>
            <ul data-testid="import-summary" className="space-y-1 text-sm text-foreground">
                {lines.map((line) => (
                    <li key={line}>{line}</li>
                ))}
            </ul>
            {reason && (
                <Alert variant="destructive">
                    <AlertDescription>{reason}</AlertDescription>
                </Alert>
            )}
            {needsAcknowledge && (
                <div className="flex items-center gap-2">
                    <Checkbox id="import-acknowledge" checked={acknowledged} onCheckedChange={(value) => setAcknowledged(value === true)} />
                    <Label htmlFor="import-acknowledge">{acknowledgeText}</Label>
                </div>
            )}
            <div className="flex items-center justify-between gap-2">
                <Button type="button" variant="outline" onClick={onBack}>
                    Kembali
                </Button>
                <Button
                    type="button"
                    disabled={!canSubmit}
                    onClick={() =>
                        submit.mutate(
                            { content_hash: batch.content_hash, warnings_acknowledged: needsAcknowledge && acknowledged },
                            { onSuccess: (updated) => onSubmitted(updated.id) },
                        )
                    }
                >
                    Ajukan
                </Button>
            </div>
        </div>
    );
}
