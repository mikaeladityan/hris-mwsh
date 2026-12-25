import type { ReactNode } from "react";
import { EmployeeBackLink } from "./back-link";

interface EmployeeTopBarProps {
    title: string;
    /** The bell slot. `me/notifications` fills it (BR35); an empty slot takes no space. */
    bell?: ReactNode;
    /** Beranda: the head lies on the dark panel of the page. It shows the bell only, and the title is for a screen reader. */
    overlay?: boolean;
}

/** The page head (BR27, AC161): no background and no border. It is a part of the page and scrolls with it. */
export function EmployeeTopBar({ title, bell, overlay = false }: EmployeeTopBarProps) {
    if (overlay) {
        return (
            // `attendance-surface` holds the colors of the dark panel. Only the bell takes a tap, so the panel below stays usable.
            <header className="attendance-surface pointer-events-none absolute inset-x-0 top-0 z-10 flex justify-end px-4 pt-3 text-hero-foreground">
                <h1 className="sr-only">{title}</h1>
                {bell ? <div className="pointer-events-auto -mr-2.5">{bell}</div> : null}
            </header>
        );
    }
    return (
        <header className="mb-3 flex min-h-11 shrink-0 items-center gap-1">
            <EmployeeBackLink />
            <h1 className="min-w-0 flex-1 text-2xl leading-tight font-semibold tracking-tight break-words text-foreground">{title}</h1>
            {bell ? <div className="-mr-2.5 shrink-0 self-start">{bell}</div> : null}
        </header>
    );
}
