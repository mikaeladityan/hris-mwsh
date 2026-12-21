import { useRef, useState } from "react";
import type { Column } from "@tanstack/react-table";
import { ArrowLeftToLine, ArrowRightToLine, Pin, PinOff, Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { cn } from "@/lib/utils";

const choices = [
    { side: "left", label: "Pin kiri", icon: ArrowLeftToLine },
    { side: "right", label: "Pin kanan", icon: ArrowRightToLine },
    { side: false, label: "Lepas pin", icon: PinOff },
] as const;

export function ColumnPinControl<TData>({ column }: { column: Column<TData> }) {
    const [open, setOpen] = useState(false);
    const triggerRef = useRef<HTMLButtonElement>(null);
    const gridRef = useRef<HTMLTableElement | null>(null);
    const label = typeof column.columnDef.header === "string" ? column.columnDef.header : column.id;
    const pinned = column.getIsPinned();

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button type="button" variant="ghost" size="icon"
                    ref={triggerRef} data-column-pin-trigger={column.id}
                    aria-label={`Atur pin ${label}`}
                    title={pinned ? `Pin ${pinned === "left" ? "kiri" : "kanan"}` : "Atur pin kolom"}
                    className={cn("size-5 shrink-0 rounded text-muted-foreground/50 hover:bg-primary/10 hover:text-primary", pinned && "bg-primary/10 text-primary")}
                    onPointerDown={(event) => event.stopPropagation()}
                    onClick={(event) => {
                        gridRef.current = event.currentTarget.closest("table");
                        event.stopPropagation();
                    }}>
                    <Pin className={cn("size-3", pinned === "right" && "-rotate-90")} />
                </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-40 p-1" aria-label={`Pin kolom ${label}`}
                onCloseAutoFocus={(event) => {
                    if (triggerRef.current?.isConnected) return;
                    // Pin/unpin replaces the draggable header and its original trigger.
                    event.preventDefault();
                    const triggers = gridRef.current?.tHead?.querySelectorAll<HTMLButtonElement>("[data-column-pin-trigger]");
                    Array.from(triggers ?? []).find((trigger) => trigger.dataset.columnPinTrigger === column.id)?.focus();
                }}
                onPointerDown={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()}>
                {choices.map(({ side, label: action, icon: Icon }) => (
                    <Button key={action} type="button" variant="ghost" size="sm"
                        aria-label={`${action} ${label}`} aria-pressed={pinned === side}
                        className="h-8 w-full justify-start gap-2 px-2 text-xs font-medium"
                        onClick={() => { column.pin(side); setOpen(false); }}>
                        <Icon className="size-3.5" />
                        {action}
                        {pinned === side && <Check className="ml-auto size-3 text-primary" />}
                    </Button>
                ))}
            </PopoverContent>
        </Popover>
    );
}
