import type { ColumnOrderState, Table, Updater } from "@tanstack/react-table";
import { GripVertical, Settings2, ChevronDown } from "lucide-react";
import { Reorder } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { cn } from "@/lib/utils";

export function ColumnSettings<TData>({ table, columnOrder, enableReorder, compactTrigger = false, onOrderChange, onResetPinning }: {
    table: Table<TData>;
    columnOrder: ColumnOrderState;
    enableReorder: boolean;
    compactTrigger?: boolean;
    onOrderChange: (updater: Updater<ColumnOrderState>) => void;
    onResetPinning: () => void;
}) {
    return (
        <Popover>
            <PopoverTrigger asChild>
                <Button
                    variant="outline"
                    size="sm"
                    aria-label="Kolom"
                    className={cn(
                        "z-1 rounded bg-card text-muted-foreground transition-all hover:text-primary",
                        compactTrigger && "gap-1 px-2 sm:gap-2 sm:px-3",
                    )}
                >
                    <Settings2 aria-hidden="true" className={cn("size-4", compactTrigger ? "sm:mr-2" : "mr-2")} />
                    <span data-slot="column-settings-label">Kolom</span>
                    <ChevronDown aria-hidden="true" className={cn("size-3 opacity-50", compactTrigger ? "hidden sm:ml-2 sm:block" : "ml-2")} />
                </Button>
            </PopoverTrigger>
            <PopoverContent
                aria-label="Pengaturan kolom"
                align="end"
                className="w-64 p-2 z-50 rounded shadow-md border bg-card"
            >
                <div className="px-3 py-2 text-[10px] font-bold text-muted-foreground uppercase tracking-widest border-b mb-1">
                    Urutan & Visibilitas
                </div>
                <Reorder.Group
                    axis="y"
                    values={columnOrder}
                    onReorder={(newOrder) => {
                        const withoutSelect = newOrder.filter((id) => id !== "select");
                        onOrderChange(
                            newOrder.includes("select") ? ["select", ...withoutSelect] : newOrder,
                        );
                    }}
                    className="max-h-[350px] overflow-auto py-1 space-y-0.5"
                >
                    {columnOrder.map((columnId) => {
                        // Safe lookup to prevent crash
                        const column = table
                            .getAllLeafColumns()
                            .find((c) => c.id === columnId);
                        if (!column) return null;
                        const isHidable = column.getCanHide();
                        const header =
                            column.columnDef.meta?.label ??
                            (typeof column.columnDef.header === "string"
                                ? column.columnDef.header
                                : column.id === "select"
                                  ? "Selection"
                                  : column.id || "Action");

                        // Skip select column from reordering in UI if needed, or allow it
                        if (column.id === "select") return null;

                        return (
                            <Reorder.Item
                                key={columnId}
                                value={columnId}
                                drag={enableReorder ? "y" : false}
                                className={cn(
                                    "flex items-center gap-2 px-2 py-1.5 rounded-lg hover:bg-muted transition-colors group",
                                    enableReorder ? "cursor-default" : "cursor-pointer"
                                )}
                            >
                                {enableReorder && (
                                    <div className="cursor-grab active:cursor-grabbing p-1 text-muted-foreground group-hover:text-muted-foreground transition-colors">
                                        <GripVertical className="size-3.5" />
                                    </div>
                                )}
                                <div className="flex items-center gap-2 flex-1">
                                    <Checkbox
                                        id={`col-vis-${columnId}`}
                                        checked={column.getIsVisible()}
                                        onCheckedChange={(val) =>
                                            column.toggleVisibility(!!val)
                                        }
                                        disabled={!isHidable}
                                        className="size-4 rounded border data-[state=checked]:bg-primary data-[state=checked]:border-primary"
                                    />
                                    <label
                                        htmlFor={`col-vis-${columnId}`}
                                        className="text-xs font-semibold text-foreground flex-1 truncate cursor-pointer select-none"
                                    >
                                        {header}
                                    </label>
                                </div>
                            </Reorder.Item>
                        );
                    })}
                </Reorder.Group>
                <div role="separator" className="my-1 border-t border-border" />
                <Button
                    variant="ghost"
                    size="sm"
                    className="w-full text-xs font-semibold text-primary hover:bg-primary/5 rounded-lg py-2 h-auto"
                    onClick={() => {
                        onOrderChange(table.getAllLeafColumns().map((d) => d.id));
                        table.resetColumnVisibility();
                        onResetPinning();
                    }}
                >
                    Reset ke Default
                </Button>
            </PopoverContent>
        </Popover>
    );
}
