import { useEffect, type ReactNode } from "react";
import { useCurrentPageTitle } from "@/components/providers/page-title";
import { cn } from "@/lib/utils";
import { EmployeeBottomNav, type EmployeeNavItem } from "./bottom-nav";
import { EmployeeTopBar } from "./top-bar";

/** The scroll element of the shell. The router moves it to the top on a new page (`router.tsx`). */
export const EMPLOYEE_SCROLL_ID = "employee-scroll";

interface EmployeeShellProps {
    children: ReactNode;
    /** Bottom navigation entries. Default: the routes that exist (`EMPLOYEE_NAV_ITEMS`). */
    navItems?: readonly EmployeeNavItem[];
    /** Bell slot of the page head. */
    bell?: ReactNode;
    /** Beranda: the head lies on the dark panel that starts the page (AC161). */
    overlayHead?: boolean;
    /** Alert that floats over the top of every page. `privacy-notice` fills it (BR31). It never moves the page (AC166). */
    banner?: ReactNode;
}

/**
 * The employee shell (ADR 0039, BR27): mobile-only. One column that scrolls a page head and the
 * page above a fixed bottom navigation. On a wide screen the same column stays centered at a maximum width. ADR 0039 §1 sets this width limit for
 * the shell, so DS-L01 (no max width on page content) does not apply here.
 */
export function EmployeeShell({ children, navItems, bell, banner, overlayHead = false }: EmployeeShellProps) {
    const title = useCurrentPageTitle();
    // A dialog renders in `body`, outside the column. The mark gives it the controls of the employee app (`styles.css`).
    useEffect(() => {
        document.body.dataset.shell = "employee";
        return () => {
            delete document.body.dataset.shell;
        };
    }, []);
    return (
        <div className="flex h-dvh w-full justify-center overflow-hidden bg-muted/40">
            <div
                data-testid="employee-column"
                data-shell="employee"
                className="relative flex h-full w-full max-w-md min-w-0 flex-col overflow-hidden border-x border-border bg-background"
            >
                {banner ? (
                    // Only the alert takes a tap, so the page beside and below it stays usable.
                    <div data-testid="employee-banner-slot" className="pointer-events-none absolute inset-x-0 top-0 z-20 p-3 empty:hidden *:pointer-events-auto">
                        {banner}
                    </div>
                ) : null}
                {/* The padding stays on this element: the sticky action bars of the pages count on it (`-bottom-4`). */}
                <div
                    id={EMPLOYEE_SCROLL_ID}
                    data-testid="employee-scroll"
                    className={cn("relative flex min-h-0 flex-1 flex-col overflow-auto px-4 pb-4", !overlayHead && "pt-3")}
                >
                    <EmployeeTopBar title={title} bell={bell} overlay={overlayHead} />
                    <main className="shrink-0 grow">{children}</main>
                </div>
                <EmployeeBottomNav items={navItems} />
            </div>
        </div>
    );
}
