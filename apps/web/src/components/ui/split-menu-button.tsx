import type { ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

interface Props {
    label: string;
    shortLabel?: string;
    icon?: ReactNode;
    menuLabel: string;
    disabled?: boolean;
    onAction: () => void;
    children: ReactNode;
}

export function SplitMenuButton({ label, shortLabel, icon, menuLabel, disabled, onAction, children }: Props) {
    return (
        <div className="inline-flex min-w-0 items-stretch rounded-md border border-border bg-card">
            <Button type="button" variant="ghost" size="sm"
                className="h-9 min-w-0 flex-1 justify-start rounded-r-none px-3"
                aria-label={label} disabled={disabled} onClick={onAction}>
                {icon}
                {shortLabel ? (
                    <>
                        <span className="truncate sm:hidden">{shortLabel}</span>
                        <span className="hidden truncate sm:inline">{label}</span>
                    </>
                ) : <span className="truncate">{label}</span>}
            </Button>
            <DropdownMenu>
                <Tooltip>
                    <TooltipTrigger asChild>
                        <DropdownMenuTrigger asChild>
                            <Button type="button" variant="ghost" size="sm"
                                className="size-9 shrink-0 rounded-l-none border-l border-border p-0"
                                aria-label={menuLabel}>
                                <ChevronDown aria-hidden="true" />
                            </Button>
                        </DropdownMenuTrigger>
                    </TooltipTrigger>
                    <TooltipContent>{menuLabel}</TooltipContent>
                </Tooltip>
                <DropdownMenuContent align="end" className="w-56">
                    {children}
                </DropdownMenuContent>
            </DropdownMenu>
        </div>
    );
}
