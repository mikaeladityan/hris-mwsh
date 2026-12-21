import { useLayoutEffect, useRef, type ReactNode } from "react";
import type { HTMLAttributes } from "react";
import { ArrowLeft } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

const HEADER_HEIGHT_VAR = "--object-page-header-h";

export type ObjectPageSectionLink = { id: string; label: string };

export type ObjectPageHeaderProps = {
    backLink: ReactNode;
    title: ReactNode;
    statuses?: ReactNode;
    subtitle?: ReactNode;
    note?: ReactNode;
    actions?: ReactNode;
    sections?: readonly ObjectPageSectionLink[];
    navigationLabel: string;
    titleProps?: HTMLAttributes<HTMLHeadingElement> & { [key: `data-${string}`]: string | boolean | undefined };
    titleClassName?: string;
};

/** Sticky object page header with a title, statuses, actions and section anchors. */
export function ObjectPageHeader({ backLink, title, statuses, subtitle, note, actions, sections = [], navigationLabel, titleProps, titleClassName }: ObjectPageHeaderProps) {
    const ref = useRef<HTMLElement>(null);
    useLayoutEffect(() => {
        const header = ref.current;
        const root = header?.parentElement;
        if (!header || !root) return;
        const publish = () => root.style.setProperty(HEADER_HEIGHT_VAR, `${header.offsetHeight}px`);
        publish();
        if (typeof ResizeObserver === "undefined") return;
        const observer = new ResizeObserver(publish);
        observer.observe(header);
        return () => observer.disconnect();
    }, []);

    return (
        <header ref={ref} className="sticky -top-4 z-20 -mx-4 -mt-4 flex flex-col gap-3 border-b border-border bg-background px-4 py-3 md:-top-6 md:-mx-6 md:-mt-6 md:px-6">
            <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
                <div className="flex min-w-0 flex-col gap-1">
                    {backLink}
                    <div className="flex flex-wrap items-center gap-2">
                        <h1 {...titleProps} className={cn("min-w-0 break-words text-lg font-bold text-foreground md:text-2xl", titleClassName)}>{title}</h1>
                        {statuses}
                    </div>
                    {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
                    {note}
                </div>
                {actions}
            </div>
            {sections.length > 0 && (
                <nav aria-label={navigationLabel} className="-mx-1 flex gap-1 overflow-x-auto">
                    {sections.map((section) => (
                        <Button key={section.id} asChild variant="ghost" size="sm" className="shrink-0 text-xs">
                            <a href={`#${section.id}`}>{section.label}</a>
                        </Button>
                    ))}
                </nav>
            )}
        </header>
    );
}

/** Shared icon and link styling for object page back links. */
export function ObjectPageBackLink({ children }: { children: ReactNode }) {
    return <span className="inline-flex w-fit items-center gap-1.5 text-xs font-bold text-muted-foreground hover:text-foreground"><ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />{children}</span>;
}

export type ObjectPageSectionProps = { id: string; label?: string; children: ReactNode };

/** Section anchor with scroll offset for the sticky object page header. */
export function ObjectPageSection({ id, label, children }: ObjectPageSectionProps) {
    return (
        <section id={id} aria-label={label} className="flex flex-col gap-5 empty:hidden" style={{ scrollMarginTop: `calc(var(${HEADER_HEIGHT_VAR}, 10rem) + 1rem)` }}>
            {children}
        </section>
    );
}

