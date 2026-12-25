import { ChevronRight, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

/** The class of a row of the Akun menu, for a `Button` (schedule BR65). */
export const menuRowClass = "h-auto min-h-13 w-full justify-start gap-3 rounded-none px-4 py-2 text-left text-sm font-medium whitespace-normal";

interface MenuRowContentProps {
    icon: LucideIcon;
    label: string;
    /** `danger` is the logout: it leads to no page, so it has no arrow. */
    tone?: "default" | "danger";
    /** The action runs: the icon turns. */
    pending?: boolean;
}

/** The content of a menu row: the icon on a tinted tile, the label, and the arrow. */
export function MenuRowContent({ icon: Icon, label, tone = "default", pending = false }: MenuRowContentProps) {
    const danger = tone === "danger";
    return (
        <>
            <span
                className={cn(
                    "flex size-9.5 shrink-0 items-center justify-center rounded-sm",
                    danger ? "bg-destructive/10 text-destructive" : "bg-primary/10 text-primary",
                )}
            >
                <Icon aria-hidden="true" className={cn("size-5", pending && "animate-spin")} />
            </span>
            <span className={cn("min-w-0 flex-1 break-words", danger && "text-destructive")}>{label}</span>
            {!danger && <ChevronRight aria-hidden="true" className="size-5 text-muted-foreground" />}
        </>
    );
}
