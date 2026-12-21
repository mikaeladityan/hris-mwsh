import { Download, Printer } from "lucide-react";
import { Button } from "@/components/ui/button";
import { formatNumber } from "@/lib/utils";

export type ReportScope = "ALL" | "SELECTED";

interface Props {
    /** Selected rows of the table. With rows, both buttons report only those rows (BR4). */
    selectedCount: number;
    isPending: boolean;
    /** Disables the Print PDF button alone, for example until the table reports its visible columns. */
    printDisabled?: boolean;
    /** Disables both buttons, for example when no visible column can be reported. */
    disabled?: boolean;
    /** False hides the CSV button, for example without its permission key. */
    canCsv?: boolean;
    /** False hides the Print PDF button. */
    canPrint?: boolean;
    onCsv: (scope: ReportScope) => void;
    onPrint: (scope: ReportScope) => void;
}

/**
 * The direct "CSV" and "Print PDF" buttons of a list report toolbar (BR3, BR4).
 * Without selected rows they report all filtered rows. With selected rows they read "CSV (n)" and report the selection.
 */
export function ReportButtons({
    selectedCount, isPending, disabled = false, printDisabled = false, canCsv = true, canPrint = true, onCsv, onPrint,
}: Props) {
    const scope: ReportScope = selectedCount > 0 ? "SELECTED" : "ALL";
    const count = formatNumber(selectedCount);
    const selected = scope === "SELECTED";
    const csvLabel = selected ? `CSV (${count})` : "CSV";
    const printLabel = selected ? `Print PDF (${count})` : "Print PDF";
    // The sr-only text completes the name. The name starts with the visible label (WCAG 2.5.3).
    const suffix = selected ? "baris terpilih" : "semua hasil filter";

    return (
        <>
            {canCsv && (
                <Button type="button" variant="outline" size="sm" disabled={isPending || disabled} onClick={() => onCsv(scope)}>
                    <Download aria-hidden="true" /> {csvLabel}{" "}
                    <span className="sr-only">{suffix}</span>
                </Button>
            )}
            {canPrint && (
                <Button type="button" variant="outline" size="sm" disabled={isPending || disabled || printDisabled} onClick={() => onPrint(scope)}>
                    <Printer aria-hidden="true" /> {printLabel}{" "}
                    <span className="sr-only">{suffix}</span>
                </Button>
            )}
        </>
    );
}
