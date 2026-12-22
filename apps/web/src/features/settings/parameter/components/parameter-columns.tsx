import type { ColumnDef } from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import type { ResponseSettingsParameterDTO } from "@/lib/contract-types";
import { formatLimits } from "../parameter-value";
import { SCOPE_LEVEL_LABELS, VALUE_TYPE_LABELS } from "../parameter.labels";

/** Catalog columns (AC1). The key is the identifier and comes first (DS-G02). */
export function parameterColumns(): ColumnDef<ResponseSettingsParameterDTO>[] {
    return [
        {
            id: "key",
            header: "Kunci",
            cell: ({ row }) => (
                <Link
                    to="/system-settings/parameters/$key"
                    params={{ key: row.original.key }}
                    search={{ section: "versions" }}
                    className="font-mono text-xs font-bold text-primary hover:underline"
                >
                    {row.original.key}
                </Link>
            ),
        },
        { id: "name", header: "Nama", cell: ({ row }) => <span className="text-foreground">{row.original.name}</span> },
        { id: "owner_module", header: "Modul", cell: ({ row }) => <span className="text-foreground">{row.original.owner_module}</span> },
        { id: "value_type", header: "Tipe", cell: ({ row }) => <span className="text-foreground">{VALUE_TYPE_LABELS[row.original.value_type]}</span> },
        { id: "unit", header: "Satuan", cell: ({ row }) => <span className="text-foreground">{row.original.unit ?? "—"}</span> },
        { id: "limits", header: "Batas", cell: ({ row }) => <span className="tabular-nums text-foreground">{formatLimits(row.original.limits)}</span> },
        {
            id: "scope_levels",
            header: "Level Cakupan",
            cell: ({ row }) => <span className="text-foreground">{row.original.scope_levels.map((level) => SCOPE_LEVEL_LABELS[level]).join(", ")}</span>,
        },
        { id: "sensitive", header: "Sensitif", cell: ({ row }) => <span className="text-foreground">{row.original.sensitive ? "Ya" : "Tidak"}</span> },
    ];
}
