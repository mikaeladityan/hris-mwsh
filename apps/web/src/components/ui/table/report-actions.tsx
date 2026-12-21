import { Download, Printer } from "lucide-react";
import { Button } from "@/components/ui/button";

export function GenericReportActions({ scope, selectedCount = 0, isPending = false, onCsv, onPrint, onClear }: {
    scope: "ALL" | "SELECTED";
    selectedCount?: number;
    isPending?: boolean;
    onCsv: () => void;
    onPrint: () => void;
    onClear?: () => void;
}) {
    const selected = scope === "SELECTED";
    const disabled = isPending || (selected && selectedCount === 0);
    return <div className="flex flex-wrap items-center gap-2" aria-label={selected ? "Laporan terpilih" : "Laporan semua data"}>
        <Button size="sm" variant="outline" disabled={disabled} onClick={onCsv}>
            <Download className="mr-2 size-4" />CSV{selected ? " Terpilih" : ""}
        </Button>
        <Button size="sm" variant="outline" disabled={disabled} onClick={onPrint}>
            <Printer className="mr-2 size-4" />Cetak / PDF{selected ? " Terpilih" : ""}
        </Button>
        {selected && onClear && <Button size="sm" variant="ghost" disabled={disabled} onClick={onClear}>Batal pilih</Button>}
    </div>;
}
