import { Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

interface MenuSearchTriggerProps {
    collapsed?: boolean;
    onOpen: (trigger: HTMLButtonElement) => void;
}

export function MenuSearchTrigger({ collapsed = false, onOpen }: MenuSearchTriggerProps) {
    const trigger = (
        <Button variant="outline" size="sm" aria-label="Cari menu" aria-haspopup="dialog"
            onClick={event => onOpen(event.currentTarget)}
            className={cn(
                "h-9 w-full justify-start gap-2 border-sidebar-foreground/10 bg-sidebar-foreground/[0.04] px-3 font-normal text-sidebar-foreground/65 hover:bg-sidebar-foreground/[0.08] hover:text-sidebar-foreground",
                collapsed && "justify-center px-0",
            )}>
            <Search className="size-4" aria-hidden="true" />
            {!collapsed && <span>Cari menu…</span>}
        </Button>
    );

    if (!collapsed) return trigger;
    return <Tooltip>
        <TooltipTrigger asChild>{trigger}</TooltipTrigger>
        <TooltipContent side="right">Cari menu</TooltipContent>
    </Tooltip>;
}
