import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { StatusPill } from "@/components/ui/status-pill";
import type { ResponseContractTypeDTO } from "@/lib/contract-types";

export const CATEGORY_LABELS: Record<ResponseContractTypeDTO["category"], string> = { PERMANENT: "Tetap", FIXED_TERM: "Berbatas waktu", OTHER: "Lainnya" };

const ACTIVE_STYLES = { active: "border-success/25 bg-success/10 text-success", inactive: "border-border bg-muted text-muted-foreground" } as const;
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;

export interface ContractTypeActions {
    onEdit: (row: ResponseContractTypeDTO) => void;
    onToggle: (row: ResponseContractTypeDTO) => void;
    onRemove: (row: ResponseContractTypeDTO) => void;
}

/** Columns of `Jenis Kontrak` (organization/ui.md): the name first and bold (DS-G02), the status last (DS-G03). */
export const contractTypeColumns = (actions: ContractTypeActions | null): ColumnDef<ResponseContractTypeDTO>[] => [
    { id: "name", meta: { label: "Nama" }, header: () => plainHeader("Nama"), cell: ({ row }) => <span className="text-sm font-bold text-foreground">{row.original.name}</span> },
    { id: "category", meta: { label: "Kategori" }, header: () => plainHeader("Kategori"), cell: ({ row }) => text(CATEGORY_LABELS[row.original.category]) },
    {
        id: "default_months",
        meta: { label: "Lama Default (bulan)" },
        header: () => <span className="block text-right text-[9px] font-black uppercase">Lama Default (bulan)</span>,
        cell: ({ row }) => <span className="block text-right text-sm tabular-nums text-foreground">{row.original.default_months ?? "—"}</span>,
    },
    {
        id: "active",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => (
            <StatusPill className={row.original.active ? ACTIVE_STYLES.active : ACTIVE_STYLES.inactive}>{row.original.active ? "Aktif" : "Nonaktif"}</StatusPill>
        ),
    },
    // Without `master-data:manage` the list only reads: no menu column.
    ...(actions
        ? [
              {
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
                                  <DropdownMenuItem onSelect={() => actions.onEdit(row.original)}>Ubah</DropdownMenuItem>
                                  <DropdownMenuItem onSelect={() => actions.onToggle(row.original)}>{row.original.active ? "Nonaktifkan" : "Aktifkan"}</DropdownMenuItem>
                                  <DropdownMenuSeparator />
                                  <DropdownMenuItem variant="destructive" onSelect={() => actions.onRemove(row.original)}>
                                      Hapus
                                  </DropdownMenuItem>
                              </DropdownMenuContent>
                          </DropdownMenu>
                      </div>
                  ),
              } satisfies ColumnDef<ResponseContractTypeDTO>,
          ]
        : []),
];
