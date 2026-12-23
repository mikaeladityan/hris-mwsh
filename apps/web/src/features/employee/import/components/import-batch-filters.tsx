import { FilterX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import type { QueryEmployeeImportBatchDTO } from "@hris/shared/employee/employee-import-query.schema";
import { IMPORT_STATUS_LABELS } from "../import.labels";

type Props = {
    search: QueryEmployeeImportBatchDTO;
    onSearchChange: (patch: Partial<QueryEmployeeImportBatchDTO>) => void;
};

const STATUS_OPTIONS: Option[] = Object.entries(IMPORT_STATUS_LABELS).map(([value, label]) => ({ value, label }));
// "Per-person choice is out of scope" (ui.md): the list shows every batch or the batches of the own account.
const UPLOADER_OPTIONS: Option[] = [
    { value: "all", label: "Semua" },
    { value: "me", label: "Saya" },
];

/** Filter row of the batch list (DS-F02, DS-G01): Status and Pengunggah. A change applies at once and lives in the URL. */
export function ImportBatchFilters({ search, onSearchChange }: Props) {
    const { status, uploader } = search;
    return (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-[auto_auto_auto] md:items-center md:justify-start">
            <SelectFilter
                aria-label="Status"
                value={status ?? null}
                onChange={(value) => onSearchChange({ status: value as QueryEmployeeImportBatchDTO["status"], page: 1 })}
                onReset={() => onSearchChange({ status: undefined, page: 1 })}
                options={STATUS_OPTIONS}
                placeholder="Semua Status"
                className="min-w-[180px]"
            />
            <SelectFilter
                aria-label="Pengunggah"
                value={uploader ?? "all"}
                // "Semua" is the absence of the filter, so the URL stays clean.
                onChange={(value) => onSearchChange({ uploader: value === "me" ? "me" : undefined, page: 1 })}
                options={UPLOADER_OPTIONS}
                placeholder="Semua"
                className="min-w-[140px]"
            />
            {(status || uploader) && (
                <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => onSearchChange({ status: undefined, uploader: undefined, page: 1 })}
                    className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground"
                >
                    <FilterX aria-hidden className="mr-2 size-4" /> Reset
                </Button>
            )}
        </div>
    );
}
