import type { ColumnDef } from "@tanstack/react-table";
import { Badge } from "@/components/ui/badge";
import { ParseDate } from "@/lib/utils";
import type { LogActivity, ResponseActivityLogDTO } from "@/features/activity-log/activity-log.schema";

const activityVariant = (
    activity: LogActivity,
): "default" | "destructive" | "secondary" | "outline" => {
    switch (activity) {
        case "CREATE":
            return "default";
        case "UPDATE":
            return "secondary";
        case "DELETE":
        case "CLEAN":
            return "destructive";
        default: // LOGIN / LOGOUT
            return "outline";
    }
};

export const ActivityLogColumns = (): ColumnDef<ResponseActivityLogDTO>[] => [
    {
        id: "created_at",
        accessorKey: "created_at",
        header: "WAKTU",
        cell: ({ row }) => (
            <span className="font-mono text-xs text-muted-foreground whitespace-nowrap">
                {ParseDate(row.original.created_at)} WIB
            </span>
        ),
    },
    {
        id: "activity",
        accessorKey: "activity",
        header: "AKTIVITAS",
        cell: ({ row }) => (
            <Badge variant={activityVariant(row.original.activity)} className="font-mono text-[10px]">
                {row.original.activity}
            </Badge>
        ),
    },
    {
        id: "email",
        accessorKey: "email",
        header: "EMAIL",
        cell: ({ row }) => <span className="text-sm">{row.original.email}</span>,
    },
    {
        id: "description",
        accessorKey: "description",
        header: "DESKRIPSI",
        cell: ({ row }) => (
            <span className="line-clamp-2 max-w-md text-xs text-muted-foreground">
                {row.original.description}
            </span>
        ),
    },
    {
        id: "company",
        header: "PERUSAHAAN",
        meta: { label: "Perusahaan" },
        // An untagged row (a login, a global change, an old row) and a deleted company both come as null (AC-L14).
        cell: ({ row }) => <span className="font-mono text-xs text-muted-foreground">{row.original.company_code ?? "-"}</span>,
    },
];
