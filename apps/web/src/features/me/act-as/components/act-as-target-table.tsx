import { useMemo } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { MoreHorizontal, UserCheck } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { QueryActAsTargetDTO, ResponseActAsTargetDTO } from "@/lib/contract-types";
import { useActAsTargets } from "../use.act-as";

type Props = {
    // The table state always holds a page and a size; the generated query leaves both optional.
    params: QueryActAsTargetDTO & { page: number; take: number };
    onPageChange: (page: number) => void;
    onPageSizeChange: (size: number) => void;
    onStart: (target: ResponseActAsTargetDTO) => void;
};

function targetColumns(onStart: Props["onStart"]): ColumnDef<ResponseActAsTargetDTO>[] {
    return [
        {
            id: "name",
            accessorKey: "name",
            header: "Nama",
            cell: ({ row }) => <span className="font-bold text-foreground">{row.original.name}</span>,
        },
        {
            id: "email",
            accessorKey: "email",
            header: "Email",
            cell: ({ row }) => <span className="text-foreground">{row.original.email}</span>,
        },
        {
            id: "role_name",
            accessorKey: "role_name",
            header: "Jabatan",
            cell: ({ row }) => <span className="text-foreground">{row.original.role_name}</span>,
        },
        {
            id: "division_name",
            accessorKey: "division_name",
            header: "Divisi",
            cell: ({ row }) => <span className="text-foreground">{row.original.division_name}</span>,
        },
        {
            id: "actions",
            meta: { label: "Aksi" },
            header: "",
            cell: ({ row }) => (
                <div className="flex justify-end">
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button size="icon" variant="ghost" aria-label="Aksi">
                                <MoreHorizontal className="size-4" />
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-48">
                            <DropdownMenuItem onClick={() => onStart(row.original)}>
                                <UserCheck className="size-4" /> Act-as
                            </DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            ),
        },
    ];
}

/** Target view of Manage User (BR13): the accounts the caller may act as. Read only; the row menu starts act-as. */
export function ActAsTargetTable({ params, onPageChange, onPageSizeChange, onStart }: Props) {
    const { data, isLoading, isError } = useActAsTargets(params);
    const columns = useMemo(() => targetColumns(onStart), [onStart]);

    if (isLoading) return <TableSkeleton />;
    if (isError || !data) {
        return (
            <Alert variant="destructive">
                <AlertTitle>Daftar akun tidak dapat dimuat</AlertTitle>
                <AlertDescription>Muat ulang halaman, lalu coba lagi.</AlertDescription>
            </Alert>
        );
    }
    if (data.total === 0) {
        return (
            <div className="flex flex-col items-center gap-1 py-12 text-center">
                <p className="text-sm font-bold text-foreground">Belum ada akun target</p>
                <p className="text-xs text-muted-foreground">
                    {params.search ? "Tidak ada akun yang cocok dengan pencarian." : "Belum ada akun yang dapat Anda act-as."}
                </p>
            </div>
        );
    }
    return (
        <DataTable
            tableId="act-as-target-list"
            columns={columns}
            data={data.items}
            page={params.page}
            pageSize={params.take}
            total={data.total}
            onPageChange={onPageChange}
            onPageSizeChange={onPageSizeChange}
        />
    );
}
