import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseSettingsCompanyDTO, ResponseSettingsLocationDTO, ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import { ACTIVE_STYLES } from "../master-data.labels";

/** What a row menu does. `canRemove` is false for a company without `company:access:all` (BR27). */
export interface RowActions<TRow> {
    canRemove: boolean;
    onEdit: (row: TRow) => void;
    onToggle: (row: TRow) => void;
    onRemove: (row: TRow) => void;
}

interface Row {
    code: string;
    active: boolean;
}

/** The identifier comes first (DS-G02). */
const codeColumn = <TRow extends Row>(): ColumnDef<TRow> => ({
    id: "code",
    header: "Kode",
    cell: ({ row }) => <span className="font-mono text-xs font-bold text-foreground">{row.original.code}</span>,
});

const statusColumn = <TRow extends Row>(): ColumnDef<TRow> => ({
    id: "active",
    header: "Status",
    cell: ({ row }) => (
        <StatusPill className={row.original.active ? ACTIVE_STYLES.active : ACTIVE_STYLES.inactive}>
            {row.original.active ? "Aktif" : "Nonaktif"}
        </StatusPill>
    ),
});

/** Row menu (DS-G04): the main action first, the destructive one at the bottom and separated. */
function actionsColumn<TRow extends Row>({ canRemove, onEdit, onToggle, onRemove }: RowActions<TRow>): ColumnDef<TRow> {
    return {
        id: "actions",
        meta: { label: "Aksi" },
        header: "",
        cell: ({ row }) => (
            <div className="flex justify-end">
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button size="icon" variant="ghost" aria-label="Aksi">
                            <MoreHorizontal className="size-4" aria-hidden />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-48">
                        <DropdownMenuItem onSelect={() => onEdit(row.original)}>Ubah</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => onToggle(row.original)}>{row.original.active ? "Nonaktifkan" : "Aktifkan"}</DropdownMenuItem>
                        {canRemove && (
                            <>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem variant="destructive" onSelect={() => onRemove(row.original)}>
                                    Hapus
                                </DropdownMenuItem>
                            </>
                        )}
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
        ),
    };
}

export function companyColumns(actions: RowActions<ResponseSettingsCompanyDTO>): ColumnDef<ResponseSettingsCompanyDTO>[] {
    return [
        codeColumn(),
        { id: "legal_name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.legal_name}</span> },
        statusColumn(),
        actionsColumn(actions),
    ];
}

export function locationColumns(actions: RowActions<ResponseSettingsLocationDTO>): ColumnDef<ResponseSettingsLocationDTO>[] {
    return [
        codeColumn(),
        { id: "name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.name}</span> },
        { id: "company", header: "Perusahaan", cell: ({ row }) => <span className="text-foreground">{row.original.company.name}</span> },
        { id: "location_type", header: "Tipe Lokasi", cell: ({ row }) => <span className="text-foreground">{row.original.location_type.name}</span> },
        { id: "time_zone", header: "Zona Waktu", cell: ({ row }) => <span className="font-mono text-xs text-foreground">{row.original.time_zone}</span> },
        statusColumn(),
        actionsColumn(actions),
    ];
}

export function referenceItemColumns(actions: RowActions<ResponseSettingsReferenceItemDTO>): ColumnDef<ResponseSettingsReferenceItemDTO>[] {
    return [
        codeColumn(),
        { id: "name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.name}</span> },
        {
            id: "sort_order",
            meta: { label: "Urutan" },
            header: () => <span className="block text-right">Urutan</span>,
            cell: ({ row }) => <span className="block text-right tabular-nums text-foreground">{row.original.sort_order}</span>,
        },
        statusColumn(),
        actionsColumn(actions),
    ];
}
