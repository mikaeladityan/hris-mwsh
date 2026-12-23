import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { IMPORT_SOURCE_LABELS } from "../import.labels";

type CountItem = { label: string; value: number };

/** The count group of a batch (`employee/ui.md` → step 2): the detected format and the counts of the preview. */
export function ImportCounts({ batch }: { batch: ResponseEmployeeImportBatchDTO }) {
    const items: CountItem[] = [
        { label: "Total", value: batch.total_rows },
        { label: "Siap", value: batch.ready_rows },
        { label: "Duplikat", value: batch.duplicate_rows },
        { label: "Peringatan", value: batch.warning_rows },
        { label: "Error", value: batch.error_rows },
        { label: "Karyawan nonaktif", value: batch.resign_count },
    ];
    return (
        <section data-testid="import-counts" aria-label="Ringkasan data" className="space-y-3">
            {batch.source_format && (
                <p className="text-sm text-muted-foreground">
                    Format file: <span className="font-semibold text-foreground">{IMPORT_SOURCE_LABELS[batch.source_format]}</span>
                </p>
            )}
            <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
                {items.map((item) => (
                    <div key={item.label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{item.label}</dt>
                        <dd className="text-lg font-semibold text-foreground">{formatNumber(item.value)}</dd>
                    </div>
                ))}
            </dl>
        </section>
    );
}
