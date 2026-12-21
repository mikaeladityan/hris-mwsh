import { isListWindowCapped, listPageCount, MAX_LIST_WINDOW } from "@hris/shared/lib/boundary";
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select";
import { cn, formatNumber } from "@/lib/utils";

export interface DataTablePaginationProps {
    page: number;
    take: number;
    total: number;
    /** The server capped the total at the list window. Shows "10.000+" and the window info text. */
    totalCapped?: boolean;
    pageLength?: number[];
    onPageChange: (page: number) => void;
    onPageSizeChange: (take: number) => void;
    className?: string;
}

export function DataTablePagination({
    page,
    take,
    total,
    totalCapped,
    pageLength = [10, 25, 50, 100, 250, 500],
    onPageChange,
    onPageSizeChange,
    className,
}: DataTablePaginationProps) {
    const totalPages = listPageCount(total, take);
    const capped = totalCapped ?? isListWindowCapped(total, take);
    const totalText = totalCapped === true ?`${formatNumber(MAX_LIST_WINDOW)}+` : formatNumber(total);
    const startItem = total === 0 ? 0 : (page - 1) * take + 1;
    const endItem = Math.min(total, page * take);
    const sizes = Array.from(new Set([...pageLength, take])).sort((a, b) => a - b);

    return (
        <div
            className={cn(
                "flex flex-col sm:flex-row sm:flex-wrap items-center justify-between gap-4 py-2 px-1",
                className,
            )}
        >
            <div className="flex items-center gap-2">
                <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                    Menampilkan{" "}
                    <span className="text-foreground font-bold">
                        {formatNumber(startItem)}-{formatNumber(endItem)}
                    </span>{" "}
                    dari{" "}
                    <span className="text-foreground font-bold">{totalText}</span>
                </p>
            </div>

            <div className="flex flex-wrap items-center gap-3">
                <div className="flex items-center gap-1.5">
                    <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                        Baris
                    </span>
                    <Select
                        value={take.toString()}
                        onValueChange={(v) => onPageSizeChange(Number(v))}
                    >
                        <SelectTrigger
                            size="sm"
                            className="h-7 w-auto gap-1 px-2 text-xs font-bold"
                        >
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent align="end" className="min-w-0">
                            {sizes.map((s) => (
                                <SelectItem key={s} value={s.toString()} className="text-xs">
                                    {s}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                </div>

                <div className="flex items-center gap-1.5">
                    <div className="flex h-7 items-center justify-center rounded-md bg-muted/50 px-2.5 text-xs font-bold tabular-nums text-foreground">
                        {page} <span className="mx-1.5 font-normal text-muted-foreground">/</span>{" "}
                        {totalPages}
                    </div>

                    <div className="flex items-center gap-1">
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7 rounded-md shadow-none transition-all hover:bg-muted hover:text-primary"
                            aria-label="Halaman pertama"
                            onClick={() => onPageChange(1)}
                            disabled={page <= 1 || total === 0}
                        >
                            <ChevronsLeft size={14} />
                        </Button>
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7 rounded-md shadow-none transition-all hover:bg-muted hover:text-primary"
                            aria-label="Halaman sebelumnya"
                            onClick={() => onPageChange(page - 1)}
                            disabled={page <= 1 || total === 0}
                        >
                            <ChevronLeft size={14} />
                        </Button>
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7 rounded-md shadow-none transition-all hover:bg-muted hover:text-primary"
                            aria-label="Halaman berikutnya"
                            onClick={() => onPageChange(page + 1)}
                            disabled={page >= totalPages || total === 0}
                        >
                            <ChevronRight size={14} />
                        </Button>
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7 rounded-md shadow-none transition-all hover:bg-muted hover:text-primary"
                            aria-label="Halaman terakhir"
                            onClick={() => onPageChange(totalPages)}
                            disabled={page >= totalPages || total === 0}
                        >
                            <ChevronsRight size={14} />
                        </Button>
                    </div>
                </div>
            </div>
            {capped && (
                <p className="w-full text-xs text-muted-foreground sm:text-right">
                    Hanya {formatNumber(MAX_LIST_WINDOW)} data pertama yang bisa dibuka. Persempit pencarian atau filter untuk melihat data lain.
                </p>
            )}
        </div>
    );
}
