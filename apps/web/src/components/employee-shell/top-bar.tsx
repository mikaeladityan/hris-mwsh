import type { ReactNode } from "react";

interface EmployeeTopBarProps {
    title: string;
    /** The bell slot. `me/notifications` fills it (BR35); an empty slot takes no space. */
    bell?: ReactNode;
}

export function EmployeeTopBar({ title, bell }: EmployeeTopBarProps) {
    return (
        <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-background px-4">
            <h1 className="min-w-0 truncate text-base font-semibold tracking-tight text-foreground">{title}</h1>
            {bell ? <div className="flex shrink-0 items-center">{bell}</div> : null}
        </header>
    );
}
