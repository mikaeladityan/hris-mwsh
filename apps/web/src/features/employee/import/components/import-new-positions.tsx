import type { ResponseEmployeeImportBatchDTO, ResponseEmployeeImportNewObjectDTO } from "@/lib/contract-types";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const KIND_LABELS: Record<ResponseEmployeeImportNewObjectDTO["kind"], string> = {
    POSITION: "Posisi",
    JABATAN: "Jabatan",
};

/**
 * The section "Posisi dan jabatan baru" (`employee/ui.md` → step 2, BR50): names only, with the division and the count of
 * rows that use each one. It shows only when the publish creates a position or a Jabatan.
 */
export function ImportNewPositions({ batch }: { batch: ResponseEmployeeImportBatchDTO }) {
    const items = batch.new_objects ?? [];
    if (((batch.new_position_count ?? 0) === 0 && (batch.new_jabatan_count ?? 0) === 0) || items.length === 0) return null;
    return (
        <section data-testid="import-new-objects" aria-label="Posisi dan jabatan baru" className="space-y-2">
            <h2 className="text-sm font-bold text-foreground">Posisi dan jabatan baru</h2>
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Jenis</TableHead>
                        <TableHead>Nama</TableHead>
                        <TableHead>Divisi</TableHead>
                        <TableHead className="text-right">Dipakai</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {items.map((item) => (
                        <TableRow key={`${item.kind}-${item.division_name}-${item.name}`}>
                            <TableCell>{KIND_LABELS[item.kind]}</TableCell>
                            <TableCell className="font-medium">{item.name}</TableCell>
                            <TableCell>{item.division_name}</TableCell>
                            <TableCell className="text-right">{item.row_count} baris</TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
        </section>
    );
}
